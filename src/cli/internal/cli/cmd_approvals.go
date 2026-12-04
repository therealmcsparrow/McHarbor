// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"net/http"
	"strings"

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
				{Header: "EXPIRY (MIN)", Path: "expiryMinutes"},
			})
		},
	})

	var in client.ApprovalsRuleInput
	var env string
	var disabled bool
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
	root.AddCommand(ap)
}
