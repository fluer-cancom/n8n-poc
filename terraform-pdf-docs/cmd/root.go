package cmd

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/cancom/terraform-pdf-docs/internal/config"
	"github.com/cancom/terraform-pdf-docs/internal/n8n"
	"github.com/cancom/terraform-pdf-docs/internal/packager"
	"github.com/cancom/terraform-pdf-docs/internal/state"
	"github.com/cancom/terraform-pdf-docs/internal/ui"
	"github.com/spf13/cobra"
)

var (
	cfgFile       string
	workDir       string
	customerName  string
	projectName   string
	uploadMode    string
	includeTF     bool
	outputFile    string
	webhookURL    string
	blobAccount   string
	blobContainer string
)

var rootCmd = &cobra.Command{
	Use:   "terraform-pdf-docs [directory]",
	Short: "Generate PDF documentation from Terraform codebases",
	Long: `terraform-pdf-docs reads a Terraform codebase and its state
(local or AzureRM backend) and generates a professional, customer-ready
PDF documentation via an n8n workflow.

The documentation contains:
  - Section 1: Azure Resources (always included)
  - Section 2: Terraform Deployment (optional)

Examples:
  # Use current directory
  terraform-pdf-docs

  # Specify a directory
  terraform-pdf-docs /path/to/terraform/project

  # Skip Terraform section, custom output
  terraform-pdf-docs --no-terraform --output my-docs.pdf

  # Upload codebase via Azure Blob Storage
  terraform-pdf-docs --upload blob --blob-account mystorageacct --blob-container tf-docs`,
	Args: cobra.MaximumNArgs(1),
	RunE: runGenerate,
}

func Execute() error {
	return rootCmd.Execute()
}

func init() {
	rootCmd.Flags().StringVarP(&cfgFile, "config", "c", "", "config file (default: ~/.terraform-pdf-docs.yaml)")
	rootCmd.Flags().StringVarP(&customerName, "customer", "C", "", "customer name for the documentation (required)")
	rootCmd.Flags().StringVarP(&projectName, "project", "P", "", "project name for the documentation (required)")
	rootCmd.Flags().StringVarP(&uploadMode, "upload", "u", "base64", "codebase upload mode: 'base64' (zip+base64) or 'blob' (Azure Blob Storage)")
	rootCmd.Flags().BoolVar(&includeTF, "terraform", true, "include Terraform deployment section")
	rootCmd.Flags().StringVarP(&outputFile, "output", "o", "", "output PDF file path (default: <project>_Azure_Documentation.pdf)")
	rootCmd.Flags().StringVar(&webhookURL, "webhook-url", "", "n8n webhook URL (default from config or env N8N_WEBHOOK_URL)")
	rootCmd.Flags().StringVar(&blobAccount, "blob-account", "", "Azure Storage account name (for blob upload mode)")
	rootCmd.Flags().StringVar(&blobContainer, "blob-container", "terraform-docs", "Azure Blob Storage container name")

	rootCmd.MarkFlagRequired("customer")
	rootCmd.MarkFlagRequired("project")
}

func runGenerate(cmd *cobra.Command, args []string) error {
	// Determine working directory
	if len(args) > 0 {
		workDir = args[0]
	} else {
		var err error
		workDir, err = os.Getwd()
		if err != nil {
			return fmt.Errorf("could not determine working directory: %w", err)
		}
	}

	// Resolve to absolute path
	absDir, err := filepath.Abs(workDir)
	if err != nil {
		return fmt.Errorf("could not resolve path: %w", err)
	}
	workDir = absDir

	// Verify directory exists
	info, err := os.Stat(workDir)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("directory does not exist: %s", workDir)
	}

	// Load config
	cfg, err := config.Load(cfgFile)
	if err != nil {
		return fmt.Errorf("config error: %w", err)
	}

	// Override config with flags
	if webhookURL != "" {
		cfg.WebhookURL = webhookURL
	}
	if cfg.WebhookURL == "" {
		cfg.WebhookURL = os.Getenv("N8N_WEBHOOK_URL")
	}
	if cfg.WebhookURL == "" {
		return fmt.Errorf("webhook URL not set. Use --webhook-url, N8N_WEBHOOK_URL env, or config file")
	}

	ui.PrintBanner()
	ui.PrintInfo("Working directory: %s", workDir)
	ui.PrintInfo("Customer: %s", customerName)
	ui.PrintInfo("Project: %s", projectName)
	ui.PrintInfo("Upload mode: %s", uploadMode)
	ui.PrintInfo("Include Terraform section: %v", includeTF)
	fmt.Println()

	// ── Step 1: Detect and download Terraform state ──
	ui.PrintStep(1, 4, "Detecting Terraform state...")

	stateReader := state.NewReader(workDir)
	backendType, err := stateReader.DetectBackend()
	if err != nil {
		return fmt.Errorf("failed to detect Terraform backend: %w", err)
	}
	ui.PrintInfo("Detected backend: %s", backendType)

	stateJSON, err := stateReader.ReadState()
	if err != nil {
		return fmt.Errorf("failed to read Terraform state: %w", err)
	}
	ui.PrintSuccess("Terraform state loaded (%d bytes)", len(stateJSON))

	// ── Step 2: Package Terraform codebase ──
	ui.PrintStep(2, 4, "Packaging Terraform codebase...")

	var codebasePayload packager.CodebasePayload
	switch uploadMode {
	case "base64":
		codebasePayload, err = packager.PackAsBase64Zip(workDir)
	case "blob":
		if blobAccount == "" {
			blobAccount = cfg.BlobAccount
		}
		if blobContainer == "" {
			blobContainer = cfg.BlobContainer
		}
		if blobAccount == "" {
			return fmt.Errorf("blob-account is required for blob upload mode")
		}
		codebasePayload, err = packager.UploadToBlob(workDir, blobAccount, blobContainer)
	default:
		return fmt.Errorf("invalid upload mode: %s (use 'base64' or 'blob')", uploadMode)
	}
	if err != nil {
		return fmt.Errorf("failed to package codebase: %w", err)
	}
	ui.PrintSuccess("Codebase packaged via %s (%s)", uploadMode, codebasePayload.Summary())

	// ── Step 3: Send to n8n workflow ──
	ui.PrintStep(3, 4, "Sending to n8n workflow...")

	client := n8n.NewClient(cfg.WebhookURL)
	request := n8n.GenerateRequest{
		CustomerName:            customerName,
		ProjectName:             projectName,
		IncludeTerraformSection: includeTF,
		TerraformState:          stateJSON,
		CodebaseMode:            uploadMode,
		CodebaseBase64:          codebasePayload.Base64Data,
		CodebaseBlobURL:         codebasePayload.BlobURL,
	}

	pdfData, err := client.GenerateDocumentation(request)
	if err != nil {
		return fmt.Errorf("workflow execution failed: %w", err)
	}
	ui.PrintSuccess("Documentation generated (%d bytes)", len(pdfData))

	// ── Step 4: Save PDF ──
	ui.PrintStep(4, 4, "Saving PDF...")

	if outputFile == "" {
		safeName := sanitizeFilename(projectName)
		outputFile = fmt.Sprintf("%s_Azure_Documentation.pdf", safeName)
	}

	if err := os.WriteFile(outputFile, pdfData, 0644); err != nil {
		return fmt.Errorf("failed to save PDF: %w", err)
	}

	ui.PrintSuccess("PDF saved to: %s", outputFile)
	fmt.Println()
	ui.PrintDone(outputFile)
	return nil
}

func sanitizeFilename(name string) string {
	result := make([]byte, 0, len(name))
	for i := 0; i < len(name); i++ {
		c := name[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' {
			result = append(result, c)
		} else {
			result = append(result, '_')
		}
	}
	return string(result)
}
