// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package i18n is the ingress plugin's own backend message catalog.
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
	ErrUnauthorized       MsgCode = "ingress.unauthorized"
	ErrInvalidBody        MsgCode = "ingress.invalid_body"
	ErrNoEnvironment      MsgCode = "ingress.environment_required"
	ErrInvalidHost        MsgCode = "ingress.invalid_host"
	ErrInvalidPath        MsgCode = "ingress.invalid_path"
	ErrInvalidTarget      MsgCode = "ingress.invalid_target"
	ErrInvalidPort        MsgCode = "ingress.invalid_port"
	ErrInvalidAuthUser    MsgCode = "ingress.invalid_auth_user"
	ErrWeakPassword       MsgCode = "ingress.weak_password"
	ErrInvalidIP          MsgCode = "ingress.invalid_ip"
	ErrInvalidEmail       MsgCode = "ingress.invalid_email"
	ErrRouteNotFound      MsgCode = "ingress.route_not_found"
	ErrRouteExists        MsgCode = "ingress.route_exists"
	ErrNotInstalled       MsgCode = "ingress.not_installed"
	ErrAlreadyInstalled   MsgCode = "ingress.already_installed"
	ErrPortInUse          MsgCode = "ingress.port_in_use"
	ErrInstallFailed      MsgCode = "ingress.install_failed"
	ErrUninstallFailed    MsgCode = "ingress.uninstall_failed"
	ErrApplyFailed        MsgCode = "ingress.apply_failed"
	ErrConfigRejected     MsgCode = "ingress.config_rejected"
	ErrDockerUnavailable  MsgCode = "ingress.docker_unavailable"
	ErrListFailed         MsgCode = "ingress.list_failed"
	ErrSaveFailed         MsgCode = "ingress.save_failed"
	ErrDeleteFailed       MsgCode = "ingress.delete_failed"
	MsgInstalled          MsgCode = "ingress.installed"
	MsgUninstalled        MsgCode = "ingress.uninstalled"
	ErrUpgradeUnconfirmed MsgCode = "ingress.upgrade_unconfirmed"
	ErrUpgradeFailed      MsgCode = "ingress.upgrade_failed"
	ErrAlreadyCurrent     MsgCode = "ingress.already_current"
	MsgUpgraded           MsgCode = "ingress.upgraded"
	ErrInvalidWake        MsgCode = "ingress.invalid_wake"
	ErrNoSleepRoutes      MsgCode = "ingress.no_sleep_routes"
	ErrWakeNetworkJoined  MsgCode = "ingress.wake_network_joined"
	ErrRoutePrefixTaken   MsgCode = "ingress.route_prefix_taken"

	// Firewall codes.
	ErrInvalidWAFMode       MsgCode = "ingress.waf.invalid_mode"
	ErrInvalidWAFSettings   MsgCode = "ingress.waf.invalid_settings"
	ErrInvalidExclusion     MsgCode = "ingress.waf.invalid_exclusion"
	ErrExclusionNotFound    MsgCode = "ingress.waf.exclusion_not_found"
	ErrTooManyExclusions    MsgCode = "ingress.waf.too_many_exclusions"
	ErrWAFImageUnpinned     MsgCode = "ingress.waf.image_unavailable"
	ErrWAFSwitchUnconfirmed MsgCode = "ingress.waf.switch_unconfirmed"
	ErrInvalidSince         MsgCode = "ingress.waf.invalid_since"
	ErrWAFSaveFailed        MsgCode = "ingress.waf.save_failed"
	ErrWAFSwitchNeedsManage MsgCode = "ingress.waf.switch_needs_manage"
)

var en = map[MsgCode]string{
	ErrUnauthorized:       "Authentication is required.",
	ErrInvalidBody:        "The request body could not be read.",
	ErrNoEnvironment:      "Select an environment first.",
	ErrInvalidHost:        "The hostname must be a lower-case DNS name such as app.example.com.",
	ErrInvalidPath:        "The path prefix must start with / and use only letters, digits and . _ ~ - /.",
	ErrInvalidTarget:      "The target must be a container name.",
	ErrInvalidPort:        "The port must be between 1 and 65535.",
	ErrInvalidAuthUser:    "The basic-auth user may use letters, digits and . _ - only.",
	ErrWeakPassword:       "The basic-auth password must be at least 8 characters.",
	ErrInvalidIP:          "An allow-list entry is not a valid IP address or CIDR range.",
	ErrInvalidEmail:       "The ACME email address is not valid.",
	ErrRouteNotFound:      "The route does not exist.",
	ErrRouteExists:        "A route for this hostname and path already exists.",
	ErrNotInstalled:       "The ingress controller is not installed on this environment.",
	ErrAlreadyInstalled:   "The ingress controller is already installed on this environment.",
	ErrPortInUse:          "Port 80 or 443 is already published by another container on this environment.",
	ErrInstallFailed:      "Installing the ingress controller failed.",
	ErrUninstallFailed:    "Removing the ingress controller failed.",
	ErrApplyFailed:        "The route was saved but the proxy could not be reloaded.",
	ErrConfigRejected:     "The proxy rejected the generated configuration; the previous configuration is still running.",
	ErrDockerUnavailable:  "The Docker environment could not be reached.",
	ErrListFailed:         "Reading ingress data failed.",
	ErrSaveFailed:         "Saving the route failed.",
	ErrDeleteFailed:       "Deleting the route failed.",
	MsgInstalled:          "The ingress controller is installed.",
	MsgUninstalled:        "The ingress controller was removed.",
	ErrUpgradeUnconfirmed: "Upgrading recreates the proxy container, which briefly drops connections. Confirm to continue.",
	ErrUpgradeFailed:      "The upgraded controller did not come up, so the previous one was restored. Your routes and certificates are unchanged.",
	ErrAlreadyCurrent:     "The controller already runs the current image.",
	MsgUpgraded:           "The ingress controller was upgraded.",
	ErrInvalidWake:        "The wake address must be an http or https URL with a host, an optional port and a path, and the wake token must be 32 to 128 URL-safe characters.",
	ErrNoSleepRoutes:      "No route on this environment points at a container of that stack, so there is nothing to put to sleep.",
	ErrWakeNetworkJoined:  "A container of that stack is on the mcharbor-wake network, which is for the proxy and McHarbor only. Remove the network from the stack's compose file before letting it sleep.",
	ErrRoutePrefixTaken:   "Another route on this hostname has the same path prefix apart from upper and lower case or a trailing slash. The proxy would treat them as one route, so change one of them.",

	ErrInvalidWAFMode:       "The firewall mode must be off, detect or block.",
	ErrInvalidWAFSettings:   "The paranoia level must be 1 to 4 and the anomaly threshold 1 to 100.",
	ErrInvalidExclusion:     "The exclusion needs a rule id outside 10000-19999, and for a parameter a name of letters, digits and . _ - (at most 64).",
	ErrExclusionNotFound:    "The exclusion does not exist.",
	ErrTooManyExclusions:    "This route already has 100 exclusions.",
	ErrWAFImageUnpinned:     "This release has no firewall image pinned yet, so the firewall cannot be enabled.",
	ErrWAFSwitchUnconfirmed: "Enabling the firewall here moves the proxy to the firewall image, which briefly drops connections. Confirm to continue.",
	ErrInvalidSince:         "The since time must be an RFC 3339 timestamp.",
	ErrWAFSaveFailed:        "Saving the firewall change failed.",
	ErrWAFSwitchNeedsManage: "Enabling the firewall here recreates the proxy on the firewall image, which also needs the ingress.manage permission.",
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

// FromRequest reads the caller's preferred language from Accept-Language.
func FromRequest(r *http.Request) Lang {
	if r == nil {
		return EN
	}
	for _, part := range strings.Split(r.Header.Get("Accept-Language"), ",") {
		tag := strings.ToLower(strings.TrimSpace(strings.SplitN(part, ";", 2)[0]))
		switch Lang(strings.SplitN(tag, "-", 2)[0]) {
		case NL:
			return NL
		case DE:
			return DE
		case ES:
			return ES
		case FR:
			return FR
		case PT:
			return PT
		case EN:
			return EN
		}
	}
	return EN
}
