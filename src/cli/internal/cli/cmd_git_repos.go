// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"

	"github.com/spf13/cobra"
)

// repoIDPattern bounds a repository id before it becomes a path segment.
var repoIDPattern = regexp.MustCompile(`^[a-z0-9]{1,40}$`)

// fingerprintArg is the only form --pin accepts, so the operator types the exact value they compared.
var fingerprintArg = regexp.MustCompile(`^SHA256:[A-Za-z0-9+/]{43}$`)

// maxCredentialFile bounds a key or known_hosts file read from disk; both are a few KiB.
const maxCredentialFile = 64 << 10

// addGitRepoCommands registers `gitops repo`. It joins the existing gitops group, so it must
// be called after addGitopsCommands. Reading needs git.view; everything else needs git.manage.
func addGitRepoCommands(root *cobra.Command, g *globals) {
	gx := findCommand(root, "gitops")
	if gx == nil {
		gx = &cobra.Command{Use: "gitops", Short: "GitOps pipelines and promotions"}
		root.AddCommand(gx)
	}
	repo := &cobra.Command{Use: "repo", Aliases: []string{"repos", "repository"}, Short: "Git repositories: list, create, update, SSH host keys"}

	repo.AddCommand(&cobra.Command{
		Use: "list", Aliases: []string{"ls"}, Short: "List Git repositories; credentials are never shown", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runList(cmd, "gitListRepos", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, "/api/git", url.Values{"per_page": {"1000"}}, map[string]string{"Accept": jsonContent})
			}, []Column{
				{Header: "ID", Path: "id"}, {Header: "NAME", Path: "name"}, {Header: "URL", Path: "url"},
				{Header: "BRANCH", Path: "branch"}, {Header: "AUTH", Path: "authType"},
				{Header: "LAST SYNC", Path: "lastSyncAt", Format: age},
			})
		},
	})

	create := &cobra.Command{
		Use: "create", Short: "Add a Git repository", Args: cobra.NoArgs,
		Long: "An SSH repository (ssh://... or user@host:path) needs --ssh-key-file with a deploy key\n" +
			"and at least one pinned host key (--host-key or --known-hosts-file). Get the host key with\n" +
			"`gitops repo fetch-host-key <url>` and compare its fingerprint with the one your Git host\n" +
			"publishes. A passphrase-protected key needs --ssh-passphrase-file. Pull requests, merges and\n" +
			"preview comments need a forge API token beside the key: --api-token-file.",
		Example: "  mcharbor gitops repo create --name infra --url git@github.com:team/infra.git \\\n" +
			"    --ssh-key-file ./deploy_key --host-key \"SHA256:+DiY3wvvV6TuJJhbpZisF/zLDA0zPMSvHdkr4UvCOqU\"",
		RunE: func(cmd *cobra.Command, _ []string) error {
			body, err := repoBody(cmd, true)
			if err != nil {
				return err
			}
			payload, err := json.Marshal(body)
			if err != nil {
				return err
			}
			return g.runAction(cmd, "gitCreateRepo", Reversible, "create", fmt.Sprint(body["name"]), func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, "/api/git", nil, payload)
			})
		},
	}
	repoFlags(create, true)

	update := &cobra.Command{
		Use: "update <repo-id>", Short: "Change a Git repository; only the flags you pass are sent", Args: cobra.ExactArgs(1),
		Long: "--host-key and --known-hosts-file replace the whole pinned set. A stored key, API token\n" +
			"and passphrase are kept unless their flag is passed; --clear-api-token and\n" +
			"--clear-ssh-passphrase remove them.",
		Example: "  mcharbor gitops repo update d4kq2 --known-hosts-file ./pinned_hosts",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := repoIDArg(args[0])
			if err != nil {
				return err
			}
			body, err := repoBody(cmd, false)
			if err != nil {
				return err
			}
			if len(body) == 0 {
				return usageError("nothing to change: pass at least one flag")
			}
			payload, err := json.Marshal(body)
			if err != nil {
				return err
			}
			return g.runAction(cmd, "gitUpdateRepo", Reversible, "update", id, func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPut, "/api/git/"+id, nil, payload)
			})
		},
	}
	repoFlags(update, false)

	repo.AddCommand(create, update, fetchHostKeyCommand(g))
	gx.AddCommand(repo)
}

func repoFlags(c *cobra.Command, creating bool) {
	c.Flags().String("name", "", "repository name")
	c.Flags().String("url", "", "clone URL: https://..., ssh://user@host/path or user@host:path")
	c.Flags().String("branch", "", "branch to sync (main when empty)")
	c.Flags().String("auth", "", "none, token, basic or ssh_key; ssh_key is implied by --ssh-key-file")
	c.Flags().String("ssh-key-file", "", "file holding an unencrypted SSH private key (deploy key)")
	c.Flags().String("known-hosts-file", "", "file of known_hosts lines or SHA256 fingerprints to pin, one per line")
	c.Flags().StringArray("host-key", nil, "a known_hosts line or SHA256 fingerprint to pin (repeatable)")
	c.Flags().String("api-token-file", "", "file holding the forge API token an SSH repository opens pull requests with")
	c.Flags().String("ssh-passphrase-file", "", "file holding the passphrase of a passphrase-protected SSH key")
	if !creating {
		c.Flags().Bool("clear-api-token", false, "remove the stored forge API token")
		c.Flags().Bool("clear-ssh-passphrase", false, "remove the stored SSH key passphrase")
	}
	if creating {
		c.Flags().Bool("auto-sync", false, "sync the repository on a schedule")
	}
}

// repoBody turns the flags into the request body. Files are read here so the key never
// appears on a command line or in shell history.
func repoBody(cmd *cobra.Command, creating bool) (map[string]any, error) {
	body := map[string]any{}
	for flag, field := range map[string]string{"name": "name", "url": "url", "branch": "branch", "auth": "authType"} {
		if cmd.Flags().Changed(flag) {
			v, err := cmd.Flags().GetString(flag)
			if err != nil {
				return nil, err
			}
			body[field] = v
		}
	}
	if creating {
		if body["name"] == nil || body["name"] == "" || body["url"] == nil || body["url"] == "" {
			return nil, usageError("--name and --url are required")
		}
		if cmd.Flags().Changed("auto-sync") {
			v, err := cmd.Flags().GetBool("auto-sync")
			if err != nil {
				return nil, err
			}
			body["autoSync"] = v
		}
	}
	if path, err := cmd.Flags().GetString("ssh-key-file"); err != nil {
		return nil, err
	} else if path != "" {
		key, err := readSmallFile(path, "--ssh-key-file")
		if err != nil {
			return nil, err
		}
		if !strings.Contains(key, "PRIVATE KEY") {
			return nil, usageError("--ssh-key-file does not hold a private key")
		}
		body["credentialRef"] = key
		if _, set := body["authType"]; !set {
			body["authType"] = "ssh_key"
		}
	}
	if err := sidecarSecrets(cmd, body, creating); err != nil {
		return nil, err
	}
	var pins []string
	if path, err := cmd.Flags().GetString("known-hosts-file"); err != nil {
		return nil, err
	} else if path != "" {
		text, err := readSmallFile(path, "--known-hosts-file")
		if err != nil {
			return nil, err
		}
		pins = append(pins, strings.TrimSpace(text))
	}
	extra, err := cmd.Flags().GetStringArray("host-key")
	if err != nil {
		return nil, err
	}
	for _, line := range extra {
		if strings.ContainsAny(line, "\r\n") {
			return nil, usageError("--host-key takes one line; use --known-hosts-file for several")
		}
		pins = append(pins, strings.TrimSpace(line))
	}
	if len(pins) > 0 {
		body["hostKeys"] = strings.Join(pins, "\n")
	}
	if body["authType"] == "ssh_key" && creating && body["hostKeys"] == nil {
		return nil, usageError("an SSH repository needs a pinned host key: pass --host-key or --known-hosts-file (see `gitops repo fetch-host-key`)")
	}
	return body, nil
}

// sidecarSecrets reads the API token and key passphrase from files, so neither reaches a
// command line; a trailing newline from `echo > file` is not part of either.
func sidecarSecrets(cmd *cobra.Command, body map[string]any, creating bool) error {
	for _, s := range []struct{ file, clear, field string }{
		{"api-token-file", "clear-api-token", "apiToken"},
		{"ssh-passphrase-file", "clear-ssh-passphrase", "sshPassphrase"},
	} {
		path, err := cmd.Flags().GetString(s.file)
		if err != nil {
			return err
		}
		clearIt := false
		if !creating {
			if clearIt, err = cmd.Flags().GetBool(s.clear); err != nil {
				return err
			}
		}
		if path != "" && clearIt {
			return usageError("--%s and --%s cannot be combined", s.file, s.clear)
		}
		if clearIt {
			body[s.field] = ""
			continue
		}
		if path == "" {
			continue
		}
		text, err := readSmallFile(path, "--"+s.file)
		if err != nil {
			return err
		}
		text = strings.TrimRight(text, "\r\n")
		if text == "" {
			return usageError("--%s is empty", s.file)
		}
		body[s.field] = text
	}
	return nil
}

func readSmallFile(path, flag string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", usageError("%s: %v", flag, err)
	}
	if info.Size() > maxCredentialFile {
		return "", usageError("%s is larger than %d bytes", flag, maxCredentialFile)
	}
	raw, err := os.ReadFile(path) //nolint:gosec // the operator names the file on purpose
	if err != nil {
		return "", usageError("%s: %v", flag, err)
	}
	return string(raw), nil
}

// fetchHostKeyCommand is `gitops repo fetch-host-key`: it prints what the server offers and pins
// one only when the operator passes its fingerprint with --pin, which is the confirmation.
func fetchHostKeyCommand(g *globals) *cobra.Command {
	var pin, repoID string
	c := &cobra.Command{
		Use:   "fetch-host-key <ssh-url>",
		Short: "Show an SSH Git server's host keys and fingerprints; pin one with --pin",
		Long: "Connects to the server (through McHarbor's egress rules) and prints each host key it\n" +
			"offers with its SHA256 fingerprint. Nothing is stored. Compare the fingerprint with the\n" +
			"one your Git host publishes, then pin it on a repository with\n" +
			"--repo <id> --pin <fingerprint>, which adds that key to the repository's pinned set.",
		Example: "  mcharbor gitops repo fetch-host-key git@github.com:team/infra.git\n" +
			"  mcharbor gitops repo fetch-host-key git@github.com:team/infra.git --repo d4kq2 --pin SHA256:+DiY3wvvV6TuJJhbpZisF/zLDA0zPMSvHdkr4UvCOqU --yes",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if (pin == "") != (repoID == "") {
				return usageError("--pin and --repo go together")
			}
			if pin != "" && !fingerprintArg.MatchString(pin) {
				return usageError("--pin takes a fingerprint as printed, SHA256:...")
			}
			if repoID != "" {
				if _, err := repoIDArg(repoID); err != nil {
					return err
				}
			}
			payload, err := json.Marshal(map[string]string{"url": args[0]})
			if err != nil {
				return err
			}
			v, err := g.fetch(cmd, "gitFetchHostKey", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, "/api/git/fetch-host-key", nil, payload)
			})
			if err != nil {
				return err
			}
			keys := listItems(lookup(v, "keys"))
			if pin == "" {
				p, err := g.printer()
				if err != nil {
					return err
				}
				if p.format != "table" {
					return p.Object(v, nil)
				}
				if err := p.List(keys, []Column{{Header: "ALGORITHM", Path: "algorithm"}, {Header: "FINGERPRINT", Path: "fingerprint"}}); err != nil {
					return err
				}
				emitln(g.stderr, "Nothing was stored. Compare the fingerprint with your Git host's, then pin it with --repo <id> --pin <fingerprint>.")
				return nil
			}
			return g.pinHostKey(cmd, repoID, pin, keys)
		},
	}
	c.Flags().StringVar(&pin, "pin", "", "fingerprint (SHA256:...) of the offered key to pin; needs --repo")
	c.Flags().StringVar(&repoID, "repo", "", "repository id to pin the key on")
	return c
}

// pinHostKey appends the offered key whose fingerprint the operator typed to the repository's
// pinned set. A fingerprint the server did not offer is refused rather than stored blind.
func (g *globals) pinHostKey(cmd *cobra.Command, repoID, pin string, keys []map[string]any) error {
	line := ""
	for _, k := range keys {
		if render(k["fingerprint"]) == pin {
			line = render(k["knownHostsLine"])
		}
	}
	if line == "" {
		return usageError("the server did not offer a key with fingerprint %s; nothing was pinned", pin)
	}
	current, err := g.fetch(cmd, "gitGetRepo", func(ctx context.Context, a *API) (*http.Response, error) {
		return a.rawGet(ctx, "/api/git/"+repoID, url.Values{}, map[string]string{"Accept": jsonContent})
	})
	if err != nil {
		return err
	}
	existing := strings.TrimSpace(render(lookup(current, "hostKeys")))
	for _, l := range strings.Split(existing, "\n") {
		if strings.TrimSpace(l) == line {
			emitf(g.stderr, "%s is already pinned on %s.\n", pin, repoID)
			return nil
		}
	}
	next := line
	if existing != "" {
		next = existing + "\n" + line
	}
	payload, err := json.Marshal(map[string]string{"hostKeys": next})
	if err != nil {
		return err
	}
	return g.runAction(cmd, "gitUpdateRepo", Disruptive, "pin host key "+pin+" on", repoID, func(ctx context.Context, a *API) (*http.Response, error) {
		return a.rawRequest(ctx, http.MethodPut, "/api/git/"+repoID, nil, payload)
	})
}

func repoIDArg(raw string) (string, error) {
	if !repoIDPattern.MatchString(raw) {
		return "", usageError("%q is not a McHarbor id", raw)
	}
	return raw, nil
}
