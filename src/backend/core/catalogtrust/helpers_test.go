// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package catalogtrust

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"testing"
	"time"
)

// testCatalog is the catalog URL every test root names.
const testCatalog = "https://catalog.test.invalid/Plugins"

// src is the source key the tests store state under.
const src = testCatalog + "/index.json"

// testNow is the injected clock; every expiry in the fixtures is relative to it.
var testNow = time.Date(2026, 12, 4, 15, 30, 0, 0, time.UTC)

// testKey derives a throwaway key from a fixed seed. Names starting "test-root" are the dev/test
// root keys: they exist only in tests and are never baked into a host.
func testKey(name string) ed25519.PrivateKey {
	seed := sha256.Sum256([]byte("mcharbor-catalogtrust-test-only:" + name))
	return ed25519.NewKeyFromSeed(seed[:])
}

func pub(k ed25519.PrivateKey) ed25519.PublicKey { return k.Public().(ed25519.PublicKey) }

func pubs(keys ...ed25519.PrivateKey) []ed25519.PublicKey {
	out := make([]ed25519.PublicKey, len(keys))
	for i, k := range keys {
		out[i] = pub(k)
	}
	return out
}

type memFetcher map[string][]byte

func (m memFetcher) Fetch(_ context.Context, path string) ([]byte, error) {
	b, ok := m[path]
	if !ok {
		return nil, ErrNotFound
	}
	return b, nil
}

type memStore struct {
	states map[string]State
	saves  int
}

func newMemStore() *memStore { return &memStore{states: map[string]State{}} }

func (m *memStore) Load(_ context.Context, source string) (State, bool, error) {
	s, ok := m.states[source]
	return s, ok, nil
}

func (m *memStore) Save(_ context.Context, source string, s State) error {
	m.saves++
	m.states[source] = s
	return nil
}

// roles names the keys a test root lists per role.
type roles struct {
	root      []ed25519.PrivateKey
	release   []ed25519.PublicKey
	timestamp []ed25519.PublicKey
}

func declare(p *RootPayload, name string, keys []ed25519.PublicKey) {
	role := RoleDecl{Threshold: 1, KeyIDs: []string{}}
	for _, k := range keys {
		id := KeyID(k)
		p.Keys[id] = KeyDecl{Ed25519: base64.StdEncoding.EncodeToString(k)}
		role.KeyIDs = append(role.KeyIDs, id)
	}
	p.Roles[name] = role
}

// rootDoc builds and signs one root envelope.
func rootDoc(t *testing.T, version int64, r roles, signers ...ed25519.PrivateKey) []byte {
	t.Helper()
	p := RootPayload{Type: "root", Version: version, Expires: testNow.Add(RootLifetime).Format(time.RFC3339), Catalog: testCatalog,
		Keys: map[string]KeyDecl{}, Roles: map[string]RoleDecl{}}
	declare(&p, "root", pubs(r.root...))
	declare(&p, "release", r.release)
	declare(&p, "timestamp", r.timestamp)
	payload, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	env, err := SignEnvelope(RootPayloadType, payload, signers...)
	if err != nil {
		t.Fatal(err)
	}
	return env
}

func digest(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// snapshotDoc is the release-signed statement "index.json version v has these bytes".
func snapshotDoc(t *testing.T, version, rootVersion int64, index []byte, signers ...ed25519.PrivateKey) []byte {
	t.Helper()
	payload, err := json.Marshal(SnapshotPayload{Type: "snapshot", Version: version, RootVersion: rootVersion,
		Index: IndexMeta{Path: "index.json", SHA256: digest(index), Length: int64(len(index))}})
	if err != nil {
		t.Fatal(err)
	}
	env, err := SignEnvelope(SnapshotPayloadType, payload, signers...)
	if err != nil {
		t.Fatal(err)
	}
	return env
}

// tsDoc is the timestamp-signed statement "index version v with this hash is current until expires".
func tsDoc(t *testing.T, version int64, expires time.Time, rootVersion, indexVersion int64, index []byte, signers ...ed25519.PrivateKey) []byte {
	t.Helper()
	payload, err := json.Marshal(TimestampPayload{Type: "timestamp", Version: version, Expires: expires.UTC().Format(time.RFC3339),
		RootVersion: rootVersion, Index: IndexPointer{Version: indexVersion, SHA256: digest(index), Length: int64(len(index))}})
	if err != nil {
		t.Fatal(err)
	}
	env, err := SignEnvelope(TimestampPayloadType, payload, signers...)
	if err != nil {
		t.Fatal(err)
	}
	return env
}

func indexBytes(n int64) []byte {
	return []byte(`[{"slug":"addon-test","versions":[{"version":"2026.12.` + strconv.FormatInt(n, 10) +
		`","download_url":"` + testCatalog + `/files/x.tar.gz"}]}]`)
}

// publish writes index v, a snapshot signed by release and a timestamp (version ts) signed by stamp.
func (m memFetcher) publish(t *testing.T, v, ts int64, rootVersion int64, release, stamp ed25519.PrivateKey) {
	t.Helper()
	index := indexBytes(v)
	m["index.json"] = index
	m["snapshot.json"] = snapshotDoc(t, v, rootVersion, index, release)
	m["timestamp.json"] = tsDoc(t, ts, testNow.Add(TimestampLifetime), rootVersion, v, index, stamp)
}

func newVerifier(baked []byte, floor int64, store Store) *Verifier {
	return &Verifier{Pins: Pins{Root: baked, Floor: floor}, Store: store, Now: func() time.Time { return testNow }}
}
