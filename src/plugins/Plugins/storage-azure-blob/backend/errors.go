// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"strings"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
)

// Failure classes the operator can act on. classify wraps the SDK error in
// exactly one of them, with a message that names the fix.
var (
	errAuth             = errors.New("authentication failed")
	errPermission       = errors.New("not authorized")
	errContainerMissing = errors.New("container not found")
	errBlobMissing      = errors.New("blob not found")
	errSnapshots        = errors.New("blob has snapshots")
	errNetwork          = errors.New("network error")
	errIntegrity        = errors.New("integrity check failed")
	errRemote           = errors.New("unexpected response from Azure")
	errEntraTLS         = errors.New("bearer token needs https")

	// errDestinationRefused marks a dial to an address no storage endpoint
	// should ever use, such as a cloud metadata service.
	errDestinationRefused = errors.New("storage-azure-blob: the configured endpoint resolves to a refused address")
)

var aadsRe = regexp.MustCompile(`AADSTS\d+`)

func isErr(err, target error) bool { return errors.Is(err, target) }

// classify turns an SDK, identity or transport error into one of the failure
// classes above and then sanitises it, so no branch can hand back raw SDK text.
func classify(c azureConfig, err error) error {
	if err == nil {
		return nil
	}
	return sanitize(c, classifyRaw(c, err))
}

// classifyRaw picks the class and writes the operator-facing message. It never
// copies the SDK message through, because that can embed the request URL.
func classifyRaw(c azureConfig, err error) error {
	var cfgErr *configError
	if errors.As(err, &cfgErr) {
		return cfgErr
	}
	host := ""
	if c.endpoint != nil {
		host = c.endpoint.Host
	}
	switch {
	case errors.Is(err, errDestinationRefused):
		return fmt.Errorf("%w (%s)", errDestinationRefused, host)
	case errors.Is(err, context.Canceled):
		return fmt.Errorf("%w: the request was cancelled", context.Canceled)
	case errors.Is(err, context.DeadlineExceeded):
		return fmt.Errorf("%w: the request timed out", context.DeadlineExceeded)
	case strings.Contains(err.Error(), "non TLS protected"):
		return fmt.Errorf("%w: Azure refuses to send an Entra ID token over http; use an https endpoint", errEntraTLS)
	}

	if c.auth == authManagedIdentity || c.auth == authWorkloadIdentity {
		if e := classifyIdentity(c, err); e != nil {
			return e
		}
	}

	var authErr *azidentity.AuthenticationFailedError
	if errors.As(err, &authErr) {
		detail := ""
		if code := aadsRe.FindString(err.Error()); code != "" {
			detail = " (" + code + ")"
		}
		return fmt.Errorf("%w: Microsoft Entra ID rejected the service principal%s; check tenant id, client id, client secret and that the secret has not expired", errAuth, detail)
	}

	var re *azcore.ResponseError
	if errors.As(err, &re) {
		return classifyResponse(c, re)
	}
	return fmt.Errorf("%w: cannot reach %s: %s; check the endpoint, DNS and any firewall between McHarbor and Azure", errNetwork, host, rootCause(err))
}

// classifyIdentity maps a managed or workload identity failure to an operator message. It
// returns nil for an error that is not a token failure, so the blob classification still runs.
// The SDK text is never copied: it can quote the identity endpoint's response body.
func classifyIdentity(c azureConfig, err error) error {
	var authErr *azidentity.AuthenticationFailedError
	msg := err.Error()
	failed := errors.As(err, &authErr)
	managed := c.auth == authManagedIdentity
	switch {
	case managed && (strings.Contains(msg, "ManagedIdentityCredential") || failed):
		which := "the system-assigned identity"
		if c.clientID != "" {
			which = "the user-assigned identity " + c.clientID
		}
		return fmt.Errorf("%w: no token for %s%s; McHarbor must run on an Azure VM, App Service, Container Apps or Arc host that has the identity assigned", errAuth, which, aadsDetail(msg))
	case !managed && (strings.Contains(msg, "WorkloadIdentityCredential") || failed):
		return fmt.Errorf("%w: Microsoft Entra ID rejected the federated token%s; check that the service account is federated with client %s and the token file is current", errAuth, aadsDetail(msg), c.clientID)
	}
	return nil
}

func aadsDetail(msg string) string {
	if code := aadsRe.FindString(msg); code != "" {
		return " (" + code + ")"
	}
	return ""
}

func classifyResponse(c azureConfig, re *azcore.ResponseError) error {
	code := re.ErrorCode
	switch {
	case code == "ContainerNotFound":
		return fmt.Errorf("%w: container %q does not exist in account %q; create it or fix the container name", errContainerMissing, c.container, c.account)
	case code == "BlobNotFound":
		return fmt.Errorf("%w", errBlobMissing)
	case code == "SnapshotsPresent":
		return fmt.Errorf("%w: delete the blob's snapshots first, this plugin does not remove them", errSnapshots)
	case code == "AuthorizationPermissionMismatch" ||
		code == "AuthorizationResourceTypeMismatch" || code == "AuthorizationServiceMismatch" || code == "AuthorizationProtocolMismatch":
		return fmt.Errorf("%w: credentials are valid but lack permission (%s); grant Storage Blob Data Contributor, give the SAS read/write/delete/list rights, or allow this host through the storage firewall", errPermission, code)
	case code == "AuthenticationFailed" || code == "InvalidAuthenticationInfo" || re.StatusCode == 401 ||
		code == "KeyBasedAuthenticationNotPermitted":
		return fmt.Errorf("%w: Azure rejected the credentials (%s); check the account name and %s", errAuth, orStatus(code, re.StatusCode), credentialHint(c.auth))
	case re.StatusCode == 403:
		// AuthorizationFailure is what Azurite answers to a wrong key and what Azure answers to a
		// firewall block, so the hint covers both.
		return fmt.Errorf("%w: Azure refused the request (%s); check the credentials, the SAS permissions and its expiry, and the storage account firewall", errAuth, orStatus(code, re.StatusCode))
	case re.StatusCode == 404:
		return fmt.Errorf("%w: container %q was not found in account %q; create it or fix the container name", errContainerMissing, c.container, c.account)
	}
	return fmt.Errorf("%w: HTTP %d (%s)", errRemote, re.StatusCode, orStatus(code, re.StatusCode))
}

func credentialHint(auth string) string {
	switch auth {
	case authSAS:
		return "that the SAS token is current and signed for this account"
	case authEntraID:
		return "the Entra ID service principal"
	case authManagedIdentity:
		return "that the managed identity is assigned to this host"
	case authWorkloadIdentity:
		return "the workload identity federation"
	}
	return "that the account key is the current key"
}

func orStatus(code string, status int) string {
	if code != "" {
		return code
	}
	return fmt.Sprintf("HTTP %d", status)
}

// rootCause returns the innermost error message, which for a dial failure is
// the useful part ("connection refused", "no such host").
func rootCause(err error) string {
	for {
		next := errors.Unwrap(err)
		if next == nil {
			return err.Error()
		}
		err = next
	}
}

// sanitizedClasses are the classes sanitize keeps visible to errors.Is.
var sanitizedClasses = []error{
	context.Canceled, context.DeadlineExceeded, errDestinationRefused, errAuth, errPermission,
	errContainerMissing, errBlobMissing, errSnapshots, errNetwork, errIntegrity, errRemote, errEntraTLS,
}

// sanitize is applied to every error the plugin returns. It scrubs credential
// values and SAS query parameters from the text and replaces the error chain
// with its class, so a *url.Error (whose text is the full request URL) is never
// handed back or reachable through errors.As.
func sanitize(c azureConfig, err error) error {
	if err == nil || err == io.EOF {
		return err
	}
	var ce *configError
	if errors.As(err, &ce) {
		return &configError{field: ce.field, msg: c.redact(ce.msg)}
	}
	class := errRemote
	for _, s := range sanitizedClasses {
		if errors.Is(err, s) {
			class = s
			break
		}
	}
	return &redacted{msg: c.redact(err.Error()), err: class}
}

type redacted struct {
	msg string
	err error
}

func (r *redacted) Error() string { return r.msg }
func (r *redacted) Unwrap() error { return r.err }

// bearerRe and jwtRe catch an access token or federated assertion that an identity error or a
// response dump might quote, whatever credential it belongs to.
var (
	bearerRe = regexp.MustCompile(`(?i)bearer\s+[A-Za-z0-9._~+/=-]+`)
	jwtRe    = regexp.MustCompile(`eyJ[A-Za-z0-9_-]{5,}\.[A-Za-z0-9_-]{5,}\.[A-Za-z0-9_-]*`)
)

// sasParamRe matches a SAS query parameter and its value, whether the "=" and
// the delimiter before it are raw or percent-encoded.
var sasParamRe = regexp.MustCompile(`(?i)(^|[?&\s"'(;,]|%3F|%26)(sig|se|sv|sp|spr|srt|ss|st|sr|skoid|sktid|skt|ske|sks|skv|sip|si|sdd|saoid|suoid|scid|ses|rscc|rscd|rsce|rscl|rsct)(=|%3D)[^&\s"'<>)]*`)

// redact removes every credential value from s: the account key, the client
// secret and the SAS token, as typed and percent-encoded, plus every SAS query
// parameter that appears in a URL inside s. The SDK re-encodes and reorders a
// query, so matching the stored token string alone is not enough.
func (c azureConfig) redact(s string) string {
	vals := append([]string{c.accountKey, c.clientSecret, c.sasToken}, c.extraSecrets...)
	if c.sasToken != "" {
		if q, err := url.ParseQuery(c.sasToken); err == nil {
			for _, v := range q {
				vals = append(vals, v...)
			}
		}
	}
	for _, v := range vals {
		if len(v) < 4 {
			continue
		}
		for _, form := range []string{v, url.QueryEscape(v), url.PathEscape(v), url.QueryEscape(url.QueryEscape(v))} {
			s = strings.ReplaceAll(s, form, "[redacted]")
		}
	}
	s = bearerRe.ReplaceAllString(s, "Bearer [redacted]")
	s = jwtRe.ReplaceAllString(s, "[redacted]")
	return sasParamRe.ReplaceAllString(s, "${1}${2}${3}[redacted]")
}
