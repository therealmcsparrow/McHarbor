// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

// buildIDPattern bounds a definition or run id before it becomes a path segment.
var buildIDPattern = regexp.MustCompile(`^[a-z0-9]{1,40}$`)

// buildLogPoll is how often `build logs --follow` asks for new output.
var buildLogPoll = 2 * time.Second

// addBuildCommands adds `mcharbor build`: image builds from Git. Reading needs
// builds.view, running and cancelling builds.manage, deleting builds.delete.
func addBuildCommands(root *cobra.Command, g *globals) {
	b := &cobra.Command{
		Use:     "build",
		Aliases: []string{"builds"},
		Short:   "Image builds from Git: list, run, history, logs, cancel, delete",
		Long: "A build fetches a Git ref, builds it (its Dockerfile, or Railpack/Nixpacks) on a builder environment and\n" +
			"pushes the tags to a registry. Definitions are created in the UI under Builds;\n" +
			"these commands run and inspect them.",
	}

	list := &cobra.Command{
		Use: "list", Aliases: []string{"ls"}, Short: "The build definitions and their last outcome", Args: cobra.NoArgs,
		Example: "  mcharbor build list",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runList(cmd, "buildsList", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, "/api/builds", url.Values{}, map[string]string{"Accept": jsonContent})
			}, buildListColumns)
		},
	}

	run := &cobra.Command{
		Use: "run <definition-id>", Short: "Start a build now", Args: cobra.ExactArgs(1),
		Long:    "Queues the build and returns its run id; follow it with `build logs <run-id> --follow`.",
		Example: "  mcharbor build run d4kq2",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := buildIDArg(args[0])
			if err != nil {
				return err
			}
			return g.runAction(cmd, "buildsRun", Reversible, "run", id, func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, "/api/builds/"+id+"/run", nil, []byte("{}"))
			})
		},
	}

	history := &cobra.Command{
		Use: "history <definition-id>", Short: "The runs of a build, newest first", Args: cobra.ExactArgs(1),
		Example: "  mcharbor build history d4kq2\n  mcharbor build history d4kq2 -o json",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := buildIDArg(args[0])
			if err != nil {
				return err
			}
			return g.runList(cmd, "buildsRuns", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, "/api/builds/"+id+"/runs", url.Values{"perPage": {"100"}}, map[string]string{"Accept": jsonContent})
			}, buildRunColumns)
		},
	}

	var follow bool
	logs := &cobra.Command{
		Use: "logs <run-id>", Short: "Print a run's build log", Args: cobra.ExactArgs(1),
		Long:    "Prints the stored log. --follow keeps printing new output until the run finishes.",
		Example: "  mcharbor build logs d4m71\n  mcharbor build logs d4m71 --follow --timeout 0",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := buildIDArg(args[0])
			if err != nil {
				return err
			}
			return g.buildLogs(cmd, id, follow)
		},
	}
	logs.Flags().BoolVarP(&follow, "follow", "f", false, "keep printing until the run finishes")

	cancel := &cobra.Command{
		Use: "cancel <run-id>", Short: "Stop a running build (disruptive)", Args: cobra.ExactArgs(1),
		Example: "  mcharbor build cancel d4m71 --yes",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := buildIDArg(args[0])
			if err != nil {
				return err
			}
			return g.runAction(cmd, "buildsCancel", Disruptive, "cancel", id, func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, "/api/builds/runs/"+id+"/cancel", nil, []byte("{}"))
			})
		},
	}

	del := &cobra.Command{
		Use: "delete <definition-id>", Aliases: []string{"rm"}, Short: "Delete a build definition and its history", Args: cobra.ExactArgs(1),
		Long:    "Irreversible: name the id with --confirm, or type it at the prompt. Pushed images stay in the registry.",
		Example: "  mcharbor build delete d4kq2 --confirm d4kq2",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := buildIDArg(args[0])
			if err != nil {
				return err
			}
			return g.runAction(cmd, "buildsDelete", Irreversible, "delete", id, func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodDelete, "/api/builds/"+id, nil, nil)
			})
		},
	}

	var redeployStacks bool
	var platforms []string
	var builder string
	var planNetwork bool
	set := &cobra.Command{
		Use: "set <definition-id>", Short: "Change a build definition setting", Args: cobra.ExactArgs(1),
		Long: "--redeploy-stacks=true makes a successful, pushed build pull and recreate every managed stack\n" +
			"whose compose file names the destination repository, for each stack the definition's creator\n" +
			"may manage (stacks.manage). --redeploy-stacks=false turns it off.\n" +
			"--platforms replaces the target platforms with a comma list. Two or more build one manifest list\n" +
			"with docker buildx, need push on, and need a local-socket builder or an agent at 2026.12.01 or\n" +
			"newer with docker buildx; the server refuses otherwise and names why. --platforms \"\" clears them.\n" +
			"--builder dockerfile|railpack|nixpacks picks how the image is built: railpack and nixpacks detect the\n" +
			"language and need no Dockerfile. Railpack builds one platform, must push, needs a local-socket builder and\n" +
			"--plan-network=true (it downloads its tooling while planning; planning runs repository files in an\n" +
			"isolated helper container, so use a dedicated builder). The server names why it refuses a change.",
		Example: "  mcharbor build set d4kq2 --redeploy-stacks=true\n  mcharbor build set d4kq2 --platforms linux/amd64,linux/arm64\n  mcharbor build set d4kq2 --builder railpack --plan-network=true",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := buildIDArg(args[0])
			if err != nil {
				return err
			}
			changes := map[string]any{}
			if cmd.Flags().Changed("redeploy-stacks") {
				changes["redeployStacks"] = redeployStacks
			}
			if cmd.Flags().Changed("platforms") {
				list, err := parseBuildPlatforms(platforms)
				if err != nil {
					return err
				}
				changes["platforms"] = list
			}
			if cmd.Flags().Changed("plan-network") {
				changes["planNetwork"] = planNetwork
			}
			if cmd.Flags().Changed("builder") {
				name, err := parseBuilder(builder)
				if err != nil {
					return err
				}
				changes["builder"] = name
			}
			if len(changes) == 0 {
				return usageError("name the setting to change: --redeploy-stacks, --platforms, --builder or --plan-network")
			}
			return g.runAction(cmd, "buildsSet", Reversible, "update", id, func(ctx context.Context, a *API) (*http.Response, error) {
				resp, err := a.rawGet(ctx, "/api/builds/"+id, url.Values{}, map[string]string{"Accept": jsonContent})
				data, err := a.do("buildsGet", resp, err)
				if err != nil {
					return nil, err
				}
				body, err := buildUpdateBody(data, changes)
				if err != nil {
					return nil, err
				}
				return a.rawRequest(ctx, http.MethodPut, "/api/builds/"+id, nil, body)
			})
		},
	}
	set.Flags().BoolVar(&redeployStacks, "redeploy-stacks", false, "redeploy the stacks that use the pushed image after a successful build")
	set.Flags().StringSliceVar(&platforms, "platforms", nil, "target platforms as a comma list, e.g. linux/amd64,linux/arm64")
	set.Flags().StringVar(&builder, "builder", "", "how the image is built: dockerfile, railpack or nixpacks")
	set.Flags().BoolVar(&planNetwork, "plan-network", false, "let the Railpack or Nixpacks planning container reach the network (Railpack needs it)")

	b.AddCommand(list, run, history, logs, cancel, set, del)
	root.AddCommand(b)
}

// buildRunLog is the log route's data.
type buildRunLog struct {
	Next int    `json:"next"`
	Text string `json:"text"`
	Done bool   `json:"done"`
}

// buildLogs prints a run's log, polling from the last offset when following.
func (g *globals) buildLogs(cmd *cobra.Command, id string, follow bool) error {
	ctx, cancel := g.ctx(cmd)
	defer cancel()
	a, err := g.api()
	if err != nil {
		return err
	}
	offset := 0
	for {
		resp, err := a.rawGet(ctx, "/api/builds/runs/"+id+"/log", url.Values{"offset": {strconv.Itoa(offset)}}, map[string]string{"Accept": jsonContent})
		data, err := a.do("buildsRunLog", resp, err)
		if err != nil {
			return err
		}
		var chunk buildRunLog
		if err := json.Unmarshal(data, &chunk); err != nil {
			return &Error{Code: ExitRemote, Operation: "buildsRunLog", Message: "the build log answer could not be read"}
		}
		if chunk.Text != "" {
			emitf(g.stdout, "%s", chunk.Text)
		}
		offset = chunk.Next
		if !follow || chunk.Done {
			return nil
		}
		select {
		case <-ctx.Done():
			return transportError("buildsRunLog", ctx.Err())
		case <-time.After(buildLogPoll):
		}
	}
}

func buildIDArg(raw string) (string, error) {
	if !buildIDPattern.MatchString(raw) {
		return "", usageError("%q is not a McHarbor id", raw)
	}
	return raw, nil
}

// buildPlatformPattern is the server's os/arch[/variant] shape, checked here so a typo is a
// usage error before the round trip.
var buildPlatformPattern = regexp.MustCompile(`^[a-z0-9]+/[a-z0-9_]+(/[a-z0-9]+)?$`)

// parseBuildPlatforms trims a --platforms list and drops empty entries.
func parseBuildPlatforms(raw []string) ([]string, error) {
	out := make([]string, 0, len(raw))
	for _, p := range raw {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if !buildPlatformPattern.MatchString(p) {
			return nil, usageError("%q is not a platform; use os/arch or os/arch/variant, e.g. linux/arm64", p)
		}
		out = append(out, p)
	}
	return out, nil
}

// parseBuilder checks a --builder value against the three the server accepts, so a typo is a
// usage error before the round trip.
func parseBuilder(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	switch name {
	case "dockerfile", "railpack", "nixpacks":
		return name, nil
	}
	return "", usageError("%q is not a builder; use dockerfile, railpack or nixpacks", raw)
}

// buildUpdateBody turns a stored definition into the full update body, which
// the API replaces field by field, with changes applied on top.
func buildUpdateBody(stored []byte, changes map[string]any) ([]byte, error) {
	var def map[string]json.RawMessage
	if err := json.Unmarshal(stored, &def); err != nil {
		return nil, &Error{Code: ExitRemote, Operation: "buildsGet", Message: "the build definition answer could not be read"}
	}
	body := map[string]json.RawMessage{}
	for _, k := range []string{"name", "repoUrl", "ref", "gitUsername", "gitTokenRef", "contextPath", "dockerfilePath", "builder", "planNetwork", "target",
		"buildArgs", "platforms", "tagTemplates", "repository", "push", "noCache", "builderEnvironmentId", "schedule", "scheduleEnabled", "redeployStacks"} {
		if v, ok := def[k]; ok {
			body[k] = v
		}
	}
	for k, v := range changes {
		raw, err := json.Marshal(v)
		if err != nil {
			return nil, usageError("encoding %s: %v", k, err)
		}
		body[k] = raw
	}
	out, err := json.Marshal(body)
	if err != nil {
		return nil, usageError("encoding the update: %v", err)
	}
	return out, nil
}

// redeploySummary counts a run's stack outcomes by status for the table; -o json
// keeps each stack and its reason.
func redeploySummary(v any) string {
	outcomes, ok := v.([]any)
	if !ok || len(outcomes) == 0 {
		return ""
	}
	counts := map[string]int{}
	order := []string{}
	for _, o := range outcomes {
		m, ok := o.(map[string]any)
		if !ok {
			continue
		}
		status, ok := m["status"].(string)
		if !ok || status == "" {
			continue
		}
		if counts[status] == 0 {
			order = append(order, status)
		}
		counts[status]++
	}
	parts := make([]string, 0, len(order))
	for _, status := range order {
		parts = append(parts, strconv.Itoa(counts[status])+" "+status)
	}
	return strings.Join(parts, ", ")
}

// buildListColumns is the definitions table.
var buildListColumns = []Column{
	{Header: "ID", Path: "id"},
	{Header: "NAME", Path: "name"},
	{Header: "REPO", Path: "repoUrl"},
	{Header: "REF", Path: "ref"},
	{Header: "BUILDER", Path: "builder"},
	{Header: "PLATFORMS", Path: "platforms", Format: commaList},
	{Header: "DESTINATION", Path: "repository"},
	{Header: "SCHEDULE", Path: "schedule"},
	{Header: "LAST RUN", Path: "lastRunAt", Format: age},
	{Header: "STATUS", Path: "lastStatus"},
}

// commaList renders a JSON string array as one cell.
func commaList(v any) string {
	items, ok := v.([]any)
	if !ok {
		return ""
	}
	parts := make([]string, 0, len(items))
	for _, item := range items {
		if s, ok := item.(string); ok && s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, ",")
}

// buildRunColumns is the history table; SBOM is the CycloneDX document's id, SPDX the
// Syft-generated one, both downloadable through scans sbom on the builder environment.
var buildRunColumns = []Column{
	{Header: "RUN", Path: "id"},
	{Header: "WHEN", Path: "createdAt", Format: age},
	{Header: "TRIGGER", Path: "trigger"},
	{Header: "STATUS", Path: "status"},
	{Header: "COMMIT", Path: "commitSha"},
	{Header: "DIGEST", Path: "imageDigest"},
	{Header: "SBOM", Path: "sbomId"},
	{Header: "SPDX", Path: "spdxSbomId"},
	{Header: "REDEPLOYS", Path: "redeploys", Format: redeploySummary},
	{Header: "ERROR", Path: "error"},
}
