// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package i18n is the Podman plugin's backend message catalog; the plugin
// cannot add codes to the host's catalog without changing a linked package.
package i18n

import (
	"net/http"
	"strings"
)

// MsgCode is a stable, translatable message identifier sent as the envelope's code.
type MsgCode string

// Lang is one of the six UI languages the host ships.
type Lang string

// Languages the host ships; English is the fallback for a missing entry.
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
	ErrUnauthorized           MsgCode = "podman.unauthorized"
	ErrNoEnvironment          MsgCode = "podman.environment_required"
	ErrInvalidBody            MsgCode = "podman.invalid_body"
	ErrInvalidPod             MsgCode = "podman.invalid_pod"
	ErrInvalidAction          MsgCode = "podman.invalid_action"
	ErrInvalidYAML            MsgCode = "podman.invalid_yaml"
	ErrNotPodman              MsgCode = "podman.not_podman"
	ErrAgentUnsupported       MsgCode = "podman.agent_unsupported"
	ErrTransportUnsupported   MsgCode = "podman.transport_unsupported"
	ErrUnreachable            MsgCode = "podman.unreachable"
	ErrPodNotFound            MsgCode = "podman.pod_not_found"
	ErrListFailed             MsgCode = "podman.list_failed"
	ErrActionFailed           MsgCode = "podman.action_failed"
	ErrRemoveFailed           MsgCode = "podman.remove_failed"
	ErrKubeFailed             MsgCode = "podman.kube_failed"
	ErrGenerateFailed         MsgCode = "podman.generate_failed"
	ErrHostAccessRequired     MsgCode = "podman.host_access_required"
	ErrYAMLUnparsable         MsgCode = "podman.yaml_unparsable"
	ErrPermissionCheck        MsgCode = "podman.permission_check_failed"
	ErrAgentOutdated          MsgCode = "podman.agent_outdated"
	ErrAgentNoSocket          MsgCode = "podman.agent_no_socket"
	ErrAgentOffline           MsgCode = "podman.agent_offline"
	ErrAgentRefused           MsgCode = "podman.agent_refused"
	ErrQuadletsNeedAgent      MsgCode = "podman.quadlets_need_agent"
	ErrQuadletsUnsupported    MsgCode = "podman.quadlets_unsupported"
	ErrInvalidQuadletName     MsgCode = "podman.invalid_quadlet_name"
	ErrInvalidQuadlet         MsgCode = "podman.invalid_quadlet"
	ErrQuadletNotFound        MsgCode = "podman.quadlet_not_found"
	ErrQuadletFailed          MsgCode = "podman.quadlet_failed"
	ErrQuadletHostAccess      MsgCode = "podman.quadlet_host_access_required"
	ErrQuadletReservedName    MsgCode = "podman.quadlet_reserved_name"
	ErrQuadletShadowsUnit     MsgCode = "podman.quadlet_shadows_host_unit"
	ErrQuadletPodUnusable     MsgCode = "podman.quadlet_pod_unusable"
	ErrDataRootForbidden      MsgCode = "podman.data_root_forbidden"
	ErrDataRootRefInvalid     MsgCode = "podman.data_root_ref_invalid"
	ErrDataRootPrefixInvalid  MsgCode = "podman.data_root_prefix_invalid"
	ErrDataRootUnsupported    MsgCode = "podman.data_root_unsupported"
	ErrDataRootFailed         MsgCode = "podman.data_root_failed"
	ErrDataRootStopTimeout    MsgCode = "podman.data_root_stop_timeout"
	ErrDataRootPodSpecUnknown MsgCode = "podman.data_root_pod_spec_unknown"
)

// T returns the message for code in lang, falling back to English and then to the code.
func T(lang Lang, code MsgCode) string {
	if s, ok := translations[lang][code]; ok {
		return s
	}
	if s, ok := translations[EN][code]; ok {
		return s
	}
	return string(code)
}

// FromRequest picks the first supported language in Accept-Language, English otherwise.
func FromRequest(r *http.Request) Lang {
	if r == nil {
		return EN
	}
	for _, part := range strings.Split(r.Header.Get("Accept-Language"), ",") {
		tag := strings.ToLower(strings.TrimSpace(strings.SplitN(part, ";", 2)[0]))
		lang := Lang(strings.SplitN(tag, "-", 2)[0])
		if _, ok := translations[lang]; ok {
			return lang
		}
	}
	return EN
}
