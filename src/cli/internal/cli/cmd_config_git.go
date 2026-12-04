// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/spf13/cobra"
)

const configGitPath = "/api/config-sync/git-source"

// configGitPlan is the slice of the server's Git plan the CLI reads.
type configGitPlan struct {
	Commit string     `json:"commit"`
	Plan   configPlan `json:"plan"`
}

// configGitCommand adds `mcharbor config git`: the repository directory the
// server watches. Show and plan need config_sync.view; set, remove and apply
// need config_sync.manage, and apply also each touched kind's own key.
func configGitCommand(g *globals) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "git",
		Short: "Read configuration from a Git repository: show, set, plan, apply, remove",
		Long: "The Git source is one directory of a repository registered under Git repositories.\n" +
			"The server polls it; in propose mode a new commit is planned and left for review, in\n" +
			"apply mode it is applied as the user who saved the source, unless the plan is invalid,\n" +
			"widens access, or that user no longer holds config_sync.manage.",
	}
	cmd.AddCommand(configGitShowCommand(g), configGitSetCommand(g), configGitPlanCommand(g),
		configGitApplyCommand(g), configGitRemoveCommand(g))
	return cmd
}

func configGitShowCommand(g *globals) *cobra.Command {
	return &cobra.Command{
		Use: "show", Short: "Show the Git source and what the watcher last saw", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runGet(cmd, "configSyncGitSource", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, configGitPath, nil, map[string]string{"Accept": jsonContent})
			}, []Column{
				{Header: "REPOSITORY", Path: "source.repoId"},
				{Header: "BRANCH", Path: "source.branch"},
				{Header: "PATH", Path: "source.path"},
				{Header: "MODE", Path: "source.mode"},
				{Header: "ENABLED", Path: "source.enabled"},
				{Header: "PRUNE", Path: "source.prune"},
				{Header: "OWNER", Path: "source.ownerName"},
				{Header: "STATUS", Path: "source.lastStatus"},
				{Header: "PENDING", Path: "source.pendingCommit"},
				{Header: "APPLIED", Path: "source.appliedCommit"},
			})
		},
	}
}

func configGitSetCommand(g *globals) *cobra.Command {
	var in struct {
		RepoID          string `json:"repoId"`
		Branch          string `json:"branch"`
		Path            string `json:"path"`
		Mode            string `json:"mode"`
		Prune           bool   `json:"prune"`
		Enabled         bool   `json:"enabled"`
		IntervalMinutes int    `json:"intervalMinutes"`
	}
	cmd := &cobra.Command{
		Use: "set", Short: "Point configuration as code at a repository directory", Args: cobra.NoArgs,
		Long: "You become the source's owner: an unattended apply never holds more than you do.",
		Example: "  mcharbor config git set --repo d1abc --branch main --path mcharbor --enabled\n" +
			"  mcharbor config git set --repo d1abc --mode apply --interval 30 --enabled",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if in.RepoID == "" {
				return usageError("pass --repo <repository id>")
			}
			if in.Mode != "propose" && in.Mode != "apply" {
				return usageError("--mode must be propose or apply")
			}
			body, err := json.Marshal(in)
			if err != nil {
				return err
			}
			return g.runAction(cmd, "configSyncGitSourceSave", Reversible, "save", "git source", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPut, configGitPath, nil, body)
			})
		},
	}
	cmd.Flags().StringVar(&in.RepoID, "repo", "", "the Git repository id (see `mcharbor git repos`)")
	cmd.Flags().StringVar(&in.Branch, "branch", "", "the branch to read; the repository's own branch when empty")
	cmd.Flags().StringVar(&in.Path, "path", "", "the folder inside the repository holding the YAML files")
	cmd.Flags().StringVar(&in.Mode, "mode", "propose", "propose (plan and wait for review) or apply (apply unattended)")
	cmd.Flags().BoolVar(&in.Prune, "prune", false, "delete resources the files do not mention")
	cmd.Flags().BoolVar(&in.Enabled, "enabled", false, "poll the repository")
	cmd.Flags().IntVar(&in.IntervalMinutes, "interval", 15, "minutes between polls (5-1440)")
	return cmd
}

// configGitPlanCall plans one commit of the Git source ("" is the branch head).
func configGitPlanCall(commit string) (apiCall, error) {
	body, err := json.Marshal(map[string]string{"commit": commit})
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, a *API) (*http.Response, error) {
		return a.rawRequest(ctx, http.MethodPost, configGitPath+"/plan", nil, body)
	}, nil
}

func configGitPlanCommand(g *globals) *cobra.Command {
	var commit string
	cmd := &cobra.Command{
		Use: "plan", Short: "Plan the branch head (or --commit) against the current configuration", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := g.printer()
			if err != nil {
				return err
			}
			call, err := configGitPlanCall(commit)
			if err != nil {
				return err
			}
			v, err := g.fetch(cmd, "configSyncGitPlan", call)
			if err != nil {
				return err
			}
			if p.format != "table" {
				return p.Object(v, nil)
			}
			m, _ := v.(map[string]any)
			emitf(g.stderr, "Commit %v\n", m["commit"])
			plan, _ := m["plan"].(map[string]any)
			return p.List(listItemsPreferring(plan, "steps"), planColumns)
		},
	}
	cmd.Flags().StringVar(&commit, "commit", "", "plan this commit instead of the branch head")
	return cmd
}

func configGitApplyCommand(g *globals) *cobra.Command {
	var commit string
	var acceptWidening bool
	cmd := &cobra.Command{
		Use: "apply", Short: "Plan a commit, confirm, then apply exactly that commit", Args: cobra.NoArgs,
		Long: "The plan names the commit it read; apply sends that commit and the plan's fingerprint,\n" +
			"so a push between the two is never applied unreviewed.",
		Example: "  mcharbor config git apply --yes\n  mcharbor config git apply --commit 3f2a9c1 --confirm config",
		RunE: func(cmd *cobra.Command, _ []string) error {
			call, err := configGitPlanCall(commit)
			if err != nil {
				return err
			}
			v, err := g.fetch(cmd, "configSyncGitPlan", call)
			if err != nil {
				return err
			}
			raw, err := json.Marshal(v)
			if err != nil {
				return err
			}
			var planned configGitPlan
			if err := json.Unmarshal(raw, &planned); err != nil {
				return err
			}
			sum := planned.Plan.Summary
			if sum["invalid"] > 0 {
				return usageError("the plan of %s has %d invalid documents; run `mcharbor config git plan` to see them", planned.Commit, sum["invalid"])
			}
			if sum["create"]+sum["change"]+sum["delete"] == 0 {
				emitln(g.stderr, "Nothing to apply.")
				return nil
			}
			if err := refuseUnacceptedWidening(sum, acceptWidening); err != nil {
				return err
			}
			emitf(g.stderr, "Commit %s: %d to create, %d to change, %d to delete, %d denied.\n",
				planned.Commit, sum["create"], sum["change"], sum["delete"], sum["denied"])
			risk := Disruptive
			if sum["delete"] > 0 {
				risk = Irreversible
			}
			body, err := json.Marshal(map[string]any{
				"commit": planned.Commit, "fingerprint": planned.Plan.Fingerprint, "acceptWidening": acceptWidening,
			})
			if err != nil {
				return err
			}
			return g.runAction(cmd, "configSyncGitApply", risk, "apply", "config", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, configGitPath+"/apply", nil, body)
			})
		},
	}
	cmd.Flags().StringVar(&commit, "commit", "", "apply this commit instead of the branch head")
	cmd.Flags().BoolVar(&acceptWidening, "accept-widening", false, "apply steps that widen access (ABAC allow policies, weakened deny policies)")
	return cmd
}

func configGitRemoveCommand(g *globals) *cobra.Command {
	return &cobra.Command{
		Use: "remove", Short: "Stop reading configuration from Git; nothing applied is undone", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runAction(cmd, "configSyncGitSourceDelete", Disruptive, "remove", "git source", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodDelete, configGitPath, nil, nil)
			})
		},
	}
}
