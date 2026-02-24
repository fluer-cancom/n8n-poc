package n8n

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Client communicates with the n8n webhook
type Client struct {
	webhookURL string
	httpClient *http.Client
}

// GenerateRequest is the payload sent to the n8n workflow
type GenerateRequest struct {
	CustomerName            string `json:"customer_name"`
	ProjectName             string `json:"project_name"`
	IncludeTerraformSection bool   `json:"include_terraform_section"`
	TerraformState          string `json:"terraform_state"`
	CodebaseMode            string `json:"codebase_mode"`
	CodebaseBase64          string `json:"codebase_base64,omitempty"`
	CodebaseBlobURL         string `json:"codebase_blob_url,omitempty"`
}

// ErrorResponse from the n8n webhook
type ErrorResponse struct {
	Message string `json:"message"`
	Error   string `json:"error"`
}

// NewClient creates a new n8n webhook client
func NewClient(webhookURL string) *Client {
	return &Client{
		webhookURL: webhookURL,
		httpClient: &http.Client{
			Timeout: 5 * time.Minute, // PDF generation can take a while
		},
	}
}

// GenerateDocumentation sends the Terraform data to n8n and returns the PDF
func (c *Client) GenerateDocumentation(req GenerateRequest) ([]byte, error) {
	// Marshal the request
	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	// Create HTTP request
	httpReq, err := http.NewRequest("POST", c.webhookURL, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/pdf,application/json")

	// Send request
	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	// Read response
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	// Check for errors
	if resp.StatusCode != http.StatusOK {
		var errResp ErrorResponse
		if json.Unmarshal(respBody, &errResp) == nil && (errResp.Message != "" || errResp.Error != "") {
			msg := errResp.Message
			if msg == "" {
				msg = errResp.Error
			}
			return nil, fmt.Errorf("workflow returned error (HTTP %d): %s", resp.StatusCode, msg)
		}
		return nil, fmt.Errorf("workflow returned HTTP %d: %s", resp.StatusCode, string(respBody))
	}

	// Check content type
	contentType := resp.Header.Get("Content-Type")
	if contentType == "application/pdf" || len(respBody) > 4 && string(respBody[:4]) == "%PDF" {
		return respBody, nil
	}

	// Might be a JSON response with base64 PDF
	var jsonResp map[string]interface{}
	if json.Unmarshal(respBody, &jsonResp) == nil {
		if pdfB64, ok := jsonResp["pdf_base64"].(string); ok {
			decoded, err := base64.StdEncoding.DecodeString(pdfB64)
			if err != nil {
				return nil, fmt.Errorf("failed to decode base64 PDF: %w", err)
			}
			return decoded, nil
		}
		if errMsg, ok := jsonResp["error"].(string); ok {
			return nil, fmt.Errorf("workflow error: %s", errMsg)
		}
	}

	// Return raw body as PDF if it starts with %PDF
	if len(respBody) > 0 {
		return respBody, nil
	}

	return nil, fmt.Errorf("unexpected response format (Content-Type: %s)", contentType)
}
