// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"

	"github.com/spf13/cobra"
)

// explainTargetPattern bounds a container id or name before it goes into the request body.
var explainTargetPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)

// addExplainCommands registers `mcharbor explain`: the AI root-cause explanation the
// interface offers beside a failure. It needs ai_assistant.use plus the object's view key.
func addExplainCommands(root *cobra.Command, g *globals) {
	explain := &cobra.Command{
		Use:   "explain",
		Short: "Ask the AI assistant why an object is failing",
		Long: "Evidence (state, recent logs, events, changes) is redacted and bounded, then sent to\n" +
			"the default AI connection. Suggested fixes are only printed; nothing is run.",
	}
	var errText string
	container := &cobra.Command{
		Use: "container <id|name>", Short: "Explain why a container is failing", Args: cobra.ExactArgs(1),
		Example: "  mcharbor explain container web --env prod\n  mcharbor explain container web -o json",
		RunE: func(cmd *cobra.Command, args []string) error {
			if !explainTargetPattern.MatchString(args[0]) {
				return usageError("%q is not a valid container id or name", args[0])
			}
			payload, err := json.Marshal(map[string]string{"kind": "container", "id": args[0], "error": errText})
			if err != nil {
				return err
			}
			p, err := g.printer()
			if err != nil {
				return err
			}
			v, err := g.fetch(cmd, "aiExplain", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, "/api/ai/explain", a.envQuery(), payload)
			})
			if err != nil {
				return err
			}
			if p.format != "table" {
				return p.Object(v, nil)
			}
			printExplanation(p, v)
			return nil
		},
	}
	container.Flags().StringVar(&errText, "error", "", "the error text you are looking at, added to the evidence")
	explain.AddCommand(container)
	root.AddCommand(explain)
}

func printExplanation(p *Printer, v any) {
	p.Message("%s", lookupString(v, "summary"))
	items, _ := lookup(v, "evidence").([]any)
	if len(items) > 0 {
		p.Message("\nEvidence:")
	}
	for _, it := range items {
		mark := " "
		if c, _ := lookup(it, "cited").(bool); c {
			mark = "*"
		}
		p.Message("  %s %s (%s)", mark, lookupString(it, "id"), lookupString(it, "label"))
	}
	sugg, _ := lookup(v, "suggestions").([]any)
	if len(sugg) > 0 {
		p.Message("\nSuggested actions (not run; needs %s):", lookupString(sugg[0], "permission"))
	}
	for _, s := range sugg {
		p.Message("  mcharbor container %s <id>   # %s", lookupString(s, "action"), lookupString(s, "label"))
	}
}

func lookupString(v any, path string) string {
	s, _ := lookup(v, path).(string)
	return strings.TrimSpace(s)
}
