// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/catalogtrust"
)

var guardNow = time.Date(2026, 12, 4, 15, 30, 0, 0, time.UTC)

type published struct {
	dir, signedIndex, anchor string
	keys                     metaKeys
}

// signedRow writes files/<slug>-<version>.tar.gz and returns the index row build-plugin.sh and the
// index script would write for it, signed with keyPath.
func signedRow(t *testing.T, dir, slug, version, keyPath, content string) map[string]any {
	t.Helper()
	name := slug + "-" + version + ".tar.gz"
	if err := os.MkdirAll(filepath.Join(dir, "files"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := []byte(content)
	if err := os.WriteFile(filepath.Join(dir, "files", name), body, 0o644); err != nil {
		t.Fatal(err)
	}
	key, err := loadKey(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(body)
	return map[string]any{
		"version":      version,
		"download_url": testCatalogURL + "/files/" + name,
		"checksum":     hex.EncodeToString(sum[:]),
		"signature":    base64.StdEncoding.EncodeToString(ed25519.Sign(key, body)),
		"build":        "202611010000",
	}
}

func writeIndex(t *testing.T, path string, entries []map[string]any) {
	t.Helper()
	raw, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(raw, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

func entry(slug string, rows ...map[string]any) map[string]any {
	vs := make([]any, 0, len(rows))
	for _, r := range rows {
		vs = append(vs, r)
	}
	return map[string]any{"slug": slug, "name": slug, "versions": vs}
}

// publishedCatalog is the state a seed leaves: a published index of two plugins under a signed
// snapshot and timestamp, plus the pinned root (a copy of root/1.json kept outside the catalog).
func publishedCatalog(t *testing.T) published {
	t.Helper()
	dir, k := newCatalogDir(t, guardNow)
	writeIndex(t, filepath.Join(dir, "index.json"), []map[string]any{
		entry("addon-x", signedRow(t, dir, "addon-x", "2026.11.01", k.release+".key", "x 2026.11.01")),
		entry("addon-y", signedRow(t, dir, "addon-y", "2026.11.02", k.release+".key", "y 2026.11.02")),
	})
	if _, err := signSnapshot(dir, k.release+".key", guardNow); err != nil {
		t.Fatal(err)
	}
	if _, err := signTimestamp(dir, k.stamp+".key", guardNow); err != nil {
		t.Fatal(err)
	}
	pin := filepath.Join(t.TempDir(), "root.json")
	root1, err := os.ReadFile(filepath.Join(dir, "root", "1.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pin, root1, 0o644); err != nil {
		t.Fatal(err)
	}
	signed := filepath.Join(t.TempDir(), "index.signed.json")
	idx, err := os.ReadFile(filepath.Join(dir, "index.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(signed, idx, 0o644); err != nil {
		t.Fatal(err)
	}
	return published{dir: dir, signedIndex: signed, anchor: pin, keys: k}
}

func (p published) options(rebuilt ...string) guardOptions {
	return guardOptions{dir: p.dir, signedIndex: p.signedIndex, catalog: testCatalogURL, rebuilt: rebuilt,
		anchor: anchorFlags{trustedRoot: p.anchor}}
}

func (p published) currentIndex(t *testing.T) []map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(p.dir, "index.json"))
	if err != nil {
		t.Fatal(err)
	}
	var out []map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestGuardAcceptsAnUnchangedCatalog(t *testing.T) {
	p := publishedCatalog(t)
	if _, err := guardPublish(p.options()); err != nil {
		t.Fatalf("unchanged catalog: %v", err)
	}
}

func TestGuardAcceptsARebuiltRow(t *testing.T) {
	p := publishedCatalog(t)
	idx := p.currentIndex(t)
	idx[0] = entry("addon-x", signedRow(t, p.dir, "addon-x", "2026.12.01", p.keys.release+".key", "x 2026.12.01"))
	writeIndex(t, filepath.Join(p.dir, "index.json"), idx)
	if _, err := guardPublish(p.options("addon-x")); err != nil {
		t.Fatalf("rebuilt addon-x: %v", err)
	}
}

// TestGuardRefusesATamperedUnbuiltRow is the HIGH finding: a row the run did not build, changed in
// the seeded copy, would otherwise be re-signed by the release key.
func TestGuardRefusesATamperedUnbuiltRow(t *testing.T) {
	p := publishedCatalog(t)
	idx := p.currentIndex(t)
	row := idx[1]["versions"].([]any)[0].(map[string]any)
	row["download_url"] = "https://evil.invalid/addon-y.tar.gz"
	writeIndex(t, filepath.Join(p.dir, "index.json"), idx)
	_, err := guardPublish(p.options("addon-x"))
	if err == nil || !strings.Contains(err.Error(), "addon-y") {
		t.Fatalf("tampered unbuilt addon-y: want a refusal naming it, got %v", err)
	}
}

// TestGuardRefusesAPlantedTarball: a tarball swapped under an unbuilt row changes the checksum the
// index script writes, and a rebuilt row's tarball must carry a release-key signature.
func TestGuardRefusesAPlantedTarball(t *testing.T) {
	p := publishedCatalog(t)
	idx := p.currentIndex(t)
	other := filepath.Join(t.TempDir(), "evil")
	if err := generateKeyPair(other); err != nil {
		t.Fatal(err)
	}
	idx[1] = entry("addon-y", signedRow(t, p.dir, "addon-y", "2026.11.02", other+".key", "planted"))
	writeIndex(t, filepath.Join(p.dir, "index.json"), idx)
	if _, err := guardPublish(p.options()); err == nil {
		t.Fatal("planted tarball under an unbuilt row: want a refusal")
	}
	if _, err := guardPublish(p.options("addon-y")); err == nil || !strings.Contains(err.Error(), "release key") {
		t.Fatalf("planted tarball under a rebuilt row: want a release-key refusal, got %v", err)
	}
}

// withARM64 adds the row's linux/arm64 build, signed with keyPath, the way catalog_entry.py writes it.
func withARM64(t *testing.T, row map[string]any, dir, slug, version, keyPath, content string) map[string]any {
	t.Helper()
	arm := signedRow(t, dir, slug, version+"-linux-arm64", keyPath, content)
	delete(arm, "version")
	row["platform"] = "linux/amd64"
	row["platforms"] = map[string]any{"linux/arm64": arm}
	return row
}

// TestGuardChecksEveryPlatformBuild: the ARM64 build of a row is held to the same signature,
// checksum and address as the row itself, and a rebuild may not drop a build the index already has.
func TestGuardChecksEveryPlatformBuild(t *testing.T) {
	p := publishedCatalog(t)
	index := filepath.Join(p.dir, "index.json")
	const v = "2026.12.01"
	release := p.keys.release + ".key"
	row := func(armKey string) map[string]any {
		return withARM64(t, signedRow(t, p.dir, "addon-x", v, release, "x"), p.dir, "addon-x", v, armKey, "x arm")
	}
	publish := func(r map[string]any) error {
		idx := p.currentIndex(t)
		idx[0] = entry("addon-x", r)
		writeIndex(t, index, idx)
		_, err := guardPublish(p.options("addon-x"))
		return err
	}
	if err := publish(row(release)); err != nil {
		t.Fatalf("a row with both builds: %v", err)
	}
	other := filepath.Join(t.TempDir(), "evil")
	if err := generateKeyPair(other); err != nil {
		t.Fatal(err)
	}
	if err := publish(row(other + ".key")); err == nil || !strings.Contains(err.Error(), "release key") {
		t.Fatalf("ARM64 build signed by another key: want a release-key refusal, got %v", err)
	}
	bad := row(release)
	bad["platforms"].(map[string]any)["linux/arm64"].(map[string]any)["download_url"] = "https://evil.invalid/x.tar.gz"
	if err := publish(bad); err == nil || !strings.Contains(err.Error(), "download_url") {
		t.Fatalf("ARM64 build from another address: want a refusal, got %v", err)
	}
	if err := publish(row(release)); err != nil {
		t.Fatal(err)
	}
	signed, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.signedIndex, signed, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := signSnapshot(p.dir, release, guardNow); err != nil {
		t.Fatal(err)
	}
	if _, err := signTimestamp(p.dir, p.keys.stamp+".key", guardNow); err != nil {
		t.Fatal(err)
	}
	if err := publish(signedRow(t, p.dir, "addon-x", "2026.12.02", release, "amd64 only")); err == nil || !strings.Contains(err.Error(), "linux/arm64") {
		t.Fatalf("a rebuild without the ARM64 build: want a refusal naming it, got %v", err)
	}
}

func TestGuardRefusesARollback(t *testing.T) {
	p := publishedCatalog(t)
	idx := p.currentIndex(t)
	idx[0] = entry("addon-x", signedRow(t, p.dir, "addon-x", "2026.10.01", p.keys.release+".key", "x old"))
	writeIndex(t, filepath.Join(p.dir, "index.json"), idx)
	if _, err := guardPublish(p.options("addon-x")); err == nil || !strings.Contains(err.Error(), "rollback") {
		t.Fatalf("addon-x 2026.10.01 below the signed 2026.11.01: want a rollback refusal, got %v", err)
	}
}

func TestGuardRefusesARemovedEntry(t *testing.T) {
	p := publishedCatalog(t)
	writeIndex(t, filepath.Join(p.dir, "index.json"), p.currentIndex(t)[:1])
	if _, err := guardPublish(p.options("addon-x")); err == nil {
		t.Fatal("addon-y dropped from the index: want a refusal")
	}
}

// TestGuardRefusesATamperedPublishedIndex: the seeded index must be the one the published
// snapshot signed, so a tampered seed is caught before anything is compared against it.
func TestGuardRefusesATamperedPublishedIndex(t *testing.T) {
	p := publishedCatalog(t)
	raw, err := os.ReadFile(p.signedIndex)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.signedIndex, append(raw, ' '), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := guardPublish(p.options()); err == nil {
		t.Fatal("seeded index that no longer matches snapshot.json: want a refusal")
	}
}

func TestGuardRefusesASnapshotBelowTheFloorOrTheTimestamp(t *testing.T) {
	p := publishedCatalog(t)
	o := p.options()
	o.floor = 999999999999
	if _, err := guardPublish(o); err == nil {
		t.Fatal("snapshot below the pinned floor: want a refusal")
	}
	snap, err := os.ReadFile(filepath.Join(p.dir, "snapshot.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := signSnapshot(p.dir, p.keys.release+".key", guardNow); err != nil {
		t.Fatal(err)
	}
	if _, err := signTimestamp(p.dir, p.keys.stamp+".key", guardNow); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.dir, "snapshot.json"), snap, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := guardPublish(p.options()); err == nil || !strings.Contains(err.Error(), "rollback") {
		t.Fatalf("older snapshot than timestamp.json names: want a rollback refusal, got %v", err)
	}
}

func TestGuardNeedsAnAnchor(t *testing.T) {
	p := publishedCatalog(t)
	o := p.options()
	o.anchor = anchorFlags{}
	if _, err := guardPublish(o); err == nil || !strings.Contains(err.Error(), "--root-pubkey") {
		t.Fatalf("no pinned root and no operator root: want a refusal naming --root-pubkey, got %v", err)
	}
	o.anchor = anchorFlags{rootPubkey: p.keys.root2 + ".pub"}
	if _, err := guardPublish(o); err == nil {
		t.Fatal("root/1.json not signed by the operator's root key: want a refusal")
	}
	o.anchor = anchorFlags{rootPubkey: p.keys.root + ".pub"}
	if _, err := guardPublish(o); err != nil {
		t.Fatalf("root/1.json signed by the operator's root key: %v", err)
	}
}

func TestGuardFirstSignedPublishIsExplicit(t *testing.T) {
	p := publishedCatalog(t)
	for _, f := range []string{"snapshot.json", "timestamp.json"} {
		if err := os.Remove(filepath.Join(p.dir, f)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := guardPublish(p.options()); err == nil {
		t.Fatal("no published snapshot.json: want a refusal without -first-signed-publish")
	}
	o := p.options()
	o.firstSigned = true
	if _, err := guardPublish(o); err != nil {
		t.Fatalf("first signed publish: %v", err)
	}
}

// TestVerifyMetadataStartsFromTheAnchor: a catalog whose root/1.json was swapped for an attacker's
// self-signed root verifies from root/1.json, and must not from the pinned root.
func TestVerifyMetadataStartsFromTheAnchor(t *testing.T) {
	p := publishedCatalog(t)
	evil := filepath.Join(t.TempDir(), "evil")
	if err := generateKeyPair(evil); err != nil {
		t.Fatal(err)
	}
	payload := filepath.Join(t.TempDir(), "root.json")
	if err := rootInit(payload, 1, testCatalogURL, []string{evil + ".pub"}, []string{evil + ".pub"}, []string{evil + ".pub"}, guardNow); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(p.dir, "root", "1.json")); err != nil {
		t.Fatal(err)
	}
	if err := rootSign(payload, filepath.Join(p.dir, "root", "1.json"), []string{evil + ".key"}); err != nil {
		t.Fatal(err)
	}
	if _, err := signSnapshot(p.dir, evil+".key", guardNow); err != nil {
		t.Fatal(err)
	}
	if _, err := signTimestamp(p.dir, evil+".key", guardNow); err != nil {
		t.Fatal(err)
	}
	if _, err := verifyMetadata(p.dir, anchorFlags{trustedRoot: p.anchor}, guardNow); err == nil {
		t.Fatal("attacker root/1.json: verify-metadata from the pinned root must refuse")
	}
	if _, err := verifyMetadata(p.dir, anchorFlags{}, guardNow); err == nil {
		t.Fatal("verify-metadata with no anchor must refuse")
	}
}

func rootEnvelope(t *testing.T, version int64, catalog string, threshold int, roots []string, release, stamp string, signers ...string) []byte {
	t.Helper()
	p := catalogtrust.RootPayload{Type: "root", Version: version, Expires: guardNow.Add(catalogtrust.RootLifetime).Format(time.RFC3339),
		Catalog: catalog, Keys: map[string]catalogtrust.KeyDecl{}, Roles: map[string]catalogtrust.RoleDecl{}}
	add := func(role string, th int, prefixes ...string) {
		decl := catalogtrust.RoleDecl{Threshold: th}
		for _, prefix := range prefixes {
			keys, err := loadTrustKeys(prefix + ".pub")
			if err != nil {
				t.Fatal(err)
			}
			id := catalogtrust.KeyID(keys[0])
			p.Keys[id] = catalogtrust.KeyDecl{Ed25519: base64.StdEncoding.EncodeToString(keys[0])}
			decl.KeyIDs = append(decl.KeyIDs, id)
		}
		p.Roles[role] = decl
	}
	add(catalogtrust.RoleRoot, threshold, roots...)
	add(catalogtrust.RoleRelease, 1, release)
	add(catalogtrust.RoleTimestamp, 1, stamp)
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	privs := make([]ed25519.PrivateKey, 0, len(signers))
	for _, s := range signers {
		k, err := loadKey(s + ".key")
		if err != nil {
			t.Fatal(err)
		}
		privs = append(privs, k)
	}
	env, err := catalogtrust.SignEnvelope(catalogtrust.RootPayloadType, raw, privs...)
	if err != nil {
		t.Fatal(err)
	}
	return env
}

// TestSelfVerifiedRootChecksItsSignatures: a flipped signature byte and a root threshold of two
// with one signature are both refused; two signatures pass.
func TestSelfVerifiedRootChecksItsSignatures(t *testing.T) {
	_, k := newCatalogDir(t, guardNow)
	good := rootEnvelope(t, 1, testCatalogURL, 1, []string{k.root}, k.release, k.stamp, k.root)
	if _, err := catalogtrust.SelfVerifiedRoot(good); err != nil {
		t.Fatalf("well-signed root: %v", err)
	}
	var env catalogtrust.Envelope
	if err := json.Unmarshal(good, &env); err != nil {
		t.Fatal(err)
	}
	sig, err := base64.StdEncoding.DecodeString(env.Signatures[0].Sig)
	if err != nil {
		t.Fatal(err)
	}
	sig[0] ^= 0xff
	env.Signatures[0].Sig = base64.StdEncoding.EncodeToString(sig)
	bad, err := json.Marshal(env)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := catalogtrust.SelfVerifiedRoot(bad); !errors.Is(err, catalogtrust.ErrTrustUnreadable) {
		t.Fatalf("flipped root signature: want ErrTrustUnreadable, got %v", err)
	}
	one := rootEnvelope(t, 1, testCatalogURL, 2, []string{k.root, k.root2}, k.release, k.stamp, k.root)
	if _, err := catalogtrust.SelfVerifiedRoot(one); err == nil {
		t.Fatal("threshold 2 with one signature: want a refusal")
	}
	dup := rootEnvelope(t, 1, testCatalogURL, 2, []string{k.root, k.root2}, k.release, k.stamp, k.root, k.root)
	if _, err := catalogtrust.SelfVerifiedRoot(dup); err == nil {
		t.Fatal("threshold 2 with the same key twice: want a refusal")
	}
	two := rootEnvelope(t, 1, testCatalogURL, 2, []string{k.root, k.root2}, k.release, k.stamp, k.root, k.root2)
	if _, err := catalogtrust.SelfVerifiedRoot(two); err != nil {
		t.Fatalf("threshold 2 with two signatures: %v", err)
	}
}

// TestNextRootStepsByOneOnTheSameCatalog: root 3 after root 1, and a root naming another catalog,
// are refused even when correctly signed by old and new keys.
func TestNextRootStepsByOneOnTheSameCatalog(t *testing.T) {
	_, k := newCatalogDir(t, guardNow)
	r1, err := catalogtrust.SelfVerifiedRoot(rootEnvelope(t, 1, testCatalogURL, 1, []string{k.root}, k.release, k.stamp, k.root))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := catalogtrust.NextRoot(r1, rootEnvelope(t, 2, testCatalogURL, 1, []string{k.root2}, k.release, k.stamp, k.root, k.root2)); err != nil {
		t.Fatalf("root 2: %v", err)
	}
	if _, err := catalogtrust.NextRoot(r1, rootEnvelope(t, 3, testCatalogURL, 1, []string{k.root2}, k.release, k.stamp, k.root, k.root2)); err == nil {
		t.Fatal("root 3 directly after root 1: want a refusal")
	}
	if _, err := catalogtrust.NextRoot(r1, rootEnvelope(t, 2, "https://other.invalid/Plugins", 1, []string{k.root2}, k.release, k.stamp, k.root, k.root2)); err == nil {
		t.Fatal("root 2 naming another catalog: want a refusal")
	}
}

// TestLoadKeyKeepsASeedEndingInWhitespace: a random seed whose last byte is 0x0a or 0x20 is key
// material, not editor whitespace; trimming it made about one generated key in 64 unusable.
func TestLoadKeyKeepsASeedEndingInWhitespace(t *testing.T) {
	for _, last := range []byte{'\n', ' ', '\r', '\t'} {
		seed := bytes.Repeat([]byte{7}, ed25519.SeedSize)
		seed[len(seed)-1] = last
		path := filepath.Join(t.TempDir(), "k.key")
		if err := os.WriteFile(path, seed, 0o600); err != nil {
			t.Fatal(err)
		}
		k, err := loadKey(path)
		if err != nil || !bytes.Equal(k.Seed(), seed) {
			t.Fatalf("seed ending in %#x: err=%v", last, err)
		}
		if err := os.WriteFile(path, append(append([]byte{}, seed...), '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
		if k, err := loadKey(path); err != nil || !bytes.Equal(k.Seed(), seed) {
			t.Fatalf("seed ending in %#x plus an editor newline: err=%v", last, err)
		}
	}
}
