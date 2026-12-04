// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package registry

import (
	"context"
	"errors"
	"fmt"

	"github.com/therealmcsparrow/mcharbor/core/audit"
)

// actionCredentialsUse is the audit action of one stored login used for a plugin's pull.
const actionCredentialsUse = "registry.credentials.use" //nolint:gosec // an audit action name, not a credential

// errRegistryRowGone is a credential read for a row that no longer exists.
var errRegistryRowGone = errors.New("registry not found")

// PluginSource hands the registry rows to the plugin runtime's secrets view, which
// checks the acting user and the image host before it asks for a login.
type PluginSource struct {
	svc   *Service
	audit *audit.Logger
}

// NewPluginSource returns the source plugin_boot.go wires into the plugin runtime;
// auditLog is required, because a use that cannot be audited is refused.
func NewPluginSource(svc *Service, auditLog *audit.Logger) *PluginSource {
	return &PluginSource{svc: svc, audit: auditLog}
}

// ViewPermission is the module's own view key, so the runtime names no registry key.
func (p *PluginSource) ViewPermission() string { return string(PermRegistryView) }

// RegistryByID reads the row's URL and name without touching the password.
func (p *PluginSource) RegistryByID(ctx context.Context, id string) (string, string, bool, error) {
	reg, err := p.svc.ByID(ctx, id)
	if err != nil {
		return "", "", false, err
	}
	if reg == nil {
		return "", "", false, nil
	}
	return reg.URL, reg.Name, true, nil
}

// CredentialsByID decrypts the row's login; a row deleted since RegistryByID is an error.
func (p *PluginSource) CredentialsByID(ctx context.Context, id string) (string, string, error) {
	username, password, found, err := p.svc.CredentialsByID(ctx, id)
	if err != nil {
		return "", "", err
	}
	if !found {
		return "", "", errRegistryRowGone
	}
	return username, password, nil
}

// RecordCredentialUse writes the audit row for one use, attributed to the acting user.
// The plugin slug comes from the loader, never from the plugin.
func (p *PluginSource) RecordCredentialUse(ctx context.Context, userID, environmentID, registryID, registryName, pluginSlug, resourceID, resourceName string) error {
	if p.audit == nil {
		return errors.New("no audit log to record a registry login use")
	}
	details := fmt.Sprintf("plugin %s resource %s", pluginSlug, resourceID)
	if resourceName != "" {
		details += " (" + resourceName + ")"
	}
	return p.audit.RecordContext(ctx, userID, "", audit.Entry{
		Action:        actionCredentialsUse,
		Severity:      "info",
		EntityType:    "registry",
		EntityID:      registryID,
		EntityName:    registryName,
		EnvironmentID: environmentID,
		Details:       details,
	})
}
