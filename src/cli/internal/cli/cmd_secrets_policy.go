// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/spf13/cobra"
)

// The policy and reveal-request routes of one secret.
func secretPolicyPath(id string) string         { return secretPath(id) + "/policy" }
func secretPolicyApplyPath(id string) string    { return secretPath(id) + "/policy/apply" }
func secretRevealRequestsPath(id string) string { return secretPath(id) + "/reveal-requests" }

// addSecretsPolicyCommands adds `secrets policy get|set|apply` and `secrets reveal request|cancel`.
// Revealing itself stays in the browser: an API key cannot reveal, so the CLI prints the approval
// id and leaves the reveal to a signed-in session.
func addSecretsPolicyCommands(sx *cobra.Command, g *globals) {
	policy := &cobra.Command{Use: "policy", Short: "A secret's own policy: reveal mode, who may reveal or link it, what expiry does"}
	policy.AddCommand(secretsPolicyGetCommand(g), secretsPolicySetCommand(g), secretsPolicyApplyCommand(g))
	reveal := &cobra.Command{Use: "reveal", Short: "Ask for, or withdraw, a second person's approval to reveal a two-person secret"}
	reveal.AddCommand(secretsRevealRequestCommand(g), secretsRevealCancelCommand(g))
	sx.AddCommand(policy, reveal)
}

var policyColumns = []Column{
	{Header: "REVEAL", Path: "revealMode"}, {Header: "APPROVERS", Path: "revealApprovers"},
	{Header: "REVEAL PRINCIPALS", Path: "revealPrincipals"}, {Header: "USE PRINCIPALS", Path: "usePrincipals"},
	{Header: "ON EXPIRY", Path: "onExpiry"}, {Header: "HELD CHANGE", Path: "pendingApprovalId"},
}

func secretsPolicyGetCommand(g *globals) *cobra.Command {
	var scope string
	get := &cobra.Command{
		Use: "get <name>", Short: "Show a secret's policy and any change held for approval", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := resolveSecretName(g, cmd, args[0], scope)
			if err != nil {
				return err
			}
			return g.runGet(cmd, "secretsGetPolicy", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, secretPolicyPath(id), a.stackQuery(), map[string]string{"Accept": jsonContent})
			}, policyColumns)
		},
	}
	get.Flags().StringVar(&scope, "scope", "", "narrow the name to one scope: global, environment or stack")
	return get
}

// revealModes maps the CLI spelling to the API's.
var revealModes = map[string]string{"default": "default", "never": "never", "two-person": "two_person", "two_person": "two_person"}

// parsePrincipals reads role ids and user ids into the policy's principal list; "none" clears it.
func parsePrincipals(roles, users []string) ([]map[string]string, bool) {
	var out []map[string]string
	cleared := false
	for _, group := range []struct {
		kind string
		ids  []string
	}{{"role", roles}, {"user", users}} {
		for _, raw := range group.ids {
			for _, id := range strings.Split(raw, ",") {
				switch id = strings.TrimSpace(id); id {
				case "":
				case "none":
					cleared = true
				default:
					out = append(out, map[string]string{"type": group.kind, "id": id})
				}
			}
		}
	}
	return out, cleared
}

// policyBody merges the flags that were set onto the current policy; nothing else changes.
func policyBody(cmd *cobra.Command, current map[string]any, reveal string, approvers int, useRoles, useUsers, revealRoles, revealUsers []string, onExpiry string) (map[string]any, error) {
	body := map[string]any{
		"revealMode": lookup(current, "revealMode"), "revealApprovers": lookup(current, "revealApprovers"),
		"revealPrincipals": lookup(current, "revealPrincipals"), "usePrincipals": lookup(current, "usePrincipals"),
		"onExpiry": lookup(current, "onExpiry"),
	}
	changed := false
	if cmd.Flags().Changed("reveal") {
		mode, ok := revealModes[reveal]
		if !ok {
			return nil, usageError("--reveal must be default, never or two-person, not %q", reveal)
		}
		body["revealMode"] = mode
		changed = true
	}
	if cmd.Flags().Changed("approvers") {
		if approvers < 1 || approvers > 3 {
			return nil, usageError("--approvers must be 1 to 3, not %d", approvers)
		}
		body["revealApprovers"] = approvers
		changed = true
	}
	if cmd.Flags().Changed("use-roles") || cmd.Flags().Changed("use-users") {
		list, cleared := parsePrincipals(useRoles, useUsers)
		if cleared {
			list = nil
		}
		body["usePrincipals"] = list
		changed = true
	}
	if cmd.Flags().Changed("reveal-roles") || cmd.Flags().Changed("reveal-users") {
		list, cleared := parsePrincipals(revealRoles, revealUsers)
		if cleared {
			list = nil
		}
		body["revealPrincipals"] = list
		changed = true
	}
	if cmd.Flags().Changed("on-expiry") {
		if onExpiry != "warn" && onExpiry != "block" {
			return nil, usageError("--on-expiry must be warn or block, not %q", onExpiry)
		}
		body["onExpiry"] = onExpiry
		changed = true
	}
	if !changed {
		return nil, usageError("set at least one of --reveal, --approvers, --use-roles, --use-users, --reveal-roles, --reveal-users or --on-expiry")
	}
	return body, nil
}

func secretsPolicySetCommand(g *globals) *cobra.Command {
	var scope, reveal, onExpiry string
	var approvers int
	var useRoles, useUsers, revealRoles, revealUsers []string
	set := &cobra.Command{
		Use: "set <name>", Short: "Change a secret's policy (secrets.manage_policy)", Args: cobra.ExactArgs(1),
		Long: "set changes only the parts named by flags. A policy only narrows what RBAC allows. Tightening\n" +
			"applies at once. Loosening a two-person or never secret is held for a second person: set prints\n" +
			"the approval id, and once it is approved you apply it with `secrets policy apply`.\n" +
			"Principal lists take role or user ids, comma-separated or repeated; none clears the list.",
		Example: "  mcharbor secrets policy set DB_ROOT --reveal two-person --approvers 2 --use-roles <ops-role-id>\n" +
			"  mcharbor secrets policy set API_TOKEN --on-expiry block",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := resolveSecretName(g, cmd, args[0], scope)
			if err != nil {
				return err
			}
			current, err := g.fetch(cmd, "secretsGetPolicy", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, secretPolicyPath(id), a.stackQuery(), map[string]string{"Accept": jsonContent})
			})
			if err != nil {
				return err
			}
			currentMap, _ := current.(map[string]any)
			body, err := policyBody(cmd, currentMap, reveal, approvers, useRoles, useUsers, revealRoles, revealUsers, onExpiry)
			if err != nil {
				return err
			}
			raw, err := json.Marshal(body)
			if err != nil {
				return fmt.Errorf("encoding the policy: %w", err)
			}
			if err := g.confirm(Disruptive, "change the policy of", args[0]); err != nil {
				return err
			}
			res, err := g.fetch(cmd, "secretsPutPolicy", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPut, secretPolicyPath(id), a.stackQuery(), raw)
			})
			if err != nil {
				return err
			}
			return g.printPolicyResult(args[0], res)
		},
	}
	set.Flags().StringVar(&scope, "scope", "", "narrow the name to one scope: global, environment or stack")
	set.Flags().StringVar(&reveal, "reveal", "", "default, never or two-person")
	set.Flags().IntVar(&approvers, "approvers", 1, "approvals a two-person reveal needs (1 to 3)")
	set.Flags().StringArrayVar(&useRoles, "use-roles", nil, "role ids that may link the secret (none clears)")
	set.Flags().StringArrayVar(&useUsers, "use-users", nil, "user ids that may link the secret (none clears)")
	set.Flags().StringArrayVar(&revealRoles, "reveal-roles", nil, "role ids that may reveal or approve a reveal (none clears)")
	set.Flags().StringArrayVar(&revealUsers, "reveal-users", nil, "user ids that may reveal or approve a reveal (none clears)")
	set.Flags().StringVar(&onExpiry, "on-expiry", "", "warn or block")
	return set
}

// printPolicyResult reports an applied change, or the approval a held one waits on.
func (g *globals) printPolicyResult(name string, res any) error {
	p, err := g.printer()
	if err != nil {
		return err
	}
	if p.format != "table" {
		return p.Object(res, nil)
	}
	if applied, _ := lookup(res, "applied").(bool); applied {
		p.Message("%s: policy changed", name)
		return nil
	}
	p.Message("%s: loosening held for a second person's approval %s; once approved run: mcharbor secrets policy apply %s --approval %s",
		name, lookupString(res, "approvalId"), name, lookupString(res, "approvalId"))
	return nil
}

func secretsPolicyApplyCommand(g *globals) *cobra.Command {
	var scope, approval string
	apply := &cobra.Command{
		Use: "apply <name>", Short: "Apply a held policy loosening once a second person approved it", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(approval) == "" {
				return usageError("--approval is required: the id `secrets policy set` printed")
			}
			id, err := resolveSecretName(g, cmd, args[0], scope)
			if err != nil {
				return err
			}
			raw, err := json.Marshal(map[string]string{"approvalId": approval})
			if err != nil {
				return fmt.Errorf("encoding the approval: %w", err)
			}
			return g.runAction(cmd, "secretsApplyPolicy", Disruptive, "loosen the policy of", args[0], func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, secretPolicyApplyPath(id), a.stackQuery(), raw)
			})
		},
	}
	apply.Flags().StringVar(&scope, "scope", "", "narrow the name to one scope: global, environment or stack")
	apply.Flags().StringVar(&approval, "approval", "", "the approval id the held change waits on")
	return apply
}

func secretsRevealRequestCommand(g *globals) *cobra.Command {
	var scope, reason string
	request := &cobra.Command{
		Use: "request <name>", Short: "Ask a second person to approve revealing a two-person secret", Args: cobra.ExactArgs(1),
		Long: "request queues the reveal for approval and prints the approval id. Revealing itself happens in\n" +
			"the browser, in a signed-in session with a step-up: an API key cannot reveal. Reveal within\n" +
			"15 minutes of the last approval.",
		Example: "  mcharbor secrets reveal request DB_ROOT --reason \"restore drill, ticket OPS-112\"",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len([]rune(strings.TrimSpace(reason))) < 10 {
				return usageError("--reason needs at least 10 characters; it is recorded with the request")
			}
			id, err := resolveSecretName(g, cmd, args[0], scope)
			if err != nil {
				return err
			}
			raw, err := json.Marshal(map[string]string{"reason": reason})
			if err != nil {
				return fmt.Errorf("encoding the request: %w", err)
			}
			res, err := g.fetch(cmd, "secretsCreateRevealRequest", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, secretRevealRequestsPath(id), a.stackQuery(), raw)
			})
			if err != nil {
				return err
			}
			p, err := g.printer()
			if err != nil {
				return err
			}
			if p.format != "table" {
				return p.Object(res, nil)
			}
			p.Message("%s: reveal requested, approval %s (expires %s). Once approved, reveal it in the browser within 15 minutes.",
				args[0], lookupString(res, "approvalId"), lookupString(res, "expiresAt"))
			return nil
		},
	}
	request.Flags().StringVar(&scope, "scope", "", "narrow the name to one scope: global, environment or stack")
	request.Flags().StringVar(&reason, "reason", "", "why you need the value (at least 10 characters)")
	return request
}

func secretsRevealCancelCommand(g *globals) *cobra.Command {
	var scope, approval string
	cancel := &cobra.Command{
		Use: "cancel <name>", Short: "Withdraw your own reveal request", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(approval) == "" {
				return usageError("--approval is required: the id `secrets reveal request` printed")
			}
			id, err := resolveSecretName(g, cmd, args[0], scope)
			if err != nil {
				return err
			}
			return g.runAction(cmd, "secretsCancelRevealRequest", Reversible, "cancel the reveal request for", args[0], func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodDelete, secretRevealRequestsPath(id)+"/"+url.PathEscape(approval), a.stackQuery(), nil)
			})
		},
	}
	cancel.Flags().StringVar(&scope, "scope", "", "narrow the name to one scope: global, environment or stack")
	cancel.Flags().StringVar(&approval, "approval", "", "the approval id `secrets reveal request` printed")
	return cancel
}
