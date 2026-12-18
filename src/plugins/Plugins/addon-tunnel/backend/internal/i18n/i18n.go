// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package i18n is the tunnel plugin's own backend message catalog.
package i18n

import (
	"net/http"
	"strings"
)

// MsgCode is a stable, translatable message identifier.
type MsgCode string

// Lang is a supported UI language.
type Lang string

// Languages the host ships.
const (
	EN Lang = "en"
	NL Lang = "nl"
	DE Lang = "de"
	ES Lang = "es"
	FR Lang = "fr"
	PT Lang = "pt"
)

// Message codes this plugin emits.
const (
	ErrUnauthorized      MsgCode = "tunnel.unauthorized"
	ErrInvalidBody       MsgCode = "tunnel.invalid_body"
	ErrNoEnvironment     MsgCode = "tunnel.environment_required"
	ErrInvalidConfig     MsgCode = "tunnel.invalid_config"
	ErrInvalidHost       MsgCode = "tunnel.invalid_host"
	ErrInvalidTarget     MsgCode = "tunnel.invalid_target"
	ErrInvalidPort       MsgCode = "tunnel.invalid_port"
	ErrTunnelNotFound    MsgCode = "tunnel.not_found"
	ErrTunnelExists      MsgCode = "tunnel.exists"
	ErrExposureNotFound  MsgCode = "tunnel.exposure_not_found"
	ErrExposureExists    MsgCode = "tunnel.exposure_exists"
	ErrPortsExhausted    MsgCode = "tunnel.ports_exhausted"
	ErrNoProvider        MsgCode = "tunnel.no_provider"
	ErrVaultUnavailable  MsgCode = "tunnel.vault_unavailable"
	ErrVaultDenied       MsgCode = "tunnel.vault_denied"
	ErrVaultNotFound     MsgCode = "tunnel.vault_secret_not_found"
	ErrVaultReveal       MsgCode = "tunnel.vault_reveal_required"
	ErrProviderRejected  MsgCode = "tunnel.provider_rejected"
	ErrDockerUnavailable MsgCode = "tunnel.docker_unavailable"
	ErrListFailed        MsgCode = "tunnel.list_failed"
	ErrCreateFailed      MsgCode = "tunnel.create_failed"
	ErrExposeFailed      MsgCode = "tunnel.expose_failed"
	ErrRemoveFailed      MsgCode = "tunnel.remove_failed"
	ErrForeignRule       MsgCode = "tunnel.foreign_rule"
	ErrForeignDNS        MsgCode = "tunnel.foreign_dns"
	ErrConfirmFunnel     MsgCode = "tunnel.confirm_funnel_required"
	ErrContainerPerm     MsgCode = "tunnel.container_permission_required"
	ErrTargetDotted      MsgCode = "tunnel.target_dotted"
	ErrTargetMissing     MsgCode = "tunnel.target_missing"
)

var en = map[MsgCode]string{
	ErrUnauthorized:      "Authentication is required.",
	ErrInvalidBody:       "The request body could not be read.",
	ErrNoEnvironment:     "Select an environment first.",
	ErrInvalidConfig:     "The tunnel settings are not valid for this provider.",
	ErrInvalidHost:       "The hostname must be a lower-case DNS name such as app.example.com.",
	ErrInvalidTarget:     "The target must be a container or service name.",
	ErrInvalidPort:       "The port must be between 1 and 65535.",
	ErrTunnelNotFound:    "The tunnel does not exist.",
	ErrTunnelExists:      "A tunnel with this name already exists on this environment.",
	ErrExposureNotFound:  "The exposed service does not exist.",
	ErrExposureExists:    "This hostname is already exposed to a different service.",
	ErrPortsExhausted:    "This Tailscale node has no free HTTPS port left (443, 8443 and 10000 are the only ones Tailscale serves).",
	ErrNoProvider:        "No tunnel on this environment can serve this hostname.",
	ErrVaultUnavailable:  "This McHarbor gives the plugin no access to the secret vault.",
	ErrVaultDenied:       "You may not read secrets in this environment.",
	ErrVaultNotFound:     "No secret by that name is visible in this environment.",
	ErrVaultReveal:       "Using a vault secret needs the secrets.reveal permission in this environment.",
	ErrProviderRejected:  "The tunnel provider rejected the request.",
	ErrDockerUnavailable: "The Docker environment could not be reached.",
	ErrListFailed:        "Reading tunnel data failed.",
	ErrCreateFailed:      "Creating the tunnel failed.",
	ErrExposeFailed:      "Exposing the service failed.",
	ErrRemoveFailed:      "Removing failed.",
	ErrForeignRule:       "This hostname already has an ingress rule in the tunnel that McHarbor did not create. It was left untouched; remove it in Cloudflare first.",
	ErrForeignDNS:        "This hostname already has a DNS record that McHarbor did not create. It was left untouched; remove it in Cloudflare first.",
	ErrConfirmFunnel:     "Tailscale Funnel opens the service to the whole internet. Confirm it explicitly to continue.",
	ErrContainerPerm:     "Attaching a container to the tunnel network needs the containers.manage permission in this environment.",
	ErrTargetDotted:      "A container whose name contains a dot cannot be published, because Docker may resolve such a name outside the network. Rename the container.",
	ErrTargetMissing:     "The target container is stopped or gone. The hostname is suspended and resumes when the same container is back.",
}

// T returns the message for code in lang, falling back to English.
func T(lang Lang, code MsgCode) string {
	if s, ok := translations[lang][code]; ok {
		return s
	}
	if s, ok := en[code]; ok {
		return s
	}
	return string(code)
}

// Codes lists every code the English catalog carries, for the coverage test.
func Codes() []MsgCode {
	out := make([]MsgCode, 0, len(en))
	for c := range en {
		out = append(out, c)
	}
	return out
}

// FromRequest reads the caller's preferred language from Accept-Language.
func FromRequest(r *http.Request) Lang {
	if r == nil {
		return EN
	}
	for _, part := range strings.Split(r.Header.Get("Accept-Language"), ",") {
		tag := strings.ToLower(strings.TrimSpace(strings.SplitN(part, ";", 2)[0]))
		switch l := Lang(strings.SplitN(tag, "-", 2)[0]); l {
		case NL, DE, ES, FR, PT, EN:
			return l
		}
	}
	return EN
}
