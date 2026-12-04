// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package plugins

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func sbomKeys(seed byte) (ed25519.PublicKey, ed25519.PrivateKey) {
	s := make([]byte, ed25519.SeedSize)
	for i := range s {
		s[i] = seed
	}
	priv := ed25519.NewKeyFromSeed(s)
	return priv.Public().(ed25519.PublicKey), priv
}

// signedSBOM builds an SBOM document bound to tarballSum and the row that lists it, signed by priv.
func signedSBOM(t *testing.T, priv ed25519.PrivateKey, tarballSum string) ([]byte, PluginVersion) {
	t.Helper()
	doc, err := json.Marshal(map[string]any{
		"spdxVersion": "SPDX-2.3",
		"packages": []any{
			map[string]any{"SPDXID": "SPDXRef-Package-demo", "name": "demo", "versionInfo": "2026.12.01",
				"packageFileName": "demo-2026.12.01.tar.gz",
				"checksums":       []any{map[string]any{"algorithm": "SHA256", "checksumValue": tarballSum}}},
			map[string]any{"SPDXID": "SPDXRef-Package-go-x", "name": "example.com/x", "versionInfo": "v1.2.3",
				"externalRefs": []any{map[string]any{"referenceType": "purl", "referenceLocator": "pkg:golang/example.com/x@v1.2.3"}}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	v := PluginVersion{
		Version: "2026.12.01", DownloadURL: "https://example.invalid/files/demo-2026.12.01.tar.gz",
		Checksum: tarballSum, SBOMURL: "https://example.invalid/files/demo-2026.12.01.tar.gz.spdx.json",
		SBOMSHA256:    hexSum(doc),
		SBOMSignature: base64.StdEncoding.EncodeToString(ed25519.Sign(priv, doc)),
	}
	return doc, v
}

func TestVerifySBOM(t *testing.T) {
	pubA, privA := sbomKeys(1)
	pubB, _ := sbomKeys(2)
	sum := hexSum([]byte("tarball"))
	doc, v := signedSBOM(t, privA, sum)

	if err := VerifySBOM(doc, "demo", v, []ed25519.PublicKey{pubB, pubA}); err != nil {
		t.Fatalf("a correctly signed SBOM was refused: %v", err)
	}

	if err := VerifySBOM(doc, "demo", v, []ed25519.PublicKey{pubB}); !errors.Is(err, ErrSBOMSignature) {
		t.Errorf("signature by a key outside the release set: err = %v, want ErrSBOMSignature", err)
	}
	if err := VerifySBOM(append([]byte{' '}, doc...), "demo", v, []ed25519.PublicKey{pubA}); !errors.Is(err, ErrSBOMHash) {
		t.Errorf("SBOM bytes that differ from sbom_sha256: err = %v, want ErrSBOMHash", err)
	}

	other := v
	other.Checksum = hexSum([]byte("another tarball"))
	if err := VerifySBOM(doc, "demo", other, []ed25519.PublicKey{pubA}); !errors.Is(err, ErrSBOMTarball) {
		t.Errorf("SBOM bound to a different tarball: err = %v, want ErrSBOMTarball", err)
	}
	other.Checksum = ""
	if err := VerifySBOM(doc, "demo", other, []ed25519.PublicKey{pubA}); !errors.Is(err, ErrSBOMTarball) {
		t.Errorf("row without a checksum: err = %v, want ErrSBOMTarball", err)
	}
	renamed := v
	renamed.DownloadURL = "https://example.invalid/files/other-2026.12.01.tar.gz"
	if err := VerifySBOM(doc, "demo", renamed, []ed25519.PublicKey{pubA}); !errors.Is(err, ErrSBOMTarball) {
		t.Errorf("SBOM naming another file: err = %v, want ErrSBOMTarball", err)
	}
	if err := VerifySBOM([]byte("{"), "demo", PluginVersion{SBOMSHA256: hexSum([]byte("{")), SBOMSignature: v.SBOMSignature}, []ed25519.PublicKey{pubA}); err == nil {
		t.Error("a malformed document was accepted")
	}
}

func TestSBOMPackagesSkipsTheRoot(t *testing.T) {
	_, priv := sbomKeys(1)
	doc, _ := signedSBOM(t, priv, hexSum([]byte("t")))
	pkgs, err := SBOMPackages(doc, "demo")
	if err != nil {
		t.Fatal(err)
	}
	if len(pkgs) != 1 || pkgs[0].Name != "example.com/x" || pkgs[0].Version != "v1.2.3" || pkgs[0].PURL != "pkg:golang/example.com/x@v1.2.3" {
		t.Fatalf("packages = %+v, want only the dependency with its purl", pkgs)
	}
}

type sbomHarness struct {
	v       *sbomVerifier
	fetches atomic.Int32
	body    []byte
	verifed bool
	keys    []ed25519.PublicKey
}

func newSBOMHarness(keys []ed25519.PublicKey, verified bool, body []byte) *sbomHarness {
	h := &sbomHarness{body: body, verifed: verified, keys: keys}
	h.v = newSBOMVerifier(func(context.Context, string) ([]byte, error) {
		h.fetches.Add(1)
		return h.body, nil
	}, func(string) ([]ed25519.PublicKey, bool) { return h.keys, h.verifed })
	return h
}

func (h *sbomHarness) settle(t *testing.T, slug string, v PluginVersion) string {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if st := h.v.state(context.Background(), slug, v); st != SBOMPending {
			return st
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the background check never settled")
	return ""
}

func TestSBOMStateIsHostVerifiedAndNeverBlocks(t *testing.T) {
	pub, priv := sbomKeys(1)
	doc, v := signedSBOM(t, priv, hexSum([]byte("tarball")))

	h := newSBOMHarness([]ed25519.PublicKey{pub}, true, doc)
	if got := h.v.state(context.Background(), "demo", v); got != SBOMPending {
		t.Fatalf("first read = %q, want pending: the request must not wait for the fetch", got)
	}
	if got := h.settle(t, "demo", v); got != SBOMVerified {
		t.Fatalf("settled = %q, want verified", got)
	}
	n := h.fetches.Load()
	for i := 0; i < 3; i++ {
		h.v.state(context.Background(), "demo", v)
	}
	if h.fetches.Load() != n {
		t.Errorf("a settled verdict was fetched again (%d -> %d)", n, h.fetches.Load())
	}

	tampered := newSBOMHarness([]ed25519.PublicKey{pub}, true, append([]byte(" "), doc...))
	tampered.v.state(context.Background(), "demo", v)
	if got := tampered.settle(t, "demo", v); got != SBOMInvalid {
		t.Errorf("tampered SBOM = %q, want invalid", got)
	}

	unverifiedIndex := newSBOMHarness([]ed25519.PublicKey{pub}, false, doc)
	if got := unverifiedIndex.v.state(context.Background(), "demo", v); got != SBOMUnverified || unverifiedIndex.fetches.Load() != 0 {
		t.Errorf("a source whose index is not verified: state %q after %d fetches, want unverified and none", got, unverifiedIndex.fetches.Load())
	}
	if got := h.v.state(context.Background(), "demo", PluginVersion{Version: "1"}); got != SBOMAbsent {
		t.Errorf("row without an SBOM = %q, want absent", got)
	}
}

func TestAnnotateSBOMIgnoresAStateTheCatalogSupplied(t *testing.T) {
	h := newSBOMHarness(nil, false, nil)
	entries := []PluginEntry{{Slug: "demo", Versions: []PluginVersion{{Version: "2026.12.01", SBOMState: SBOMVerified}}}}
	out := h.v.annotate(context.Background(), entries)
	if got := out[0].Versions[0].SBOMState; got != SBOMAbsent {
		t.Fatalf("state = %q: a catalog file must not be able to claim verification", got)
	}
	if entries[0].Versions[0].SBOMState != SBOMVerified {
		t.Error("annotate rewrote the caller's slice instead of copying it")
	}
}

func TestSBOMReportNamesTheReason(t *testing.T) {
	pub, priv := sbomKeys(1)
	doc, v := signedSBOM(t, priv, hexSum([]byte("tarball")))
	h := newSBOMHarness([]ed25519.PublicKey{pub}, true, doc)

	r, err := h.v.report(context.Background(), "demo", v)
	if err != nil || r.State != SBOMVerified || r.PackageCount != 1 || r.Packages[0].Name != "example.com/x" {
		t.Fatalf("report = %+v, %v; want verified with the one dependency", r, err)
	}

	h.body = append([]byte(" "), doc...)
	if r, err = h.v.report(context.Background(), "demo", v); err != nil || r.State != SBOMInvalid || r.Reason != "hash_mismatch" {
		t.Fatalf("tampered report = %+v, %v; want invalid with reason hash_mismatch", r, err)
	}

	h.verifed = false
	if r, err = h.v.report(context.Background(), "demo", v); err != nil || r.State != SBOMUnverified || r.PackageCount != 0 {
		t.Fatalf("unverified source report = %+v", r)
	}
}

// TestServiceSBOMFailsClosedWithoutAVerifiedIndex: a Service that holds no verified index must never
// call an SBOM verified, however well the document is signed.
func TestServiceSBOMFailsClosedWithoutAVerifiedIndex(t *testing.T) {
	_, priv := sbomKeys(1)
	_, v := signedSBOM(t, priv, hexSum([]byte("tarball")))
	svc := &Service{}
	if got := svc.sboms().state(context.Background(), "demo", v); got != SBOMUnverified {
		t.Fatalf("state = %q, want unverified", got)
	}
}
