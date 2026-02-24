package state

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob"
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsimple"
)

const (
	BackendLocal   = "local"
	BackendAzureRM = "azurerm"
)

// Reader reads Terraform state from various backends
type Reader struct {
	workDir string
	backend string
	config  *backendConfig
}

// backendConfig holds AzureRM backend configuration
type backendConfig struct {
	ResourceGroup  string `hcl:"resource_group_name,optional"`
	StorageAccount string `hcl:"storage_account_name,optional"`
	ContainerName  string `hcl:"container_name,optional"`
	Key            string `hcl:"key,optional"`
	// For partial config from environment
	SubscriptionID string
}

// tfFileBackend is used to parse backend blocks from .tf files
type tfFileBackend struct {
	Terraform []tfTerraformBlock `hcl:"terraform,block"`
	Remain    hcl.Body           `hcl:",remain"`
}

type tfTerraformBlock struct {
	Backend []tfBackendBlock `hcl:"backend,block"`
	Remain  hcl.Body         `hcl:",remain"`
}

type tfBackendBlock struct {
	Type   string   `hcl:"type,label"`
	Remain hcl.Body `hcl:",remain"`
}

// NewReader creates a new state reader for the given working directory
func NewReader(workDir string) *Reader {
	return &Reader{
		workDir: workDir,
	}
}

// DetectBackend determines which backend is configured
func (r *Reader) DetectBackend() (string, error) {
	// Strategy 1: Check for local terraform.tfstate
	localState := filepath.Join(r.workDir, "terraform.tfstate")
	if _, err := os.Stat(localState); err == nil {
		r.backend = BackendLocal
		return BackendLocal, nil
	}

	// Strategy 2: Parse .tf files for backend configuration
	backendType, cfg, err := r.parseBackendFromHCL()
	if err == nil && backendType != "" {
		r.backend = backendType
		r.config = cfg
		return backendType, nil
	}

	// Strategy 3: Check .terraform directory for cached state
	tfDir := filepath.Join(r.workDir, ".terraform")
	if _, err := os.Stat(tfDir); err == nil {
		// Try to read from terraform show
		r.backend = BackendLocal // Will use `terraform show`
		return "auto (terraform show)", nil
	}

	return "", fmt.Errorf("no Terraform state found in %s. Run 'terraform init' and 'terraform apply' first", r.workDir)
}

// ReadState returns the terraform state as a JSON string
func (r *Reader) ReadState() (string, error) {
	switch r.backend {
	case BackendLocal:
		return r.readLocalState()
	case BackendAzureRM:
		return r.readAzureRMState()
	default:
		// Fallback: try terraform show -json
		return r.readViaCLI()
	}
}

// readLocalState reads terraform.tfstate from disk
func (r *Reader) readLocalState() (string, error) {
	statePath := filepath.Join(r.workDir, "terraform.tfstate")
	data, err := os.ReadFile(statePath)
	if err != nil {
		// Fallback to terraform show
		return r.readViaCLI()
	}

	// Validate it's valid JSON
	var js json.RawMessage
	if err := json.Unmarshal(data, &js); err != nil {
		return "", fmt.Errorf("terraform.tfstate is not valid JSON: %w", err)
	}

	return string(data), nil
}

// readAzureRMState downloads state from Azure Blob Storage
func (r *Reader) readAzureRMState() (string, error) {
	if r.config == nil {
		return "", fmt.Errorf("azurerm backend configuration is incomplete")
	}

	cfg := r.config

	// Try environment variables for partial config
	if cfg.StorageAccount == "" {
		cfg.StorageAccount = os.Getenv("ARM_STORAGE_ACCOUNT")
	}
	if cfg.ContainerName == "" {
		cfg.ContainerName = os.Getenv("ARM_CONTAINER_NAME")
	}
	if cfg.Key == "" {
		cfg.Key = os.Getenv("ARM_STATE_KEY")
	}
	if cfg.ResourceGroup == "" {
		cfg.ResourceGroup = os.Getenv("ARM_RESOURCE_GROUP")
	}

	// Validate required fields
	if cfg.StorageAccount == "" || cfg.ContainerName == "" || cfg.Key == "" {
		// Fallback to terraform CLI if config is incomplete
		return r.readViaCLI()
	}

	// Build the blob service URL
	serviceURL := fmt.Sprintf("https://%s.blob.core.windows.net", cfg.StorageAccount)

	// Use DefaultAzureCredential (supports az login, managed identity, env vars, etc.)
	cred, err := azidentity.NewDefaultAzureCredential(nil)
	if err != nil {
		// If Azure auth fails, fallback to terraform CLI
		return r.readViaCLI()
	}

	client, err := azblob.NewClient(serviceURL, cred, nil)
	if err != nil {
		return r.readViaCLI()
	}

	ctx := context.Background()
	resp, err := client.DownloadStream(ctx, cfg.ContainerName, cfg.Key, nil)
	if err != nil {
		// Could be access key based - fallback to CLI
		return r.readViaCLI()
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read state blob: %w", err)
	}

	// Validate JSON
	var js json.RawMessage
	if err := json.Unmarshal(data, &js); err != nil {
		return "", fmt.Errorf("downloaded state is not valid JSON: %w", err)
	}

	return string(data), nil
}

// readViaCLI uses `terraform show -json` as a fallback
func (r *Reader) readViaCLI() (string, error) {
	cmd := exec.Command("terraform", "show", "-json")
	cmd.Dir = r.workDir

	output, err := cmd.Output()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return "", fmt.Errorf("terraform show failed: %s", string(exitErr.Stderr))
		}
		return "", fmt.Errorf("terraform show failed: %w (is Terraform installed and initialized?)", err)
	}

	// Validate JSON
	var js json.RawMessage
	if err := json.Unmarshal(output, &js); err != nil {
		return "", fmt.Errorf("terraform show output is not valid JSON: %w", err)
	}

	return string(output), nil
}

// parseBackendFromHCL scans .tf files for backend configuration
func (r *Reader) parseBackendFromHCL() (string, *backendConfig, error) {
	// Look for all .tf files
	tfFiles, err := filepath.Glob(filepath.Join(r.workDir, "*.tf"))
	if err != nil {
		return "", nil, err
	}

	for _, tfFile := range tfFiles {
		content, err := os.ReadFile(tfFile)
		if err != nil {
			continue
		}

		strContent := string(content)

		// Quick check: does the file contain a backend block?
		if !strings.Contains(strContent, "backend") {
			continue
		}

		// Check for azurerm backend
		if strings.Contains(strContent, `backend "azurerm"`) || strings.Contains(strContent, "backend \"azurerm\"") {
			cfg := &backendConfig{}
			// Try to extract config values via simple parsing
			cfg.StorageAccount = extractHCLValue(strContent, "storage_account_name")
			cfg.ContainerName = extractHCLValue(strContent, "container_name")
			cfg.Key = extractHCLValue(strContent, "key")
			cfg.ResourceGroup = extractHCLValue(strContent, "resource_group_name")
			return BackendAzureRM, cfg, nil
		}

		// Check for local backend (or no backend = local)
		if strings.Contains(strContent, `backend "local"`) {
			return BackendLocal, nil, nil
		}
	}

	return "", nil, fmt.Errorf("no backend configuration found")
}

// extractHCLValue does a simple string extraction for HCL attribute values.
// This is intentionally simple - for complex configs, we fallback to terraform CLI.
func extractHCLValue(content, key string) string {
	// Search for: key = "value" or key = var.something
	lines := strings.Split(content, "\n")
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, key) {
			parts := strings.SplitN(trimmed, "=", 2)
			if len(parts) == 2 {
				val := strings.TrimSpace(parts[1])
				// Remove quotes
				val = strings.Trim(val, "\"")
				// If it's a variable reference, we can't resolve it
				if strings.HasPrefix(val, "var.") || strings.HasPrefix(val, "local.") {
					return ""
				}
				return val
			}
		}
	}
	return ""
}

// Ensure we use hclsimple to satisfy the import (it's used in more complex parsing scenarios)
var _ = hclsimple.Decode
