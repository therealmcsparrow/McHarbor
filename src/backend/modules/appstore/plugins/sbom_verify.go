// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package plugins

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"
)

// The five states a release's SBOM can be in, as this host judges it; the Store renders them and never decides.
const (
	SBOMVerified   = "verified"
	SBOMInvalid    = "invalid"
	SBOMPending    = "pending"
	SBOMUnverified = "unverified"
	SBOMAbsent     = "absent"
)

// Reasons VerifySBOM refuses a document, each a distinct sentinel so a caller reports which half failed.
var (
	ErrSBOMHash      = errors.New("sbom does not match its sbom_sha256")
	ErrSBOMSignature = errors.New("sbom signature is not by a release key")
	ErrSBOMTarball   = errors.New("sbom is not bound to this release's tarball")
	ErrSBOMMalformed = errors.New("sbom is not a readable SPDX document")
)

const (
	sbomMaxBytes     = 8 << 20
	sbomFetchTimeout = 30 * time.Second
	sbomConcurrency  = 8
)

type spdxDoc struct {
	SpdxVersion string `json:"spdxVersion"`
	Packages    []struct {
		ID              string `json:"SPDXID"`
		Name            string `json:"name"`
		Version         string `json:"versionInfo"`
		PackageFileName string `json:"packageFileName"`
		Checksums       []struct {
			Algorithm string `json:"algorithm"`
			Value     string `json:"checksumValue"`
		} `json:"checksums"`
		ExternalRefs []struct {
			Type    string `json:"referenceType"`
			Locator string `json:"referenceLocator"`
		} `json:"externalRefs"`
	} `json:"packages"`
}

func parseSPDX(doc []byte) (spdxDoc, error) {
	var d spdxDoc
	if err := json.Unmarshal(doc, &d); err != nil || !strings.HasPrefix(d.SpdxVersion, "SPDX-2.") {
		return spdxDoc{}, ErrSBOMMalformed
	}
	return d, nil
}

// VerifySBOM accepts doc only when its hash is the row's sbom_sha256, a release key signed it, and its root
// package names this tarball with the row's checksum, so no pairing is taken from the index alone.
func VerifySBOM(doc []byte, slug string, v PluginVersion, keys []ed25519.PublicKey) error {
	sum := sha256.Sum256(doc)
	want, err := hex.DecodeString(strings.ToLower(v.SBOMSHA256))
	if err != nil || subtle.ConstantTimeCompare(sum[:], want) != 1 {
		return ErrSBOMHash
	}
	sig, err := base64.StdEncoding.DecodeString(v.SBOMSignature)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return ErrSBOMSignature
	}
	signed := false
	for _, k := range keys {
		if len(k) == ed25519.PublicKeySize && ed25519.Verify(k, doc, sig) {
			signed = true
			break
		}
	}
	if !signed {
		return ErrSBOMSignature
	}
	d, err := parseSPDX(doc)
	if err != nil {
		return err
	}
	for _, p := range d.Packages {
		if p.ID != "SPDXRef-Package-"+slug {
			continue
		}
		if p.PackageFileName != path.Base(v.DownloadURL) || v.Checksum == "" {
			return ErrSBOMTarball
		}
		for _, c := range p.Checksums {
			if c.Algorithm == "SHA256" && strings.EqualFold(c.Value, v.Checksum) {
				return nil
			}
		}
		return ErrSBOMTarball
	}
	return ErrSBOMTarball
}

// SBOMPackage is one dependency an SBOM lists.
type SBOMPackage struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
	PURL    string `json:"purl,omitempty"`
}

// SBOMPackages lists the dependencies in doc without the release's own root package or syft's scan-directory package.
func SBOMPackages(doc []byte, slug string) ([]SBOMPackage, error) {
	d, err := parseSPDX(doc)
	if err != nil {
		return nil, err
	}
	out := make([]SBOMPackage, 0, len(d.Packages))
	for _, p := range d.Packages {
		if p.ID == "SPDXRef-Package-"+slug || strings.HasPrefix(p.ID, "SPDXRef-Package-Directory") || p.Name == "" {
			continue
		}
		pkg := SBOMPackage{Name: p.Name, Version: p.Version}
		for _, r := range p.ExternalRefs {
			if r.Type == "purl" {
				pkg.PURL = r.Locator
				break
			}
		}
		out = append(out, pkg)
	}
	return out, nil
}

// fetchSBOM downloads an SBOM through the egress-guarded client, https only and size capped.
func fetchSBOM(ctx context.Context, url string) ([]byte, error) {
	if !strings.HasPrefix(url, "https://") {
		return nil, fmt.Errorf("sbom url %q is not https", url)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("sbom: build request: %w", err)
	}
	resp, err := remoteHTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("sbom: GET %s: %w", url, err)
	}
	defer func() {
		if cerr := resp.Body.Close(); cerr != nil {
			slog.Debug("sbom: closing response body failed", "error", cerr)
		}
	}()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("sbom: GET %s: %s", url, resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, sbomMaxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("sbom: read body: %w", err)
	}
	if len(body) > sbomMaxBytes {
		return nil, fmt.Errorf("sbom: body exceeds %d bytes", sbomMaxBytes)
	}
	return body, nil
}

// sbomVerifier keeps the host's verdict per SBOM. A verdict is keyed by the immutable sbom_sha256 plus what it
// is judged against, so a settled one is never fetched twice, and a request never waits for a fetch.
type sbomVerifier struct {
	fetch   func(ctx context.Context, url string) ([]byte, error)
	keysFor func(downloadURL string) ([]ed25519.PublicKey, bool)

	mu       sync.Mutex
	verdicts map[string]string
	inflight map[string]struct{}
	sem      chan struct{}
}

func newSBOMVerifier(fetch func(context.Context, string) ([]byte, error), keysFor func(string) ([]ed25519.PublicKey, bool)) *sbomVerifier {
	return &sbomVerifier{fetch: fetch, keysFor: keysFor, verdicts: map[string]string{},
		inflight: map[string]struct{}{}, sem: make(chan struct{}, sbomConcurrency)}
}

func verdictKey(slug string, v PluginVersion, keys []ed25519.PublicKey) string {
	var b bytes.Buffer
	b.WriteString(slug + "|" + v.SBOMSHA256 + "|" + v.Checksum + "|" + v.SBOMSignature + "|" + path.Base(v.DownloadURL))
	for _, k := range keys {
		b.WriteString("|" + hex.EncodeToString(k))
	}
	return b.String()
}

// state returns the cached verdict for v, or pending after starting one bounded, single-flight background check.
func (c *sbomVerifier) state(ctx context.Context, slug string, v PluginVersion) string {
	if v.SBOMURL == "" {
		return SBOMAbsent
	}
	keys, ok := c.keysFor(v.DownloadURL)
	if !ok {
		return SBOMUnverified
	}
	key := verdictKey(slug, v, keys)
	c.mu.Lock()
	defer c.mu.Unlock()
	if s, done := c.verdicts[key]; done {
		return s
	}
	if _, running := c.inflight[key]; !running {
		c.inflight[key] = struct{}{}
		// goroutine lifecycle: ends when the 30 s fetch settles; concurrency is bounded by c.sem.
		go c.run(ctx, key, slug, v, keys)
	}
	return SBOMPending
}

func (c *sbomVerifier) run(ctx context.Context, key, slug string, v PluginVersion, keys []ed25519.PublicKey) {
	c.sem <- struct{}{}
	defer func() { <-c.sem }()
	// The check must outlive the request that started it, so it keeps the request's values but not its cancellation.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), sbomFetchTimeout)
	defer cancel()
	verdict := SBOMInvalid
	if doc, err := c.fetch(ctx, v.SBOMURL); err == nil && VerifySBOM(doc, slug, v, keys) == nil {
		verdict = SBOMVerified
	}
	c.mu.Lock()
	c.verdicts[key] = verdict
	delete(c.inflight, key)
	c.mu.Unlock()
}

// annotate returns entries with every version's SBOMState set by this host, ignoring whatever a catalog file claimed.
func (c *sbomVerifier) annotate(ctx context.Context, entries []PluginEntry) []PluginEntry {
	out := make([]PluginEntry, len(entries))
	for i, e := range entries {
		vs := make([]PluginVersion, len(e.Versions))
		for j, v := range e.Versions {
			v.SBOMState = c.state(ctx, e.Slug, v)
			vs[j] = v
		}
		e.Versions = vs
		e.SBOMState = ""
		if len(vs) > 0 {
			e.SBOMState = vs[0].SBOMState
		}
		out[i] = e
	}
	return out
}

// SBOMReport is the host's synchronous verdict on one release's SBOM, with its dependency list.
type SBOMReport struct {
	Slug         string        `json:"slug"`
	Version      string        `json:"version"`
	State        string        `json:"state"`
	Reason       string        `json:"reason,omitempty"`
	TarballSHA   string        `json:"tarball_sha256,omitempty"`
	SBOMSHA      string        `json:"sbom_sha256,omitempty"`
	SBOMURL      string        `json:"sbom_url,omitempty"`
	PackageCount int           `json:"package_count"`
	Packages     []SBOMPackage `json:"packages"`
}

// reasonOf maps a verification failure to the short key the CLI and the Store print.
func reasonOf(err error) string {
	switch {
	case errors.Is(err, ErrSBOMHash):
		return "hash_mismatch"
	case errors.Is(err, ErrSBOMSignature):
		return "signature"
	case errors.Is(err, ErrSBOMTarball):
		return "tarball_mismatch"
	case errors.Is(err, ErrSBOMMalformed):
		return "malformed"
	}
	return "unreadable"
}

// report verifies v now, waiting for the fetch, for the operator who asked to see the SBOM.
func (c *sbomVerifier) report(ctx context.Context, slug string, v PluginVersion) (SBOMReport, error) {
	r := SBOMReport{Slug: slug, Version: v.Version, SBOMURL: v.SBOMURL, TarballSHA: v.Checksum,
		SBOMSHA: v.SBOMSHA256, Packages: []SBOMPackage{}}
	if v.SBOMURL == "" {
		r.State = SBOMAbsent
		return r, nil
	}
	keys, ok := c.keysFor(v.DownloadURL)
	if !ok {
		r.State = SBOMUnverified
		return r, nil
	}
	fctx, cancel := context.WithTimeout(ctx, sbomFetchTimeout)
	defer cancel()
	doc, err := c.fetch(fctx, v.SBOMURL)
	if err != nil {
		return r, fmt.Errorf("fetching sbom for %s@%s: %w", slug, v.Version, err)
	}
	if err := VerifySBOM(doc, slug, v, keys); err != nil {
		r.State, r.Reason = SBOMInvalid, reasonOf(err)
		return r, nil
	}
	r.State = SBOMVerified
	if pkgs, err := SBOMPackages(doc, slug); err == nil {
		r.PackageCount = len(pkgs)
		if len(pkgs) > 1000 {
			pkgs = pkgs[:1000]
		}
		r.Packages = pkgs
	}
	return r, nil
}
