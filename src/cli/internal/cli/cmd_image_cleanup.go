// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"net/http"

	"github.com/spf13/cobra"

	"github.com/therealmcsparrow/mcharbor-cli/internal/client"
)

// defaultCleanupDays is the age limit a schedule starts from; a manual prune starts at 0, any age, as it always did.
const defaultCleanupDays = 14

// pruneConfirmTarget is what --confirm must name to remove images non-interactively.
const pruneConfirmTarget = "unused-images"

// cleanupFlags are the filters a prune and a cleanup schedule share.
type cleanupFlags struct {
	olderThan  int
	keepLabels []string
	dangling   bool
}

func (c *cleanupFlags) bind(cmd *cobra.Command, defaultDays int) {
	cmd.Flags().IntVar(&c.olderThan, "older-than", defaultDays, "only images created more than this many days ago; 0 means any age")
	cmd.Flags().StringArrayVar(&c.keepLabels, "keep-label", nil, "keep images carrying this label (key or key=value); repeatable")
	cmd.Flags().BoolVar(&c.dangling, "dangling", false, "only images without a tag")
}

func (c *cleanupFlags) body(extra map[string]any) map[string]any {
	labels := c.keepLabels
	if labels == nil {
		labels = []string{}
	}
	body := map[string]any{"olderThanDays": c.olderThan, "keepLabels": labels, "danglingOnly": c.dangling}
	for k, v := range extra {
		body[k] = v
	}
	return body
}

// imagePruneCommand is `mcharbor image prune`: remove unused images the filters allow, or
// with --dry-run list what would go. Removing needs images.manage and is irreversible.
func imagePruneCommand(g *globals) *cobra.Command {
	var f cleanupFlags
	var dryRun bool
	cmd := &cobra.Command{
		Use:   "prune",
		Short: "Remove unused images, optionally only old or unlabelled ones (irreversible)",
		Long: "Removes images no container uses. An image is kept when it is younger than --older-than days,\n" +
			"carries a --keep-label, or (with --dangling) has a tag. Nothing is forced: an image another image\n" +
			"still needs is reported and left in place. --dry-run lists what would be removed and changes nothing.",
		Example: "  mcharbor image prune --dry-run --older-than 30 --keep-label keep\n" +
			"  mcharbor image prune --older-than 30 --confirm unused-images",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			call := func(ctx context.Context, a *API) (*http.Response, error) {
				body, err := jsonBody(f.body(map[string]any{"dryRun": dryRun}))
				if err != nil {
					return nil, err
				}
				return a.c.ImagesPruneWithBody(ctx, &client.ImagesPruneParams{Env: a.env()}, jsonContent, body)
			}
			if dryRun {
				p, err := g.printer()
				if err != nil {
					return err
				}
				v, err := g.fetch(cmd, "imagesPrune", call)
				if err != nil {
					return err
				}
				return p.List(listItemsPreferring(v, "candidates"), []Column{
					{Header: "IMAGE", Path: "name"}, {Header: "SIZE", Path: "size", Format: bytesHuman},
					{Header: "AGE (DAYS)", Path: "ageDays"}, {Header: "REASON", Path: "reason"},
				})
			}
			return g.runAction(cmd, "imagesPrune", Irreversible, "remove", pruneConfirmTarget, call)
		},
	}
	f.bind(cmd, 0)
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "list the images that would be removed and remove nothing")
	return cmd
}

var cleanupScheduleColumns = []Column{
	{Header: "Enabled", Path: "enabled"}, {Header: "Cron", Path: "cron"}, {Header: "Older than (days)", Path: "olderThanDays"},
	{Header: "Keep labels", Path: "keepLabels"}, {Header: "Dangling only", Path: "danglingOnly"},
	{Header: "Next run", Path: "nextRunAt"}, {Header: "Last run", Path: "lastRunAt"}, {Header: "Last result", Path: "lastResult"},
}

// imageCleanupScheduleCommand is `mcharbor image cleanup-schedule get|set|delete`, the
// per-environment schedule the Images page edits. Reading needs images.view, changing images.manage.
func imageCleanupScheduleCommand(g *globals) *cobra.Command {
	group := &cobra.Command{Use: "cleanup-schedule", Short: "The scheduled cleanup of unused images in the selected environment"}
	group.AddCommand(&cobra.Command{
		Use: "get", Short: "Show the cleanup schedule, if the environment has one", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := g.printer()
			if err != nil {
				return err
			}
			v, err := g.fetch(cmd, "imagesGetSchedule", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.c.ImagesGetSchedule(ctx, &client.ImagesGetScheduleParams{Env: a.env()})
			})
			if err != nil {
				return err
			}
			if v == nil {
				p.Message("no cleanup schedule is set on this environment")
				return nil
			}
			return p.Object(v, cleanupScheduleColumns)
		},
	})

	var f cleanupFlags
	var cron string
	var disable bool
	set := &cobra.Command{
		Use: "set --cron <expression>", Short: "Create or replace the cleanup schedule", Args: cobra.NoArgs,
		Long: "Sets when unused images are removed on the selected environment and which ones are spared.\n" +
			"The cron is five fields in the server's time zone. Each scheduled run is audited as images.prune_scheduled.",
		Example: "  mcharbor image cleanup-schedule set --cron '0 3 * * 0' --older-than 14 --keep-label keep",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if cron == "" {
				return usageError("--cron is required, for example --cron '0 3 * * 0'")
			}
			return g.runAction(cmd, "imagesPutSchedule", Reversible, "set", "cleanup-schedule", func(ctx context.Context, a *API) (*http.Response, error) {
				body, err := jsonBody(f.body(map[string]any{"enabled": !disable, "cron": cron}))
				if err != nil {
					return nil, err
				}
				return a.c.ImagesPutScheduleWithBody(ctx, &client.ImagesPutScheduleParams{Env: a.env()}, jsonContent, body)
			})
		},
	}
	f.bind(set, defaultCleanupDays)
	set.Flags().StringVar(&cron, "cron", "", "five-field cron expression, such as '0 3 * * 0'")
	set.Flags().BoolVar(&disable, "disable", false, "save the schedule turned off")
	group.AddCommand(set)

	group.AddCommand(&cobra.Command{
		Use: "delete", Aliases: []string{"rm"}, Short: "Delete the cleanup schedule", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runAction(cmd, "imagesDeleteSchedule", Disruptive, "delete", "cleanup-schedule", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.c.ImagesDeleteSchedule(ctx, &client.ImagesDeleteScheduleParams{Env: a.env()})
			})
		},
	})
	return group
}
