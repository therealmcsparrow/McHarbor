// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

// Bounds of an exchanged key's lifetime; the server enforces the same.
const (
	maxExchangeTTL     = 60 * time.Minute
	defaultExchangeTTL = 15 * time.Minute
)

// exchangeBody is POST /api/api-keys/exchange. A list left nil is omitted, which tells the
// server to inherit it from the calling key.
type exchangeBody struct {
	TTLMinutes     int      `json:"ttlMinutes"`
	Name           string   `json:"name,omitempty"`
	RoleIDs        []string `json:"roleIds,omitempty"`
	Scopes         []string `json:"scopes,omitempty"`
	EnvironmentIDs []string `json:"environmentIds,omitempty"`
	AllowedCIDRs   []string `json:"allowedCidrs,omitempty"`
}

// warnAnyAddress tells the operator that 0.0.0.0/0 or ::/0 lifts the IP restriction for its
// address family. It is a warning, not a refusal: the server accepts it, and so does the CLI.
func warnAnyAddress(g *globals, cidrs []string) {
	for _, c := range cidrs {
		if c := strings.TrimSpace(c); c == "0.0.0.0/0" || c == "::/0" {
			emitf(g.stderr, "Warning: %s matches every address, so for that address family the key works from anywhere.\n", c)
		}
	}
}

func addTokenCommands(root *cobra.Command, g *globals) {
	t := &cobra.Command{Use: "token", Short: "Short-lived API keys for CI jobs"}
	var ttl time.Duration
	var name string
	var scopes, roles, envs, cidrs []string
	var secretFile string
	var oidc oidcFlags
	exchange := &cobra.Command{
		Use:   "exchange",
		Short: "Trade the current API key, or a CI job's OIDC token, for a short-lived key and print it",
		Long: "exchange calls the server with the key in MCHARBOR_API_KEY (or the current context) and prints a new key that expires after --ttl (15 minutes by default, 60 at most). " +
			"It can do no more than the key that minted it: --scope, --role, --env-scope and --allow-cidr only narrow it, and anything left out is inherited. " +
			"Revoking or rotating the parent key ends it at once, and it cannot be exchanged again.\n\n" +
			"A parent that requires signed requests (MCHARBOR_SIGNING_SECRET set) mints a child with a signing secret of its own; " +
			"--signing-secret-file writes it to a new file readable only by you, and is required in that case.\n\n" +
			"In CI: export MCHARBOR_API_KEY=\"$(mcharbor token exchange --ttl 15m --scope stacks.manage)\"\n\n" +
			"With --oidc-token-file or --oidc-from-env github|gitlab it needs no key at all: it sends the CI system's OIDC token to " +
			"POST /api/auth/workload/exchange, and a workload identity trust policy on the server decides what the key may do " +
			"(Settings, API keys, Workload identity). --ttl then shortens the policy's lifetime; the narrowing flags do not apply.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if oidc.requested() {
				return runOIDCExchange(cmd, g, &oidc, ttl)
			}
			if ttl <= 0 || ttl > maxExchangeTTL || ttl%time.Minute != 0 {
				return usageError("--ttl must be whole minutes from 1m to 60m, such as 15m")
			}
			if os.Getenv("MCHARBOR_SIGNING_SECRET") != "" && secretFile == "" {
				return usageError("the parent key signs its requests, so its child gets a signing secret of its own: give --signing-secret-file <path>")
			}
			body := exchangeBody{
				TTLMinutes: int(ttl / time.Minute), Name: name,
				RoleIDs: roles, Scopes: scopes, EnvironmentIDs: envs, AllowedCIDRs: cidrs,
			}
			raw, err := json.Marshal(body)
			if err != nil {
				return err
			}
			warnAnyAddress(g, cidrs)
			v, err := g.fetch(cmd, "apiKeysExchange", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, "/api/api-keys/exchange", nil, raw)
			})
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
			if secret, ok := lookup(v, "signingSecret").(string); ok && secret != "" {
				if secretFile == "" {
					return usageError("the new key requires signed requests and no --signing-secret-file was given; revoke it or let it expire")
				}
				if err := writeSecretFile(secretFile, secret); err != nil {
					return err
				}
			}
			emitln(g.stdout, render(lookup(v, "key")))
			emitf(g.stderr, "Short-lived key %s expires %s. It is shown only once.\n", render(lookup(v, "id")), render(lookup(v, "expiresAt")))
			return nil
		},
	}
	exchange.Flags().DurationVar(&ttl, "ttl", defaultExchangeTTL, "lifetime in whole minutes, 1m to 60m")
	exchange.Flags().StringVar(&name, "name", "", "name of the new key; defaults to the parent's name")
	exchange.Flags().StringArrayVar(&scopes, "scope", nil, "keep only this permission, which the parent must hold; repeat for more")
	exchange.Flags().StringArrayVar(&roles, "role", nil, "keep only this role id of the parent's; repeat for more")
	exchange.Flags().StringArrayVar(&envs, "env-scope", nil, "fence the key to this environment id; repeat for more")
	exchange.Flags().StringArrayVar(&cidrs, "allow-cidr", nil, "only accept the key from this address or CIDR, inside the parent's list; repeat for more")
	exchange.Flags().StringVar(&secretFile, "signing-secret-file", "", "write the child's signing secret to this new file (mode 0600); required when the parent signs its requests")
	oidc.register(exchange)
	t.AddCommand(exchange)
	root.AddCommand(t)
}

// writeSecretFile creates path readable only by its owner and writes secret to it; an existing
// file is refused, so a secret is never written into something another process already holds.
func writeSecretFile(path, secret string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("creating the signing secret file: %w", err)
	}
	if _, err := f.WriteString(secret); err != nil {
		return errors.Join(fmt.Errorf("writing the signing secret file: %w", err), f.Close())
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("closing the signing secret file: %w", err)
	}
	return nil
}
