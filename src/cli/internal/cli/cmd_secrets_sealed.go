// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/spf13/cobra"

	"github.com/therealmcsparrow/mcharbor-cli/internal/client"
)

var sealedFileColumns = []Column{{Header: "NAME", Path: "name"}, {Header: "SIZE", Path: "size"}}

var backupKeyColumns = []Column{
	{Header: "KEY ID", Path: "keyId"}, {Header: "SET BY", Path: "setBy"}, {Header: "SET AT", Path: "setAt"},
	{Header: "EARLIER KEYS", Path: "previousKeys"},
}

var sealedStorageColumns = []Column{
	{Header: "ENV", Path: "envId"}, {Header: "MODE", Path: "mode"}, {Header: "ROOT", Path: "root"},
	{Header: "TPM SUPPORTED", Path: "tpmSupported"}, {Header: "REASON", Path: "unsupportedReason"},
	{Header: "AGENT SETUP", Path: "agentSetup"}, {Header: "VERIFICATION", Path: "verification.state"},
}

// sealedRefusal explains a step-up refusal in terms an API-key caller can act on: the server's own
// text asks for a password, which a key cannot give, so the sentence says where to do it instead.
func sealedRefusal(err error) error {
	var e *Error
	if errors.As(err, &e) && e.ServerCode == sudoRequiredCode {
		e.Message += ". Sealed files, the backup passphrase and sealed storage need a fresh password check, which an API key cannot give; use the web interface"
	}
	return err
}

// addSecretsSealedCommands adds `secrets mount ls|cat`, `secrets backup-key set|status` and
// `secrets sealed-storage status|set|setup|verify`: the sealed secret mounts' read side, the backup passphrase and
// where an environment keeps its sealed volumes. Reading content and every change go through a
// step-up window the server refuses to API keys, so the CLI shows the refusal and nothing else.
func addSecretsSealedCommands(sx *cobra.Command, g *globals) {
	addSecretsMountCommands(sx, g)
	addSecretsBackupKeyCommands(sx, g)
	addSecretsSealedStorageCommands(sx, g)
}

func addSecretsMountCommands(sx *cobra.Command, g *globals) {
	mount := &cobra.Command{
		Use: "mount", Short: "Look inside the sealed secret mount of a stack or container",
		Long: "A secret delivered as a file lives in a sealed volume owned by a stack id or a container id.\n" +
			"ls lists its file names and sizes, cat prints one file. Both need secrets.mount.view in the --env\n" +
			"environment and a fresh password check, which an API key cannot give, so with a key the server\n" +
			"refuses with err.auth.sudo_required. Every attempt is audited.",
	}
	ls := &cobra.Command{
		Use: "ls <owner>", Aliases: []string{"list"}, Short: "List the files of a sealed mount", Args: cobra.ExactArgs(1),
		Example: "  mcharbor secrets mount ls d1abc2 --env prod",
		RunE: func(cmd *cobra.Command, args []string) error {
			err := g.runList(cmd, "secretsSealedFiles", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.c.SecretsSealedFiles(ctx, args[0], &client.SecretsSealedFilesParams{Env: a.env()})
			}, sealedFileColumns)
			return sealedRefusal(err)
		},
	}
	cat := &cobra.Command{
		Use: "cat <owner> <path>", Short: "Print one file of a sealed mount", Args: cobra.ExactArgs(2),
		Example: "  mcharbor secrets mount cat d1abc2 db_password --env prod",
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := g.printer()
			if err != nil {
				return err
			}
			v, err := g.fetch(cmd, "secretsSealedContent", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.c.SecretsSealedContent(ctx, args[0], &client.SecretsSealedContentParams{Env: a.env(), Path: &args[1]})
			})
			if err != nil {
				return sealedRefusal(err)
			}
			if p.format != "table" {
				return p.Object(v, nil)
			}
			content := lookupString(v, "content")
			emit(g.stdout, content)
			if !strings.HasSuffix(content, "\n") {
				emitln(g.stdout)
			}
			return nil
		},
	}
	mount.AddCommand(ls, cat)
	sx.AddCommand(mount)
}

func addSecretsBackupKeyCommands(sx *cobra.Command, g *globals) {
	bk := &cobra.Command{
		Use: "backup-key", Short: "The passphrase sealed volumes are encrypted with in container backups",
		Long: "Container backups encrypt sealed volumes with this passphrase; earlier passphrases are kept so older\n" +
			"backups still restore. Both commands need secrets.backup_key.manage. status reads metadata only and\n" +
			"works with an API key; set needs a fresh password check, which an API key cannot give.",
	}
	status := &cobra.Command{
		Use: "status", Short: "Show the active backup key's id, setter and time", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runGet(cmd, "secretsBackupKeyStatus", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.c.SecretsBackupKeyStatus(ctx)
			}, backupKeyColumns)
		},
	}
	var fromStdin bool
	var keyID string
	set := &cobra.Command{
		Use: "set", Short: "Set a new backup passphrase (read from stdin or a no-echo prompt)", Args: cobra.NoArgs,
		Example: "  printf '%s' \"$PASSPHRASE\" | mcharbor secrets backup-key set --passphrase-stdin",
		RunE: func(cmd *cobra.Command, _ []string) error {
			passphrase, err := readSecret(g, fromStdin, "Backup passphrase: ")
			if err != nil {
				return err
			}
			body := client.SecretsSetBackupKeyJSONRequestBody{Passphrase: passphrase}
			if keyID != "" {
				body.KeyId = &keyID
			}
			err = g.runAction(cmd, "secretsSetBackupKey", Reversible, "set", "the sealed backup passphrase", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.c.SecretsSetBackupKey(ctx, body)
			})
			return sealedRefusal(err)
		},
	}
	set.Flags().BoolVar(&fromStdin, "passphrase-stdin", false, "read the passphrase from stdin instead of prompting")
	set.Flags().StringVar(&keyID, "key-id", "", "name this key (letters, digits, dot, dash, underscore); a fresh id is made when empty")
	bk.AddCommand(status, set)
	sx.AddCommand(bk)
}

func addSecretsSealedStorageCommands(sx *cobra.Command, g *globals) {
	ss := &cobra.Command{
		Use: "sealed-storage", Short: "Where an environment keeps its sealed secret volumes",
		Long: "plain keeps them as Docker volumes owned by root; tpm keeps them in a TPM-protected folder on a Linux host\n" +
			"that has one. Changing the mode marks every sealed volume there for rematerialisation at its next deploy.\n" +
			"All of them need secrets.sealed_storage.manage and the --env environment; status and verify work with an API key,\n" +
			"set and setup need a fresh password check, which an API key cannot give. setup formats a new encrypted\n" +
			"disk file on the host through its native agent; the root must be /var/lib/mcharbor-sealed, the one sealed root a host has.",
	}
	envOf := func() (string, error) {
		a, err := g.api()
		if err != nil {
			return "", err
		}
		if a.target.Env == "" {
			return "", usageError("an environment is required: pass --env or set MCHARBOR_ENV")
		}
		return a.target.Env, nil
	}
	status := &cobra.Command{
		Use: "status", Short: "Show the storage mode and whether the TPM opt-in is available", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			env, err := envOf()
			if err != nil {
				return err
			}
			return g.runGet(cmd, "secretsSealedStorage", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.c.SecretsSealedStorage(ctx, env)
			}, sealedStorageColumns)
		},
	}
	set := &cobra.Command{
		Use: "set <plain|tpm>", Short: "Change where the environment keeps sealed volumes", Args: cobra.ExactArgs(1),
		Example: "  mcharbor secrets sealed-storage set tpm --env prod",
		RunE: func(cmd *cobra.Command, args []string) error {
			mode := args[0]
			if mode != "plain" && mode != "tpm" {
				return usageError("the mode must be plain or tpm, not %q", mode)
			}
			env, err := envOf()
			if err != nil {
				return err
			}
			err = g.runAction(cmd, "secretsSetSealedStorage", Reversible, "set", "sealed storage of "+env+" to "+mode, func(ctx context.Context, a *API) (*http.Response, error) {
				return a.c.SecretsSetSealedStorage(ctx, env, client.SecretsSetSealedStorageJSONRequestBody{Mode: mode})
			})
			return sealedRefusal(err)
		},
	}
	var setupRoot string
	var sizeGiB int
	setup := &cobra.Command{
		Use: "setup", Short: "Format a TPM-encrypted disk on the host through its native agent", Args: cobra.NoArgs,
		Long: "Creates a LUKS disk file on the environment's host, unlocked by its TPM and mounted before Docker starts, then\n" +
			"verifies it. It does not switch the mode: run `sealed-storage set tpm` afterwards. Needs a native agent, a TPM2 device\n" +
			"and a fresh password check, which an API key cannot give.",
		Example: "  mcharbor secrets sealed-storage setup --env prod --size-gib 2",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if sizeGiB < 1 || sizeGiB > 64 {
				return usageError("--size-gib must be between 1 and 64")
			}
			env, err := envOf()
			if err != nil {
				return err
			}
			size := sizeGiB << 30
			body := client.SecretsSealedStorageSetupJSONRequestBody{Root: &setupRoot, SizeBytes: &size}
			err = g.runAction(cmd, "secretsSealedStorageSetup", Disruptive, "set up TPM encryption on", env, func(ctx context.Context, a *API) (*http.Response, error) {
				return a.c.SecretsSealedStorageSetup(ctx, env, body)
			})
			return sealedRefusal(err)
		},
	}
	setup.Flags().StringVar(&setupRoot, "root", "/var/lib/mcharbor-sealed", "folder on the host: only /var/lib/mcharbor-sealed is accepted")
	setup.Flags().IntVar(&sizeGiB, "size-gib", 1, "size of the disk file in GiB (1 to 64)")
	var verifyRoot string
	verify := &cobra.Command{
		Use: "verify", Short: "Check the sealed root and show whether the agent verified it", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			env, err := envOf()
			if err != nil {
				return err
			}
			body := client.SecretsSealedStorageVerifyJSONRequestBody{}
			if verifyRoot != "" {
				body.Root = &verifyRoot
			}
			return g.runGet(cmd, "secretsSealedStorageVerify", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.c.SecretsSealedStorageVerify(ctx, env, body)
			}, sealedStorageColumns)
		},
	}
	verify.Flags().StringVar(&verifyRoot, "root", "", "the root to check (default: the stored one)")
	ss.AddCommand(status, set, setup, verify)
	sx.AddCommand(ss)
}
