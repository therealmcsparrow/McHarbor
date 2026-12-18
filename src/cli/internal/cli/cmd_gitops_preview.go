// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	"github.com/spf13/cobra"

	"github.com/therealmcsparrow/mcharbor-cli/internal/client"
)

// addPreviewCommands registers `gitops preview`. It is a separate file, and a
// separate call, because the GitOps command group is edited by several people at
// once; register it from NewRoot beside addGitopsCommands.
func addPreviewCommands(root *cobra.Command, g *globals) {
	gx := findCommand(root, "gitops")
	if gx == nil {
		gx = &cobra.Command{Use: "gitops", Short: "GitOps pipelines and promotions"}
		root.AddCommand(gx)
	}

	pv := &cobra.Command{Use: "preview", Aliases: []string{"previews"}, Short: "Ephemeral pull-request preview environments"}

	var pipelineID string
	list := &cobra.Command{
		Use: "list", Aliases: []string{"ls"}, Short: "List pull-request previews", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runList(cmd, "gitopsListPRPreviews", func(ctx context.Context, a *API) (*http.Response, error) {
				params := &client.GitopsListPRPreviewsParams{}
				if pipelineID != "" {
					params.PipelineId = &pipelineID
				}
				return a.c.GitopsListPRPreviews(ctx, params)
			}, []Column{
				{Header: "ID", Path: "id"},
				{Header: "PR", Path: "prNumber"},
				{Header: "BRANCH", Path: "sourceBranch"},
				{Header: "STATUS", Path: "status"},
				{Header: "URL", Path: "url"},
				{Header: "ROUTE", Path: "routeProvider"},
				{Header: "ROUTE WARNING", Path: "routeWarning"},
				{Header: "EXPIRES", Path: "expiresAt", Format: age},
				{Header: "TORN DOWN BY", Path: "tornDownBy"},
			})
		},
	}
	list.Flags().StringVar(&pipelineID, "pipeline", "", "only previews for this pipeline")
	pv.AddCommand(list)

	// Destroying a preview deletes an environment, so it carries Disruptive risk
	// and the route it reaches is gated on gitops.delete.
	pv.AddCommand(&cobra.Command{
		Use: "destroy <preview-id>", Short: "Destroy a preview environment now, before its TTL", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return g.runAction(cmd, "gitopsDestroyPRPreview", Disruptive, "destroy preview", args[0],
				func(ctx context.Context, a *API) (*http.Response, error) {
					return a.rawRequest(ctx, http.MethodDelete, "/api/gitops/previews/"+args[0], nil, nil)
				})
		},
	})

	pv.AddCommand(&cobra.Command{
		Use: "providers", Short: "List the hostname providers a pipeline's previews can be routed through", Args: cobra.NoArgs,
		Long: "Each row is an installed plugin that declares a hostname provider. Pick one for a pipeline\n" +
			"with `gitops preview route`. Needs gitops.view.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runList(cmd, "gitopsListHostnameProviders", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, "/api/gitops/hostname-providers", nil, map[string]string{"Accept": jsonContent})
			}, []Column{{Header: "PROVIDER", Path: "plugin"}})
		},
	})

	var provider, routeEnv, target string
	var port int
	var off bool
	route := &cobra.Command{
		Use: "route <pipeline-id>", Short: "Choose the hostname provider that publishes a pipeline's preview URLs",
		Long: "Each new preview asks the provider for a hostname proxied to the preview's container, and the\n" +
			"URL shown is the provider's. Without a provider the URL stays informational. The provider's\n" +
			"routes run as the pipeline's preview owner, so that user needs the provider's own permission.\n" +
			"--target may carry {stack} and {number}. Needs gitops.manage.",
		Example: "  mcharbor gitops preview route d4kq2 --provider <plugin> --environment e1 --target '{stack}-web-1' --port 8080\n" +
			"  mcharbor gitops preview route d4kq2 --off",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			policy := map[string]any{}
			if off {
				if provider != "" {
					return usageError("--off and --provider cannot be used together")
				}
				policy["routeProvider"] = ""
			}
			if cmd.Flags().Changed("provider") {
				policy["routeProvider"] = provider
			}
			if cmd.Flags().Changed("environment") {
				policy["routeEnvironmentId"] = routeEnv
			}
			if cmd.Flags().Changed("target") {
				policy["routeTarget"] = target
			}
			if cmd.Flags().Changed("port") {
				policy["routePort"] = port
			}
			if len(policy) == 0 {
				return usageError("give --provider, --environment, --target, --port or --off")
			}
			return g.runAction(cmd, "gitopsUpdatePipeline", Reversible, "update", args[0], func(ctx context.Context, a *API) (*http.Response, error) {
				raw, err := json.Marshal(map[string]any{"preview": policy})
				if err != nil {
					return nil, fmt.Errorf("encoding request: %w", err)
				}
				return a.rawRequest(ctx, http.MethodPut, "/api/gitops/pipelines/"+url.PathEscape(args[0]), nil, raw)
			})
		},
	}
	route.Flags().StringVar(&provider, "provider", "", "hostname-provider plugin to publish previews through (see: gitops preview providers)")
	route.Flags().StringVar(&routeEnv, "environment", "", "environment id the provider publishes in")
	route.Flags().StringVar(&target, "target", "", "container the hostname proxies to; {stack} and {number} are filled in per preview")
	route.Flags().IntVar(&port, "port", 0, "container port the hostname proxies to")
	route.Flags().BoolVar(&off, "off", false, "stop routing previews; their URL becomes informational again")
	pv.AddCommand(route)

	gx.AddCommand(pv)
}
