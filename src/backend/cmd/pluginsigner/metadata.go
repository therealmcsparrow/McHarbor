// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/catalogtrust"
)

// minuteVersion is the yyyyMMddHHmm integer every snapshot and timestamp version is built from.
func minuteVersion(now time.Time) int64 {
	v, err := strconv.ParseInt(now.UTC().Format("200601021504"), 10, 64)
	if err != nil {
		return 0
	}
	return v
}

// nextVersion is the signing minute, forced above the published version so two signings inside one
// minute, or a clock behind the last publisher, still move forward.
func nextVersion(now time.Time, previous int64) int64 {
	return max(minuteVersion(now), previous+1)
}

// stringList is a repeatable flag.
type stringList []string

func (s *stringList) String() string { return strings.Join(*s, ",") }

// Set appends one occurrence.
func (s *stringList) Set(v string) error {
	*s = append(*s, v)
	return nil
}

func (s stringList) first() string {
	if len(s) == 0 {
		return ""
	}
	return s[0]
}

// rootInit writes an unsigned root payload listing the given public keys (PEM files) per role.
func rootInit(out string, version int64, catalog string, rootPubs, releasePubs, timestampPubs []string, now time.Time) error {
	if version < 1 {
		return errors.New("-root-init needs -version >= 1")
	}
	p := catalogtrust.RootPayload{Type: "root", Version: version, Expires: now.UTC().Add(catalogtrust.RootLifetime).Format(time.RFC3339),
		Catalog: strings.TrimRight(catalog, "/"), Keys: map[string]catalogtrust.KeyDecl{}, Roles: map[string]catalogtrust.RoleDecl{}}
	for role, paths := range map[string][]string{catalogtrust.RoleRoot: rootPubs, catalogtrust.RoleRelease: releasePubs, catalogtrust.RoleTimestamp: timestampPubs} {
		if len(paths) == 0 {
			return fmt.Errorf("-root-init needs at least one %s public key", role)
		}
		decl := catalogtrust.RoleDecl{Threshold: 1}
		for _, path := range paths {
			keys, err := loadTrustKeys(path)
			if err != nil {
				return err
			}
			for _, k := range keys {
				id := catalogtrust.KeyID(k)
				p.Keys[id] = catalogtrust.KeyDecl{Ed25519: base64.StdEncoding.EncodeToString(k)}
				decl.KeyIDs = append(decl.KeyIDs, id)
			}
		}
		p.Roles[role] = decl
	}
	raw, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	if _, err := catalogtrust.ParseRoot(raw); err != nil {
		return fmt.Errorf("the root payload would not validate: %w", err)
	}
	return os.WriteFile(out, append(raw, '\n'), 0o644)
}

// rootSign signs a root payload with every given root key into out. It refuses to overwrite a
// published root: every root version is kept forever and hosts walk them in order.
func rootSign(payloadPath, out string, keyPaths []string) error {
	if len(keyPaths) == 0 {
		return errors.New("-root-sign needs -key for every root key that must sign (old and new on a rotation)")
	}
	if _, err := os.Stat(out); err == nil {
		return fmt.Errorf("%s already exists; root versions are never rewritten", out)
	}
	payload, err := os.ReadFile(payloadPath)
	if err != nil {
		return fmt.Errorf("reading root payload: %w", err)
	}
	if _, err := catalogtrust.ParseRoot(payload); err != nil {
		return fmt.Errorf("root payload %s: %w", payloadPath, err)
	}
	keys := make([]ed25519.PrivateKey, 0, len(keyPaths))
	for _, p := range keyPaths {
		k, err := loadKey(p)
		if err != nil {
			return fmt.Errorf("loading root key %s: %w", p, err)
		}
		keys = append(keys, k)
	}
	env, err := catalogtrust.SignEnvelope(catalogtrust.RootPayloadType, payload, keys...)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	return os.WriteFile(out, env, 0o644)
}

// newestRoot returns the highest n with root/<n>.json in dir.
func newestRoot(dir string) (int64, error) {
	var n int64
	for n = 1; ; n++ {
		if _, err := os.Stat(filepath.Join(dir, "root", fmt.Sprintf("%d.json", n))); err != nil {
			break
		}
	}
	if n == 1 {
		return 0, fmt.Errorf("no root/1.json in %s: seed the published catalog or sign a root first", dir)
	}
	return n - 1, nil
}

// publishedVersion reads the version of an existing envelope without checking its signature; a
// file that exists but does not read is an error, never a silent reset to zero.
func publishedVersion(path, payloadType string) (int64, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	_, payload, err := catalogtrust.OpenEnvelope(raw, payloadType)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", path, err)
	}
	var v struct {
		Version int64 `json:"version"`
	}
	if err := json.Unmarshal(payload, &v); err != nil {
		return 0, fmt.Errorf("%s: %w", path, err)
	}
	return v.Version, nil
}

func signInto(path, payloadType string, payload any, keyPath string) error {
	key, err := loadKey(keyPath)
	if err != nil {
		return fmt.Errorf("loading key %s: %w", keyPath, err)
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	env, err := catalogtrust.SignEnvelope(payloadType, raw, key)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, env, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// signSnapshot signs dir/snapshot.json over dir/index.json with the release key.
func signSnapshot(dir, keyPath string, now time.Time) (int64, error) {
	root, err := newestRoot(dir)
	if err != nil {
		return 0, err
	}
	index, err := os.ReadFile(filepath.Join(dir, "index.json"))
	if err != nil {
		return 0, fmt.Errorf("reading index.json: %w", err)
	}
	prev, err := publishedVersion(filepath.Join(dir, "snapshot.json"), catalogtrust.SnapshotPayloadType)
	if err != nil {
		return 0, err
	}
	sum := sha256.Sum256(index)
	v := nextVersion(now, prev)
	p := catalogtrust.SnapshotPayload{Type: "snapshot", Version: v, RootVersion: root,
		Index: catalogtrust.IndexMeta{Path: "index.json", SHA256: hex.EncodeToString(sum[:]), Length: int64(len(index))}}
	return v, signInto(filepath.Join(dir, "snapshot.json"), catalogtrust.SnapshotPayloadType, p, keyPath)
}

// signTimestamp signs dir/timestamp.json with the timestamp key, naming the snapshot already in dir
// and expiring catalogtrust.TimestampLifetime from now. It reads the index only through the snapshot.
func signTimestamp(dir, keyPath string, now time.Time) (int64, error) {
	root, err := newestRoot(dir)
	if err != nil {
		return 0, err
	}
	raw, err := os.ReadFile(filepath.Join(dir, "snapshot.json"))
	if err != nil {
		return 0, fmt.Errorf("reading snapshot.json: %w", err)
	}
	_, payload, err := catalogtrust.OpenEnvelope(raw, catalogtrust.SnapshotPayloadType)
	if err != nil {
		return 0, fmt.Errorf("snapshot.json: %w", err)
	}
	snap, err := catalogtrust.ParseSnapshot(payload)
	if err != nil {
		return 0, err
	}
	prev, err := publishedVersion(filepath.Join(dir, "timestamp.json"), catalogtrust.TimestampPayloadType)
	if err != nil {
		return 0, err
	}
	v := nextVersion(now, max(prev, snap.Version))
	p := catalogtrust.TimestampPayload{Type: "timestamp", Version: v, Expires: now.UTC().Add(catalogtrust.TimestampLifetime).Format(time.RFC3339),
		RootVersion: root, Index: catalogtrust.IndexPointer{Version: snap.Version, SHA256: snap.Index.SHA256, Length: snap.Index.Length}}
	return v, signInto(filepath.Join(dir, "timestamp.json"), catalogtrust.TimestampPayloadType, p, keyPath)
}

type dirMetadata string

func (d dirMetadata) Fetch(_ context.Context, path string) ([]byte, error) {
	b, err := os.ReadFile(filepath.Join(string(d), filepath.FromSlash(path)))
	if errors.Is(err, os.ErrNotExist) {
		return nil, catalogtrust.ErrNotFound
	}
	return b, err
}

type oneShotStore struct{}

func (oneShotStore) Load(context.Context, string) (catalogtrust.State, bool, error) {
	return catalogtrust.State{}, false, nil
}

func (oneShotStore) Save(context.Context, string, catalogtrust.State) error { return nil }

// verifyMetadata runs the host's own verifier over dir, starting from the anchor (the pinned root or
// the operator's root key), never from the catalog's own root/1.json, and reports the expiry.
func verifyMetadata(dir string, a anchorFlags, now time.Time) (string, error) {
	anchor, err := trustAnchor(dir, a)
	if err != nil {
		return "", err
	}
	v := &catalogtrust.Verifier{Pins: catalogtrust.Pins{Root: anchor.Raw, Floor: 1}, Store: oneShotStore{}, Now: func() time.Time { return now }}
	res, err := v.Refresh(context.Background(), dir, dirMetadata(dir))
	if err != nil {
		return "", err
	}
	if !res.Verified {
		return "", errors.New("the catalog verified without signatures")
	}
	return fmt.Sprintf("root %d, index %d, timestamp %d, expires %s (%s left)", res.RootVersion, res.IndexVersion,
		res.TimestampVersion, res.Expires.Format(time.RFC3339), res.Expires.Sub(now).Round(time.Hour)), nil
}

// metadataFlags are the catalog-trust modes of pluginsigner.
type metadataFlags struct {
	snapshot, timestamp, verify, rootInit, rootSign, out, catalog, checkPin string
	guard, signedIndex                                                      string
	version, floor                                                          int64
	keys, rootPubs, releasePubs, timestampPubs, rebuilt                     stringList
	firstSigned, allowUnpinned                                              bool
	anchor                                                                  anchorFlags
}

// runMetadata runs the one catalog-trust mode f selects and reports whether it ran one. Each
// signing mode takes exactly one -key except -root-sign, which takes every root key that must sign.
func runMetadata(f metadataFlags) (bool, error) {
	now := time.Now()
	oneKey := func(mode string) (string, error) {
		if len(f.keys) != 1 {
			return "", fmt.Errorf("%s needs exactly one -key", mode)
		}
		return f.keys[0], nil
	}
	switch {
	case f.rootInit != "":
		return true, rootInit(f.rootInit, f.version, f.catalog, f.rootPubs, f.releasePubs, f.timestampPubs, now)
	case f.rootSign != "":
		if f.out == "" {
			return true, errors.New("-root-sign needs -out root/<n>.json")
		}
		return true, rootSign(f.rootSign, f.out, f.keys)
	case f.snapshot != "":
		key, err := oneKey("-snapshot")
		if err != nil {
			return true, err
		}
		v, err := signSnapshot(f.snapshot, key, now)
		if err == nil {
			fmt.Printf("pluginsigner: signed snapshot.json, index version %d\n", v)
		}
		return true, err
	case f.timestamp != "":
		key, err := oneKey("-timestamp")
		if err != nil {
			return true, err
		}
		v, err := signTimestamp(f.timestamp, key, now)
		if err == nil {
			fmt.Printf("pluginsigner: signed timestamp.json, version %d, valid for %s\n", v, catalogtrust.TimestampLifetime)
		}
		return true, err
	case f.guard != "":
		if f.signedIndex == "" {
			return true, errors.New("-guard-publish needs -signed-index <the seeded index.json saved before re-indexing>")
		}
		var rebuilt []string
		for _, r := range f.rebuilt {
			rebuilt = append(rebuilt, strings.Fields(r)...)
		}
		summary, err := guardPublish(guardOptions{dir: f.guard, signedIndex: f.signedIndex, catalog: f.catalog,
			rebuilt: rebuilt, floor: f.floor, firstSigned: f.firstSigned, anchor: f.anchor})
		if err == nil {
			fmt.Printf("pluginsigner: publish guard ok: %s\n", summary)
		}
		return true, err
	case f.checkPin != "":
		summary, err := checkPin(f.checkPin, f.allowUnpinned, now)
		if err == nil {
			fmt.Printf("pluginsigner: trust pin ok: %s\n", summary)
		}
		return true, err
	case f.verify != "":
		summary, err := verifyMetadata(f.verify, f.anchor, now)
		if err == nil {
			fmt.Printf("pluginsigner: catalog metadata verifies: %s\n", summary)
		}
		return true, err
	}
	return false, nil
}

// checkPin is the release gate over the trust/ directory a host build embeds: the floor parses, a
// floor needs a root, a pinned root verifies and outlives one more timestamp lifetime, and a build
// with no root fails unless allowUnpinned says an unverified catalog is intended.
func checkPin(trustDir string, allowUnpinned bool, now time.Time) (string, error) {
	raw, err := os.ReadFile(filepath.Join(trustDir, "floor"))
	if err != nil {
		return "", fmt.Errorf("reading floor: %w", err)
	}
	floor, err := strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 64)
	if err != nil || floor < 0 {
		return "", fmt.Errorf("floor is not a non-negative integer: %q", strings.TrimSpace(string(raw)))
	}
	root, err := os.ReadFile(filepath.Join(trustDir, "root.json"))
	if errors.Is(err, os.ErrNotExist) {
		if floor > 0 {
			return "", fmt.Errorf("floor %d is pinned without a root.json", floor)
		}
		if !allowUnpinned {
			return "", errors.New("no root pinned: hosts from this build would read the catalog unverified; run catalog.sh pin, " +
				"or pass -allow-unpinned (release.yml input allow_unpinned) for a deliberate unverified build")
		}
		return "no root pinned (allowed): hosts from this build read the catalog unverified", nil
	}
	if err != nil {
		return "", err
	}
	r, err := catalogtrust.SelfVerifiedRoot(root)
	if err != nil {
		return "", fmt.Errorf("pinned root: %w", err)
	}
	if !now.Add(catalogtrust.TimestampLifetime).Before(r.Expires) {
		return "", fmt.Errorf("pinned root %d expires %s, inside one timestamp lifetime: publish a new root and pin it",
			r.Version, r.Expires.Format(time.RFC3339))
	}
	return fmt.Sprintf("root %d pinned for %s, expires %s, index floor %d", r.Version, r.Catalog, r.Expires.Format(time.RFC3339), floor), nil
}
