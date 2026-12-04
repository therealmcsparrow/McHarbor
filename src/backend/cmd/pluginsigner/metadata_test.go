// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/catalogtrust"
)

const testCatalogURL = "https://catalog.test.invalid/Plugins"

type metaKeys struct{ root, root2, release, stamp string }

// newCatalogDir writes throwaway keys (the "test-root" pair is a dev/test root only), root/1.json
// and an index, the state `catalog.sh root` and `build` leave behind.
func newCatalogDir(t *testing.T, now time.Time) (string, metaKeys) {
	t.Helper()
	keysDir, dir := t.TempDir(), t.TempDir()
	k := metaKeys{}
	for name, dst := range map[string]*string{"test-root": &k.root, "test-root-2": &k.root2, "release": &k.release, "timestamp": &k.stamp} {
		prefix := filepath.Join(keysDir, name)
		if err := generateKeyPair(prefix); err != nil {
			t.Fatal(err)
		}
		*dst = prefix
	}
	payload := filepath.Join(keysDir, "root-1.payload.json")
	if err := rootInit(payload, 1, testCatalogURL, []string{k.root + ".pub"}, []string{k.release + ".pub"}, []string{k.stamp + ".pub"}, now); err != nil {
		t.Fatal(err)
	}
	if err := rootSign(payload, filepath.Join(dir, "root", "1.json"), []string{k.root + ".key"}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "index.json"), []byte(`[{"slug":"addon-x","versions":[]}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, k
}

type dirFetcher string

func (d dirFetcher) Fetch(_ context.Context, path string) ([]byte, error) {
	b, err := os.ReadFile(filepath.Join(string(d), filepath.FromSlash(path)))
	if errors.Is(err, os.ErrNotExist) {
		return nil, catalogtrust.ErrNotFound
	}
	return b, err
}

// TestMetadataRoundTripIsWhatTheHostAccepts signs a catalog the way catalog.sh index does and
// checks the host's own verifier accepts it.
func TestMetadataRoundTripIsWhatTheHostAccepts(t *testing.T) {
	now := time.Date(2026, 12, 4, 15, 30, 0, 0, time.UTC)
	dir, k := newCatalogDir(t, now)
	if _, err := signSnapshot(dir, k.release+".key", now); err != nil {
		t.Fatal(err)
	}
	if _, err := signTimestamp(dir, k.stamp+".key", now); err != nil {
		t.Fatal(err)
	}
	if _, err := verifyMetadata(dir, anchorFlags{rootPubkey: k.root + ".pub"}, now); err != nil {
		t.Fatalf("verify-metadata: %v", err)
	}
	root, err := os.ReadFile(filepath.Join(dir, "root", "1.json"))
	if err != nil {
		t.Fatal(err)
	}
	v := &catalogtrust.Verifier{Pins: catalogtrust.Pins{Root: root}, Store: newMemStore(), Now: func() time.Time { return now }}
	res, err := v.Refresh(context.Background(), "x", dirFetcher(dir))
	if err != nil || !res.Verified || res.IndexVersion != 202612041530 {
		t.Fatalf("host verifier: err=%v res=%+v", err, res)
	}
}

// TestRefreshSignsOnlyTheTimestamp: a refresh with the timestamp key alone moves the timestamp
// version and expiry and leaves the release-signed snapshot byte for byte.
func TestRefreshSignsOnlyTheTimestamp(t *testing.T) {
	now := time.Date(2026, 12, 4, 15, 30, 0, 0, time.UTC)
	dir, k := newCatalogDir(t, now)
	if _, err := signSnapshot(dir, k.release+".key", now); err != nil {
		t.Fatal(err)
	}
	first, err := signTimestamp(dir, k.stamp+".key", now)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := os.ReadFile(filepath.Join(dir, "snapshot.json"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := signTimestamp(dir, k.stamp+".key", now)
	if err != nil {
		t.Fatal(err)
	}
	if second <= first {
		t.Fatalf("a refresh in the same minute must still raise the version: %d then %d", first, second)
	}
	after, err := os.ReadFile(filepath.Join(dir, "snapshot.json"))
	if err != nil || !bytes.Equal(snap, after) {
		t.Fatal("a timestamp refresh rewrote snapshot.json")
	}
	if _, err := verifyMetadata(dir, anchorFlags{rootPubkey: k.root + ".pub"}, now.Add(catalogtrust.TimestampLifetime-time.Minute)); err != nil {
		t.Fatalf("refreshed catalog: %v", err)
	}
}

// TestVerifyMetadataRefusesTheWrongRole: a timestamp signed with the release key fails verification.
func TestVerifyMetadataRefusesTheWrongRole(t *testing.T) {
	now := time.Date(2026, 12, 4, 15, 30, 0, 0, time.UTC)
	dir, k := newCatalogDir(t, now)
	if _, err := signSnapshot(dir, k.release+".key", now); err != nil {
		t.Fatal(err)
	}
	if _, err := signTimestamp(dir, k.release+".key", now); err != nil {
		t.Fatal(err)
	}
	if _, err := verifyMetadata(dir, anchorFlags{rootPubkey: k.root + ".pub"}, now); !errors.Is(err, catalogtrust.ErrUntrustedKey) {
		t.Fatalf("timestamp by the release key: want ErrUntrustedKey, got %v", err)
	}
}

// TestRootRotationNeedsBothRootKeys: root/2.json signed by the new key alone does not chain.
func TestRootRotationNeedsBothRootKeys(t *testing.T) {
	now := time.Date(2026, 12, 4, 15, 30, 0, 0, time.UTC)
	dir, k := newCatalogDir(t, now)
	payload := filepath.Join(t.TempDir(), "root-2.payload.json")
	if err := rootInit(payload, 2, testCatalogURL, []string{k.root2 + ".pub"}, []string{k.release + ".pub"}, []string{k.stamp + ".pub"}, now); err != nil {
		t.Fatal(err)
	}
	if err := rootSign(payload, filepath.Join(dir, "root", "2.json"), []string{k.root2 + ".key"}); err != nil {
		t.Fatal(err)
	}
	if _, err := signSnapshot(dir, k.release+".key", now); err != nil {
		t.Fatal(err)
	}
	if _, err := signTimestamp(dir, k.stamp+".key", now); err != nil {
		t.Fatal(err)
	}
	if _, err := verifyMetadata(dir, anchorFlags{rootPubkey: k.root + ".pub"}, now); !errors.Is(err, catalogtrust.ErrUntrustedKey) {
		t.Fatalf("root 2 by the new key alone: want ErrUntrustedKey, got %v", err)
	}
	if err := os.Remove(filepath.Join(dir, "root", "2.json")); err != nil {
		t.Fatal(err)
	}
	if err := rootSign(payload, filepath.Join(dir, "root", "2.json"), []string{k.root + ".key", k.root2 + ".key"}); err != nil {
		t.Fatal(err)
	}
	if _, err := signSnapshot(dir, k.release+".key", now); err != nil {
		t.Fatal(err)
	}
	if _, err := signTimestamp(dir, k.stamp+".key", now); err != nil {
		t.Fatal(err)
	}
	summary, err := verifyMetadata(dir, anchorFlags{rootPubkey: k.root + ".pub"}, now)
	if err != nil || !strings.Contains(summary, "root 2") {
		t.Fatalf("root 2 by old and new keys: summary=%q err=%v", summary, err)
	}
}

// TestRootSignRefusesWithoutARootKeyAndOverwrites keeps the offline root key's output from being
// clobbered or produced unsigned.
func TestRootSignRefusesWithoutARootKeyAndOverwrites(t *testing.T) {
	now := time.Date(2026, 12, 4, 15, 30, 0, 0, time.UTC)
	dir, k := newCatalogDir(t, now)
	payload := filepath.Join(t.TempDir(), "p.json")
	if err := rootInit(payload, 1, testCatalogURL, []string{k.root + ".pub"}, []string{k.release + ".pub"}, []string{k.stamp + ".pub"}, now); err != nil {
		t.Fatal(err)
	}
	if err := rootSign(payload, filepath.Join(dir, "root", "9.json"), nil); err == nil {
		t.Fatal("root-sign without a key must fail")
	}
	if err := rootSign(payload, filepath.Join(dir, "root", "1.json"), []string{k.root + ".key"}); err == nil {
		t.Fatal("root-sign must refuse to overwrite a published root")
	}
}

type memStore struct{ m map[string]catalogtrust.State }

func newMemStore() *memStore { return &memStore{m: map[string]catalogtrust.State{}} }

func (s *memStore) Load(_ context.Context, k string) (catalogtrust.State, bool, error) {
	st, ok := s.m[k]
	return st, ok, nil
}

func (s *memStore) Save(_ context.Context, k string, st catalogtrust.State) error {
	s.m[k] = st
	return nil
}

// TestCheckPinRefusesAnExpiringOrBrokenPin is the release gate: a pinned root must verify and
// outlive the next timestamp lifetime, and a floor without a root is a broken build.
func TestCheckPinRefusesAnExpiringOrBrokenPin(t *testing.T) {
	now := time.Date(2026, 12, 4, 15, 30, 0, 0, time.UTC)
	dir, _ := newCatalogDir(t, now)
	trust := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(trust, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("floor", "0\n")
	if _, err := checkPin(trust, false, now); err == nil {
		t.Fatal("no root pinned must fail the release unless allow-unpinned is set")
	}
	if _, err := checkPin(trust, true, now); err != nil {
		t.Fatalf("dev trust list (no root, floor 0) with allow-unpinned: %v", err)
	}
	write("floor", "202612041530\n")
	if _, err := checkPin(trust, false, now); err == nil {
		t.Fatal("a floor without a root must fail")
	}
	root, err := os.ReadFile(filepath.Join(dir, "root", "1.json"))
	if err != nil {
		t.Fatal(err)
	}
	write("root.json", string(root))
	if _, err := checkPin(trust, false, now); err != nil {
		t.Fatalf("fresh pin: %v", err)
	}
	if _, err := checkPin(trust, false, now.Add(catalogtrust.RootLifetime-catalogtrust.TimestampLifetime+time.Hour)); err == nil {
		t.Fatal("a root expiring inside one timestamp lifetime must fail the release")
	}
	write("root.json", "{}")
	if _, err := checkPin(trust, false, now); err == nil {
		t.Fatal("an unreadable pinned root must fail")
	}
}
