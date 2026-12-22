// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

// Folder, lifecycle and bulk routes the generated client predates.
const (
	secretsListPath         = "/api/secrets"                //nolint:gosec // G101: an API route, not a credential
	secretsFoldersPath      = "/api/secrets/folders"        //nolint:gosec // G101: an API route, not a credential
	secretsFolderRenamePath = "/api/secrets/folders/rename" //nolint:gosec // G101: an API route, not a credential
	secretsFolderGrantsPath = "/api/secrets/folders/grants" //nolint:gosec // G101: an API route, not a credential
)

func secretPath(id string) string { return "/api/secrets/" + url.PathEscape(id) }

// addSecretsLifecycleCommands adds `secrets list`, `secrets set` and `secrets folder ...`: the
// vault's folders (with their access), tags, expiry dates and rotation reminders.
func addSecretsLifecycleCommands(sx *cobra.Command, g *globals) {
	sx.AddCommand(secretsListCommand(g), secretsSetCommand(g), secretsFolderCommand(g))
	addSecretsPolicyCommands(sx, g)
	addSecretsMoveReviewCommands(sx, g)
	addSecretsSealedCommands(sx, g)
	addSecretsUnlinkCommand(sx, g)
}

func secretsListCommand(g *globals) *cobra.Command {
	var folder, due, search string
	var tags []string
	list := &cobra.Command{
		Use: "list", Aliases: []string{"ls"}, Short: "List vault secrets (metadata only, never values)", Args: cobra.NoArgs,
		Long: "list shows the secrets you may see in the --env environment plus the global ones. Folders whose\n" +
			"access does not include you are left out. --due rotation|expiring|expired keeps the secrets past\n" +
			"their rotation interval, expiring within 14 days, or expired. REVIEW says \"review links\" for a secret moved\n" +
			"while in use (see secrets move-review).",
		Example: "  mcharbor secrets list --due rotation\n  mcharbor secrets list --folder prod/db --tag pci",
		RunE: func(cmd *cobra.Command, _ []string) error {
			switch due {
			case "", "rotation", "expiring", "expired":
			default:
				return usageError("--due must be rotation, expiring or expired, not %q", due)
			}
			p, err := g.printer()
			if err != nil {
				return err
			}
			v, err := g.fetch(cmd, "secretsList", func(ctx context.Context, a *API) (*http.Response, error) {
				q := a.stackQuery()
				q.Set("per_page", "1000")
				for k, v := range map[string]string{"folder": folder, "due": due, "search": search} {
					if v != "" {
						q.Set(k, v)
					}
				}
				for _, t := range tags {
					q.Add("tag", t)
				}
				return a.rawGet(ctx, secretsListPath, q, map[string]string{"Accept": jsonContent})
			})
			if err != nil {
				return err
			}
			rows := listItems(v)
			for _, row := range rows {
				if flagged, _ := row["moveReview"].(bool); flagged {
					row["reviewText"] = "review links"
				}
			}
			return p.List(rows, []Column{
				{Header: "NAME", Path: "name"}, {Header: "FOLDER", Path: "group"}, {Header: "SCOPE", Path: "scope"},
				{Header: "TAGS", Path: "tags"}, {Header: "EXPIRES", Path: "expiresAt"}, {Header: "ROTATION DUE", Path: "rotationDueAt"},
				{Header: "REVIEW", Path: "reviewText"},
			})
		},
	}
	list.Flags().StringVar(&folder, "folder", "", "keep one folder and everything below it")
	list.Flags().StringArrayVar(&tags, "tag", nil, "keep secrets carrying this tag (repeatable)")
	list.Flags().StringVar(&due, "due", "", "rotation, expiring or expired")
	list.Flags().StringVar(&search, "search", "", "search name, description, folder, tag, kind, environment, stack and used-by names")
	return list
}

// parseRotateEvery reads 90 or 90d as days; none clears the interval.
func parseRotateEvery(v string) (int, error) {
	if v == "none" {
		return 0, nil
	}
	n, err := strconv.Atoi(strings.TrimSuffix(v, "d"))
	if err != nil || n < 1 || n > 3650 {
		return 0, usageError("--rotate-every must be 1 to 3650 days, such as 90d, or none; not %q", v)
	}
	return n, nil
}

// secretPatchBody builds the PATCH body from the flags that were set; nothing else is sent.
func secretPatchBody(cmd *cobra.Command, expires, rotateEvery, folder string, tags []string) (map[string]any, error) {
	body := map[string]any{}
	if cmd.Flags().Changed("expires") {
		if expires == "none" {
			expires = ""
		}
		body["expiresAt"] = expires
	}
	if cmd.Flags().Changed("rotate-every") {
		days, err := parseRotateEvery(rotateEvery)
		if err != nil {
			return nil, err
		}
		body["rotateEveryDays"] = days
	}
	if cmd.Flags().Changed("folder") {
		body["group"] = folder
	}
	if cmd.Flags().Changed("tag") {
		if tags == nil {
			tags = []string{}
		}
		body["tags"] = tags
	}
	if len(body) == 0 {
		return nil, usageError("set at least one of --expires, --rotate-every, --tag or --folder")
	}
	return body, nil
}

func secretsSetCommand(g *globals) *cobra.Command {
	var scope, expires, rotateEvery, folder string
	var tags []string
	set := &cobra.Command{
		Use: "set <name>", Short: "Set a secret's expiry, rotation interval, tags or folder", Args: cobra.ExactArgs(1),
		Long: "set changes metadata only, never the value. --tag replaces the secret's tags (pass --tag \"\" to\n" +
			"clear them); --expires none and --rotate-every none clear those. Moving to another --folder needs\n" +
			"manage on the folder the secret leaves and the one it enters.",
		Example: "  mcharbor secrets set DB_PASSWORD --expires 2027-03-31 --rotate-every 90d --tag prod --folder prod/db",
		RunE: func(cmd *cobra.Command, args []string) error {
			body, err := secretPatchBody(cmd, expires, rotateEvery, folder, nonEmpty(tags))
			if err != nil {
				return err
			}
			id, err := resolveSecretName(g, cmd, args[0], scope)
			if err != nil {
				return err
			}
			raw, err := json.Marshal(body)
			if err != nil {
				return fmt.Errorf("encoding the change: %w", err)
			}
			return g.runAction(cmd, "secretsPatch", Reversible, "update", args[0],
				func(ctx context.Context, a *API) (*http.Response, error) {
					return a.rawRequest(ctx, http.MethodPatch, secretPath(id), a.stackQuery(), raw)
				})
		},
	}
	set.Flags().StringVar(&scope, "scope", "", "narrow the name to one scope: global, environment or stack")
	set.Flags().StringVar(&expires, "expires", "", "expiry date YYYY-MM-DD, or none")
	set.Flags().StringVar(&rotateEvery, "rotate-every", "", "rotation interval in days (90 or 90d), or none")
	set.Flags().StringArrayVar(&tags, "tag", nil, "tag (repeatable); replaces the secret's tags")
	set.Flags().StringVar(&folder, "folder", "", "folder path such as prod/db; \"\" moves it out of every folder")
	return set
}

func nonEmpty(values []string) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			out = append(out, v)
		}
	}
	if values == nil {
		return nil
	}
	return out
}

// parseGrant reads role:<id>:<action> or user:<id>:<action>.
func parseGrant(v string) (map[string]string, error) {
	parts := strings.Split(v, ":")
	if len(parts) != 3 || (parts[0] != "role" && parts[0] != "user") || parts[1] == "" {
		return nil, usageError("--grant must be role:<id>:<action> or user:<id>:<action>, not %q", v)
	}
	switch parts[2] {
	case "view", "use", "manage", "reveal":
	default:
		return nil, usageError("--grant action must be view, use, manage or reveal, not %q", parts[2])
	}
	return map[string]string{"principalType": parts[0], "principalId": parts[1], "action": parts[2]}, nil
}

func secretsFolderCommand(g *globals) *cobra.Command {
	folder := &cobra.Command{Use: "folder", Aliases: []string{"folders"}, Short: "Vault folders and who they grant access"}
	folder.AddCommand(&cobra.Command{
		Use: "list", Aliases: []string{"ls"}, Short: "List the folders you may see", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runList(cmd, "secretsListFolders", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, secretsFoldersPath, a.stackQuery(), map[string]string{"Accept": jsonContent})
			}, []Column{
				{Header: "PATH", Path: "path"}, {Header: "SECRETS", Path: "secretCount"},
				{Header: "OWN ACCESS", Path: "hasGrants"}, {Header: "RESTRICTED", Path: "restricted"}, {Header: "CAN MANAGE", Path: "canManage"},
			})
		},
	})
	folder.AddCommand(&cobra.Command{
		Use: "create <path>", Short: "Create an empty folder", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			raw, err := json.Marshal(map[string]string{"path": args[0]})
			if err != nil {
				return fmt.Errorf("encoding the folder: %w", err)
			}
			return g.runAction(cmd, "secretsCreateFolder", Reversible, "create", args[0], func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, secretsFoldersPath, a.stackQuery(), raw)
			})
		},
	})
	folder.AddCommand(&cobra.Command{
		Use: "rename <from> <to>", Short: "Move a folder, its secrets, subfolders and access to a new path", Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			raw, err := json.Marshal(map[string]string{"from": args[0], "to": args[1]})
			if err != nil {
				return fmt.Errorf("encoding the rename: %w", err)
			}
			return g.runAction(cmd, "secretsRenameFolder", Disruptive, "move to "+args[1], args[0], func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, secretsFolderRenamePath, a.stackQuery(), raw)
			})
		},
	})
	folder.AddCommand(&cobra.Command{
		Use: "delete <path>", Aliases: []string{"rm"}, Short: "Delete an empty folder and its access settings", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return g.runAction(cmd, "secretsDeleteFolder", Irreversible, "delete", args[0], func(ctx context.Context, a *API) (*http.Response, error) {
				q := a.stackQuery()
				q.Set("path", args[0])
				return a.rawRequest(ctx, http.MethodDelete, secretsFoldersPath, q, nil)
			})
		},
	})
	folder.AddCommand(secretsFolderAccessCommand(g))
	return folder
}

func secretsFolderAccessCommand(g *globals) *cobra.Command {
	access := &cobra.Command{Use: "access", Short: "Who a folder grants view, use, manage and reveal (secrets.manage_global)"}
	access.AddCommand(&cobra.Command{
		Use: "get <path>", Short: "Show a folder's grants", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return g.runList(cmd, "secretsGetFolderGrants", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, secretsFolderGrantsPath, url.Values{"path": {args[0]}}, map[string]string{"Accept": jsonContent})
			}, []Column{
				{Header: "TYPE", Path: "principalType"}, {Header: "ID", Path: "principalId"},
				{Header: "NAME", Path: "principalName"}, {Header: "ACTION", Path: "action"},
			})
		},
	})
	var grants []string
	set := &cobra.Command{
		Use: "set <path>", Short: "Replace a folder's grants", Args: cobra.ExactArgs(1),
		Long: "set replaces every grant on the folder. A grant only narrows: access needs the role's permission\n" +
			"and the folder's grant. With no --grant the folder has none and inherits its parent's access.",
		Example: "  mcharbor secrets folder access set prod/db --grant role:<ops-role-id>:view --grant role:<ops-role-id>:use",
		RunE: func(cmd *cobra.Command, args []string) error {
			list := make([]map[string]string, 0, len(grants))
			for _, v := range grants {
				grant, err := parseGrant(v)
				if err != nil {
					return err
				}
				list = append(list, grant)
			}
			raw, err := json.Marshal(map[string]any{"path": args[0], "grants": list})
			if err != nil {
				return fmt.Errorf("encoding the grants: %w", err)
			}
			return g.runAction(cmd, "secretsPutFolderGrants", Disruptive, "change access of", args[0], func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPut, secretsFolderGrantsPath, nil, raw)
			})
		},
	}
	set.Flags().StringArrayVar(&grants, "grant", nil, "role:<id>:<action> or user:<id>:<action> (repeatable)")
	access.AddCommand(set)
	return access
}
