// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"

	"github.com/spf13/cobra"
)

// writebackModes is the closed set the server accepts for --mode.
var writebackModes = map[string]bool{"off": true, "branch": true, "pull_request": true}

var commitSHAPattern = regexp.MustCompile(`^[0-9a-f]{40}$`)

// writebackPath is the GitOps route of one stack; the name is escaped because it
// becomes a path segment.
func writebackPath(name, leaf string) string {
	return "/api/gitops/stacks/" + url.PathEscape(name) + "/" + leaf
}

// addStackWritebackCommands adds `stack writeback show|set|unlink` and `stack push`:
// two-way GitOps. Reading needs gitops.view; everything else needs gitops.manage.
func addStackWritebackCommands(st *cobra.Command, g *globals) {
	wb := &cobra.Command{
		Use:   "writeback",
		Short: "A stack's Git source and whether saved edits are committed back to it",
		Long: "Links a stack to a Git repository registered in McHarbor. With --mode branch, a saved\n" +
			"Compose or env edit is committed to the branch; with pull_request it is pushed to a new\n" +
			"mcharbor/<stack>-<time> branch and a pull request is opened. Nothing is ever force-pushed.",
	}

	show := &cobra.Command{
		Use: "show <stack>", Short: "Show a stack's Git source", Args: cobra.ExactArgs(1),
		Example: "  mcharbor stack writeback show web",
		RunE: func(cmd *cobra.Command, args []string) error {
			return g.runGet(cmd, "gitopsGetStackSource", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, writebackPath(args[0], "source"), nil, map[string]string{"Accept": jsonContent})
			}, []Column{
				{Header: "Stack", Path: "stackName"}, {Header: "Repository", Path: "repoId"},
				{Header: "Branch", Path: "branch"}, {Header: "Compose path", Path: "composePath"},
				{Header: "Env path", Path: "envPath"}, {Header: "Writeback", Path: "writeback"},
				{Header: "Recorded commit", Path: "lastCommit"}, {Header: "Last writeback", Path: "lastWritebackCommit"},
				{Header: "Pull request", Path: "lastPullRequestUrl"},
			})
		},
	}

	set := &cobra.Command{
		Use: "set <stack>", Short: "Link a stack to a repository, or change the link", Args: cobra.ExactArgs(1),
		Long: "--repo is the McHarbor repository id (`mcharbor` lists them under git). --mode is off,\n" +
			"branch or pull_request. --env-path, when given, receives the stack's variables except\n" +
			"those that look like credentials.",
		Example: "  mcharbor stack writeback set web --repo d4kq2 --branch main --compose-path deploy/compose.yml --mode branch",
		RunE: func(cmd *cobra.Command, args []string) error {
			body := map[string]string{}
			for flag, key := range map[string]string{"repo": "repoId", "branch": "branch", "compose-path": "composePath", "env-path": "envPath", "mode": "writeback"} {
				v, err := cmd.Flags().GetString(flag)
				if err != nil {
					return err
				}
				body[key] = v
			}
			if body["repoId"] == "" {
				return usageError("--repo is required")
			}
			if body["writeback"] != "" && !writebackModes[body["writeback"]] {
				return usageError("--mode must be off, branch or pull_request")
			}
			payload, err := json.Marshal(body)
			if err != nil {
				return err
			}
			return g.runAction(cmd, "gitopsSetStackSource", Reversible, "set", args[0], func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPut, writebackPath(args[0], "source"), nil, payload)
			})
		},
	}
	set.Flags().String("repo", "", "McHarbor repository id")
	set.Flags().String("branch", "main", "branch the stack's files live on")
	set.Flags().String("compose-path", "docker-compose.yml", "compose file path inside the repository")
	set.Flags().String("env-path", "", "optional env file path inside the repository")
	set.Flags().String("mode", "off", "off, branch or pull_request")

	unlink := &cobra.Command{
		Use: "unlink <stack>", Short: "Unlink a stack from Git (the repository is untouched)", Args: cobra.ExactArgs(1),
		Example: "  mcharbor stack writeback unlink web --yes",
		RunE: func(cmd *cobra.Command, args []string) error {
			return g.runAction(cmd, "gitopsDeleteStackSource", Disruptive, "unlink", args[0], func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodDelete, writebackPath(args[0], "source"), nil, nil)
			})
		},
	}
	wb.AddCommand(show, set, unlink)
	st.AddCommand(wb, stackPushCommand(g), stackPRCommand(g))
}

// stackPushCommand is `mcharbor stack push`: commit the stack's saved compose and
// env to its Git source now. A moved remote exits with the conflict code and the
// diff on stderr; --on-top-of the commit it names lands the change after it.
func stackPushCommand(g *globals) *cobra.Command {
	var message, onTopOf string
	push := &cobra.Command{
		Use: "push <stack>", Short: "Commit a stack's saved compose and env to its Git source", Args: cobra.ExactArgs(1),
		Long: "Uses the stack's writeback mode. Exits 6 when the branch moved on the remote since the\n" +
			"stack's recorded commit, printing the remote-vs-local diff; review it, then rerun with\n" +
			"--on-top-of <remote commit> to commit after it. Nothing is ever force-pushed.",
		Example: "  mcharbor stack push web -m \"Bump nginx\"\n  mcharbor stack push web --on-top-of 2f9c...e1",
		RunE: func(cmd *cobra.Command, args []string) error {
			if onTopOf != "" && !commitSHAPattern.MatchString(onTopOf) {
				return usageError("--on-top-of must be a full 40-character commit sha")
			}
			payload, err := json.Marshal(map[string]string{"message": message, "onTopOf": onTopOf})
			if err != nil {
				return err
			}
			p, err := g.printer()
			if err != nil {
				return err
			}
			a, err := g.api()
			if err != nil {
				return err
			}
			ctx, cancel := g.ctx(cmd)
			defer cancel()
			resp, err := a.rawRequest(ctx, http.MethodPost, writebackPath(args[0], "writeback"), nil, payload)
			if err == nil && resp.StatusCode == http.StatusConflict {
				return writebackConflict(g.stderr, resp)
			}
			data, err := a.do("gitopsStackWriteback", resp, err)
			if err != nil {
				return err
			}
			v, err := decodeAny(data)
			if err != nil {
				return err
			}
			return p.Object(v, nil)
		},
	}
	push.Flags().StringVarP(&message, "message", "m", "", "commit message (default: Update <stack> from McHarbor)")
	push.Flags().StringVar(&onTopOf, "on-top-of", "", "remote commit a previous conflict named; commit after it")
	return push
}

// writebackConflict prints the conflict body and returns the conflict exit code.
func writebackConflict(stderr io.Writer, resp *http.Response) error {
	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	warnErr(resp.Body.Close())
	var env struct {
		Error string `json:"error"`
		Code  string `json:"code"`
		Data  struct {
			Branch         string `json:"branch"`
			Path           string `json:"path"`
			RecordedCommit string `json:"recordedCommit"`
			RemoteCommit   string `json:"remoteCommit"`
			Diff           string `json:"diff"`
		} `json:"data"`
	}
	if readErr != nil || json.Unmarshal(raw, &env) != nil {
		return &Error{Code: ExitConflict, Operation: "gitopsStackWriteback", Status: resp.StatusCode, Message: "the branch moved on the remote; nothing was pushed"}
	}
	d := env.Data
	if _, err := fmt.Fprintf(stderr, "--- remote %s (%s)\n+++ local\n%s", d.RemoteCommit, d.Path, d.Diff); err != nil {
		return err
	}
	msg := env.Error
	if msg == "" {
		msg = "the branch moved on the remote; nothing was pushed"
	}
	if d.RemoteCommit != "" {
		msg += fmt.Sprintf(" (rerun with --on-top-of %s to commit after it)", d.RemoteCommit)
	}
	return &Error{Code: ExitConflict, Operation: "gitopsStackWriteback", Status: resp.StatusCode, ServerCode: env.Code, Message: msg,
		RequestID: resp.Header.Get("X-Request-Id")}
}

// stackPRCommand is `mcharbor stack pr merge`: merge the pull request the last
// pull_request-mode push opened. It changes the remote repository, so it is Disruptive.
func stackPRCommand(g *globals) *cobra.Command {
	pr := &cobra.Command{Use: "pr", Short: "Work with a stack's open pull request"}
	merge := &cobra.Command{
		Use: "merge <stack>", Short: "Merge the pull request McHarbor opened for a stack", Args: cobra.ExactArgs(1),
		Long: "Asks the Git host (GitHub, GitLab, Gitea or Forgejo) to merge the pull request recorded by the\n" +
			"last pull_request-mode push. The host decides mergeability; its refusal (checks failing,\n" +
			"conflict, not mergeable) is reported and nothing changes.",
		Example: "  mcharbor stack pr merge web --yes",
		RunE: func(cmd *cobra.Command, args []string) error {
			return g.runAction(cmd, "gitopsMergeStackPullRequest", Disruptive, "merge pull request of", args[0], func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, writebackPath(args[0], "pull-request/merge"), nil, []byte("{}"))
			})
		},
	}
	pr.AddCommand(merge)
	return pr
}
