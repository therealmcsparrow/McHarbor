// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package main is the Go side of the storage-azure-blob plugin. It exports the
// `Plugin` symbol the host loads with plugin.Open and registers one storage
// location type, "azure_blob".
//
// Sign-in is chosen per destination with cfg["auth_method"]: an account key, a
// SAS token, a Microsoft Entra ID service principal, a managed identity of the
// Azure resource McHarbor runs on, or an AKS workload identity. There is no quota
// reporter because an Azure storage account has no quota to show.
package main

import (
	"context"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// azureLocationType is the LocationType this plugin owns.
const azureLocationType = "azure_blob"

// AzureBlobPlugin is the singleton the host dispatches to.
type AzureBlobPlugin struct {
	manifest plugin.Manifest
	host     plugin.HostContext
}

// Manifest returns the static manifest the loader read from plugin.yaml.
func (p *AzureBlobPlugin) Manifest() plugin.Manifest { return p.manifest }

// RegisterRoutes adds nothing: destinations are managed from the host's storage page.
func (p *AzureBlobPlugin) RegisterRoutes(_ plugin.Registry) error { return nil }

// RegisterMenu adds no sidebar entry.
func (p *AzureBlobPlugin) RegisterMenu(_ plugin.MenuRegistry) error { return nil }

// RegisterWidgets adds no dashboard widget.
func (p *AzureBlobPlugin) RegisterWidgets(_ plugin.WidgetRegistry) error { return nil }

// RegisterNodes adds no workflow node.
func (p *AzureBlobPlugin) RegisterNodes(_ plugin.NodeRegistry) error { return nil }

// RegisterPermissions adds no keys; the host's settings permissions already gate storage locations.
func (p *AzureBlobPlugin) RegisterPermissions(_ plugin.AccessRegistry) error { return nil }

// RegisterAdapters registers the Azure Blob storage adapter.
func (p *AzureBlobPlugin) RegisterAdapters(reg plugin.AdapterRegistry) error {
	return reg.Storage().Register(
		plugin.StorageAdapterSpec{
			LocationType: azureLocationType,
			DisplayName:  "Azure Blob Storage",
			Slug:         "storage-azure-blob",
			Icon:         "plugin.svg",
			Capabilities: plugin.StorageAdapterCapabilities{
				EncryptedCredentials: true,
				SupportsListing:      true,
				SupportsDelete:       true,
			},
			ConfigSchema: azureConfigSchema(),
		},
		newAzureClient(),
	)
}

// Init stores the host context and audits the start.
func (p *AzureBlobPlugin) Init(_ context.Context, host plugin.HostContext) error {
	p.host = host
	if host.Audit != nil {
		_ = host.Audit.Emit("plugin.storage-azure-blob.init", map[string]any{"slug": p.manifest.Slug})
	}
	return nil
}

// Shutdown audits the stop.
func (p *AzureBlobPlugin) Shutdown(_ context.Context) error {
	if p.host.Audit != nil {
		_ = p.host.Audit.Emit("plugin.storage-azure-blob.shutdown", nil)
	}
	return nil
}

// azureConfigSchema declares the form fields. Secret fields carry Secret so the
// host stores them encrypted and lets an operator link them to a vault secret.
func azureConfigSchema() []plugin.ConfigFieldDecl {
	f := func(key, typ, label, help, ph string, required bool) plugin.ConfigFieldDecl {
		return plugin.ConfigFieldDecl{
			Key: key, Type: typ, Label: label, Help: help, Placeholder: ph, Required: required, Secret: typ == "secret",
			LabelKey: "config.field." + key + ".label", HelpKey: "config.field." + key + ".help",
		}
	}
	auth := f(cfgAuthMethod, "string", "Authentication method",
		"account_key, sas_token, entra_id (service principal), managed_identity or workload_identity.", "", true)
	auth.Default = authAccountKey
	return []plugin.ConfigFieldDecl{
		f(cfgAccountName, "string", "Storage account", "Name of the storage account (3-24 lowercase letters and digits).", "mystorageaccount", true),
		f(cfgContainer, "string", "Container", "Existing blob container that receives the backups.", "mcharbor-backups", true),
		f(cfgPrefix, "string", "Prefix", "Optional folder inside the container; every blob key is stored under it.", "backups/prod", false),
		auth,
		f(cfgAccountKey, "secret", "Account key", "Base64 key from the account's Access keys page. Used with the account key method.", "", false),
		f(cfgSASToken, "secret", "SAS token", "Shared access signature query string with read, write, delete and list rights on the container.", "", false),
		f(cfgTenantID, "string", "Tenant ID", "Microsoft Entra directory (tenant) id. Used with the Entra ID method; with workload_identity it defaults to AZURE_TENANT_ID.", "", false),
		f(cfgClientID, "string", "Client ID", "Application (client) id of the service principal. With managed_identity, the client id of a user-assigned identity; empty selects the system-assigned one. With workload_identity, defaults to AZURE_CLIENT_ID.", "", false),
		f(cfgClientSecret, "secret", "Client secret", "Client secret of the service principal. It needs the Storage Blob Data Contributor role on the container.", "", false),
		f(cfgEndpoint, "string", "Endpoint override", "Optional blob service URL for sovereign clouds, private endpoints or Azurite.", "https://acct.blob.core.usgovcloudapi.net", false),
		f(cfgAuthorityHost, "string", "Entra authority host", "Optional sign-in authority for sovereign clouds, for example https://login.microsoftonline.us/.", "", false),
	}
}

var (
	_ plugin.Plugin = (*AzureBlobPlugin)(nil)

	// Plugin is the symbol plugin.Open resolves.
	Plugin plugin.Plugin = &AzureBlobPlugin{
		manifest: plugin.Manifest{
			Schema:  "mcharbor.plugin/v1",
			Slug:    "storage-azure-blob",
			Name:    "Azure Blob Storage",
			Version: "2026.12.02-rc.1",
			Perms:   []string{"storage.adapter.register", "audit.emit"},
		},
	}
)

// main is required by -buildmode=plugin; the loader never calls it.
func main() { _ = Plugin }
