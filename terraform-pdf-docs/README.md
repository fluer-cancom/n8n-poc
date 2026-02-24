# terraform-pdf-docs

CLI-Tool zur automatischen Generierung von kundenfertiger PDF-Dokumentation aus Terraform Codebases und State-Files. Nutzt einen n8n-Workflow mit OpenAI zur intelligenten Dokumentationserstellung.

## Features

- **Automatische State-Erkennung**: Local `.tfstate` und AzureRM Backend
- **Azure Blob Storage Upload**: Codebase als ZIP via Azure Blob hochladen
- **Base64-Modus**: Codebase als ZIP+Base64 direkt an den Workflow senden
- **Zwei-Abschnitt-PDF**: Azure Ressourcen + optionaler Terraform-Deployment-Abschnitt
- **DefaultAzureCredential**: Nutzt `az login`, Managed Identity, etc.

## Installation

```bash
# Build
cd terraform-pdf-docs
go mod tidy
go build -o terraform-pdf-docs .

# Optional: in PATH installieren
sudo mv terraform-pdf-docs /usr/local/bin/
```

## Voraussetzungen

- Go 1.22+
- n8n Workflow läuft und ist aktiviert (Webhook erreichbar)
- OpenAI API Key in n8n konfiguriert
- Terraform muss initialisiert sein (`terraform init`)
- Für AzureRM Backend: `az login` oder Azure-Umgebungsvariablen

## Verwendung

```bash
# Minimal - im aktuellen Terraform-Verzeichnis
terraform-pdf-docs \
  --customer "ACME GmbH" \
  --project "Azure Landing Zone" \
  --webhook-url "http://localhost:5678/webhook/generate-terraform-docs"

# Mit spezifischem Verzeichnis
terraform-pdf-docs /pfad/zum/terraform/projekt \
  --customer "ACME GmbH" \
  --project "Kubernetes Platform" \
  --output kunde-doku.pdf

# Ohne Terraform-Abschnitt (nur Azure Ressourcen)
terraform-pdf-docs \
  --customer "ACME GmbH" \
  --project "Network Hub" \
  --terraform=false

# Upload via Azure Blob Storage
terraform-pdf-docs \
  --customer "ACME GmbH" \
  --project "Data Platform" \
  --upload blob \
  --blob-account mystorageaccount \
  --blob-container terraform-docs
```

## Konfiguration

### Config-Datei (`~/.terraform-pdf-docs.json`)

```json
{
  "webhook_url": "http://localhost:5678/webhook/generate-terraform-docs",
  "blob_account": "mystorageaccount",
  "blob_container": "terraform-docs"
}
```

### Umgebungsvariablen

| Variable | Beschreibung |
|----------|-------------|
| `N8N_WEBHOOK_URL` | n8n Webhook URL (Fallback wenn nicht per Flag/Config gesetzt) |
| `ARM_STORAGE_ACCOUNT` | AzureRM Backend: Storage Account |
| `ARM_CONTAINER_NAME` | AzureRM Backend: Container Name |
| `ARM_STATE_KEY` | AzureRM Backend: State Key |
| `ARM_RESOURCE_GROUP` | AzureRM Backend: Resource Group |

## CLI Flags

| Flag | Kurz | Default | Beschreibung |
|------|------|---------|-------------|
| `--customer` | `-C` | *(required)* | Kundenname für die Dokumentation |
| `--project` | `-P` | *(required)* | Projektname |
| `--output` | `-o` | `<project>_Azure_Documentation.pdf` | PDF-Ausgabepfad |
| `--upload` | `-u` | `base64` | Upload-Modus: `base64` oder `blob` |
| `--terraform` | | `true` | Terraform-Abschnitt einschließen |
| `--webhook-url` | | *(from config/env)* | n8n Webhook URL |
| `--blob-account` | | | Azure Storage Account |
| `--blob-container` | | `terraform-docs` | Azure Blob Container |
| `--config` | `-c` | `~/.terraform-pdf-docs.json` | Config-Datei |

## Architektur

```
terraform-pdf-docs/
├── main.go                    # Entry point
├── cmd/
│   └── root.go                # CLI commands & flags (cobra)
└── internal/
    ├── config/
    │   └── config.go          # Konfiguration laden
    ├── state/
    │   └── reader.go          # Terraform State lesen (local/azurerm)
    ├── packager/
    │   └── packager.go        # Codebase zippen & uploaden
    ├── n8n/
    │   └── client.go          # n8n Webhook Client
    └── ui/
        └── ui.go              # Terminal UI & Farben
```

## State-Erkennung

Das Tool erkennt automatisch den Backend-Typ:

1. **Local**: `terraform.tfstate` im Arbeitsverzeichnis
2. **AzureRM**: Parst `backend "azurerm" {}` aus `.tf`-Dateien
3. **Fallback**: `terraform show -json` (benötigt initialisiertes Projekt)

## Beispiel-Output

```
┌─────────────────────────────────────────────┐
│       Terraform PDF Documentation CLI       │
│         Azure Infrastructure Docs           │
└─────────────────────────────────────────────┘

  → Working directory: /home/user/terraform/landing-zone
  → Customer: ACME GmbH
  → Project: Azure Landing Zone
  → Upload mode: base64
  → Include Terraform section: true

[1/4] Detecting Terraform state...
  → Detected backend: azurerm
  ✓ Terraform state loaded (245832 bytes)

[2/4] Packaging Terraform codebase...
  ✓ Codebase packaged via base64 (23 files, 142 KB base64)

[3/4] Sending to n8n workflow...
  ✓ Documentation generated (2834567 bytes)

[4/4] Saving PDF...
  ✓ PDF saved to: Azure_Landing_Zone_Azure_Documentation.pdf

━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
  Done! PDF saved to: Azure_Landing_Zone_Azure_Documentation.pdf
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
```
