// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"

	"github.com/spf13/cobra"
)

// alertIDPattern bounds an alert id before it becomes a path segment, so a
// crafted argument cannot walk to another route.
var alertIDPattern = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,128}$`)

// addAlertCommands registers `mcharbor alert`: acting on a firing alert from a
// runbook or an incident shell. Acknowledging needs alerts.manage.
func addAlertCommands(root *cobra.Command, g *globals) {
	alert := &cobra.Command{Use: "alert", Aliases: []string{"alerts"}, Short: "Alert rules, history and firing alerts"}

	ack := &cobra.Command{
		Use:   "ack <alert-id>",
		Short: "Acknowledge a firing alert for one subject (container, stack or host)",
		Long: "Marks the alert as acknowledged for one environment and subject, the same action as the\n" +
			"Acknowledge button on a push notification. An alert that is no longer firing is refused.",
		Example: "  mcharbor alert ack 7f3k --env k3x9 --subject web-1",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id := args[0]
			if !alertIDPattern.MatchString(id) {
				return errors.New("alert id must be 1-128 characters of letters, digits, '.', ':', '_' or '-'")
			}
			// The environment comes from the global --env, so a context or MCHARBOR_ENV default
			// applies here exactly as it does to every other scoped command.
			a, err := g.api()
			if err != nil {
				return err
			}
			env := a.target.Env
			subject, err := cmd.Flags().GetString("subject")
			if err != nil {
				return err
			}
			if env == "" || subject == "" {
				return errors.New("--env and --subject are required: an alert fires per environment and subject")
			}
			payload, err := json.Marshal(map[string]string{"environmentId": env, "subjectId": subject})
			if err != nil {
				return err
			}
			return g.runAction(cmd, "alertsAcknowledge", Reversible, "acknowledge", id, func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, "/api/alerts/"+url.PathEscape(id)+"/acknowledge", nil, payload)
			})
		},
	}
	ack.Flags().String("subject", "", "the subject the alert fired for (container, stack or host id)")

	alert.AddCommand(ack)
	addAlertRuleCommands(alert, g)
	root.AddCommand(alert)
}
