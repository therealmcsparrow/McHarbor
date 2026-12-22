// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package passkeys

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-webauthn/webauthn/protocol"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
)

const testOrigin = "https://harbor.example.com"

// softKey is a passkey in software: it answers a ceremony with the bytes a browser and an authenticator
// would send. Its fields let a test make it misbehave.
type softKey struct {
	id      []byte
	key     *ecdsa.PrivateKey
	origin  string
	rpID    string
	handle  []byte
	counter uint32
	flags   byte
}

const (
	flagUP = 0x01
	flagUV = 0x04
	flagAT = 0x40
)

func newSoftKey(t *testing.T) *softKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	id := make([]byte, 32)
	if _, err := rand.Read(id); err != nil {
		t.Fatal(err)
	}
	return &softKey{id: id, key: key, origin: testOrigin, rpID: "harbor.example.com", flags: flagUP | flagUV}
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func cborBytes(b []byte) []byte {
	if len(b) < 256 {
		return append([]byte{0x58, byte(len(b))}, b...)
	}
	return append([]byte{0x59, byte(len(b) >> 8), byte(len(b))}, b...)
}

func (k *softKey) authData(flags byte) []byte {
	rp := sha256.Sum256([]byte(k.rpID))
	return binary.BigEndian.AppendUint32(append(rp[:], flags), k.counter)
}

func (k *softKey) clientData(t *testing.T, kind string, challenge []byte) []byte {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"type": kind, "challenge": b64(challenge), "origin": k.origin, "crossOrigin": false})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func answer(t *testing.T, k *softKey, response map[string]string) []byte {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"id": b64(k.id), "rawId": b64(k.id), "type": "public-key", "response": response})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func (k *softKey) create(t *testing.T, options *protocol.CredentialCreation) []byte {
	t.Helper()
	pub, err := k.key.PublicKey.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	cose := append([]byte{0xa5, 0x01, 0x02, 0x03, 0x26, 0x20, 0x01, 0x21}, cborBytes(pub[1:33])...)
	cose = append(append(cose, 0x22), cborBytes(pub[33:65])...)
	data := append(k.authData(k.flags|flagAT), make([]byte, 16)...)
	data = append(append(binary.BigEndian.AppendUint16(data, uint16(len(k.id))), k.id...), cose...) //nolint:gosec // G115: 32 bytes
	object := append([]byte{0xa3, 0x63, 'f', 'm', 't', 0x64, 'n', 'o', 'n', 'e', 0x67, 'a', 't', 't', 'S', 't', 'm', 't', 0xa0, 0x68, 'a', 'u', 't', 'h', 'D', 'a', 't', 'a'}, cborBytes(data)...)
	return answer(t, k, map[string]string{
		"clientDataJSON": b64(k.clientData(t, "webauthn.create", options.Response.Challenge)), "attestationObject": b64(object),
	})
}

func (k *softKey) get(t *testing.T, options *protocol.CredentialAssertion) []byte {
	t.Helper()
	k.counter++
	auth, client := k.authData(k.flags), k.clientData(t, "webauthn.get", options.Response.Challenge)
	hash := sha256.Sum256(client)
	digest := sha256.Sum256(append(append([]byte{}, auth...), hash[:]...))
	sig, err := ecdsa.SignASN1(rand.Reader, k.key, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return answer(t, k, map[string]string{
		"clientDataJSON": b64(client), "authenticatorData": b64(auth), "signature": b64(sig), "userHandle": b64(k.handle),
	})
}

func testService(t *testing.T) (*Service, *sql.DB) {
	t.Helper()
	database, err := coredb.OpenSQLite(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := coredb.Migrate(database, coredb.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"alice", "bob"} {
		if _, err := database.Exec(`INSERT INTO users (id, username, password_hash, created_at, updated_at) VALUES (?, ?, 'x', 'x', 'x')`, id, id); err != nil {
			t.Fatal(err)
		}
	}
	svc := NewService(database)
	if _, err := svc.SetOrigin(t.Context(), testOrigin); err != nil {
		t.Fatal(err)
	}
	return svc, database
}

func register(t *testing.T, svc *Service, user string, k *softKey) (*Passkey, error) {
	t.Helper()
	options, ticket, err := svc.BeginRegister(t.Context(), user, "session")
	if err != nil {
		return nil, err
	}
	k.handle = []byte(user)
	return svc.FinishRegister(t.Context(), user, "session", ticket, "laptop", k.create(t, options))
}

func mustRegister(t *testing.T, svc *Service, user string) (*softKey, *Passkey) {
	t.Helper()
	k := newSoftKey(t)
	p, err := register(t, svc, user, k)
	if err != nil {
		t.Fatal(err)
	}
	return k, p
}

func login(t *testing.T, svc *Service, k *softKey) (string, error) {
	t.Helper()
	options, ticket, err := svc.BeginLogin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return svc.FinishLogin(t.Context(), ticket, k.get(t, options))
}

func TestRegisterThenSignIn(t *testing.T) {
	svc, _ := testService(t)
	alice, _ := mustRegister(t, svc, "alice")
	bob, _ := mustRegister(t, svc, "bob")
	for range 2 {
		for want, k := range map[string]*softKey{"alice": alice, "bob": bob} {
			if got, err := login(t, svc, k); err != nil || got != want {
				t.Fatalf("sign-in = %q, %v; want %s", got, err, want)
			}
		}
	}
	items, err := svc.List(t.Context(), "alice")
	if err != nil || len(items) != 1 || items[0].LastUsedAt == nil || !items[0].Usable || items[0].Name != "laptop" {
		t.Fatalf("List = %+v, %v", items, err)
	}
	if _, err := register(t, svc, "alice", alice); !errors.Is(err, errAlreadyPresent) {
		t.Fatalf("registering the same key twice = %v", err)
	}
	if _, err := register(t, svc, "bob", alice); !errors.Is(err, errAlreadyPresent) {
		t.Fatalf("registering a key of another account = %v", err)
	}
}

// TestSignInRefusals is everything a sign-in must not accept.
func TestSignInRefusals(t *testing.T) {
	svc, _ := testService(t)
	cases := map[string]struct {
		change func(t *testing.T, k *softKey)
		want   error
	}{
		"no user verification":  {func(_ *testing.T, k *softKey) { k.flags = flagUP }, errRejected},
		"another web address":   {func(_ *testing.T, k *softKey) { k.origin = "https://harbor.example.com.evil.test" }, errRejected},
		"another relying party": {func(_ *testing.T, k *softKey) { k.rpID = "evil.test" }, errRejected},
		"another private key":   {func(t *testing.T, k *softKey) { k.key = newSoftKey(t).key }, errRejected},
		"unknown credential":    {func(t *testing.T, k *softKey) { k.id = newSoftKey(t).id }, errRejected},
		"another user's handle": {func(_ *testing.T, k *softKey) { k.handle = []byte("bob") }, errRejected},
		"counter went back":     {func(_ *testing.T, k *softKey) { k.counter = 1 }, errCloned},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			k, _ := mustRegister(t, svc, "alice")
			k.counter = 10
			if _, err := login(t, svc, k); err != nil {
				t.Fatal(err)
			}
			tc.change(t, k)
			if got, err := login(t, svc, k); !errors.Is(err, tc.want) || got != "" {
				t.Fatalf("sign-in = %q, %v; want %v", got, err, tc.want)
			}
		})
	}
}

func TestAChallengeWorksOnceAndOnlyForItsPurpose(t *testing.T) {
	svc, _ := testService(t)
	ctx := t.Context()
	k, _ := mustRegister(t, svc, "alice")
	options, ticket, err := svc.BeginLogin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	reply := k.get(t, options)
	if _, err := svc.FinishLogin(ctx, "", reply); !errors.Is(err, errChallenge) {
		t.Fatalf("without the browser's ticket = %v", err)
	}
	if err := svc.FinishStepUp(ctx, "alice", "session", ticket, reply); !errors.Is(err, errChallenge) {
		t.Fatalf("a sign-in challenge used as a step-up = %v", err)
	}
	if _, err := svc.FinishLogin(ctx, ticket, reply); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.FinishLogin(ctx, ticket, reply); !errors.Is(err, errChallenge) {
		t.Fatalf("a replayed answer = %v", err)
	}
	// An answer to one challenge does not fit another.
	_, second, err := svc.BeginLogin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.FinishLogin(ctx, second, reply); !errors.Is(err, errRejected) {
		t.Fatalf("an old answer with a new challenge = %v", err)
	}
	options, ticket, err = svc.BeginLogin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	svc.now = func() time.Time { return time.Now().Add(challengeTTL + time.Minute) }
	if _, err := svc.FinishLogin(ctx, ticket, k.get(t, options)); !errors.Is(err, errChallenge) {
		t.Fatalf("an expired challenge = %v", err)
	}
}

func TestStepUpTakesOnlyTheUsersOwnKeyAndSession(t *testing.T) {
	svc, _ := testService(t)
	ctx := t.Context()
	alice, _ := mustRegister(t, svc, "alice")
	bob, _ := mustRegister(t, svc, "bob")
	try := func(k *softKey, user, session string) error {
		options, ticket, err := svc.BeginStepUp(ctx, "alice", "session")
		if err != nil {
			t.Fatal(err)
		}
		return svc.FinishStepUp(ctx, user, session, ticket, k.get(t, options))
	}
	if err := try(alice, "alice", "session"); err != nil {
		t.Fatal(err)
	}
	if err := try(bob, "alice", "session"); !errors.Is(err, errRejected) {
		t.Fatalf("another user's key = %v", err)
	}
	if err := try(alice, "alice", "stolen"); !errors.Is(err, errChallenge) {
		t.Fatalf("another session = %v", err)
	}
	if err := try(bob, "bob", "session"); !errors.Is(err, errChallenge) {
		t.Fatalf("another user's challenge = %v", err)
	}
	alice.flags = flagUP
	if err := try(alice, "alice", "session"); !errors.Is(err, errRejected) {
		t.Fatalf("a check without user verification = %v", err)
	}
}

func TestRegistrationRefusals(t *testing.T) {
	svc, _ := testService(t)
	unverified, elsewhere := newSoftKey(t), newSoftKey(t)
	unverified.flags = flagUP
	elsewhere.origin = "https://evil.test"
	for name, k := range map[string]*softKey{"no user verification": unverified, "another web address": elsewhere} {
		if _, err := register(t, svc, "alice", k); !errors.Is(err, errRejected) {
			t.Errorf("%s = %v, want errRejected", name, err)
		}
	}
	for range maxPerUser {
		mustRegister(t, svc, "alice")
	}
	if _, err := register(t, svc, "alice", newSoftKey(t)); !errors.Is(err, errTooMany) {
		t.Fatalf("one over the limit = %v", err)
	}
}

func TestRemovedOrMovedPasskeyStopsWorking(t *testing.T) {
	svc, _ := testService(t)
	ctx := t.Context()
	k, p := mustRegister(t, svc, "alice")
	if err := svc.Delete(ctx, "bob", p.ID); !errors.Is(err, errNotFound) {
		t.Fatalf("removing another user's passkey = %v", err)
	}
	if err := svc.Rename(ctx, "bob", p.ID, "mine"); !errors.Is(err, errNotFound) {
		t.Fatalf("renaming another user's passkey = %v", err)
	}
	if err := svc.Rename(ctx, "alice", p.ID, "  "+strings.Repeat("x", maxNameLen+1)); !errors.Is(err, errInvalidName) {
		t.Fatalf("a long name = %v", err)
	}
	if _, err := svc.SetOrigin(ctx, "https://other.example.com"); err != nil {
		t.Fatal(err)
	}
	if _, err := login(t, svc, k); !errors.Is(err, errRejected) {
		t.Fatalf("a passkey of the earlier address = %v", err)
	}
	set, err := svc.Settings(ctx)
	if err != nil || set.ForHost != 0 || set.Other != 1 {
		t.Fatalf("Settings = %+v, %v", set, err)
	}
	if _, _, err := svc.BeginStepUp(ctx, "alice", "session"); !errors.Is(err, errNone) {
		t.Fatalf("a step-up without a usable passkey = %v", err)
	}
	if _, err := svc.SetOrigin(ctx, testOrigin); err != nil {
		t.Fatal(err)
	}
	if _, err := login(t, svc, k); err != nil {
		t.Fatalf("back on the first address = %v", err)
	}
	if err := svc.Delete(ctx, "alice", p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := login(t, svc, k); !errors.Is(err, errRejected) {
		t.Fatalf("a removed passkey = %v", err)
	}
	if _, err := svc.SetOrigin(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.BeginLogin(ctx); !errors.Is(err, errOff) {
		t.Fatalf("with passkeys off = %v", err)
	}
}

func TestParseOrigin(t *testing.T) {
	for raw, want := range map[string]string{
		"https://Harbor.Example.com/": "https://harbor.example.com", "https://harbor.lan:8705": "https://harbor.lan:8705",
		"https://harbor.example.com:443": "https://harbor.example.com", "http://localhost:8173": "http://localhost:8173",
		"http://harbor.example.com": "", "https://192.168.1.10": "", "https://[::1]:8705": "", "harbor.example.com": "", "": "",
		"https://harbor": "", "https://user@harbor.example.com": "", "https://harbor.example.com/path": "", "https://harbor.example.com?x=1": "",
		"javascript:alert(1)": "", "https://harbor.example.com.": "",
	} {
		got, _, err := parseOrigin(raw)
		if got != want || (err == nil) != (want != "") {
			t.Errorf("parseOrigin(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
}
