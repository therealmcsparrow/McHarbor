// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package container_backups

import (
	"archive/tar"
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/client"

	"github.com/therealmcsparrow/mcharbor/core/contracts/sealedsecrets"
	"github.com/therealmcsparrow/mcharbor/core/db"
	coredocker "github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/sealedarchive"
)

const (
	sealedTestMarker = "PLAINTEXT-SECRET-MARKER-42"
	sealedTestTarget = "/run/secrets"
)

// fakeSealedPort is a sealed-secrets port with one active key and any number of stored ones.
type fakeSealedPort struct {
	activeID string
	active   []byte
	stored   map[string][]byte
	asked    []string
	// authErr is what AuthorizeView answers; authCalls counts the asks.
	authErr   error
	authCalls int
	// keyErr is what reading the active key answers, when set.
	keyErr error
}

func (f *fakeSealedPort) AtRest(context.Context, string) (sealedsecrets.AtRest, error) {
	return sealedsecrets.AtRest{Mode: coredocker.AtRestPlain}, nil
}

func (f *fakeSealedPort) ActiveBackupKey(context.Context) (string, []byte, error) {
	if f.keyErr != nil {
		return "", nil, f.keyErr
	}
	if f.activeID == "" {
		return "", nil, sealedsecrets.ErrNoBackupKey
	}
	return f.activeID, bytes.Clone(f.active), nil
}

func (f *fakeSealedPort) PassphraseFor(_ context.Context, keyID string) ([]byte, error) {
	f.asked = append(f.asked, keyID)
	if p, ok := f.stored[keyID]; ok {
		return bytes.Clone(p), nil
	}
	return nil, sealedsecrets.ErrNoBackupKey
}

func (f *fakeSealedPort) AuthorizeView(*http.Request, string) error {
	f.authCalls++
	return f.authErr
}

// recordingWriter stands in for the helper container that commits restored files into the volume.
type recordingWriter struct {
	mu     sync.Mutex
	calls  int
	target string
	data   []byte
}

func (w *recordingWriter) write(_ context.Context, _ *BackupRun, target string, plainTar []byte) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.calls++
	w.target = target
	w.data = bytes.Clone(plainTar)
	return nil
}

func sealedMounts() []container.MountPoint {
	return []container.MountPoint{
		{Type: mount.TypeVolume, Name: "appdata", Destination: "/data"},
		{Type: mount.TypeVolume, Name: coredocker.SecretVolumeName("d4k2owner"), Destination: sealedTestTarget, RW: false},
	}
}

func optionByKey(t *testing.T, options []BackupOption, key string) BackupOption {
	t.Helper()
	for _, o := range options {
		if o.Key == key {
			return o
		}
	}
	t.Fatalf("option %s missing from %+v", key, options)
	return BackupOption{}
}

func TestSealedMountNotDefault(t *testing.T) {
	s := &Service{}
	s.SetSealedSecrets(&fakeSealedPort{activeID: "bk_a", active: []byte("pass-a")})
	options := s.mountOptions(context.Background(), sealedMounts())

	sealed := optionByKey(t, options, "mount:"+sealedTestTarget)
	if !sealed.Sealed || sealed.Default || sealed.Disabled || sealed.Partial {
		t.Fatalf("sealed option: want sealed, not default, enabled, whole; got %+v", sealed)
	}
	plain := optionByKey(t, options, "mount:/data")
	if plain.Sealed || !plain.Default {
		t.Fatalf("plain volume option changed: %+v", plain)
	}
}

func TestSealedMountDisabledWithoutKey(t *testing.T) {
	for name, port := range map[string]sealedsecrets.Port{
		"no secrets module": nil,
		"no key set":        &fakeSealedPort{},
	} {
		s := &Service{}
		s.SetSealedSecrets(port)
		sealed := optionByKey(t, s.mountOptions(context.Background(), sealedMounts()), "mount:"+sealedTestTarget)
		if !sealed.Sealed || sealed.Default || !sealed.Disabled || sealed.DisabledReason != string(sealedBackupKeyMissingCode) {
			t.Fatalf("%s: want a disabled sealed option with the key-missing reason, got %+v", name, sealed)
		}
	}
}

// TestSealedMountDuringASealedVault: with the vault sealed the key exists but cannot be opened. The dialog
// must say that instead of "no key", and a backup must fail rather than leave the volume out.
func TestSealedMountDuringASealedVault(t *testing.T) {
	s := &Service{}
	s.SetSealedSecrets(&fakeSealedPort{keyErr: fmt.Errorf("reading: %w", encryption.ErrVaultSealed)})
	sealed := optionByKey(t, s.mountOptions(context.Background(), sealedMounts()), "mount:"+sealedTestTarget)
	if !sealed.Disabled || sealed.DisabledReason != string(vaultSealedCode) {
		t.Fatalf("option while sealed = %+v, want disabled with %s", sealed, vaultSealedCode)
	}
	if _, _, err := s.activeSealedKey(context.Background()); !errors.Is(err, encryption.ErrVaultSealed) || errors.Is(err, errNoSealedKey) {
		t.Fatalf("activeSealedKey while sealed = %v, want ErrVaultSealed, which fails the run", err)
	}
}

// sealedCaptureDaemon answers the one call the capture makes: the archive of the sealed mount.
func sealedCaptureDaemon(t *testing.T) *client.Client {
	t.Helper()
	var payload bytes.Buffer
	tw := tar.NewWriter(&payload)
	for _, h := range []*tar.Header{
		{Name: "secrets/", Typeflag: tar.TypeDir, Mode: 0o700},
		{Name: "secrets/token", Typeflag: tar.TypeReg, Mode: 0o400, Size: int64(len(sealedTestMarker))},
	} {
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if h.Typeflag == tar.TypeReg {
			if _, err := tw.Write([]byte(sealedTestMarker)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/_ping"):
			w.Header().Set("API-Version", "1.47")
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/archive"):
			st, err := json.Marshal(map[string]any{"name": "secrets", "size": 0, "mode": 0o20000000700})
			if err != nil {
				t.Error(err)
			}
			w.Header().Set("X-Docker-Container-Path-Stat", base64.StdEncoding.EncodeToString(st))
			w.Header().Set("Content-Type", "application/x-tar")
			if _, err := w.Write(payload.Bytes()); err != nil {
				t.Error(err)
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	cli, err := client.New(client.WithHost("tcp://" + strings.TrimPrefix(srv.URL, "http://")))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := cli.Close(); err != nil {
			t.Error(err)
		}
	})
	return cli
}

func sealedTestService(t *testing.T) *Service {
	t.Helper()
	database, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "sealed.db")+"?_pragma=foreign_keys(0)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("closing test database: %v", err)
		}
	})
	if err := db.Migrate(database, db.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	return &Service{db: database, logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
}

// captureSealed runs the archive writer over the sealed mount and returns the outer entries.
func captureSealed(t *testing.T, s *Service, frozen snapshotHold) map[string][]byte {
	t.Helper()
	return captureMounts(t, s, sealedMounts(), []string{sealedTestTarget}, "run1", frozen)
}

// captureMounts runs the archive writer over the selected mounts of a container with mounts.
func captureMounts(t *testing.T, s *Service, mounts []container.MountPoint, selected []string, runID string, frozen snapshotHold) map[string][]byte {
	t.Helper()
	plan := &BackupPlan{
		ID: "p1", EnvironmentID: "env1", ContainerID: "c1",
		SelectedMounts: selected,
		Selections:     map[string]BackupSelection{},
	}
	for _, m := range selected {
		plan.Selections[selectionKeyMountPfx+m] = BackupSelection{Mode: BackupSelectionFull}
	}
	info := container.InspectResponse{Mounts: mounts}
	var out bytes.Buffer
	tw := tar.NewWriter(&out)
	if err := s.writeArchiveEntries(context.Background(), sealedCaptureDaemon(t), tw, plan, info, runID, frozen); err != nil {
		t.Fatalf("writeArchiveEntries: %v", err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	entries := map[string][]byte{}
	tr := tar.NewReader(&out)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		entries[h.Name] = b
	}
	return entries
}

func TestSealedCaptureIsEncrypted(t *testing.T) {
	s := sealedTestService(t)
	s.SetSealedSecrets(&fakeSealedPort{activeID: "bk_a", active: []byte("pass-a")})
	// A frozen path for the sealed mount must be ignored: snapshots never carry a sealed volume.
	entries := captureSealed(t, s, snapshotHold{active: true, mountPaths: map[string]string{sealedTestTarget: "/nonexistent-frozen"}})

	entry, ok := entries[backupMountEntryName(sealedTestTarget)]
	if !ok {
		t.Fatalf("sealed mount entry missing; entries %v", keysOf(entries))
	}
	if !bytes.HasPrefix(entry, []byte("MCHSEAL1")) {
		t.Fatalf("sealed mount entry is not a sealed archive: % x", entry[:min(16, len(entry))])
	}
	for name, b := range entries {
		if bytes.Contains(b, []byte(sealedTestMarker)) {
			t.Fatalf("plaintext marker found in archive entry %s", name)
		}
	}
	h, _, err := sealedarchive.ReadHeader(bytes.NewReader(entry))
	if err != nil || h.KeyID != "bk_a" {
		t.Fatalf("header: %+v %v", h, err)
	}
	var manifest struct {
		SealedMounts []string `json:"sealedMounts"`
	}
	if err := json.Unmarshal(entries["manifest.json"], &manifest); err != nil {
		t.Fatal(err)
	}
	if len(manifest.SealedMounts) != 1 || manifest.SealedMounts[0] != sealedTestTarget {
		t.Fatalf("manifest sealedMounts = %v", manifest.SealedMounts)
	}
}

func TestSealedCaptureWithoutKeySkipsMount(t *testing.T) {
	s := sealedTestService(t)
	s.SetSealedSecrets(&fakeSealedPort{})
	entries := captureSealed(t, s, snapshotHold{})
	if _, ok := entries[backupMountEntryName(sealedTestTarget)]; ok {
		t.Fatal("sealed mount captured without a backup key")
	}
	for name, b := range entries {
		if bytes.Contains(b, []byte(sealedTestMarker)) {
			t.Fatalf("plaintext marker found in archive entry %s", name)
		}
	}
}

func keysOf(m map[string][]byte) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// sealedEntry builds a sealed mount entry holding a one-file tar with the marker.
func sealedEntry(t *testing.T, keyID string, pass []byte) []byte {
	t.Helper()
	var plain bytes.Buffer
	tw := tar.NewWriter(&plain)
	if err := tw.WriteHeader(&tar.Header{Name: "secrets/token", Typeflag: tar.TypeReg, Mode: 0o400, Size: int64(len(sealedTestMarker))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte(sealedTestMarker)); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	w, err := sealedarchive.NewWriter(&out, keyID, pass)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(plain.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func restoreSealedForTest(s *Service, input RestoreBackupInput, entry []byte) (bool, error) {
	run := &BackupRun{ID: "r1", EnvironmentID: "env1", ContainerID: "c1"}
	return s.restoreSealedMount(context.Background(), run, input, sealedTestTarget, bytes.NewReader(entry))
}

func TestRestoreWithTypedPassphraseOnFreshInstance(t *testing.T) {
	entry := sealedEntry(t, "bk_gone", []byte("typed passphrase"))
	for name, port := range map[string]sealedsecrets.Port{
		"no secrets module": nil,
		"no stored key":     &fakeSealedPort{},
	} {
		w := &recordingWriter{}
		s := &Service{sealedWrite: w.write}
		s.SetSealedSecrets(port)
		applied, err := restoreSealedForTest(s, RestoreBackupInput{SealedPassphrase: "typed passphrase"}, entry)
		if err != nil || !applied {
			t.Fatalf("%s: applied=%v err=%v", name, applied, err)
		}
		if w.calls != 1 || w.target != sealedTestTarget || !bytes.Contains(w.data, []byte(sealedTestMarker)) {
			t.Fatalf("%s: volume write = %d calls, target %q", name, w.calls, w.target)
		}
	}
}

// TestRestoreAfterKeyRotation covers Review Focus 2: a backup sealed under a key that has since
// been replaced restores by typing the old passphrase, or by the stored copy of that old key.
func TestRestoreAfterKeyRotation(t *testing.T) {
	oldPass := []byte("old passphrase")
	entry := sealedEntry(t, "bk_old", oldPass)

	rotated := &fakeSealedPort{activeID: "bk_new", active: []byte("new passphrase")}
	w := &recordingWriter{}
	s := &Service{sealedWrite: w.write}
	s.SetSealedSecrets(rotated)
	if applied, err := restoreSealedForTest(s, RestoreBackupInput{SealedPassphrase: string(oldPass)}, entry); err != nil || !applied {
		t.Fatalf("typed old passphrase: applied=%v err=%v", applied, err)
	}

	stillStored := &fakeSealedPort{activeID: "bk_new", active: []byte("new passphrase"), stored: map[string][]byte{"bk_old": oldPass}}
	s.SetSealedSecrets(stillStored)
	if applied, err := restoreSealedForTest(s, RestoreBackupInput{sealedStoredKeyAllowed: true}, entry); err != nil || !applied {
		t.Fatalf("stored old key: applied=%v err=%v", applied, err)
	}
	if len(stillStored.asked) != 1 || stillStored.asked[0] != "bk_old" {
		t.Fatalf("passphrase looked up for %v, want the archive's key id", stillStored.asked)
	}

	s.SetSealedSecrets(rotated)
	if _, err := restoreSealedForTest(s, RestoreBackupInput{sealedStoredKeyAllowed: true}, entry); !errors.Is(err, ErrSealedPassphraseRequired) {
		t.Fatalf("no typed passphrase and old key gone: want ErrSealedPassphraseRequired, got %v", err)
	}
	if w.calls != 2 {
		t.Fatalf("volume written %d times, want 2", w.calls)
	}
}

func TestRestoreSealedWrongPassphraseOrDamage(t *testing.T) {
	entry := sealedEntry(t, "bk_a", []byte("right"))
	w := &recordingWriter{}
	s := &Service{sealedWrite: w.write}
	if _, err := restoreSealedForTest(s, RestoreBackupInput{SealedPassphrase: "wrong"}, entry); !errors.Is(err, ErrSealedPassphraseInvalid) {
		t.Fatalf("wrong passphrase: want ErrSealedPassphraseInvalid, got %v", err)
	}
	if _, err := restoreSealedForTest(s, RestoreBackupInput{SealedPassphrase: "right"}, entry[:len(entry)-3]); err == nil {
		t.Fatal("truncated archive restored")
	}
	if w.calls != 0 {
		t.Fatalf("volume written %d times by a failed restore", w.calls)
	}
	if got := ErrSealedPassphraseInvalid.Error(); got != "wrong passphrase or damaged archive" {
		t.Fatalf("message %q", got)
	}
}

func TestRestoreSkipSealed(t *testing.T) {
	entry := sealedEntry(t, "bk_a", []byte("right"))
	w := &recordingWriter{}
	s := &Service{sealedWrite: w.write}
	applied, err := restoreSealedForTest(s, RestoreBackupInput{SkipSealed: true}, entry)
	if err != nil || applied || w.calls != 0 {
		t.Fatalf("skip: applied=%v err=%v writes=%d", applied, err, w.calls)
	}
}

func TestSealedRestoreOptionsListNoChildren(t *testing.T) {
	entry := sealedEntry(t, "bk_\x1b[31mevil", []byte("right"))
	var outer bytes.Buffer
	tw := tar.NewWriter(&outer)
	manifest := []byte(`{"plan":{"selectedMounts":["/run/secrets"]},"sealedMounts":["/run/secrets"]}`)
	for name, body := range map[string][]byte{"manifest.json": manifest} {
		if err := writeBytes(tw, name, body); err != nil {
			t.Fatal(err)
		}
	}
	if err := writeBytes(tw, backupMountEntryName(sealedTestTarget), entry); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	items, err := restoreArchiveOptions(bytes.NewReader(outer.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("want only the sealed mount row, got %+v", items)
	}
	row := items[0]
	if !row.Sealed || row.Partial || row.Default || row.KeyID != "bk_?[31mevil" {
		t.Fatalf("sealed restore row: %+v", row)
	}
}

func TestSealedSnapshotTargetsExcluded(t *testing.T) {
	s := &Service{}
	plan := &BackupPlan{SelectedMounts: []string{"/data", sealedTestTarget}}
	plan.sealedMounts = map[string]bool{sealedTestTarget: true}
	got := s.resolveSnapshotTargets(context.Background(), plan, &SnapshotConfig{})
	if len(got) != 1 || got[0] != "/data" {
		t.Fatalf("snapshot targets = %v, want only /data", got)
	}
}

// recordedRun creates a run row whose included items name every mount in mounts.
func recordedRun(t *testing.T, s *Service, mounts ...string) string {
	t.Helper()
	included := []string{}
	for _, m := range mounts {
		included = append(included, runItemMountPfx+m)
	}
	run, err := s.createRun(context.Background(), "p1", "env1", "c1", "app", included, included)
	if err != nil {
		t.Fatal(err)
	}
	return run.ID
}

func runIncluded(t *testing.T, s *Service, runID string) []string {
	t.Helper()
	var raw sql.NullString
	if err := s.db.QueryRowContext(context.Background(), `SELECT included_items FROM container_backup_runs WHERE id = ?`, runID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	items, err := decodeRunItems(raw.String)
	if err != nil {
		t.Fatal(err)
	}
	return items
}

func TestSealedSkippedMountNotInRunItems(t *testing.T) {
	s := sealedTestService(t)
	s.SetSealedSecrets(&fakeSealedPort{})
	runID := recordedRun(t, s, "/data", sealedTestTarget)
	captureMounts(t, s, sealedMounts(), []string{"/data", sealedTestTarget}, runID, snapshotHold{})
	for _, item := range runIncluded(t, s, runID) {
		if item == runItemMountPfx+sealedTestTarget {
			t.Fatalf("skipped sealed mount still recorded as included: %v", runIncluded(t, s, runID))
		}
	}
}

// TestSealedParentMountSkipped guards that a plain mount above a sealed volume never carries the
// sealed files into the archive: the daemon's copy of /run would include /run/secrets in plaintext.
func TestSealedParentMountSkipped(t *testing.T) {
	s := sealedTestService(t)
	s.SetSealedSecrets(&fakeSealedPort{activeID: "bk_a", active: []byte("pass-a")})
	mounts := append(sealedMounts(), container.MountPoint{Type: mount.TypeBind, Source: "/host/run", Destination: "/run"})
	runID := recordedRun(t, s, "/run", sealedTestTarget)
	entries := captureMounts(t, s, mounts, []string{"/run", sealedTestTarget}, runID, snapshotHold{})

	if _, ok := entries[backupMountEntryName("/run")]; ok {
		t.Fatal("parent mount of a sealed volume was archived")
	}
	if !bytes.HasPrefix(entries[backupMountEntryName(sealedTestTarget)], []byte("MCHSEAL1")) {
		t.Fatal("sealed mount not archived sealed")
	}
	for name, b := range entries {
		if bytes.Contains(b, []byte(sealedTestMarker)) {
			t.Fatalf("plaintext marker found in archive entry %s", name)
		}
	}
	got := runIncluded(t, s, runID)
	if len(got) != 1 || got[0] != runItemMountPfx+sealedTestTarget {
		t.Fatalf("run items = %v, want only the sealed mount", got)
	}
	if _, ok := sealedBelow("/", map[string]bool{sealedTestTarget: true}); !ok {
		t.Fatal("root mount not seen as above the sealed volume")
	}
	if _, ok := sealedBelow("/run/sec", map[string]bool{sealedTestTarget: true}); ok {
		t.Fatal("sibling prefix treated as a parent")
	}
}

func (f *fakeSealedPort) PendingRematerialise(context.Context, string, string) (bool, error) {
	return false, nil
}

func (f *fakeSealedPort) ClearRematerialise(context.Context, string, string) error { return nil }
