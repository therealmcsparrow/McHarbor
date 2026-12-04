// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package catalogtrust

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Role names a root must declare, and nothing else.
const (
	RoleRoot      = "root"
	RoleRelease   = "release"
	RoleTimestamp = "timestamp"
)

// RootPayload is the wire form of root/<n>.json's payload.
type RootPayload struct {
	Type    string              `json:"_type"`
	Version int64               `json:"version"`
	Expires string              `json:"expires"`
	Catalog string              `json:"catalog"`
	Keys    map[string]KeyDecl  `json:"keys"`
	Roles   map[string]RoleDecl `json:"roles"`
}

// KeyDecl is one listed key: the raw 32-byte ed25519 public key in base64.
type KeyDecl struct {
	Ed25519 string `json:"ed25519"`
}

// RoleDecl lists the keys that may sign for a role and how many must.
type RoleDecl struct {
	KeyIDs    []string `json:"keyids"`
	Threshold int      `json:"threshold"`
}

// SnapshotPayload is snapshot.json's payload: the release key's statement that index.json version
// Version has exactly these bytes. It carries no expiry; freshness is the timestamp's job.
type SnapshotPayload struct {
	Type        string    `json:"_type"`
	Version     int64     `json:"version"`
	RootVersion int64     `json:"root_version"`
	Index       IndexMeta `json:"index"`
}

// IndexMeta pins index.json by length and sha256.
type IndexMeta struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Length int64  `json:"length"`
}

// TimestampPayload is timestamp.json's payload: the timestamp key's statement that the
// release-signed index version Index.Version with this hash is current until Expires.
type TimestampPayload struct {
	Type        string       `json:"_type"`
	Version     int64        `json:"version"`
	Expires     string       `json:"expires"`
	RootVersion int64        `json:"root_version"`
	Index       IndexPointer `json:"index"`
}

// IndexPointer names the snapshot a timestamp vouches for.
type IndexPointer struct {
	Version int64  `json:"version"`
	SHA256  string `json:"sha256"`
	Length  int64  `json:"length"`
}

// Root is a validated trust list. Raw is the envelope it came from, kept so it can be stored.
type Root struct {
	Version int64
	Expires time.Time
	Catalog string
	Keys    map[string]ed25519.PublicKey
	Roles   map[string]RoleDecl
	Raw     []byte
}

// Snapshot is a validated snapshot payload.
type Snapshot struct {
	SnapshotPayload
}

// Timestamp is a validated timestamp payload with its expiry parsed.
type Timestamp struct {
	TimestampPayload
	ExpiresAt time.Time
}

// RoleKeys returns the public keys a role lists, in keyid order.
func (r *Root) RoleKeys(role string) []ed25519.PublicKey {
	decl := r.Roles[role]
	ids := append([]string(nil), decl.KeyIDs...)
	sort.Strings(ids)
	out := make([]ed25519.PublicKey, 0, len(ids))
	for _, id := range ids {
		out = append(out, r.Keys[id])
	}
	return out
}

func validHex256(s string) bool {
	if len(s) != 64 || strings.ToLower(s) != s {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

// ParseRoot decodes and validates a root payload; it checks no signature.
func ParseRoot(payload []byte) (*Root, error) {
	var p RootPayload
	if err := decodeStrict(payload, &p); err != nil {
		return nil, fmt.Errorf("root: %w", err)
	}
	if p.Type != "root" {
		return nil, fmt.Errorf("root: _type %q", p.Type)
	}
	if p.Version < 1 {
		return nil, errors.New("root: version must be at least 1")
	}
	expires, err := time.Parse(time.RFC3339, p.Expires)
	if err != nil {
		return nil, fmt.Errorf("root: expires: %w", err)
	}
	if !strings.HasPrefix(p.Catalog, "https://") {
		return nil, errors.New("root: catalog must be an https URL")
	}
	r := &Root{Version: p.Version, Expires: expires, Catalog: strings.TrimRight(p.Catalog, "/"),
		Keys: map[string]ed25519.PublicKey{}, Roles: map[string]RoleDecl{}}
	for id, k := range p.Keys {
		raw, err := base64.StdEncoding.DecodeString(k.Ed25519)
		if err != nil || len(raw) != ed25519.PublicKeySize {
			return nil, fmt.Errorf("root: key %s is not a base64 ed25519 public key", id)
		}
		if KeyID(raw) != id {
			return nil, fmt.Errorf("root: key id %s does not match its key", id)
		}
		r.Keys[id] = raw
	}
	if len(p.Roles) != 3 {
		return nil, fmt.Errorf("root: want exactly the roles %s, %s and %s", RoleRoot, RoleRelease, RoleTimestamp)
	}
	for _, name := range []string{RoleRoot, RoleRelease, RoleTimestamp} {
		decl, ok := p.Roles[name]
		if !ok {
			return nil, fmt.Errorf("root: role %s missing", name)
		}
		if decl.Threshold < 1 || decl.Threshold > len(decl.KeyIDs) {
			return nil, fmt.Errorf("root: role %s threshold %d over %d keys", name, decl.Threshold, len(decl.KeyIDs))
		}
		seen := map[string]bool{}
		for _, id := range decl.KeyIDs {
			if _, ok := r.Keys[id]; !ok || seen[id] {
				return nil, fmt.Errorf("root: role %s lists unknown or repeated key %s", name, id)
			}
			seen[id] = true
		}
		r.Roles[name] = decl
	}
	return r, nil
}

// ParseSnapshot decodes and validates a snapshot payload; it checks no signature.
func ParseSnapshot(payload []byte) (*Snapshot, error) {
	var p SnapshotPayload
	if err := decodeStrict(payload, &p); err != nil {
		return nil, fmt.Errorf("snapshot: %w", err)
	}
	if p.Type != "snapshot" || p.Version < 1 || p.RootVersion < 1 {
		return nil, errors.New("snapshot: _type, version or root_version invalid")
	}
	if p.Index.Path != "index.json" || !validHex256(p.Index.SHA256) || p.Index.Length < 1 || p.Index.Length > MaxIndexBytes {
		return nil, errors.New("snapshot: index path, sha256 or length invalid")
	}
	return &Snapshot{p}, nil
}

// ParseTimestamp decodes and validates a timestamp payload; it checks no signature.
func ParseTimestamp(payload []byte) (*Timestamp, error) {
	var p TimestampPayload
	if err := decodeStrict(payload, &p); err != nil {
		return nil, fmt.Errorf("timestamp: %w", err)
	}
	if p.Type != "timestamp" || p.Version < 1 || p.RootVersion < 1 {
		return nil, errors.New("timestamp: _type, version or root_version invalid")
	}
	expires, err := time.Parse(time.RFC3339, p.Expires)
	if err != nil {
		return nil, fmt.Errorf("timestamp: expires: %w", err)
	}
	if p.Index.Version < 1 || !validHex256(p.Index.SHA256) || p.Index.Length < 1 || p.Index.Length > MaxIndexBytes {
		return nil, errors.New("timestamp: index version, sha256 or length invalid")
	}
	return &Timestamp{TimestampPayload: p, ExpiresAt: expires}, nil
}

// verifyRole reports whether env carries signatures from at least threshold distinct keys of role.
func (r *Root) verifyRole(env *Envelope, payload []byte, role string) error {
	decl, ok := r.Roles[role]
	if !ok {
		return fmt.Errorf("%w: role %s not declared", ErrUntrustedKey, role)
	}
	allowed := make(map[string]bool, len(decl.KeyIDs))
	for _, id := range decl.KeyIDs {
		allowed[id] = true
	}
	pae := PAE(env.PayloadType, payload)
	counted := map[string]bool{}
	for _, s := range env.Signatures {
		if !allowed[s.KeyID] || counted[s.KeyID] {
			continue
		}
		sig, err := base64.StdEncoding.DecodeString(s.Sig)
		if err != nil || len(sig) != ed25519.SignatureSize {
			continue
		}
		if ed25519.Verify(r.Keys[s.KeyID], pae, sig) {
			counted[s.KeyID] = true
		}
	}
	if len(counted) < decl.Threshold {
		return fmt.Errorf("%w: %d of %d %s signatures", ErrUntrustedKey, len(counted), decl.Threshold, role)
	}
	return nil
}

// readRoot opens and parses a root envelope without checking any signature.
func readRoot(raw []byte) (*Root, *Envelope, []byte, error) {
	env, payload, err := OpenEnvelope(raw, RootPayloadType)
	if err != nil {
		return nil, nil, nil, err
	}
	r, err := ParseRoot(payload)
	if err != nil {
		return nil, nil, nil, err
	}
	r.Raw = raw
	return r, env, payload, nil
}

// SelfVerifiedRoot reads a pinned or stored root and checks it carries its own root threshold.
// Every failure is ErrTrustUnreadable: there is nothing older to fall back to.
func SelfVerifiedRoot(raw []byte) (*Root, error) {
	r, env, payload, err := readRoot(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrTrustUnreadable, err)
	}
	if err := r.verifyRole(env, payload, RoleRoot); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrTrustUnreadable, err)
	}
	return r, nil
}

// NextRoot accepts root version trusted.Version+1 only when both the trusted root's root role and
// its own root role sign it, so a root key rotation needs the old and the new key together.
func NextRoot(trusted *Root, raw []byte) (*Root, error) {
	next, env, payload, err := readRoot(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: root %d: %w", ErrTrustUnreadable, trusted.Version+1, err)
	}
	if next.Version != trusted.Version+1 {
		return nil, fmt.Errorf("%w: root %d names version %d", ErrTrustUnreadable, trusted.Version+1, next.Version)
	}
	if next.Catalog != trusted.Catalog {
		return nil, fmt.Errorf("%w: root %d names another catalog", ErrTrustUnreadable, next.Version)
	}
	if err := trusted.verifyRole(env, payload, RoleRoot); err != nil {
		return nil, fmt.Errorf("root %d by the previous root: %w", next.Version, err)
	}
	if err := next.verifyRole(env, payload, RoleRoot); err != nil {
		return nil, fmt.Errorf("root %d by itself: %w", next.Version, err)
	}
	return next, nil
}

// openSnapshot verifies snapshot.json against the release role of r.
func (r *Root) openSnapshot(raw []byte) (*Snapshot, error) {
	env, payload, err := OpenEnvelope(raw, SnapshotPayloadType)
	if err != nil {
		return nil, fmt.Errorf("%w: snapshot: %w", ErrIndexMismatch, err)
	}
	if err := r.verifyRole(env, payload, RoleRelease); err != nil {
		return nil, fmt.Errorf("snapshot: %w", err)
	}
	s, err := ParseSnapshot(payload)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrIndexMismatch, err)
	}
	return s, nil
}

// openTimestamp verifies timestamp.json against the timestamp role of r.
func (r *Root) openTimestamp(raw []byte) (*Timestamp, error) {
	env, payload, err := OpenEnvelope(raw, TimestampPayloadType)
	if err != nil {
		return nil, fmt.Errorf("%w: timestamp: %w", ErrIndexMismatch, err)
	}
	if err := r.verifyRole(env, payload, RoleTimestamp); err != nil {
		return nil, fmt.Errorf("timestamp: %w", err)
	}
	ts, err := ParseTimestamp(payload)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrIndexMismatch, err)
	}
	return ts, nil
}
