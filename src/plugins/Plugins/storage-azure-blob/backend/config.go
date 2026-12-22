// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Auth methods, selected by cfg["auth_method"]. The values match the select
// rendered by the plugin's config form.
const (
	authAccountKey = "account_key"
	authSAS        = "sas_token"
	authEntraID    = "entra_id"
	// authManagedIdentity signs in as the Azure resource McHarbor runs on: a VM, App Service,
	// Container Apps or Arc host, with the system identity or a user-assigned one by client id.
	authManagedIdentity = "managed_identity"
	// authWorkloadIdentity signs in as an AKS pod through a federated token file, with no secret.
	authWorkloadIdentity = "workload_identity"
)

// guidRe matches a client or tenant id. Both are interpolated into token requests, so an
// arbitrary string is refused up front.
var guidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// Config keys the host hands the adapter. client_secret and tenant_id are
// typed columns on the host's storage location row, so an operator can link
// the secret to a vault entry; account_key and sas_token travel in the
// plugin's own JSON config.
const (
	cfgAccountName  = "account_name"
	cfgContainer    = "container"
	cfgPrefix       = "prefix"
	cfgAuthMethod   = "auth_method"
	cfgAccountKey   = "account_key"
	cfgSASToken     = "sas_token"
	cfgTenantID     = "tenant_id"
	cfgClientID     = "client_id"
	cfgClientSecret = "client_secret"
	// cfgEndpoint is not the host's typed `endpoint` column: the host's upload dispatcher
	// does not copy that column into the config, but it passes the plugin's own
	// config keys through verbatim, so the override lives under a plugin-only key.
	cfgEndpoint      = "endpoint_url"
	cfgAuthorityHost = "authority_host"
)

var (
	accountNameRe = regexp.MustCompile(`^[a-z0-9]{3,24}$`)
	containerRe   = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9]|-[a-z0-9]){1,62}$`)
)

// azureConfig is the validated, normalised form of the host's config map.
type azureConfig struct {
	account      string
	container    string
	prefix       string // empty, or ends with "/"
	auth         string
	accountKey   string
	sasToken     string // without the leading "?"
	tenantID     string
	clientID     string
	clientSecret string
	endpoint     *url.URL // blob service base URL, no trailing slash
	authorityURL string   // optional Entra authority host override
	// tokenFile is the federated token path from AZURE_FEDERATED_TOKEN_FILE, resolved at open
	// time for workload identity. It never comes from the operator's config.
	tokenFile string
	// extraSecrets are runtime secrets (the App Service identity header) scrubbed from errors.
	extraSecrets []string
}

// configError is a validation failure the operator can fix by editing a field.
type configError struct {
	field string
	msg   string
}

func (e *configError) Error() string {
	return fmt.Sprintf("storage-azure-blob: %s: %s", e.field, e.msg)
}

func fieldErr(field, format string, args ...any) error {
	return &configError{field: field, msg: fmt.Sprintf(format, args...)}
}

// parseConfig validates cfg and returns the normalised configuration. now is
// injected so SAS expiry is testable.
func parseConfig(cfg map[string]string, now time.Time) (azureConfig, error) {
	var c azureConfig
	get := func(k string) string { return strings.TrimSpace(cfg[k]) }

	c.account = get(cfgAccountName)
	if !accountNameRe.MatchString(c.account) {
		return c, fieldErr(cfgAccountName, "must be the 3-24 character lowercase storage account name")
	}
	c.container = get(cfgContainer)
	if !containerRe.MatchString(c.container) {
		return c, fieldErr(cfgContainer, "must be 3-63 lowercase letters, digits or single hyphens")
	}
	prefix, err := normalizePrefix(get(cfgPrefix))
	if err != nil {
		return c, err
	}
	c.prefix = prefix

	if c.endpoint, err = parseEndpoint(get(cfgEndpoint), c.account); err != nil {
		return c, err
	}
	if c.authorityURL = get(cfgAuthorityHost); c.authorityURL != "" {
		u, perr := url.Parse(c.authorityURL)
		if perr != nil || u.Scheme != "https" || u.Host == "" {
			return c, fieldErr(cfgAuthorityHost, "must be an https URL such as https://login.microsoftonline.us/")
		}
	}

	c.auth = get(cfgAuthMethod)
	if c.auth == "" {
		c.auth = authAccountKey
	}
	switch c.auth {
	case authAccountKey:
		c.accountKey = get(cfgAccountKey)
		if c.accountKey == "" {
			return c, fieldErr(cfgAccountKey, "is required for account key authentication")
		}
		if _, err := base64.StdEncoding.DecodeString(c.accountKey); err != nil {
			return c, fieldErr(cfgAccountKey, "is not valid base64; paste the key exactly as shown under Access keys")
		}
	case authSAS:
		sas := strings.TrimPrefix(get(cfgSASToken), "?")
		if sas == "" {
			return c, fieldErr(cfgSASToken, "is required for SAS authentication")
		}
		q, qerr := url.ParseQuery(sas)
		if qerr != nil || q.Get("sig") == "" {
			return c, fieldErr(cfgSASToken, "must be a SAS query string containing a sig parameter")
		}
		if se := q.Get("se"); se != "" {
			if exp, terr := parseSASTime(se); terr == nil && !exp.After(now) {
				return c, fieldErr(cfgSASToken, "expired on %s; generate a new SAS token", exp.UTC().Format(time.RFC3339))
			}
		}
		c.sasToken = sas
	case authEntraID:
		c.tenantID = get(cfgTenantID)
		c.clientID = get(cfgClientID)
		c.clientSecret = get(cfgClientSecret)
		for _, f := range []struct{ key, val string }{
			{cfgTenantID, c.tenantID}, {cfgClientID, c.clientID}, {cfgClientSecret, c.clientSecret},
		} {
			if f.val == "" {
				return c, fieldErr(f.key, "is required for Entra ID authentication")
			}
		}
		if c.endpoint.Scheme != "https" {
			return c, fieldErr(cfgEndpoint, "Entra ID needs an https endpoint: Azure refuses to send a bearer token over http, so Azurite works only with an account key or SAS token")
		}
	case authManagedIdentity, authWorkloadIdentity:
		c.clientID = get(cfgClientID)
		if c.auth == authWorkloadIdentity {
			c.tenantID = get(cfgTenantID)
		}
		for _, f := range []struct{ key, val string }{{cfgTenantID, c.tenantID}, {cfgClientID, c.clientID}} {
			if f.val != "" && !guidRe.MatchString(f.val) {
				return c, fieldErr(f.key, "must be a GUID such as 00000000-0000-0000-0000-000000000000")
			}
		}
		if c.endpoint.Scheme != "https" {
			return c, fieldErr(cfgEndpoint, "managed and workload identity need an https endpoint: Azure refuses to send a bearer token over http, so Azurite works only with an account key or SAS token")
		}
	default:
		return c, fieldErr(cfgAuthMethod, "unknown value %q; use account_key, sas_token, entra_id, managed_identity or workload_identity", c.auth)
	}
	return c, nil
}

// parseSASTime reads the se= expiry, which Azure writes as RFC 3339 or a date.
func parseSASTime(v string) (time.Time, error) {
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04Z", "2006-01-02"} {
		if t, err := time.Parse(layout, v); err == nil {
			return t, nil
		}
	}
	return time.Time{}, errors.New("unrecognised time")
}

// normalizePrefix returns "" or a clean "a/b/" form and refuses traversal.
func normalizePrefix(p string) (string, error) {
	p = strings.Trim(strings.ReplaceAll(p, "\\", "/"), "/")
	if p == "" {
		return "", nil
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", fieldErr(cfgPrefix, "must not contain empty, . or .. path segments")
		}
	}
	return p + "/", nil
}

// parseEndpoint resolves the blob service base URL: the override when set
// (sovereign clouds, Azurite, private endpoints), otherwise the public cloud.
func parseEndpoint(raw, account string) (*url.URL, error) {
	if raw == "" {
		return &url.URL{Scheme: "https", Host: account + ".blob.core.windows.net"}, nil
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fieldErr(cfgEndpoint, "must be an http(s) URL such as https://acct.blob.core.usgovcloudapi.net")
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, fieldErr(cfgEndpoint, "must not carry credentials, a query string or a fragment")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	return u, nil
}

// containerURL is the container endpoint every request is rooted at.
func (c azureConfig) containerURL() string {
	u := *c.endpoint
	u.Path = u.Path + "/" + c.container
	return u.String()
}

// blobName maps a host-relative key to the stored blob name, applying the
// configured prefix. It refuses keys that would climb out of the prefix.
func (c azureConfig) blobName(key string) (string, error) {
	k := strings.TrimLeft(strings.ReplaceAll(key, "\\", "/"), "/")
	if k == "" {
		return "", errors.New("storage-azure-blob: empty object key")
	}
	for _, seg := range strings.Split(k, "/") {
		if seg == ".." {
			return "", errors.New("storage-azure-blob: object key must not contain .. segments")
		}
	}
	return c.prefix + k, nil
}
