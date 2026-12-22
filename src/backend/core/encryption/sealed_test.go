// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryption

import (
	"bytes"
	"crypto/cipher"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"
)

func testMaster(b byte) []byte {
	return bytes.Repeat([]byte{b}, keyLength)
}

// TestSealedRefusesEveryKeyedOperation guards the sealed contract: nothing sealed can be opened or
// written without a master, and the refusal is ErrVaultSealed so a handler can map it to its code.
func TestSealedRefusesEveryKeyedOperation(t *testing.T) {
	open := newTestService(t, 3)
	loadTestRing(t, open)
	v1, err := open.EncryptMaster("v1")
	if err != nil {
		t.Fatal(err)
	}
	v2, err := open.Encrypt("v2")
	if err != nil {
		t.Fatal(err)
	}
	v2a, err := open.EncryptWithAAD("v2a", "secret:1")
	if err != nil {
		t.Fatal(err)
	}
	kid, wrapped, raw, err := open.WrapNewKey(KindData)
	if err != nil {
		t.Fatal(err)
	}
	clear(raw)
	keys := []WrappedKey{{Kid: kid, Kind: KindData, Wrapped: wrapped, State: StateActive}}

	s := NewSealed()
	ops := map[string]func() error{
		"Encrypt":           func() error { _, err := s.Encrypt("x"); return err },
		"EncryptMaster":     func() error { _, err := s.EncryptMaster("x"); return err },
		"Decrypt v1":        func() error { _, err := s.Decrypt(v1); return err },
		"Decrypt v2":        func() error { _, err := s.Decrypt(v2); return err },
		"EncryptWithAAD":    func() error { _, err := s.EncryptWithAAD("x", "secret:1"); return err },
		"DecryptWithAAD":    func() error { _, err := s.DecryptWithAAD(v2a, "secret:1"); return err },
		"DecryptWithAAD v1": func() error { _, err := s.DecryptWithAAD(v1, "secret:1"); return err },
		"WrapNewKey":        func() error { _, _, _, err := s.WrapNewKey(KindData); return err },
		"RewrapAll":         func() error { _, err := s.RewrapAll(keys, testMaster(3)); return err },
		"RewrapFromPrevious": func() error {
			_, err := s.RewrapFromPrevious(keys)
			return err
		},
		"LoadRing":          func() error { return s.LoadRing(keys) },
		"SetPreviousMaster": func() error { return s.SetPreviousMaster(testMaster(4)) },
		"StableHashChecked": func() error { _, err := s.StableHashChecked("x"); return err },
	}
	for name, op := range ops {
		if err := op(); !errors.Is(err, ErrVaultSealed) {
			t.Errorf("%s while sealed = %v, want ErrVaultSealed", name, err)
		}
	}
	if got, err := s.Decrypt("plain value"); err != nil || got != "plain value" {
		t.Errorf("Decrypt of an unprefixed value while sealed = %q, %v; want it unchanged", got, err)
	}
	if s.KeyMaterial() != nil {
		t.Error("KeyMaterial while sealed must be nil")
	}
	if !s.Sealed() || s.ActiveKid() != "" || s.KnowsKid(kid) || s.HasPreviousMaster() {
		t.Error("a sealed Service must report sealed, no ring and no previous master")
	}
	if s.NeedsPreviousMaster(v1) || s.V1OpensWithCurrentMaster(v1) || s.LegacyStableHashPrevious("x") != "" {
		t.Error("a sealed Service must not open v1 values with any master")
	}
	if n := s.KeysNotOnCurrentMaster(keys); n != len(keys) {
		t.Errorf("KeysNotOnCurrentMaster while sealed = %d, want %d", n, len(keys))
	}
}

// TestSealedStableHashMatchesNothing guards fingerprint lookups while sealed: the digest must differ
// from the unsealed one and from the digest of an empty key, so a sealed lookup misses, never matches.
func TestSealedStableHashMatchesNothing(t *testing.T) {
	s := NewSealed()
	unsealed := NewSealed()
	if err := unsealed.InstallMaster(testMaster(5)); err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"", "token", "another"} {
		sealedDigest := s.StableHash(v)
		if sealedDigest == unsealed.StableHash(v) || sealedDigest == hmacHex(nil, v) || sealedDigest == hmacHex(testMaster(0), v) {
			t.Fatalf("sealed StableHash(%q) collides with a keyed digest", v)
		}
		if s.LegacyStableHash(v) == unsealed.LegacyStableHash(v) {
			t.Fatalf("sealed LegacyStableHash(%q) equals the unsealed digest", v)
		}
		if NewSealed().StableHash(v) == sealedDigest {
			t.Fatalf("two sealed Services share a StableHash key for %q", v)
		}
	}
	got, err := unsealed.StableHashChecked("token")
	if err != nil || got != unsealed.StableHash("token") {
		t.Fatalf("StableHashChecked unsealed = %q, %v; want the StableHash digest", got, err)
	}
}

// TestInstallSealInstallRoundTrip guards the transitions: a value sealed before Seal opens after the
// same master is installed again, and the ring is dropped with the master.
func TestInstallSealInstallRoundTrip(t *testing.T) {
	s := newTestService(t, 6)
	loadTestRing(t, s)
	v2, err := s.Encrypt("payload")
	if err != nil {
		t.Fatal(err)
	}
	v1, err := s.EncryptMaster("payload")
	if err != nil {
		t.Fatal(err)
	}
	s.Seal()
	if _, err := s.Decrypt(v1); !errors.Is(err, ErrVaultSealed) {
		t.Fatalf("Decrypt after Seal = %v, want ErrVaultSealed", err)
	}
	if err := s.InstallMaster(testMaster(6)); err != nil {
		t.Fatal(err)
	}
	if s.ActiveKid() != "" {
		t.Fatal("Seal must drop the ring; a reinstalled master starts ring-less")
	}
	if got, err := s.Decrypt(v1); err != nil || got != "payload" {
		t.Fatalf("v1 after reinstall = %q, %v", got, err)
	}
	if _, err := s.Decrypt(v2); err == nil {
		t.Fatal("a v2 value must not open before the ring is loaded again")
	}
	if err := s.InstallMaster(make([]byte, 16)); err == nil {
		t.Fatal("InstallMaster must refuse a key of the wrong length")
	}
	if s.Sealed() {
		t.Fatal("a refused InstallMaster must leave the installed master in place")
	}
}

// TestInstallMasterKeepsRingAndDropsEqualPrevious guards a master change on a running Service: the
// loaded data keys stay usable, and a previous master equal to the new master is dropped.
func TestInstallMasterKeepsRingAndDropsEqualPrevious(t *testing.T) {
	s := newTestService(t, 7)
	loadTestRing(t, s)
	v2, err := s.Encrypt("kept")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetPreviousMaster(testMaster(8)); err != nil {
		t.Fatal(err)
	}
	if err := s.InstallMaster(testMaster(8)); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Decrypt(v2); err != nil || got != "kept" {
		t.Fatalf("v2 after a master change = %q, %v", got, err)
	}
	if s.HasPreviousMaster() {
		t.Fatal("a previous master equal to the installed master must be dropped")
	}
}

// TestConcurrentInstallAndSeal guards the atomic master: while Install alternates between two masters
// and Seal, every operation sees exactly one of them (or sealed). A value opens to its own plaintext or
// fails; new ciphertext opens under exactly one master; digests and key material belong to one master.
// Run with -race where cgo is available.
func TestConcurrentInstallAndSeal(t *testing.T) {
	masters := [][]byte{testMaster(9), testMaster(12)}
	refs := make([]*Service, 2)
	values := make([]string, 2)
	digests := map[string]bool{}
	for i, m := range masters {
		refs[i] = NewSealed()
		if err := refs[i].InstallMaster(m); err != nil {
			t.Fatal(err)
		}
		v, err := refs[i].EncryptMaster(string(rune('a' + i)))
		if err != nil {
			t.Fatal(err)
		}
		values[i] = v
		digests[refs[i].StableHash("x")] = true
	}
	s := NewSealed()
	digests[s.StableHash("x")] = true

	var wg sync.WaitGroup
	stop := make(chan struct{})
	errs := make(chan error, 64)
	report := func(err error) {
		select {
		case errs <- err:
		default:
		}
	}
	for range runtime.GOMAXPROCS(0) + 2 {
		wg.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
				}
				if enc, err := s.EncryptMaster("x"); err == nil {
					opened := 0
					for _, r := range refs {
						if got, err := r.Decrypt(enc); err == nil && got == "x" {
							opened++
						}
					}
					if opened != 1 {
						report(fmt.Errorf("new ciphertext opens under %d masters, want 1", opened))
						return
					}
				} else if !errors.Is(err, ErrVaultSealed) {
					report(err)
					return
				}
				for i, v := range values {
					got, err := s.Decrypt(v)
					if err == nil && got != string(rune('a'+i)) {
						report(fmt.Errorf("value %d opened to %q", i, got))
						return
					}
				}
				if !digests[s.StableHash("x")] {
					report(errors.New("StableHash keyed by neither master nor the sealed key"))
					return
				}
				if km := s.KeyMaterial(); km != nil && !bytes.Equal(km, masters[0]) && !bytes.Equal(km, masters[1]) {
					report(errors.New("KeyMaterial is neither master"))
					return
				}
			}
		})
	}
	for i := range 2000 {
		if i%3 == 0 {
			s.Seal()
		}
		if err := s.InstallMaster(masters[i%2]); err != nil {
			t.Fatal(err)
		}
	}
	close(stop)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("operation during Install/Seal: %v", err)
	}
}

// TestLoadRingRefusesAfterMasterChange guards LoadRing's swap: a ring unwrapped under one master is
// not installed once another master has replaced it.
func TestLoadRingRefusesAfterMasterChange(t *testing.T) {
	s := newTestService(t, 10)
	data, _ := newWrapped(t, s, KindData, StateActive)
	hm, _ := newWrapped(t, s, KindHMAC, StateActive)
	orig := unwrapRingKey
	t.Cleanup(func() { unwrapRingKey = orig })
	swapped := false
	unwrapRingKey = func(kek cipher.AEAD, kind KeyKind, kid, wrapped string) ([]byte, error) {
		if !swapped {
			swapped = true
			if err := s.InstallMaster(testMaster(11)); err != nil {
				return nil, err
			}
		}
		return orig(kek, kind, kid, wrapped)
	}
	if err := s.LoadRing([]WrappedKey{data, hm}); !errors.Is(err, ErrMasterChanged) {
		t.Fatalf("LoadRing across a master change = %v, want ErrMasterChanged", err)
	}
	if s.ActiveKid() != "" {
		t.Fatal("a refused LoadRing must not install the ring")
	}
}

// TestLoadMasterNeverGenerates guards the boot reorder: reading the master must never create a key
// file, an unreadable key file is an error rather than a reason to overwrite it, and the source is named.
func TestLoadMasterNeverGenerates(t *testing.T) {
	dir := t.TempDir()
	key, src, err := LoadMaster(dir, "")
	if err != nil || key != nil || src != MasterSourceNone {
		t.Fatalf("LoadMaster on an empty dir = %v, %q, %v", key, src, err)
	}
	if _, err := os.Stat(filepath.Join(dir, keyFileName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("LoadMaster created a key file: %v", err)
	}

	key, src, err = LoadMaster(dir, base64.StdEncoding.EncodeToString(testMaster(1)))
	if err != nil || !bytes.Equal(key, testMaster(1)) || src != MasterSourceEnv {
		t.Fatalf("LoadMaster env = %q, %v", src, err)
	}

	gen, err := GenerateKeyFile(dir)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(filepath.Join(dir, keyFileName))
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("generated key file mode = %v, %v; want 0600", info, err)
		}
	}
	key, src, err = LoadMaster(dir, "")
	if err != nil || !bytes.Equal(key, gen) || src != MasterSourceDataDir {
		t.Fatalf("LoadMaster file = %q, %v", src, err)
	}

	resetTestHooks(t)
	readFile = func(string) ([]byte, error) { return nil, os.ErrPermission }
	if _, _, err := LoadMaster(dir, ""); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("LoadMaster on an unreadable key file = %v, want the read error", err)
	}
	writeFile = func(string, []byte, os.FileMode) error {
		t.Fatal("New must not overwrite an unreadable key file")
		return nil
	}
	if _, err := New(dir, ""); err == nil {
		t.Fatal("New on an unreadable key file must fail, not generate a new key")
	}
}

// TestGenerateKeyFileNeverOverwrites guards the window the boot reorder opens between LoadMaster and
// GenerateKeyFile: a key file that appeared meanwhile is read and used, never truncated.
func TestGenerateKeyFileNeverOverwrites(t *testing.T) {
	dir := t.TempDir()
	if key, _, err := LoadMaster(dir, ""); err != nil || key != nil {
		t.Fatalf("LoadMaster = %v, %v", key, err)
	}
	existing := testMaster(21)
	if err := os.WriteFile(filepath.Join(dir, keyFileName), existing, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := GenerateKeyFile(dir)
	if err != nil || !bytes.Equal(got, existing) {
		t.Fatalf("GenerateKeyFile with a file present = %x, %v; want the existing key", got, err)
	}
	onDisk, err := os.ReadFile(filepath.Join(dir, keyFileName))
	if err != nil || !bytes.Equal(onDisk, existing) {
		t.Fatal("GenerateKeyFile overwrote an existing key file")
	}
}

// TestConcurrentGenerateKeyFileAgree guards two processes booting on one data dir: every generator
// ends with the one key that is on disk.
func TestConcurrentGenerateKeyFileAgree(t *testing.T) {
	dir := t.TempDir()
	const n = 8
	keys := make([][]byte, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { keys[i], errs[i] = GenerateKeyFile(dir) })
	}
	wg.Wait()
	onDisk, err := os.ReadFile(filepath.Join(dir, keyFileName))
	if err != nil {
		t.Fatal(err)
	}
	for i := range n {
		if errs[i] != nil || !bytes.Equal(keys[i], onDisk) {
			t.Fatalf("generator %d = %v; it does not use the key on disk", i, errs[i])
		}
	}
}

// TestGenerateKeyFileShortWinnerFails guards a creator that died mid-write: a key file that never
// reaches 32 bytes is an error, not a short key.
func TestGenerateKeyFileShortWinnerFails(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, keyFileName), []byte("short"), 0o600); err != nil {
		t.Fatal(err)
	}
	orig := winnerWait
	winnerWait = 30 * time.Millisecond
	t.Cleanup(func() { winnerWait = orig })
	if _, err := GenerateKeyFile(dir); err == nil {
		t.Fatal("a short existing key file must be an error")
	}
}

// TestSetPreviousMasterRefusesAfterMasterChange guards SetPreviousMaster's swap: a previous master
// prepared next to one master is not installed once another master has replaced it.
func TestSetPreviousMasterRefusesAfterMasterChange(t *testing.T) {
	resetTestHooks(t)
	s := newTestService(t, 13)
	orig := newAESCipher
	swapped := false
	newAESCipher = func(key []byte) (cipher.Block, error) {
		if !swapped {
			swapped = true
			if err := s.InstallMaster(testMaster(14)); err != nil {
				return nil, err
			}
		}
		return orig(key)
	}
	if err := s.SetPreviousMaster(testMaster(15)); !errors.Is(err, ErrMasterChanged) {
		t.Fatalf("SetPreviousMaster across a master change = %v, want ErrMasterChanged", err)
	}
	if s.HasPreviousMaster() {
		t.Fatal("a refused SetPreviousMaster must not install the previous master")
	}
}

// TestZeroValueServiceIsSealed guards a Service built without New or NewSealed: it refuses keyed
// operations and its StableHash is keyed randomly, never with a nil key every process shares.
func TestZeroValueServiceIsSealed(t *testing.T) {
	var s Service
	if _, err := s.Encrypt("x"); !errors.Is(err, ErrVaultSealed) {
		t.Fatalf("zero-value Encrypt = %v", err)
	}
	if d := s.StableHash("x"); d == hmacHex(nil, "x") || d != s.StableHash("x") {
		t.Fatal("zero-value StableHash must use a stable random key, not a nil key")
	}
	if _, err := s.StableHashChecked("x"); !errors.Is(err, ErrVaultSealed) {
		t.Fatal("zero-value StableHashChecked must refuse")
	}
}

// TestReplaceAndRemoveKeyFile guards the seal's data-dir steps: disable writes the whole master
// (replacing a stale file), enable removes it, and removing a missing file is not an error.
func TestReplaceAndRemoveKeyFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, keyFileName), testMaster(1), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ReplaceKeyFile(dir, testMaster(2)); err != nil {
		t.Fatal(err)
	}
	if key, src, err := LoadMaster(dir, ""); err != nil || !bytes.Equal(key, testMaster(2)) || src != MasterSourceDataDir {
		t.Fatalf("after ReplaceKeyFile LoadMaster = %q, %v", src, err)
	}
	if err := ReplaceKeyFile(dir, testMaster(2)[:5]); err == nil {
		t.Fatal("ReplaceKeyFile must refuse a short key")
	}
	if err := RemoveKeyFile(dir); err != nil || KeyFileExists(dir) {
		t.Fatalf("RemoveKeyFile = %v, exists %v", err, KeyFileExists(dir))
	}
	if err := RemoveKeyFile(dir); err != nil {
		t.Fatalf("RemoveKeyFile on a missing file = %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("data dir left %d entries, want none (no temp files)", len(entries))
	}
}
