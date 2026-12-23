// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

// switchConfirmTarget is the name an operator types (or passes to --confirm) to switch without a
// backup, the one encryption change with no way back.
const switchConfirmTarget = "key-ring"

// sumCounts renders a {column: count} map as its total, so the table shows one number.
// backupCopies renders where the switch job's pre-switch backup went: "copying", "kept on this host
// only", or "copied to A; failed for B: reason"; the reasons were redacted by the server.
func backupCopies(v any) string {
	job, ok := v.(map[string]any)
	if !ok || job["backupId"] == nil || job["backupId"] == "" {
		return ""
	}
	if job["status"] == "copying" {
		return "copying"
	}
	if kept, _ := job["keptLocal"].(bool); kept {
		return "kept on this host only"
	}
	copies, _ := job["copies"].([]any)
	var copied, failed []string
	for _, c := range copies {
		m, ok := c.(map[string]any)
		if !ok {
			continue
		}
		name, _ := m["name"].(string)
		if done, _ := m["ok"].(bool); done {
			copied = append(copied, name)
			continue
		}
		reason, _ := m["error"].(string)
		failed = append(failed, name+": "+reason)
	}
	var parts []string
	if len(copied) > 0 {
		parts = append(parts, "copied to "+strings.Join(copied, ", "))
	}
	if len(failed) > 0 {
		parts = append(parts, "failed for "+strings.Join(failed, "; "))
	}
	return strings.Join(parts, "; ")
}

func sumCounts(v any) string {
	m, ok := v.(map[string]any)
	if !ok {
		return "0"
	}
	var total int64
	for _, n := range m {
		// Responses are decoded with UseNumber, so counts arrive as json.Number.
		if num, ok := n.(json.Number); ok {
			if i, err := num.Int64(); err == nil {
				total += i
			}
		}
	}
	return fmt.Sprintf("%d", total)
}

// addEncryptionCommands registers `encryption status|rotate|reencrypt|switch`, the key-ring
// operations of Security -> Management -> Encryption.
func addEncryptionCommands(root *cobra.Command, g *globals) {
	ex := &cobra.Command{Use: "encryption", Short: "Encryption key ring: status, rotation, re-encryption, switch"}
	root.AddCommand(ex)

	ex.AddCommand(&cobra.Command{
		Use: "status", Short: "Show the key ring, the re-encryption progress and what still needs the previous master key",
		Long: "status shows whether this node holds the key ring (or waits for the switch), the active data key id,\n" +
			"where the master key came from (env, file or datadir), the latest re-encryption run, legacy fingerprints\n" +
			"still on the pre-ring key, and whether ENCRYPTION_KEY_PREVIOUS is still needed. Key material is never shown.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runGet(cmd, "encryptionStatus", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodGet, "/api/encryption/status", nil, nil)
			}, []Column{
				{Header: "RING LOADED", Path: "ringLoaded"}, {Header: "PENDING SWITCH", Path: "pendingSwitch"},
				{Header: "REASON", Path: "ringReason"}, {Header: "ACTIVE KID", Path: "activeKid"},
				{Header: "MASTER SOURCE", Path: "masterSource"}, {Header: "RUN ACTIVE", Path: "runActive"},
				{Header: "LATEST RUN", Path: "latestRun.status"}, {Header: "FAILED", Path: "failedCount"},
				{Header: "FIRST FAILED COLUMN", Path: "latestRun.firstFailedColumn"},
				{Header: "PLUGIN UNCONVERTED", Path: "pluginUnconverted"},
				{Header: "LEGACY FINGERPRINTS", Path: "legacyFingerprints", Format: sumCounts},
				{Header: "PREVIOUS KEY NEEDED", Path: "previousMaster.needed"},
				{Header: "BLOCKING COLUMN", Path: "previousMaster.blockingColumn"},
				{Header: "NEW MASTER KEY WAITING", Path: "masterChange.pending"},
				{Header: "SWITCH", Path: "switch.status"},
				{Header: "BACKUP COPIES", Path: "switch", Format: backupCopies},
			})
		},
	})

	ex.AddCommand(&cobra.Command{
		Use: "rotate", Short: "Make a new data key active and re-encrypt every value under it in the background",
		Long: "rotate is refused while a re-encryption run is in progress and before the switch to the key ring.\n" +
			"A result with complete=false means the rotation committed and a later step is retried: do not rotate again.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runAction(cmd, "encryptionRotate", Disruptive, "rotate", "the data encryption key", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, "/api/encryption/rotate", nil, nil)
			})
		},
	})

	ex.AddCommand(&cobra.Command{
		Use: "reencrypt", Short: "Start a re-encryption run (resume or retry what earlier runs left)",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runAction(cmd, "encryptionReencrypt", Reversible, "start", "re-encryption", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, "/api/encryption/reencrypt", nil, nil)
			})
		},
	})

	var noBackup bool
	var passphraseFile string
	sw := &cobra.Command{
		Use: "switch", Short: "Switch an existing install to the key ring, backing it up first",
		Long: "switch moves an upgraded install to the new key format. By default an instance backup is taken first\n" +
			"(sealed with an instance-backup schedule's stored key, or with the passphrase in --passphrase-file when no\n" +
			"schedule key is usable) and the ring is created only when it succeeded. --no-backup skips the backup: a\n" +
			"downgrade then has no way back, so it needs --confirm " + switchConfirmTarget + ". The switch runs as a job;\n" +
			"follow it with `mcharbor encryption status`.",
		Example: "  mcharbor encryption switch --yes\n  mcharbor encryption switch --passphrase-file ./backup-pass.txt --yes\n" +
			"  mcharbor encryption switch --no-backup --confirm " + switchConfirmTarget,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if noBackup && passphraseFile != "" {
				return usageError("--passphrase-file seals the backup; it has no use with --no-backup")
			}
			body := map[string]any{"withBackup": !noBackup}
			if passphraseFile != "" {
				raw, err := os.ReadFile(passphraseFile)
				if err != nil {
					return usageError("reading --passphrase-file: %v", err)
				}
				body["passphrase"] = strings.TrimRight(string(raw), "\r\n")
			}
			payload, err := json.Marshal(body)
			if err != nil {
				return fmt.Errorf("encoding the switch request: %w", err)
			}
			risk, target := Disruptive, "the key ring"
			if noBackup {
				risk, target = Irreversible, switchConfirmTarget
			}
			return g.runAction(cmd, "encryptionSwitch", risk, "switch to", target, func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, "/api/encryption/switch", nil, payload)
			})
		},
	}
	sw.Flags().BoolVar(&noBackup, "no-backup", false, "switch without taking an instance backup first (irreversible: needs --confirm "+switchConfirmTarget+")")
	sw.Flags().StringVar(&passphraseFile, "passphrase-file", "", "file holding the backup passphrase, used when no instance-backup schedule key is usable")
	ex.AddCommand(sw)
}
