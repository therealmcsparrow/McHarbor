// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/term"
)

// addSealCommands registers `unseal` and `seal status`. Turning the seal on or off and changing its
// credentials need a step-up window, which an API key cannot hold, so those stay in the web interface.
func addSealCommands(root *cobra.Command, g *globals) {
	var share, recovery, fromStdin bool
	un := &cobra.Command{
		Use: "unseal", Short: "Unseal McHarbor after a restart with the passphrase, a key share or the recovery key",
		Long: "unseal opens the vault seal of the McHarbor node this command talks to. It asks for the seal passphrase\n" +
			"without showing it, or reads one line from standard input with --stdin. With shares, every holder runs\n" +
			"`mcharbor unseal --share` with their own share until enough were entered. It needs no API key: the\n" +
			"credential is the proof. Repeated wrong attempts are refused for a while.",
		Example: "  mcharbor unseal\n  mcharbor unseal --share\n  mcharbor unseal --recovery\n  pass show mcharbor/seal | mcharbor unseal --stdin",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if share && recovery {
				return usageError("use --share or --recovery, not both")
			}
			field, prompt := "passphrase", "Seal passphrase: "
			switch {
			case share:
				field, prompt = "share", "Key share: "
			case recovery:
				field, prompt = "recoveryKey", "Recovery key: "
			}
			secret, err := readLineSecret(g, fromStdin, prompt)
			if err != nil {
				return err
			}
			body, err := json.Marshal(map[string]string{field: secret})
			if err != nil {
				return fmt.Errorf("encoding the unseal request: %w", err)
			}
			return g.runGet(cmd, "sealUnseal", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, "/api/seal/unseal", nil, body)
			}, []Column{{Header: "STATE", Path: "state"}, {Header: "SHARES", Path: "shares", Format: shareProgress}})
		},
	}
	un.Flags().BoolVar(&share, "share", false, "enter one key share")
	un.Flags().BoolVar(&recovery, "recovery", false, "use the recovery key")
	un.Flags().BoolVar(&fromStdin, "stdin", false, "read the credential from standard input")
	root.AddCommand(un)

	seal := &cobra.Command{Use: "seal", Short: "Vault seal: status"}
	seal.AddCommand(&cobra.Command{
		Use: "status", Short: "Show whether this node is sealed and how many shares were entered",
		Long: "status needs no API key. Turning the seal on or off, new shares, a rekey and auto-unseal keys are in the web\n" +
			"interface under Security, Management, Encryption: they need a fresh password or one-time code, which an API key cannot give.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runGet(cmd, "sealStatus", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodGet, "/api/seal/status", nil, nil)
			}, []Column{
				{Header: "STATE", Path: "state"}, {Header: "SEAL ON", Path: "enabled"}, {Header: "MODE", Path: "mode"},
				{Header: "NODE", Path: "nodeId"}, {Header: "SHARES", Path: "shares", Format: shareProgress},
				{Header: "LOCKED UNTIL", Path: "lockedUntil"},
			})
		},
	})
	root.AddCommand(seal)
}

func shareProgress(v any) string {
	m, ok := v.(map[string]any)
	if !ok {
		return ""
	}
	return fmt.Sprintf("%v of %v", m["have"], m["need"])
}

// readLineSecret is readSecret without trimming spaces, which a passphrase may start or end with.
func readLineSecret(g *globals, fromStdin bool, prompt string) (string, error) {
	what := strings.ToLower(strings.TrimSuffix(prompt, ": "))
	var secret string
	if fromStdin || !g.prompt.interactive {
		line, err := bufio.NewReader(g.prompt.in).ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return "", usageError("reading the %s: %v", what, err)
		}
		secret = strings.TrimRight(line, "\r\n")
	} else {
		emit(g.stderr, prompt)
		raw, err := term.ReadPassword(int(os.Stdin.Fd()))
		emitln(g.stderr)
		if err != nil {
			return "", usageError("reading the %s: %v", what, err)
		}
		secret = string(raw)
	}
	if secret == "" {
		return "", usageError("no %s given", what)
	}
	return secret, nil
}
