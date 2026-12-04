// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"

	"github.com/spf13/cobra"
)

var backupCommitPattern = regexp.MustCompile(`^[0-9a-fA-F]{7,40}$`)

func stackBackupPath(planID, leaf string) string {
	p := "/api/gitops/stack-backups"
	if planID != "" {
		p += "/" + url.PathEscape(planID)
	}
	if leaf != "" {
		p += "/" + leaf
	}
	return p
}

// addStackGitBackupCommands adds `backup stack-git list|run|runs|commits|restore`: the scheduled
// stack configuration backup to Git. Reading needs backups.view (commits: restore.view),
// running backups.manage, restoring restore.run.
func addStackGitBackupCommands(bk *cobra.Command, g *globals) {
	sg := &cobra.Command{
		Use:   "stack-git",
		Short: "Stack configuration backup to a Git repository",
		Long: "A plan commits every stack's Compose file, variables (secrets as ${secret:NAME}\n" +
			"references) and settings to a repository folder, only when something changed. Plans are\n" +
			"created in the web UI under Settings, Configuration as code. A plan scoped to one environment shows\n" +
			"its environment id; an environment-scoped grant lists it through the context environment (--env).",
	}
	sg.AddCommand(&cobra.Command{
		Use: "list", Aliases: []string{"ls"}, Short: "List stack Git backup plans", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runList(cmd, "gitopsListBackupPlans", func(ctx context.Context, a *API) (*http.Response, error) {
				q := url.Values{}
				if a.target.Env != "" {
					q.Set("env", a.target.Env)
				}
				return a.rawGet(ctx, stackBackupPath("", ""), q, map[string]string{"Accept": jsonContent})
			}, []Column{
				{Header: "ID", Path: "id"}, {Header: "NAME", Path: "name"}, {Header: "ENVIRONMENT", Path: "environmentId"}, {Header: "REPOSITORY", Path: "repoId"},
				{Header: "BRANCH", Path: "branch"}, {Header: "FOLDER", Path: "pathPrefix"}, {Header: "SCHEDULE", Path: "cron"},
				{Header: "ENABLED", Path: "enabled"}, {Header: "LAST STATUS", Path: "lastStatus"},
				{Header: "LAST RUN", Path: "lastRunAt", Format: age}, {Header: "NEXT RUN", Path: "nextRunAt"},
			})
		},
	})
	sg.AddCommand(&cobra.Command{
		Use: "run <plan-id>", Short: "Back up the stack configuration to Git now", Args: cobra.ExactArgs(1),
		Long:    "Commits only when the export differs from the branch tip; an unchanged run says so and pushes nothing.",
		Example: "  mcharbor backup stack-git run d4kq2",
		RunE: func(cmd *cobra.Command, args []string) error {
			return g.runGet(cmd, "gitopsRunBackupPlan", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, stackBackupPath(args[0], "run"), nil, nil)
			}, []Column{
				{Header: "RUN", Path: "id"}, {Header: "STATUS", Path: "status"}, {Header: "COMMIT", Path: "commit"},
				{Header: "STACKS", Path: "stacks"}, {Header: "CHANGED", Path: "changed"},
			})
		},
	})
	sg.AddCommand(&cobra.Command{
		Use: "commits <plan-id>", Short: "List the restore points (backup commits) of a plan", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return g.runList(cmd, "gitopsListBackupCommits", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, stackBackupPath(args[0], "commits"), nil, map[string]string{"Accept": jsonContent})
			}, []Column{{Header: "COMMIT", Path: "sha"}, {Header: "WHEN", Path: "when"}, {Header: "AUTHOR", Path: "author"}, {Header: "MESSAGE", Path: "message"}})
		},
	})
	sg.AddCommand(&cobra.Command{
		Use: "runs <plan-id>", Short: "List a plan's recorded runs, newest first (at most 50)", Args: cobra.ExactArgs(1),
		Example: "  mcharbor backup stack-git runs d4kq2",
		RunE: func(cmd *cobra.Command, args []string) error {
			return g.runList(cmd, "gitopsListBackupRuns", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, stackBackupPath(args[0], "runs"), nil, map[string]string{"Accept": jsonContent})
			}, []Column{
				{Header: "RUN", Path: "id"}, {Header: "STARTED", Path: "startedAt", Format: age}, {Header: "TRIGGER", Path: "trigger"},
				{Header: "STATUS", Path: "status"}, {Header: "COMMIT", Path: "commit"}, {Header: "STACKS", Path: "stacks"},
				{Header: "ERROR", Path: "error"},
			})
		},
	})
	sg.AddCommand(stackGitRestoreCommand(g))
	bk.AddCommand(sg)
}

func stackGitRestoreCommand(g *globals) *cobra.Command {
	var commit string
	var prune, planOnly bool
	cmd := &cobra.Command{
		Use: "restore <plan-id>", Short: "Restore the stack configuration from a backup commit (irreversible)", Args: cobra.ExactArgs(1),
		Long: "Plans the commit against the current stacks and prints the plan. --plan-only stops there.\n" +
			"Otherwise it applies the reviewed plan; the server re-plans and refuses if anything changed\n" +
			"since. It needs restore.run, and each step the stack's own permission. Stacks the backup\n" +
			"lacks are deleted only with --prune. Without --commit the branch tip is used.",
		Example: "  mcharbor backup stack-git restore d4kq2 --commit 2f9c1ab --plan-only\n  mcharbor backup stack-git restore d4kq2 --commit 2f9c1ab --confirm d4kq2",
		RunE: func(cmd *cobra.Command, args []string) error {
			if commit != "" && !backupCommitPattern.MatchString(commit) {
				return usageError("--commit must be a 7 to 40 character commit sha")
			}
			body, err := json.Marshal(map[string]any{"commit": commit, "prune": prune})
			if err != nil {
				return err
			}
			v, err := g.fetch(cmd, "gitopsBackupRestorePlan", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, stackBackupPath(args[0], "restore/plan"), nil, body)
			})
			if err != nil {
				return err
			}
			raw, err := json.Marshal(v)
			if err != nil {
				return err
			}
			var preview struct {
				Commit string     `json:"commit"`
				Plan   configPlan `json:"plan"`
			}
			if err := json.Unmarshal(raw, &preview); err != nil {
				return err
			}
			p, err := g.printer()
			if err != nil {
				return err
			}
			if planOnly {
				if p.format != "table" {
					return p.Object(v, nil)
				}
				return p.List(listItemsPreferring(map[string]any{"steps": preview.Plan.Steps}, "steps"), planColumns)
			}
			if preview.Plan.Summary["invalid"] > 0 {
				return usageError("the plan has %d invalid documents; rerun with --plan-only to see them", preview.Plan.Summary["invalid"])
			}
			s := preview.Plan.Summary
			if s["create"]+s["change"]+s["delete"] == 0 {
				emitln(g.stderr, "Nothing to restore.")
				return nil
			}
			emitf(g.stderr, "Plan for %s: %d to create, %d to change, %d to delete, %d denied.\n", preview.Commit, s["create"], s["change"], s["delete"], s["denied"])
			applyBody, err := json.Marshal(map[string]any{"commit": preview.Commit, "prune": prune, "fingerprint": preview.Plan.Fingerprint})
			if err != nil {
				return err
			}
			return g.runAction(cmd, "gitopsBackupRestoreApply", Irreversible, "restore", args[0], func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, stackBackupPath(args[0], "restore/apply"), nil, applyBody)
			})
		},
	}
	cmd.Flags().StringVar(&commit, "commit", "", "backup commit to restore (see `backup stack-git commits`); the branch tip when empty")
	cmd.Flags().BoolVar(&prune, "prune", false, "delete stacks the backup does not contain")
	cmd.Flags().BoolVar(&planOnly, "plan-only", false, "print the plan and change nothing")
	return cmd
}
