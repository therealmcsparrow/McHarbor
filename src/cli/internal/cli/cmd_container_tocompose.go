// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/spf13/cobra"
)

// toComposeCommand is `mcharbor container to-compose`: it prints the Compose file for running
// containers, or with --adopt turns them into a managed stack and recreates them under it.
// Previewing needs containers.view; adopting needs stacks.manage and containers.manage.
func toComposeCommand(g *globals) *cobra.Command {
	var adopt, dryRun bool
	var stackName string
	c := &cobra.Command{
		Use:   "to-compose <id|name>...",
		Short: "Convert running containers to a Compose project, optionally adopting them as a stack",
		Long: "Prints one Compose file for the named containers, with shared networks and named\n" +
			"volumes declared once, and lists on stderr everything Compose could not express.\n" +
			"Credential-looking environment values never appear in the file: they become\n" +
			"${NAME} references and are stored as the stack's environment on --adopt.\n\n" +
			"--adopt creates the stack and recreates the containers under it. The originals are\n" +
			"renamed and stopped first and put back if the stack fails to start; volumes are\n" +
			"never removed. --dry-run only saves the stack and its file and leaves the\n" +
			"containers running as they are.",
		Example: "  mcharbor container to-compose web db > docker-compose.yml\n" +
			"  mcharbor container to-compose web db --adopt --stack-name shop --dry-run\n" +
			"  mcharbor container to-compose web db --adopt --stack-name shop --confirm shop",
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRun && !adopt {
				return usageError("--dry-run only applies together with --adopt")
			}
			if adopt && stackName == "" {
				return usageError("--adopt needs --stack-name")
			}
			if !adopt && stackName != "" {
				return usageError("--stack-name only applies together with --adopt")
			}
			if adopt {
				return runAdopt(g, cmd, args, stackName, dryRun)
			}
			return runToComposePreview(g, cmd, args)
		},
	}
	c.Flags().BoolVar(&adopt, "adopt", false, "create a stack from the containers and recreate them under it")
	c.Flags().StringVar(&stackName, "stack-name", "", "name of the stack to create (lowercase letters, digits, - and _)")
	c.Flags().BoolVar(&dryRun, "dry-run", false, "with --adopt, save the stack and its file without touching the containers")
	return c
}

func toComposeBody(ids []string, stackName string, dryRun bool) ([]byte, error) {
	body := map[string]any{"containerIds": ids}
	if stackName != "" {
		body["stackName"] = stackName
		body["dryRun"] = dryRun
	}
	return json.Marshal(body)
}

func runToComposePreview(g *globals, cmd *cobra.Command, ids []string) error {
	p, err := g.printer()
	if err != nil {
		return err
	}
	body, err := toComposeBody(ids, "", false)
	if err != nil {
		return err
	}
	v, err := g.fetch(cmd, "composeConvertPreview", func(ctx context.Context, a *API) (*http.Response, error) {
		return a.rawRequest(ctx, http.MethodPost, "/api/compose-convert/preview", a.envQuery(), body)
	})
	if err != nil {
		return err
	}
	if p.format != "table" {
		return p.Object(v, nil)
	}
	printComposeNotes(g, v)
	emit(g.stdout, lookupString(v, "yaml")+"\n")
	return nil
}

func runAdopt(g *globals, cmd *cobra.Command, ids []string, stackName string, dryRun bool) error {
	p, err := g.printer()
	if err != nil {
		return err
	}
	risk := Irreversible
	action := "adopt"
	if dryRun {
		risk, action = Reversible, "save"
	}
	if err := g.confirm(risk, action, stackName); err != nil {
		return err
	}
	body, err := toComposeBody(ids, stackName, dryRun)
	if err != nil {
		return err
	}
	v, err := g.fetch(cmd, "composeConvertAdopt", func(ctx context.Context, a *API) (*http.Response, error) {
		return a.rawRequest(ctx, http.MethodPost, "/api/compose-convert/adopt", a.envQuery(), body)
	})
	if err != nil {
		return err
	}
	if p.format != "table" {
		return p.Object(v, nil)
	}
	printComposeNotes(g, v)
	if dryRun {
		p.Message("Stack %s saved without touching the containers; adopt them with --adopt --stack-name <new name> after removing it.", stackName)
		return nil
	}
	p.Message("Stack %s created and the containers recreated under it.", stackName)
	if left, ok := lookup(v, "leftovers").([]any); ok && len(left) > 0 {
		emitf(g.stderr, "warning: these replaced containers could not be removed and are still stopped: %s\n", joinRendered(left))
	}
	return nil
}

func printComposeNotes(g *globals, v any) {
	notes, _ := lookup(v, "notes").([]any)
	for _, n := range notes {
		line := render(lookup(n, "code"))
		if svc := render(lookup(n, "service")); svc != "" {
			line += " [" + svc + "]"
		}
		if d := render(lookup(n, "detail")); d != "" {
			line += ": " + d
		}
		emitf(g.stderr, "%s: %s\n", render(lookup(n, "severity")), line)
	}
}

func joinRendered(items []any) string {
	out := ""
	for i, it := range items {
		if i > 0 {
			out += ", "
		}
		out += render(it)
	}
	return out
}
