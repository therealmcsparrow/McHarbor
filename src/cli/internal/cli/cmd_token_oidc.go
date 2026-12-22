// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

// maxOIDCTokenBytes bounds a token read from a file or the CI provider; real ones are a few KiB.
const maxOIDCTokenBytes = 64 << 10

// gitlabTokenEnv is the variable the documented GitLab job declares under id_tokens.
const gitlabTokenEnv = "MCHARBOR_ID_TOKEN" //nolint:gosec // G101 false positive: an environment variable name, not a credential

// oidcFlags are the workload identity flags of `token exchange`.
type oidcFlags struct {
	tokenFile string
	fromEnv   string
	policy    string
	audience  string
}

func (o *oidcFlags) register(cmd *cobra.Command) {
	cmd.Flags().StringVar(&o.tokenFile, "oidc-token-file", "", "exchange the OIDC token in this file instead of an API key")
	cmd.Flags().StringVar(&o.fromEnv, "oidc-from-env", "", "fetch the OIDC token from the CI job: github (needs permissions: id-token: write) or gitlab (reads "+gitlabTokenEnv+" from id_tokens)")
	cmd.Flags().StringVar(&o.policy, "policy", "", "trust policy id or name, when several policies accept the token")
	cmd.Flags().StringVar(&o.audience, "audience", "", "audience to request from GitHub Actions; defaults to the server address (scheme and host of MCHARBOR_URL), which is a new trust policy's default")
}

func (o *oidcFlags) requested() bool { return o.tokenFile != "" || o.fromEnv != "" }

// oidcExchangeBody is POST /api/auth/workload/exchange.
type oidcExchangeBody struct {
	Token      string `json:"token"`
	Policy     string `json:"policy,omitempty"`
	TTLMinutes int    `json:"ttlMinutes,omitempty"`
}

// runOIDCExchange trades a CI OIDC token for a key. The request carries no API key: the token is
// the credential, and the server's trust policy, not a parent key, decides the grant.
func runOIDCExchange(cmd *cobra.Command, g *globals, o *oidcFlags, ttl time.Duration) error {
	if o.tokenFile != "" && o.fromEnv != "" {
		return usageError("use either --oidc-token-file or --oidc-from-env, not both")
	}
	for _, flag := range []string{"scope", "role", "env-scope", "allow-cidr", "name"} {
		if cmd.Flags().Changed(flag) {
			return usageError("--%s does not apply to an OIDC exchange; the trust policy sets the grant", flag)
		}
	}
	minutes := 0
	if cmd.Flags().Changed("ttl") {
		if ttl <= 0 || ttl > maxExchangeTTL || ttl%time.Minute != 0 {
			return usageError("--ttl must be whole minutes from 1m to 60m, such as 15m")
		}
		minutes = int(ttl / time.Minute)
	}
	a, err := g.api()
	if err != nil {
		return err
	}
	if o.audience == "" {
		if o.audience, err = serverAudience(a.target.URL); err != nil {
			return err
		}
	}
	ctx, cancel := g.ctx(cmd)
	defer cancel()
	token, err := o.token(ctx)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(oidcExchangeBody{Token: token, Policy: o.policy, TTLMinutes: minutes})
	if err != nil {
		return err
	}
	anonymous := *a
	target := *a.target
	target.APIKey = ""
	anonymous.target = &target
	resp, err := anonymous.rawRequest(ctx, http.MethodPost, "/api/auth/workload/exchange", nil, raw)
	data, err := anonymous.do("apiKeysWorkloadExchange", resp, err)
	if err != nil {
		return err
	}
	v, err := decodeAny(data)
	if err != nil {
		return err
	}
	p, err := g.printer()
	if err != nil {
		return err
	}
	if p.format != "table" {
		return p.Object(v, nil)
	}
	emitln(g.stdout, render(lookup(v, "key")))
	emitf(g.stderr, "Short-lived key %s from trust policy %s expires %s. It is shown only once.\n",
		render(lookup(v, "id")), render(lookup(v, "policyName")), render(lookup(v, "expiresAt")))
	return nil
}

// token reads the OIDC token from the file or from the CI provider.
func (o *oidcFlags) token(ctx context.Context) (string, error) {
	if o.tokenFile != "" {
		f, err := os.Open(o.tokenFile)
		if err != nil {
			return "", usageError("cannot read --oidc-token-file: %v", err)
		}
		defer func() {
			if cerr := f.Close(); cerr != nil {
				emitf(os.Stderr, "Warning: closing %s: %v\n", o.tokenFile, cerr)
			}
		}()
		return readToken(f, "--oidc-token-file")
	}
	switch o.fromEnv {
	case "github":
		return githubToken(ctx, o.audience)
	case "gitlab":
		token := strings.TrimSpace(os.Getenv(gitlabTokenEnv))
		if token == "" {
			return "", usageError("%s is empty; declare it under id_tokens in the GitLab job with aud: mcharbor", gitlabTokenEnv)
		}
		return token, nil
	default:
		return "", usageError("--oidc-from-env takes github or gitlab")
	}
}

// readToken reads at most maxOIDCTokenBytes and trims surrounding whitespace.
func readToken(r io.Reader, source string) (string, error) {
	raw, err := io.ReadAll(io.LimitReader(r, maxOIDCTokenBytes+1))
	if err != nil {
		return "", usageError("cannot read %s: %v", source, err)
	}
	if len(raw) > maxOIDCTokenBytes {
		return "", usageError("%s holds more than %d bytes; that is not an OIDC token", source, maxOIDCTokenBytes)
	}
	token := strings.TrimSpace(string(raw))
	if token == "" {
		return "", usageError("%s is empty", source)
	}
	return token, nil
}

// githubToken asks the GitHub Actions runtime for an ID token with the given audience. The
// request token only goes to an https URL, which is what the runner always provides.
func githubToken(ctx context.Context, audience string) (string, error) {
	reqURL := os.Getenv("ACTIONS_ID_TOKEN_REQUEST_URL")
	reqToken := os.Getenv("ACTIONS_ID_TOKEN_REQUEST_TOKEN")
	if reqURL == "" || reqToken == "" {
		return "", usageError("ACTIONS_ID_TOKEN_REQUEST_URL is not set; give the workflow job permissions: id-token: write")
	}
	u, err := url.Parse(reqURL)
	if err != nil || u.Scheme != "https" {
		return "", usageError("ACTIONS_ID_TOKEN_REQUEST_URL is not an https URL")
	}
	q := u.Query()
	q.Set("audience", audience)
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "bearer "+reqToken)
	req.Header.Set("Accept", "application/json")
	resp, err := githubTokenClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("requesting the GitHub Actions OIDC token: %w", err)
	}
	defer func() {
		if cerr := resp.Body.Close(); cerr != nil {
			emitf(os.Stderr, "Warning: closing the GitHub token response: %v\n", cerr)
		}
	}()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("the GitHub Actions OIDC token request answered %d", resp.StatusCode)
	}
	var body struct {
		Value string `json:"value"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxOIDCTokenBytes)).Decode(&body); err != nil {
		return "", fmt.Errorf("reading the GitHub Actions OIDC token: %w", err)
	}
	if strings.TrimSpace(body.Value) == "" {
		return "", fmt.Errorf("the GitHub Actions OIDC token response held no token")
	}
	return strings.TrimSpace(body.Value), nil
}

// githubTokenClient refuses to follow a redirect, so the runner's request token is sent to
// exactly the URL the runner named and nowhere else.
var githubTokenClient = &http.Client{
	Timeout: 30 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

// serverAudience is the scheme and host of the server URL: the audience a trust policy gets by
// default, since the server fills it from the address its admin reached it at.
func serverAudience(serverURL string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(serverURL))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", usageError("cannot derive --audience from the server URL %q; pass --audience", serverURL)
	}
	return u.Scheme + "://" + u.Host, nil
}
