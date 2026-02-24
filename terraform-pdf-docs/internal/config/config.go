package config

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Config holds the CLI configuration
type Config struct {
	WebhookURL    string `json:"webhook_url"`
	BlobAccount   string `json:"blob_account"`
	BlobContainer string `json:"blob_container"`
}

// Load reads config from file, falling back to defaults
func Load(cfgFile string) (*Config, error) {
	cfg := &Config{
		BlobContainer: "terraform-docs",
	}

	if cfgFile == "" {
		home, err := os.UserHomeDir()
		if err == nil {
			cfgFile = filepath.Join(home, ".terraform-pdf-docs.json")
		}
	}

	if cfgFile != "" {
		data, err := os.ReadFile(cfgFile)
		if err == nil {
			// File exists, parse it
			if err := json.Unmarshal(data, cfg); err != nil {
				return nil, err
			}
		}
		// If file doesn't exist, that's OK - use defaults
	}

	return cfg, nil
}
