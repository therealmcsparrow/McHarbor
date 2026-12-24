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
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/catalogtrust"
	"github.com/therealmcsparrow/mcharbor/core/versionorder"
)

// anchorFlags name where trust starts: the pinned trust/root.json, or, before anything is pinned,
// the operator's own root public key, which root/1.json must be signed with.
type anchorFlags struct {
	trustedRoot, rootPubkey string
}

// errNoAnchor is the refusal when neither a pinned root nor an operator root key is given; a
// downloaded root/1.json vouching for itself proves nothing.
var errNoAnchor = errors.New("no trusted root: pin one first (catalog.sh pin) or pass the offline root public key " +
	"with --root-pubkey <pem> (pluginsigner -root-pubkey); a downloaded root/1.json is never trusted on its own")

// trustAnchor returns the root trust starts from, never the catalog's own root/1.json unchecked.
func trustAnchor(dir string, a anchorFlags) (*catalogtrust.Root, error) {
	if a.trustedRoot != "" {
		raw, err := os.ReadFile(a.trustedRoot)
		if err != nil {
			return nil, fmt.Errorf("reading trusted root: %w", err)
		}
		r, err := catalogtrust.SelfVerifiedRoot(raw)
		if err != nil {
			return nil, fmt.Errorf("trusted root %s: %w", a.trustedRoot, err)
		}
		return r, nil
	}
	if a.rootPubkey == "" {
		return nil, errNoAnchor
	}
	keys, err := loadTrustKeys(a.rootPubkey)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(filepath.Join(dir, "root", "1.json"))
	if err != nil {
		return nil, fmt.Errorf("reading root/1.json: %w", err)
	}
	r, err := catalogtrust.SelfVerifiedRoot(raw)
	if err != nil {
		return nil, fmt.Errorf("root/1.json: %w", err)
	}
	env, payload, err := catalogtrust.OpenEnvelope(raw, catalogtrust.RootPayloadType)
	if err != nil {
		return nil, fmt.Errorf("root/1.json: %w", err)
	}
	for _, k := range keys {
		if signedBy(r, env, payload, catalogtrust.RoleRoot, k) {
			return r, nil
		}
	}
	return nil, fmt.Errorf("root/1.json is not signed by the root key in %s", a.rootPubkey)
}

// signedBy reports whether pub is a key of role in r and its signature over payload verifies.
func signedBy(r *catalogtrust.Root, env *catalogtrust.Envelope, payload []byte, role string, pub ed25519.PublicKey) bool {
	id := catalogtrust.KeyID(pub)
	listed := false
	for _, k := range r.Roles[role].KeyIDs {
		listed = listed || k == id
	}
	if !listed {
		return false
	}
	pae := catalogtrust.PAE(env.PayloadType, payload)
	for _, s := range env.Signatures {
		sig, err := base64.StdEncoding.DecodeString(s.Sig)
		if s.KeyID == id && err == nil && len(sig) == ed25519.SignatureSize && ed25519.Verify(pub, pae, sig) {
			return true
		}
	}
	return false
}

// verifyRole is the host's threshold rule, repeated here because catalogtrust keeps it unexported:
// at least threshold distinct listed keys of role must verify.
func verifyRole(r *catalogtrust.Root, raw []byte, payloadType, role string) ([]byte, error) {
	env, payload, err := catalogtrust.OpenEnvelope(raw, payloadType)
	if err != nil {
		return nil, err
	}
	n := 0
	for _, id := range r.Roles[role].KeyIDs {
		if signedBy(r, env, payload, role, r.Keys[id]) {
			n++
		}
	}
	if n < r.Roles[role].Threshold {
		return nil, fmt.Errorf("%w: %d of %d %s signatures", catalogtrust.ErrUntrustedKey, n, r.Roles[role].Threshold, role)
	}
	return payload, nil
}

// walkLocalRoots follows dir/root/<n+1>.json from the anchor, each step signed by the old and the
// new root keys, and returns every root on the chain, newest last.
func walkLocalRoots(dir string, anchor *catalogtrust.Root) ([]*catalogtrust.Root, error) {
	chain := []*catalogtrust.Root{anchor}
	for {
		cur := chain[len(chain)-1]
		raw, err := os.ReadFile(filepath.Join(dir, "root", fmt.Sprintf("%d.json", cur.Version+1)))
		if errors.Is(err, os.ErrNotExist) {
			return chain, nil
		}
		if err != nil {
			return nil, err
		}
		next, err := catalogtrust.NextRoot(cur, raw)
		if err != nil {
			return nil, err
		}
		chain = append(chain, next)
	}
}

// guardOptions describe one publish: dir is the seeded and rebuilt catalog, signedIndex the seeded
// index.json saved before the index was regenerated, rebuilt the slugs this run built.
type guardOptions struct {
	dir, signedIndex, catalog string
	rebuilt                   []string
	floor                     int64
	firstSigned               bool
	anchor                    anchorFlags
}

// guardPublish runs before snapshot.json is re-signed. The seeded metadata must verify from the
// anchor, and only rows this run built may differ from the last signed index; otherwise the
// release key would re-sign whatever a writer to the catalog repository planted.
func guardPublish(o guardOptions) (string, error) {
	anchor, err := trustAnchor(o.dir, o.anchor)
	if err != nil {
		return "", err
	}
	chain, err := walkLocalRoots(o.dir, anchor)
	if err != nil {
		return "", fmt.Errorf("root chain from the trusted root %d: %w", anchor.Version, err)
	}
	root := chain[len(chain)-1]
	if o.catalog != "" && root.Catalog != strings.TrimRight(o.catalog, "/") {
		return "", fmt.Errorf("root %d names catalog %s, not %s", root.Version, root.Catalog, o.catalog)
	}
	snapRaw, err := os.ReadFile(filepath.Join(o.dir, "snapshot.json"))
	if errors.Is(err, os.ErrNotExist) {
		if !o.firstSigned {
			return "", errors.New("no published snapshot.json to compare against: re-seed, or pass --first-signed-publish " +
				"for the very first signed catalog")
		}
		return fmt.Sprintf("first signed publish under root %d; no earlier signed index", root.Version), nil
	}
	if err != nil {
		return "", err
	}
	payload, err := verifyRole(root, snapRaw, catalogtrust.SnapshotPayloadType, catalogtrust.RoleRelease)
	if err != nil {
		return "", fmt.Errorf("published snapshot.json: %w", err)
	}
	snap, err := catalogtrust.ParseSnapshot(payload)
	if err != nil {
		return "", err
	}
	signed, err := os.ReadFile(o.signedIndex)
	if err != nil {
		return "", fmt.Errorf("reading the seeded index: %w", err)
	}
	sum := sha256.Sum256(signed)
	if int64(len(signed)) != snap.Index.Length || hex.EncodeToString(sum[:]) != snap.Index.SHA256 {
		return "", fmt.Errorf("%w: the seeded index.json is not the one snapshot %d signed", catalogtrust.ErrIndexMismatch, snap.Version)
	}
	if snap.Version < o.floor {
		return "", fmt.Errorf("published snapshot %d is below the pinned floor %d: refusing to re-sign a rolled-back catalog", snap.Version, o.floor)
	}
	if err := checkPublishedTimestamp(o.dir, chain, snap); err != nil {
		return "", err
	}
	changed, err := compareIndexes(signed, o.dir, root, o.rebuilt)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("published snapshot %d verified under root %d; %d rebuilt entr(y/ies) re-checked, every other entry unchanged",
		snap.Version, root.Version, changed), nil
}

// checkPublishedTimestamp refuses a seeded snapshot older than the one the published timestamp
// names. A timestamp key may have rotated, so any root on the chain may have signed it.
func checkPublishedTimestamp(dir string, chain []*catalogtrust.Root, snap *catalogtrust.Snapshot) error {
	raw, err := os.ReadFile(filepath.Join(dir, "timestamp.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var lastErr error
	for i := len(chain) - 1; i >= 0; i-- {
		payload, err := verifyRole(chain[i], raw, catalogtrust.TimestampPayloadType, catalogtrust.RoleTimestamp)
		if err != nil {
			lastErr = err
			continue
		}
		ts, err := catalogtrust.ParseTimestamp(payload)
		if err != nil {
			return err
		}
		if ts.Index.Version > snap.Version {
			return fmt.Errorf("published timestamp names snapshot %d but snapshot.json is %d: a rollback, refusing to re-sign", ts.Index.Version, snap.Version)
		}
		if ts.Index.Version == snap.Version && ts.Index.SHA256 != snap.Index.SHA256 {
			return fmt.Errorf("%w: timestamp and snapshot name version %d with different hashes", catalogtrust.ErrIndexMismatch, snap.Version)
		}
		return nil
	}
	return fmt.Errorf("published timestamp.json: %w", lastErr)
}

// indexEntries decodes an index (array or {"plugins": [...]}) into canonical bytes per slug.
func indexEntries(raw []byte) (map[string]map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var doc any
	if err := dec.Decode(&doc); err != nil {
		return nil, err
	}
	if m, ok := doc.(map[string]any); ok {
		doc = m["plugins"]
	}
	list, ok := doc.([]any)
	if !ok {
		return nil, errors.New("index is not a list of plugins")
	}
	out := make(map[string]map[string]any, len(list))
	for _, item := range list {
		e, ok := item.(map[string]any)
		slug, _ := e["slug"].(string)
		if !ok || slug == "" {
			return nil, errors.New("index entry without a slug")
		}
		if _, dup := out[slug]; dup {
			return nil, fmt.Errorf("index lists %s twice", slug)
		}
		out[slug] = e
	}
	return out, nil
}

func canonical(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

func entryRows(e map[string]any) []map[string]any {
	var rows []map[string]any
	for _, key := range []string{"versions", "prerelease_versions"} {
		list, _ := e[key].([]any)
		for _, item := range list {
			if r, ok := item.(map[string]any); ok {
				rows = append(rows, r)
			}
		}
	}
	return rows
}

// compareIndexes holds every entry not in rebuilt to the signed bytes, and every new or changed row
// of a rebuilt entry to its local tarball, a release-key signature and no version below the signed ones.
func compareIndexes(signedRaw []byte, dir string, root *catalogtrust.Root, rebuilt []string) (int, error) {
	newRaw, err := os.ReadFile(filepath.Join(dir, "index.json"))
	if err != nil {
		return 0, err
	}
	signed, err := indexEntries(signedRaw)
	if err != nil {
		return 0, fmt.Errorf("signed index: %w", err)
	}
	fresh, err := indexEntries(newRaw)
	if err != nil {
		return 0, fmt.Errorf("new index: %w", err)
	}
	built := map[string]bool{}
	for _, s := range rebuilt {
		built[s] = true
	}
	var problems []string
	for slug := range signed {
		if _, ok := fresh[slug]; !ok {
			problems = append(problems, slug+": dropped from the index")
		}
	}
	changed := 0
	for slug, e := range fresh {
		old, had := signed[slug]
		if !built[slug] {
			if !had {
				problems = append(problems, slug+": new entry, but this run did not build it")
			} else if canonical(e) != canonical(old) {
				problems = append(problems, slug+": entry differs from the signed index, but this run did not build it")
			}
			continue
		}
		changed++
		problems = append(problems, checkRebuilt(slug, e, old, dir, root)...)
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		return 0, fmt.Errorf("refusing to sign: %s", strings.Join(problems, "; "))
	}
	return changed, nil
}

func checkRebuilt(slug string, e, old map[string]any, dir string, root *catalogtrust.Root) []string {
	prior := map[string]string{}
	platforms := map[string]bool{}
	var newestStable, newestPre string
	for _, r := range entryRows(old) {
		v, _ := r["version"].(string)
		prior[v] = canonical(r)
		for p := range rowBuilds(r) {
			platforms[p] = true
		}
		if versionorder.IsPrerelease(v) {
			if newestPre == "" || versionorder.Compare(v, newestPre) > 0 {
				newestPre = v
			}
		} else if newestStable == "" || versionorder.Compare(v, newestStable) > 0 {
			newestStable = v
		}
	}
	var problems []string
	for _, r := range entryRows(e) {
		v, _ := r["version"].(string)
		if p, ok := prior[v]; ok && p == canonical(r) {
			continue
		}
		floor := newestStable
		if versionorder.IsPrerelease(v) && newestPre != "" && (floor == "" || versionorder.Compare(newestPre, floor) > 0) {
			floor = newestPre
		}
		if _, err := versionorder.Parse(v); err != nil {
			problems = append(problems, fmt.Sprintf("%s %q: not a version", slug, v))
			continue
		}
		if floor != "" && versionorder.Compare(v, floor) < 0 {
			problems = append(problems, fmt.Sprintf("%s %s: rollback below the signed %s", slug, v, floor))
			continue
		}
		if err := checkBuiltRow(slug, v, r, dir, root); err != nil {
			problems = append(problems, err.Error())
		}
		have := rowBuilds(r)
		for p := range platforms {
			if _, ok := have[p]; !ok {
				problems = append(problems, fmt.Sprintf("%s %s: the signed index has a %s build and this one does not", slug, v, p))
			}
		}
	}
	return problems
}

// rowBuilds returns the builds a row lists beside its own linux/amd64 one, by platform.
func rowBuilds(r map[string]any) map[string]map[string]any {
	list, _ := r["platforms"].(map[string]any)
	out := make(map[string]map[string]any, len(list))
	for p, item := range list {
		b, _ := item.(map[string]any)
		out[p] = b
	}
	return out
}

// checkBuiltRow ties every build of a rebuilt row to its tarball on disk and to a release key.
func checkBuiltRow(slug, version string, r map[string]any, dir string, root *catalogtrust.Root) error {
	if err := checkBuild(slug, version, slug+"-"+version+".tar.gz", r, dir, root); err != nil {
		return err
	}
	for p, b := range rowBuilds(r) {
		if p != "linux/arm64" {
			return fmt.Errorf("%s %s: unknown platform %q", slug, version, p)
		}
		name := slug + "-" + version + "-" + strings.ReplaceAll(p, "/", "-") + ".tar.gz"
		if err := checkBuild(slug, version, name, b, dir, root); err != nil {
			return err
		}
	}
	return nil
}

// checkBuild ties one build to files/<name> and to a release key of the trust list.
func checkBuild(slug, version, name string, r map[string]any, dir string, root *catalogtrust.Root) error {
	if url, _ := r["download_url"].(string); url != root.Catalog+"/files/"+name {
		return fmt.Errorf("%s %s: download_url %q is not %s/files/%s", slug, version, url, root.Catalog, name)
	}
	body, err := os.ReadFile(filepath.Join(dir, "files", name))
	if err != nil {
		return fmt.Errorf("%s %s: tarball: %w", slug, version, err)
	}
	sum := sha256.Sum256(body)
	if c, _ := r["checksum"].(string); c != hex.EncodeToString(sum[:]) {
		return fmt.Errorf("%s %s: checksum does not match files/%s", slug, version, name)
	}
	s, _ := r["signature"].(string)
	sig, err := base64.StdEncoding.DecodeString(s)
	if err != nil || len(sig) != ed25519.SignatureSize || !verifiesWithAny(root.RoleKeys(catalogtrust.RoleRelease), body, sig) {
		return fmt.Errorf("%s %s: tarball signature is not from a release key of root %d", slug, version, root.Version)
	}
	return nil
}
