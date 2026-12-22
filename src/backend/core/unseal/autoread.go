// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package unseal

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/audit"
)

// AutoUnsealFileEnv names the file an unattended node unseals itself with. Only the environment sets the
// path, never the database, so a database writer cannot point a node at another file.
const AutoUnsealFileEnv = "MCHARBOR_UNSEAL_FILE"

// defaultAutoUnsealFile is read when the variable is unset and a secret of that name is mounted.
const defaultAutoUnsealFile = "/run/secrets/mcharbor_unseal"

// MethodAutoFile is the unseal method recorded when the file opened the seal.
const MethodAutoFile = "auto_file"

// Reasons an auto-unseal file is refused; fixed keys the settings panel translates.
const (
	AutoMissing       = "missing"
	AutoNotRegular    = "not_a_file"
	AutoWorldReadable = "world_readable"
	AutoWrongOwner    = "wrong_owner"
	AutoInsideDataDir = "inside_data_dir"
	AutoUnreadable    = "unreadable"
	AutoMalformed     = "malformed"
	AutoStaleSeal     = "stale_seal"
	AutoRevoked       = "revoked"
	AutoNotOpened     = "does_not_open"
)

type autoRefusal struct {
	reason string
	err    error
}

func (e *autoRefusal) Error() string {
	if e.err != nil {
		return "auto-unseal file refused (" + e.reason + "): " + e.err.Error()
	}
	return "auto-unseal file refused (" + e.reason + ")"
}

func (e *autoRefusal) Unwrap() error { return e.err }

// autoUnsealPath returns the configured file, or "" when this node has none.
func autoUnsealPath() string {
	if p := strings.TrimSpace(os.Getenv(AutoUnsealFileEnv)); p != "" {
		return p
	}
	if _, err := os.Stat(defaultAutoUnsealFile); err == nil {
		return defaultAutoUnsealFile
	}
	return ""
}

// readAutoUnsealFile checks where the key lives before it trusts it: a regular file, not readable by
// everyone, owned by this process or root, and not next to the data it protects. The open handle is what
// is checked and read, so the file cannot be swapped in between.
func readAutoUnsealFile(path, dataDir string) (AutoUnsealFile, error) {
	target, err := filepath.EvalSymlinks(path) // Kubernetes mounts a secret through ..data symlinks
	if err != nil {
		return AutoUnsealFile{}, &autoRefusal{reason: AutoMissing, err: err}
	}
	if target, err = filepath.Abs(target); err != nil {
		return AutoUnsealFile{}, &autoRefusal{reason: AutoUnreadable, err: err}
	}
	if inside(target, dataDir) {
		return AutoUnsealFile{}, &autoRefusal{reason: AutoInsideDataDir}
	}
	info, err := os.Stat(target)
	if err != nil {
		return AutoUnsealFile{}, &autoRefusal{reason: AutoUnreadable, err: err}
	}
	if !info.Mode().IsRegular() { // before the open, which would block on a named pipe
		return AutoUnsealFile{}, &autoRefusal{reason: AutoNotRegular}
	}
	f, err := os.Open(target) //nolint:gosec // the operator names this path in the environment
	if err != nil {
		return AutoUnsealFile{}, &autoRefusal{reason: AutoUnreadable, err: err}
	}
	data, err := readChecked(f)
	if cerr := f.Close(); err == nil && cerr != nil {
		err = &autoRefusal{reason: AutoUnreadable, err: cerr}
	}
	defer clear(data)
	if err != nil {
		return AutoUnsealFile{}, err
	}
	parsed, err := ParseAutoUnsealFile(data)
	if err != nil {
		return AutoUnsealFile{}, &autoRefusal{reason: AutoMalformed, err: err}
	}
	return parsed, nil
}

func readChecked(f *os.File) ([]byte, error) {
	info, err := f.Stat()
	if err != nil {
		return nil, &autoRefusal{reason: AutoUnreadable, err: err}
	}
	if !info.Mode().IsRegular() {
		return nil, &autoRefusal{reason: AutoNotRegular}
	}
	// Windows has no mode bits; the settings panel says the check did not run.
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o007 != 0 {
		return nil, &autoRefusal{reason: AutoWorldReadable}
	}
	if !ownedByUsOrRoot(info) {
		return nil, &autoRefusal{reason: AutoWrongOwner}
	}
	data, err := io.ReadAll(io.LimitReader(f, maxAutoFileSize+1))
	if err != nil {
		return data, &autoRefusal{reason: AutoUnreadable, err: err}
	}
	return data, nil
}

func inside(path, dir string) bool {
	if dir == "" {
		return false
	}
	base, err := filepath.EvalSymlinks(dir)
	if err != nil {
		base = dir
	}
	if base, err = filepath.Abs(base); err != nil {
		return false
	}
	rel, err := filepath.Rel(base, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// AutoUnseal opens the seal with this node's file at start-up, when one is configured. A refused file
// leaves the node sealed, is audited with its reason and shown in the settings panel; it never counts
// toward the lockout, because only the host's own configuration reaches it.
func (c *Controller) AutoUnseal(ctx context.Context) {
	path := autoUnsealPath()
	if path == "" || !c.Sealed() {
		return
	}
	defer c.Lock()()
	envelopeID, err := c.autoUnseal(ctx, path)
	if err == nil {
		c.logger.Info("unsealed with the auto-unseal file", "path", path, "envelope", envelopeID)
		c.Audit(ctx, "", "", audit.Entry{Action: ActionUnsealed, Severity: "warning", EntityType: "seal_node", EntityID: c.nodeID,
			Details: "unsealed with the auto-unseal file (envelope " + envelopeID + ")"})
		return
	}
	reason := AutoNotOpened
	var refused *autoRefusal
	if errors.As(err, &refused) {
		reason = refused.reason
	}
	c.mu.Lock()
	c.autoProblem = reason
	c.mu.Unlock()
	c.logger.Error("the auto-unseal file did not unseal this node; it stays sealed", "path", path, "reason", reason, "error", err)
	c.Audit(ctx, "", "", audit.Entry{Action: ActionAutoUnsealRefused, Severity: "error", EntityType: "seal_node", EntityID: c.nodeID,
		Details: "the auto-unseal file was refused: " + reason})
}

func (c *Controller) autoUnseal(ctx context.Context, path string) (string, error) {
	file, err := readAutoUnsealFile(path, c.dataDir)
	if err != nil {
		return "", err
	}
	defer clear(file.Key)
	cfg, err := c.store.Config(ctx)
	if err != nil {
		return "", err
	}
	if file.SealID != cfg.SealID {
		return "", &autoRefusal{reason: AutoStaleSeal}
	}
	envs, err := c.store.Envelopes(ctx, cfg.SealID)
	if err != nil {
		return "", err
	}
	for _, e := range envs {
		if e.ID != file.EnvelopeID || e.Kind != KindAutoFile {
			continue
		}
		master, err := OpenEnvelope(e.Envelope, file.Key)
		if err != nil {
			return "", &autoRefusal{reason: AutoNotOpened, err: err}
		}
		defer clear(master)
		if !VerifyMasterCheck(master, cfg.SealID, cfg.MasterCheck) {
			return "", &autoRefusal{reason: AutoNotOpened}
		}
		if err := c.Install(ctx, master, MethodAutoFile); err != nil {
			return "", fmt.Errorf("installing the unsealed master: %w", err)
		}
		if err := c.store.TouchEnvelope(ctx, e.ID); err != nil {
			c.logger.Warn("recording the envelope use failed", "error", err)
		}
		return e.ID, nil
	}
	return "", &autoRefusal{reason: AutoRevoked}
}

// AutoUnsealState reports whether this node has an auto-unseal file and why the last one was refused.
func (c *Controller) AutoUnsealState() (configured bool, problem string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return autoUnsealPath() != "", c.autoProblem
}
