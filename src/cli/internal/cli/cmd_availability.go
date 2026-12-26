// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"net/http"
	"net/url"
	"strconv"

	"github.com/spf13/cobra"
)

// addAvailabilityCommands registers the availability subtree. Register it from NewRoot in
// root.go; it is kept in its own file so command additions do not collide there.
func addAvailabilityCommands(root *cobra.Command, g *globals) {
	root.AddCommand(availabilityCommand(g))
}

// availabilityWindows are the windows the host accepts by name.
var availabilityWindows = map[string]bool{"24h": true, "7d": true, "30d": true, "90d": true}

// availabilityCommand reads uptime figures and timelines, which is what an SLA review, a cron
// report or an incident timeline asks for; only `sla set` and `sla clear` change anything.
func availabilityCommand(g *globals) *cobra.Command {
	root := &cobra.Command{
		Use:   "availability",
		Short: "Uptime and status history of containers, environments and plugin subjects",
		Long: "Availability history recorded from state changes: a container, an environment or a\n" +
			"subject a loaded plugin declares is up, degraded, down or unknown. `mcharbor\n" +
			"availability types` lists the subject types this environment answers for.\n\n" +
			"Unknown is time McHarbor was not watching; it is left out of every percentage.\n\n" +
			"Requires availability.view in the environment; a plugin subject also needs the\n" +
			"plugin's own view key.",
	}
	var subjectType, window string
	subjectFlags := func(c *cobra.Command, defWindow string) {
		c.Flags().StringVar(&subjectType, "type", "container", "subject type: container, environment, or a type `availability types` lists")
		c.Flags().StringVar(&window, "window", defWindow, "24h, 7d, 30d or 90d")
	}
	query := func(a *API, subject string) url.Values {
		q := url.Values{}
		q.Set("subject_type", subjectType)
		q.Set("subject_id", subject)
		q.Set("window", window)
		if env := a.env(); env != nil {
			q.Set("env", *env)
		}
		return q
	}

	uptime := &cobra.Command{
		Use: "uptime <subject>", Short: "Availability and health percentage of one subject over a window", Args: cobra.ExactArgs(1),
		Example: "  mcharbor availability uptime web --env prod\n" +
			"  mcharbor availability uptime prod --type environment --env prod --window 30d -o json",
		RunE: func(cmd *cobra.Command, args []string) error {
			if !availabilityWindows[window] {
				return usageError("--window must be 24h, 7d, 30d or 90d")
			}
			return g.runGet(cmd, "availabilityUptime", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, "/api/availability/uptime", query(a, args[0]), map[string]string{"Accept": jsonContent})
			}, []Column{
				{Header: "UPTIME %", Path: "availabilityPercent"},
				{Header: "AVAILABILITY %", Path: "healthPercent"},
				{Header: "UP S", Path: "upSeconds"},
				{Header: "DEGRADED S", Path: "degradedSeconds"},
				{Header: "DOWN S", Path: "downSeconds"},
				{Header: "UNKNOWN S", Path: "unknownSeconds"},
				{Header: "TRANSITIONS", Path: "transitions"},
				{Header: "FIRST SEEN", Path: "firstSeen"},
			})
		},
	}
	subjectFlags(uptime, "24h")

	var buckets int
	timeline := &cobra.Command{
		Use: "timeline <subject>", Short: "Status of one subject in fixed-width buckets, worst status per bucket", Args: cobra.ExactArgs(1),
		Example: "  mcharbor availability timeline web --env prod\n" +
			"  mcharbor availability timeline prod --type environment --env prod --window 7d --buckets 28",
		RunE: func(cmd *cobra.Command, args []string) error {
			if !availabilityWindows[window] {
				return usageError("--window must be 24h, 7d, 30d or 90d")
			}
			if buckets < 1 || buckets > 365 {
				return usageError("--buckets must be between 1 and 365")
			}
			return g.runList(cmd, "availabilityTimeline", func(ctx context.Context, a *API) (*http.Response, error) {
				q := query(a, args[0])
				q.Set("buckets", strconv.Itoa(buckets))
				return a.rawGet(ctx, "/api/availability/timeline", q, map[string]string{"Accept": jsonContent})
			}, []Column{
				{Header: "FROM", Path: "from"},
				{Header: "TO", Path: "to"},
				{Header: "STATUS", Path: "status"},
				{Header: "DETAIL", Path: "detail"},
			})
		},
	}
	subjectFlags(timeline, "30d")
	timeline.Flags().IntVar(&buckets, "buckets", 30, "how many buckets to cut the window into (1-365)")

	types := &cobra.Command{
		Use: "types", Short: "Subject types this environment answers for, including those loaded plugins declare", Args: cobra.NoArgs,
		Example: "  mcharbor availability types --env prod",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runList(cmd, "availabilitySubjectTypes", func(ctx context.Context, a *API) (*http.Response, error) {
				q := url.Values{}
				if env := a.env(); env != nil {
					q.Set("env", *env)
				}
				return a.rawGet(ctx, "/api/availability/subject-types", q, map[string]string{"Accept": jsonContent})
			}, []Column{
				{Header: "TYPE", Path: "type"},
				{Header: "PLUGIN", Path: "plugin"},
			})
		},
	}

	var listType string
	var listPage, listLimit int
	list := &cobra.Command{
		Use: "list", Short: "Subjects with their current status and availability, and the ids uptime and timeline take", Args: cobra.NoArgs,
		Long: "Lists what the environment records availability for: containers, the environment itself and every\n" +
			"subject a loaded plugin reports. The SUBJECT column is the id `availability uptime` and `availability timeline` take as\n" +
			"<subject>. Without --type every type you may read is listed.",
		Example: "  mcharbor availability list --env prod\n" +
			"  mcharbor availability list --env prod --type <type from availability types>",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if listPage < 1 {
				return usageError("--page must be at least 1")
			}
			if listLimit < 1 || listLimit > 100 {
				return usageError("--limit must be between 1 and 100")
			}
			return g.runList(cmd, "availabilitySubjects", func(ctx context.Context, a *API) (*http.Response, error) {
				q := url.Values{}
				q.Set("page", strconv.Itoa(listPage))
				q.Set("per_page", strconv.Itoa(listLimit))
				if listType != "" {
					q.Set("subject_type", listType)
				}
				if env := a.env(); env != nil {
					q.Set("env", *env)
				}
				return a.rawGet(ctx, "/api/availability/subjects", q, map[string]string{"Accept": jsonContent})
			}, []Column{
				{Header: "TYPE", Path: "subjectType"},
				{Header: "SUBJECT", Path: "subjectId"},
				{Header: "NAME", Path: "subjectName"},
				{Header: "STATUS", Path: "status"},
				{Header: "SINCE", Path: "since"},
				{Header: "24H %", Path: "uptime24h"},
				{Header: "7D %", Path: "uptime7d"},
				{Header: "30D %", Path: "uptime30d"},
			})
		},
	}
	list.Flags().StringVar(&listType, "type", "", "only this subject type (see `availability types`); default every type you may read")
	list.Flags().IntVar(&listPage, "page", 1, "page of results")
	list.Flags().IntVar(&listLimit, "limit", 100, "subjects per page (1-100)")

	root.AddCommand(uptime, timeline, list, types, slaCommand(g))
	return root
}
