// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/spf13/cobra"
)

// addModuleCommands registers the module subtree from NewRoot.
func addModuleCommands(root *cobra.Command, g *globals) {
	root.AddCommand(moduleCommand(g))
}

// moduleCommand reads the server's module host. Modules register themselves from init()
// and the resolver orders them, so this is where an operator sees what a build links and
// why one module boots after another.
func moduleCommand(g *globals) *cobra.Command {
	root := &cobra.Command{
		Use:   "module",
		Short: "Modules the server booted",
		Long: "The modules this McHarbor process booted, in boot order, with the values each one\n" +
			"provides, requires and uses when present. An edition built without a module does\n" +
			"not list it.\n\nRequires the system.view permission.",
	}
	var supplied bool
	list := &cobra.Command{
		Use: "list", Aliases: []string{"ls"}, Short: "Modules in boot order with their dependencies", Args: cobra.NoArgs,
		Example: "  mcharbor module list\n  mcharbor module list --supplied\n  mcharbor module list -o json",
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := g.printer()
			if err != nil {
				return err
			}
			v, err := g.fetch(cmd, "systemModules", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, "/api/system/modules", nil, map[string]string{"Accept": jsonContent})
			})
			if err != nil {
				return err
			}
			keys := suppliedKeys(v)
			if supplied {
				rows := make([]map[string]any, 0, len(keys))
				for _, k := range keys {
					rows = append(rows, map[string]any{"key": k})
				}
				return p.List(rows, []Column{{Header: "KEY", Path: "key"}})
			}
			rows := listItemsPreferring(v, "modules")
			for i, row := range rows {
				row["order"] = i + 1
			}
			if err := p.List(rows, []Column{
				{Header: "#", Path: "order"},
				{Header: "MODULE", Path: "name"},
				{Header: "PROVIDES", Path: "provides", Format: joinNames},
				{Header: "REQUIRES", Path: "requires", Format: joinNames},
				{Header: "OPTIONAL", Path: "optional", Format: joinNames},
			}); err != nil {
				return err
			}
			if len(keys) > 0 {
				p.Message("\nSupplied by the host before any module boots: %s", strings.Join(keys, ", "))
			}
			return nil
		},
	}
	list.Flags().BoolVar(&supplied, "supplied", false, "list only the values the host supplies to modules (module.Supply), not the modules")
	root.AddCommand(list)
	root.AddCommand(moduleDevCommand())
	return root
}

// suppliedKeys reads the host-supplied key names the modules endpoint reports beside the modules.
func suppliedKeys(v any) []string {
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	arr, _ := m["supplied"].([]any)
	out := make([]string, 0, len(arr))
	for _, k := range arr {
		out = append(out, fmt.Sprint(k))
	}
	return out
}

// joinNames renders a list of key names as one comma-separated cell.
func joinNames(v any) string {
	arr, ok := v.([]any)
	if !ok {
		return ""
	}
	out := make([]string, 0, len(arr))
	for _, s := range arr {
		out = append(out, fmt.Sprint(s))
	}
	return strings.Join(out, ", ")
}
