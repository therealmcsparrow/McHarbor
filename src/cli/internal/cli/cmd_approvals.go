// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/therealmcsparrow/mcharbor-cli/internal/client"
)

// addApprovalsCommands registers `mcharbor approvals`: the rules that hold a destructive
// action for a second person, and the categories a rule can name.
func addApprovalsCommands(root *cobra.Command, g *globals) {
	ap := &cobra.Command{Use: "approvals", Short: "Approval rules that hold destructive actions for a second person"}

	ap.AddCommand(&cobra.Command{
		Use: "categories", Short: "List the host risk categories a rule can name", Args: cobra.NoArgs,
		Long: "A plugin action is not listed here: name it as plugin:<permission key>, the key the\n" +
			"plugin declares for the route. Needs approvals.view or approvals.manage.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runList(cmd, "approvalsCategories", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.c.ApprovalsCategories(ctx)
			}, []Column{{Header: "CATEGORY", Path: "key"}})
		},
	})

	rules := &cobra.Command{Use: "rules", Short: "Manage approval rules"}
	rules.AddCommand(&cobra.Command{
		Use: "list", Aliases: []string{"ls"}, Short: "List approval rules; plugin actions show as plugin:<permission key>", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runList(cmd, "approvalsListRules", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.c.ApprovalsListRules(ctx)
			}, []Column{
				{Header: "ID", Path: "id"}, {Header: "CATEGORY", Path: "category"}, {Header: "ENV", Path: "environmentId"},
				{Header: "ENABLED", Path: "enabled"}, {Header: "APPROVERS", Path: "requiredApprovers"},
				{Header: "EXPIRY (MIN)", Path: "expiryMinutes"}, {Header: "ONE VOTE PER ACCOUNT", Path: "oneVotePerServiceAccount"},
			})
		},
	})

	var in client.ApprovalsRuleInput
	var env string
	var disabled, manyVotes bool
	create := &cobra.Command{
		Use: "create", Short: "Create a rule that holds a category for approval", Args: cobra.NoArgs,
		Long: "--category is a host category (see `mcharbor approvals categories`) or a plugin action written\n" +
			"as plugin:<permission key>, for example plugin:kvm.vm.delete. The server refuses a plugin key\n" +
			"that no installed plugin declares. Needs approvals.manage.",
		Example: "  mcharbor approvals rules create --category volume.remove --approvers 2\n" +
			"  mcharbor approvals rules create --category plugin:kvm.vm.delete",
		RunE: func(cmd *cobra.Command, _ []string) error {
			in.Category = strings.TrimSpace(in.Category)
			if in.Category == "" {
				return usageError("--category is required")
			}
			in.EnvironmentId = strPtr(env)
			if disabled {
				off := false
				in.Enabled = &off
			}
			if manyVotes {
				off := false
				in.OneVotePerServiceAccount = &off
			}
			return g.runAction(cmd, "approvalsCreateRule", Reversible, "create", in.Category, func(ctx context.Context, a *API) (*http.Response, error) {
				return a.c.ApprovalsCreateRule(ctx, in)
			})
		},
	}
	create.Flags().StringVar(&in.Category, "category", "", "host category or plugin:<permission key>")
	create.Flags().IntVar(&in.RequiredApprovers, "approvers", 0, "approvals needed, 1 to 5 (server default 1)")
	create.Flags().IntVar(&in.ExpiryMinutes, "expiry", 0, "minutes a request stays open, 5 to 10080 (server default 1440)")
	create.Flags().StringVar(&in.ApproverPermission, "approver-permission", "", "permission an approver needs (server default approvals.decide)")
	create.Flags().StringVar(&env, "env-id", "", "limit the rule to one environment id")
	create.Flags().StringVar(&in.Description, "description", "", "note shown with the rule")
	create.Flags().BoolVar(&disabled, "disabled", false, "create the rule switched off")
	create.Flags().BoolVar(&manyVotes, "allow-many-votes-per-account", false, "let one service account carry several people's approvals on a request")
	rules.AddCommand(create)

	rules.AddCommand(&cobra.Command{
		Use: "delete <rule-id>", Short: "Delete a rule; its category runs ungated again", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return g.runAction(cmd, "approvalsDeleteRule", Disruptive, "delete", args[0], func(ctx context.Context, a *API) (*http.Response, error) {
				return a.c.ApprovalsDeleteRule(ctx, args[0])
			})
		},
	})
	ap.AddCommand(rules)
	ap.AddCommand(approvalGetCommand(g), approvalExecuteCommand(g), approvalSettingsCommand(g))
	root.AddCommand(ap)
}

// approvalColumns is the one-request view of get.
var approvalColumns = []Column{
	{Header: "ID", Path: "id"}, {Header: "CATEGORY", Path: "category"}, {Header: "STATUS", Path: "status"},
	{Header: "REQUESTER", Path: "requesterName"}, {Header: "RESOURCE", Path: "resourceName"},
	{Header: "APPROVALS", Path: "approvalsCount"}, {Header: "REQUIRED", Path: "requiredApprovers"},
	{Header: "STEP-UP", Path: "stepUpScope"}, {Header: "EXPIRES", Path: "expiresAt"}, {Header: "RESULT", Path: "resultStatus"},
}

// approvalGetCommand is `approvals get`: one request's state, for a script following a held or parked call.
func approvalGetCommand(g *globals) *cobra.Command {
	return &cobra.Command{
		Use: "get <approval-id>", Short: "Show one approval request and its status", Args: cobra.ExactArgs(1),
		Long: "Status is pending, approved, denied, expired, cancelled, executing or executed. Your own requests are\n" +
			"always readable; anyone else's needs approvals.view or approvals.decide.",
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := g.printer()
			if err != nil {
				return err
			}
			v, err := g.fetch(cmd, "approvalsGet", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.c.ApprovalsGet(ctx, args[0])
			})
			if err != nil {
				return err
			}
			return p.Object(v, approvalColumns)
		},
	}
}

// approvalExecuteCommand is `approvals execute`: runs an approved request once, as its requester. With
// --wait it first waits for the decision, which is how a call parked with --no-wait is picked up again.
func approvalExecuteCommand(g *globals) *cobra.Command {
	var waitFor bool
	var wait time.Duration
	c := &cobra.Command{
		Use: "execute <approval-id>", Short: "Run your own approved request once", Args: cobra.ExactArgs(1),
		Long: "Replays the request exactly as it was held, once; every permission is checked again now. Only the\n" +
			"requester may run it, and a request parked because an API key could not step up runs only through that\n" +
			"same key. Needs approvals.run (or account.self.manage) on the key. --wait first waits for the decision.\n" +
			"Disruptive: asks on a terminal, --yes skips the prompt.",
		Example: "  mcharbor approvals execute cq1a2b3 --yes\n  mcharbor approvals execute cq1a2b3 --wait --yes",
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := g.printer()
			if err != nil {
				return err
			}
			if err := g.confirm(Disruptive, "run the approved request", args[0]); err != nil {
				return err
			}
			var v any
			if waitFor {
				v, err = g.waitForApproval(cmd, args[0], wait)
			} else {
				v, err = g.executeApproval(cmd, args[0])
			}
			if err != nil {
				return err
			}
			if p.format == "table" {
				p.Message("approval %s: ran", args[0])
				if v != nil {
					return p.Object(v, nil)
				}
				return nil
			}
			return p.Object(v, nil)
		},
	}
	c.Flags().BoolVar(&waitFor, "wait", false, "wait for the request to be approved, then run it")
	c.Flags().DurationVar(&wait, "wait-for", 0, "how long --wait waits before giving up (default: until the request expires; the request stays open)")
	return c
}

// approvalSettingsColumns is the view of `approvals settings get`.
var approvalSettingsColumns = []Column{
	{Header: "PARKED EXPIRY (MIN)", Path: "stepUpParkExpiryMinutes"}, {Header: "DEFAULT", Path: "defaultMinutes"},
	{Header: "MIN", Path: "minMinutes"}, {Header: "MAX", Path: "maxMinutes"},
}

// approvalSettingsCommand is `approvals settings get|set`: how long a call parked because its API key
// could not step up stays open.
func approvalSettingsCommand(g *globals) *cobra.Command {
	st := &cobra.Command{Use: "settings", Short: "Read or change the approvals settings"}
	st.AddCommand(&cobra.Command{
		Use: "get", Short: "Show the approvals settings", Args: cobra.NoArgs,
		Long: "PARKED EXPIRY is how many minutes a call parked because its API key could not step up stays open\n" +
			"to approve and run. Needs approvals.view or approvals.manage.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := g.printer()
			if err != nil {
				return err
			}
			v, err := g.fetch(cmd, "approvalsGetSettings", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.c.ApprovalsGetSettings(ctx)
			})
			if err != nil {
				return err
			}
			return p.Object(v, approvalSettingsColumns)
		},
	})
	var expiry time.Duration
	set := &cobra.Command{
		Use: "set", Short: "Change the approvals settings", Args: cobra.NoArgs,
		Long: "--parked-expiry is 15m to 72h, whole minutes. A request already parked keeps its deadline. Needs\n" +
			"approvals.manage. Reversible: runs without asking.",
		Example: "  mcharbor approvals settings set --parked-expiry 4h",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !cmd.Flags().Changed("parked-expiry") {
				return usageError("--parked-expiry is required")
			}
			if expiry%time.Minute != 0 || expiry < 15*time.Minute || expiry > 72*time.Hour {
				return usageError("--parked-expiry must be whole minutes from 15m to 72h, not %s", expiry)
			}
			in := client.ApprovalsSettingsInput{StepUpParkExpiryMinutes: int(expiry / time.Minute)}
			return g.runAction(cmd, "approvalsUpdateSettings", Reversible, "update", "approvals settings", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.c.ApprovalsUpdateSettings(ctx, in)
			})
		},
	}
	set.Flags().DurationVar(&expiry, "parked-expiry", 0, "how long a parked step-up request stays open, 15m to 72h")
	st.AddCommand(set)
	return st
}
