package packager

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob"
)

// CodebasePayload represents the packaged codebase
type CodebasePayload struct {
	Mode       string // "base64" or "blob"
	Base64Data string // Used for base64 mode
	BlobURL    string // Used for blob mode
	FileCount  int
	TotalSize  int64
}

// Summary returns a human-readable summary
func (p CodebasePayload) Summary() string {
	switch p.Mode {
	case "base64":
		return fmt.Sprintf("%d files, %d KB base64", p.FileCount, len(p.Base64Data)/1024)
	case "blob":
		return fmt.Sprintf("%d files uploaded to %s", p.FileCount, p.BlobURL)
	default:
		return "unknown"
	}
}

// Terraform-relevant file extensions
var tfExtensions = map[string]bool{
	".tf":       true,
	".tfvars":   true,
	".hcl":      true,
	".auto.tfvars": true,
}

// Directories to always skip
var skipDirs = map[string]bool{
	".terraform": true,
	".git":       true,
	"node_modules": true,
	"__pycache__":  true,
}

// PackAsBase64Zip creates a zip archive of the Terraform files and returns it as base64
func PackAsBase64Zip(workDir string) (CodebasePayload, error) {
	payload := CodebasePayload{Mode: "base64"}

	var buf bytes.Buffer
	zipWriter := zip.NewWriter(&buf)

	err := filepath.Walk(workDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// Get relative path
		relPath, err := filepath.Rel(workDir, path)
		if err != nil {
			return err
		}

		// Skip hidden and irrelevant directories
		if info.IsDir() {
			baseName := filepath.Base(path)
			if skipDirs[baseName] || strings.HasPrefix(baseName, ".") {
				return filepath.SkipDir
			}
			return nil
		}

		// Only include Terraform-relevant files
		if !isTerraformFile(path) {
			return nil
		}

		// Skip very large files (> 10MB)
		if info.Size() > 10*1024*1024 {
			return nil
		}

		// Create zip entry
		header, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		header.Name = relPath
		header.Method = zip.Deflate

		writer, err := zipWriter.CreateHeader(header)
		if err != nil {
			return err
		}

		file, err := os.Open(path)
		if err != nil {
			return err
		}
		defer file.Close()

		written, err := io.Copy(writer, file)
		if err != nil {
			return err
		}

		payload.FileCount++
		payload.TotalSize += written
		return nil
	})

	if err != nil {
		return payload, fmt.Errorf("failed to create zip: %w", err)
	}

	if err := zipWriter.Close(); err != nil {
		return payload, fmt.Errorf("failed to close zip: %w", err)
	}

	if payload.FileCount == 0 {
		return payload, fmt.Errorf("no Terraform files found in %s", workDir)
	}

	payload.Base64Data = base64.StdEncoding.EncodeToString(buf.Bytes())
	return payload, nil
}

// UploadToBlob uploads the Terraform codebase to Azure Blob Storage
func UploadToBlob(workDir, storageAccount, containerName string) (CodebasePayload, error) {
	payload := CodebasePayload{Mode: "blob"}

	// First create the zip in memory
	zipPayload, err := PackAsBase64Zip(workDir)
	if err != nil {
		return payload, err
	}

	// Decode base64 back to bytes for upload
	zipData, err := base64.StdEncoding.DecodeString(zipPayload.Base64Data)
	if err != nil {
		return payload, fmt.Errorf("failed to decode zip: %w", err)
	}

	// Generate a unique blob name
	timestamp := time.Now().Format("20060102-150405")
	blobName := fmt.Sprintf("terraform-codebase-%s.zip", timestamp)

	// Upload to Azure Blob Storage
	serviceURL := fmt.Sprintf("https://%s.blob.core.windows.net", storageAccount)

	cred, err := azidentity.NewDefaultAzureCredential(nil)
	if err != nil {
		return payload, fmt.Errorf("Azure authentication failed: %w", err)
	}

	client, err := azblob.NewClient(serviceURL, cred, nil)
	if err != nil {
		return payload, fmt.Errorf("failed to create blob client: %w", err)
	}

	ctx := context.Background()
	_, err = client.UploadBuffer(ctx, containerName, blobName, zipData, nil)
	if err != nil {
		return payload, fmt.Errorf("failed to upload to blob storage: %w", err)
	}

	payload.FileCount = zipPayload.FileCount
	payload.TotalSize = zipPayload.TotalSize
	payload.BlobURL = fmt.Sprintf("%s/%s/%s", serviceURL, containerName, blobName)

	return payload, nil
}

// isTerraformFile checks if a file is relevant for Terraform documentation
func isTerraformFile(path string) bool {
	ext := filepath.Ext(path)
	base := filepath.Base(path)

	// Direct extension match
	if tfExtensions[ext] {
		return true
	}

	// .auto.tfvars files
	if strings.HasSuffix(base, ".auto.tfvars") {
		return true
	}

	// Include README, docs etc.
	lowerBase := strings.ToLower(base)
	if lowerBase == "readme.md" || lowerBase == "readme.txt" || lowerBase == "changelog.md" {
		return true
	}

	// Include .tfvars files
	if ext == ".tfvars" {
		return true
	}

	// terraform.lock.hcl
	if base == ".terraform.lock.hcl" {
		return true
	}

	return false
}
