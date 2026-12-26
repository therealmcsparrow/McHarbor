// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"

	"github.com/spf13/cobra"
)

const slaTargetsPath = "/api/availability/sla/targets"

// slaCommand reads and sets SLA targets. `sla list -o json` is what a CI gate or a monthly
// job reads, and `sla set` lets targets live in a script beside the workload they describe.
func slaCommand(g *globals) *cobra.Command {
	root := &cobra.Command{
		Use:   "sla",
		Short: "Uptime and availability targets, and how much disruption they still allow",
		Long: "An SLA target promises a percentage. Uptime is time spent running, even if degraded;\n" +
			"availability is time spent running and healthy. What the target leaves free over the\n" +
			"window is the allowance; disruption uses it up. Time McHarbor could not observe never does.\n\n" +
			"A target set without a subject is the default for its whole type in the environment. A\n" +
			"subject's own target replaces that default as a whole.\n\n" +
			"Reading needs availability.view, `set` and `clear` need availability.manage; a plugin\n" +
			"type also needs the plugin's own view key.",
	}
	scoped := func(a *API, subjectType, subject string) url.Values {
		q := url.Values{}
		if subjectType != "" {
			q.Set("subject_type", subjectType)
		}
		if subject != "" {
			q.Set("subject_id", subject)
		}
		if env := a.env(); env != nil {
			q.Set("env", *env)
		}
		return q
	}

	var listType string
	var days, page, limit int
	list := &cobra.Command{
		Use: "list", Short: "Subjects against their targets, the one closest to its limit first", Args: cobra.NoArgs,
		Example: "  mcharbor availability sla list --env prod\n" +
			"  mcharbor availability sla list --env prod --type container --days 7 -o json",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if days < 1 || days > 366 {
				return usageError("--days must be between 1 and 366")
			}
			if page < 1 || limit < 1 || limit > 500 {
				return usageError("--page must be at least 1 and --limit between 1 and 500")
			}
			return g.runList(cmd, "availabilitySla", func(ctx context.Context, a *API) (*http.Response, error) {
				q := scoped(a, listType, "")
				q.Set("days", strconv.Itoa(days))
				q.Set("page", strconv.Itoa(page))
				q.Set("per_page", strconv.Itoa(limit))
				return a.rawGet(ctx, "/api/availability/sla", q, map[string]string{"Accept": jsonContent})
			}, []Column{
				{Header: "TYPE", Path: "subjectType"},
				{Header: "SUBJECT", Path: "subjectId"},
				{Header: "NAME", Path: "subjectName"},
				{Header: "TARGET FROM", Path: "source"},
				{Header: "UPTIME %", Path: "uptime.percent"},
				{Header: "TARGET", Path: "uptime.target"},
				{Header: "MET", Path: "uptime.met"},
				{Header: "AVAILABILITY %", Path: "availability.percent"},
				{Header: "TARGET", Path: "availability.target"},
				{Header: "MET", Path: "availability.met"},
			})
		},
	}
	list.Flags().StringVar(&listType, "type", "", "only this subject type (see `availability types`); default every type you may read")
	list.Flags().IntVar(&days, "days", 30, "whole UTC days ending today (1-366)")
	list.Flags().IntVar(&page, "page", 1, "page of results")
	list.Flags().IntVar(&limit, "limit", 100, "subjects per page (1-500)")

	name := func(subjectType string, args []string) (subject, label string) {
		if len(args) == 0 {
			return "", "every " + subjectType
		}
		return args[0], args[0]
	}

	var setType string
	var uptime, availability float64
	set := &cobra.Command{
		Use: "set [subject]", Short: "Set the targets of a subject, or the default for its type without one", Args: cobra.MaximumNArgs(1),
		Long: "Writes both figures at once: one you leave out is stored as no target.",
		Example: "  mcharbor availability sla set web --env prod --uptime 99.9 --availability 99.5\n" +
			"  mcharbor availability sla set --type vm --env prod --uptime 99.5",
		RunE: func(cmd *cobra.Command, args []string) error {
			body := map[string]*float64{"uptimeTarget": nil, "availabilityTarget": nil}
			for flag, field := range map[string]struct {
				key   string
				value *float64
			}{"uptime": {"uptimeTarget", &uptime}, "availability": {"availabilityTarget", &availability}} {
				if !cmd.Flags().Changed(flag) {
					continue
				}
				if *field.value <= 0 || *field.value > 100 {
					return usageError("--%s must be a percentage above 0 and up to 100", flag)
				}
				body[field.key] = field.value
			}
			if body["uptimeTarget"] == nil && body["availabilityTarget"] == nil {
				return usageError("give --uptime, --availability or both; use `sla clear` to remove a target")
			}
			payload, err := json.Marshal(body)
			if err != nil {
				return err
			}
			subject, label := name(setType, args)
			return g.runAction(cmd, "setAvailabilitySlaTarget", Reversible, "update", label, func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPut, slaTargetsPath, scoped(a, setType, subject), payload)
			})
		},
	}
	set.Flags().StringVar(&setType, "type", "container", "subject type (see `availability types`)")
	set.Flags().Float64Var(&uptime, "uptime", 0, "percentage of time it must be running, even if degraded")
	set.Flags().Float64Var(&availability, "availability", 0, "percentage of time it must be running and healthy")

	var clearType string
	clearCmd := &cobra.Command{
		Use: "clear [subject]", Short: "Remove the targets of a subject, or the default for its type without one", Args: cobra.MaximumNArgs(1),
		Example: "  mcharbor availability sla clear web --env prod",
		RunE: func(cmd *cobra.Command, args []string) error {
			subject, label := name(clearType, args)
			return g.runAction(cmd, "clearAvailabilitySlaTarget", Reversible, "remove", label, func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodDelete, slaTargetsPath, scoped(a, clearType, subject), nil)
			})
		},
	}
	clearCmd.Flags().StringVar(&clearType, "type", "container", "subject type (see `availability types`)")

	root.AddCommand(list, set, clearCmd)
	return root
}
