// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryption

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
)

func newTestService(t *testing.T, keyByte byte) *Service {
	t.Helper()
	svc, err := New(t.TempDir(), encodedKey(keyByte))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return svc
}

func newWrapped(t *testing.T, svc *Service, kind KeyKind, state string) (WrappedKey, []byte) {
	t.Helper()
	kid, wrapped, raw, err := svc.WrapNewKey(kind)
	if err != nil {
		t.Fatalf("WrapNewKey(%s): %v", kind, err)
	}
	return WrappedKey{Kid: kid, Kind: kind, Wrapped: wrapped, State: state}, raw
}

// testRing returns a minimal valid ring: one active data key and one active hmac key.
func testRing(t *testing.T, svc *Service) (data, mac WrappedKey, macRaw []byte) {
	t.Helper()
	data, _ = newWrapped(t, svc, KindData, StateActive)
	mac, macRaw = newWrapped(t, svc, KindHMAC, StateActive)
	return data, mac, macRaw
}

func loadTestRing(t *testing.T, svc *Service) (data, mac WrappedKey, macRaw []byte) {
	t.Helper()
	data, mac, macRaw = testRing(t, svc)
	if err := svc.LoadRing([]WrappedKey{data, mac}); err != nil {
		t.Fatalf("LoadRing: %v", err)
	}
	return data, mac, macRaw
}

func TestV1StillDecrypts(t *testing.T) {
	svc := newTestService(t, 3)
	v1, err := svc.Encrypt("legacy")
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	if !strings.HasPrefix(v1, "enc:v1:") {
		t.Fatalf("without a ring Encrypt must write v1, got %q", v1)
	}
	loadTestRing(t, svc)

	for _, open := range []func(string) (string, error){
		svc.Decrypt,
		func(v string) (string, error) { return svc.DecryptWithAAD(v, "secret:x") },
	} {
		got, err := open(v1)
		if err != nil || got != "legacy" {
			t.Fatalf("v1 after LoadRing = %q, %v; want legacy", got, err)
		}
	}
	if got, err := svc.Decrypt("plain"); err != nil || got != "plain" {
		t.Fatalf("plaintext passthrough = %q, %v", got, err)
	}
}

func TestEncryptWritesV2WithActiveKid(t *testing.T) {
	svc := newTestService(t, 4)
	data, _, _ := loadTestRing(t, svc)
	if svc.ActiveKid() != data.Kid {
		t.Fatalf("ActiveKid = %q, want %q", svc.ActiveKid(), data.Kid)
	}
	v, err := svc.Encrypt("hello")
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	if !strings.HasPrefix(v, "enc:v2:"+data.Kid+":") {
		t.Fatalf("Encrypt = %q, want enc:v2:%s:", v, data.Kid)
	}
	if kid, format := KidOf(v); kid != data.Kid || format != "v2" {
		t.Fatalf("KidOf = %q, %q", kid, format)
	}
	if got, err := svc.Decrypt(v); err != nil || got != "hello" {
		t.Fatalf("Decrypt = %q, %v", got, err)
	}
}

func TestV2PastedIntoVaultRefused(t *testing.T) {
	svc := newTestService(t, 16)
	loadTestRing(t, svc)
	v2, err := svc.Encrypt("column value")
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	got, err := svc.DecryptWithAAD(v2, "secret:abc")
	if !errors.Is(err, ErrAADRequired) {
		t.Fatalf("DecryptWithAAD(v2) = %q, %v; want ErrAADRequired", got, err)
	}
	if got != "" {
		t.Fatalf("DecryptWithAAD(v2) leaked %q", got)
	}
}

func TestWrappedKeyBoundToKind(t *testing.T) {
	svc := newTestService(t, 17)
	data, mac, _ := testRing(t, svc)
	extra, _ := newWrapped(t, svc, KindData, StateRetired)
	extra.Kind = KindHMAC
	if err := svc.LoadRing([]WrappedKey{data, mac, extra}); err == nil {
		t.Fatal("LoadRing accepted a data key relabelled as hmac")
	}
	if svc.ActiveKid() != "" {
		t.Fatal("a refused LoadRing must not install a ring")
	}
}

func TestEncryptWithAADNeedsRing(t *testing.T) {
	svc := newTestService(t, 18)
	if _, err := svc.EncryptWithAAD("vault", "secret:a"); !errors.Is(err, ErrNoRing) {
		t.Fatalf("EncryptWithAAD without ring error = %v, want ErrNoRing", err)
	}
}

func TestKidQuotedAndCappedInErrors(t *testing.T) {
	svc := newTestService(t, 19)
	loadTestRing(t, svc)
	long := strings.Repeat("k", 200) + "\n"
	_, err := svc.Decrypt("enc:v2:" + long + ":AAAA")
	if !errors.Is(err, ErrUnknownKid) {
		t.Fatalf("error = %v, want ErrUnknownKid", err)
	}
	if strings.Contains(err.Error(), "\n") || strings.Contains(err.Error(), strings.Repeat("k", 65)) {
		t.Fatalf("kid not quoted and capped: %q", err)
	}
}

func TestDecryptOldKidAfterRotation(t *testing.T) {
	svc := newTestService(t, 5)
	oldData, mac, _ := loadTestRing(t, svc)
	old, err := svc.Encrypt("before")
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}

	newData, _ := newWrapped(t, svc, KindData, StateActive)
	oldData.State = StateRetiring
	if err := svc.LoadRing([]WrappedKey{oldData, newData, mac}); err != nil {
		t.Fatalf("LoadRing after rotation: %v", err)
	}
	if svc.ActiveKid() != newData.Kid {
		t.Fatalf("ActiveKid = %q, want %q", svc.ActiveKid(), newData.Kid)
	}
	if !svc.KnowsKid(oldData.Kid) || !svc.KnowsKid(newData.Kid) {
		t.Fatal("ring should know both data kids")
	}
	fresh, err := svc.Encrypt("after")
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	if kid, _ := KidOf(fresh); kid != newData.Kid {
		t.Fatalf("new value under %q, want %q", kid, newData.Kid)
	}
	if got, err := svc.Decrypt(old); err != nil || got != "before" {
		t.Fatalf("old kid Decrypt = %q, %v", got, err)
	}
}

func TestV2aNeedsMatchingAAD(t *testing.T) {
	svc := newTestService(t, 6)
	data, _, _ := loadTestRing(t, svc)
	v, err := svc.EncryptWithAAD("vault", "secret:a")
	if err != nil {
		t.Fatalf("EncryptWithAAD: %v", err)
	}
	if kid, format := KidOf(v); kid != data.Kid || format != "v2a" {
		t.Fatalf("KidOf = %q, %q", kid, format)
	}
	if got, err := svc.DecryptWithAAD(v, "secret:a"); err != nil || got != "vault" {
		t.Fatalf("matching AAD = %q, %v", got, err)
	}
	if _, err := svc.DecryptWithAAD(v, "secret:b"); err == nil {
		t.Fatal("v2a opened with a different AAD")
	}
	if _, err := svc.DecryptWithAAD(v, ""); !errors.Is(err, ErrAADRequired) {
		t.Fatalf("empty AAD error = %v, want ErrAADRequired", err)
	}
	if _, err := svc.EncryptWithAAD("vault", ""); !errors.Is(err, ErrAADRequired) {
		t.Fatalf("EncryptWithAAD empty AAD error = %v, want ErrAADRequired", err)
	}
}

func TestV2aRefusedByPlainDecrypt(t *testing.T) {
	svc := newTestService(t, 7)
	loadTestRing(t, svc)
	v, err := svc.EncryptWithAAD("vault", "secret:a")
	if err != nil {
		t.Fatalf("EncryptWithAAD: %v", err)
	}
	got, err := svc.Decrypt(v)
	if !errors.Is(err, ErrAADRequired) {
		t.Fatalf("Decrypt(v2a) = %q, %v; want ErrAADRequired", got, err)
	}
	if got != "" {
		t.Fatalf("Decrypt(v2a) leaked %q", got)
	}
}

func TestV2NotOpenedAsV2a(t *testing.T) {
	svc := newTestService(t, 8)
	loadTestRing(t, svc)

	v2, err := svc.Encrypt("plain-sealed")
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	relabelled := strings.Replace(v2, "enc:v2:", "enc:v2a:", 1)
	if got, err := svc.DecryptWithAAD(relabelled, "secret:a"); err == nil {
		t.Fatalf("a v2 ciphertext relabelled v2a opened as vault data: %q", got)
	}

	v2a, err := svc.EncryptWithAAD("vault", "secret:a")
	if err != nil {
		t.Fatalf("EncryptWithAAD: %v", err)
	}
	stripped := strings.Replace(v2a, "enc:v2a:", "enc:v2:", 1)
	if got, err := svc.DecryptWithAAD(stripped, "secret:a"); err == nil {
		t.Fatalf("a v2a ciphertext relabelled v2 opened without AAD: %q", got)
	}
	if got, err := svc.Decrypt(stripped); err == nil {
		t.Fatalf("a v2a ciphertext relabelled v2 opened by Decrypt: %q", got)
	}
}

func TestWrappedKeyBoundToKid(t *testing.T) {
	svc := newTestService(t, 9)
	data, mac, _ := testRing(t, svc)
	other, _ := newWrapped(t, svc, KindData, StateRetiring)

	data.Wrapped, other.Wrapped = other.Wrapped, data.Wrapped
	if err := svc.LoadRing([]WrappedKey{data, other, mac}); err == nil {
		t.Fatal("LoadRing accepted wrapped blobs swapped between kids")
	}
	if svc.ActiveKid() != "" {
		t.Fatal("a refused LoadRing must not install a ring")
	}
}

func TestLoadRingNeedsOneActivePerKind(t *testing.T) {
	svc := newTestService(t, 10)
	data, mac, _ := testRing(t, svc)
	data2, _ := newWrapped(t, svc, KindData, StateActive)
	mac2, _ := newWrapped(t, svc, KindHMAC, StateActive)
	retiringData := data2
	retiringData.State = StateRetiring
	badState := data2
	badState.State = "paused"
	badKind := data2
	badKind.Kind = "sign"
	dup := data
	dup.State = StateRetired

	cases := map[string][]WrappedKey{
		"empty":            nil,
		"no hmac":          {data},
		"no data":          {mac},
		"no active data":   {retiringData, mac},
		"two active data":  {data, data2, mac},
		"two active hmac":  {data, mac, mac2},
		"unknown state":    {data, mac, badState},
		"unknown kind":     {data, mac, badKind},
		"duplicate kid":    {data, mac, dup},
		"undecodable blob": {data, mac, {Kid: "x", Kind: KindData, Wrapped: "%%%", State: StateRetired}},
	}
	for name, ring := range cases {
		t.Run(name, func(t *testing.T) {
			if err := svc.LoadRing(ring); err == nil {
				t.Fatalf("LoadRing(%s) succeeded", name)
			}
		})
	}

	if err := svc.LoadRing([]WrappedKey{data, retiringData, mac}); err != nil {
		t.Fatalf("valid ring refused: %v", err)
	}
	if err := svc.LoadRing([]WrappedKey{data, data2, mac}); err == nil {
		t.Fatal("reload with two active data keys succeeded")
	}
	if svc.ActiveKid() != data.Kid {
		t.Fatal("a refused reload must keep the previous ring")
	}
}

func TestStableHashUsesRingKeyAndLegacyDiffers(t *testing.T) {
	svc := newTestService(t, 11)
	legacy := svc.LegacyStableHash("token")
	if svc.StableHash("token") != legacy {
		t.Fatal("without a ring StableHash must equal the legacy master-key hash")
	}

	_, _, macRaw := loadTestRing(t, svc)
	mac := hmac.New(sha256.New, macRaw)
	mac.Write([]byte("token"))
	want := hex.EncodeToString(mac.Sum(nil))

	if got := svc.StableHash("token"); got != want {
		t.Fatalf("StableHash = %s, want HMAC with the ring key %s", got, want)
	}
	if svc.StableHash("token") == legacy {
		t.Fatal("ring StableHash must differ from the legacy hash")
	}
	if svc.LegacyStableHash("token") != legacy {
		t.Fatal("LegacyStableHash must keep using the raw master key")
	}
}

func TestRewrapWithPreviousMaster(t *testing.T) {
	oldSvc := newTestService(t, 12)
	data, mac, macRaw := loadTestRing(t, oldSvc)
	sealed, err := oldSvc.Encrypt("survives")
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	keys := []WrappedKey{data, mac}
	before := append([]WrappedKey(nil), keys...)

	newSvc := newTestService(t, 13)
	if err := newSvc.LoadRing(keys); err == nil {
		t.Fatal("a ring wrapped by another master loaded")
	}
	if _, err := newSvc.RewrapAll(keys, oldSvc.KeyMaterial()[:5]); err == nil {
		t.Fatal("RewrapAll accepted a short previous master")
	}
	if _, err := newSvc.RewrapAll(keys, newSvc.KeyMaterial()); err == nil {
		t.Fatal("RewrapAll unwrapped with the wrong previous master")
	}

	rewrapped, err := newSvc.RewrapAll(keys, oldSvc.KeyMaterial())
	if err != nil {
		t.Fatalf("RewrapAll: %v", err)
	}
	for i := range keys {
		if keys[i] != before[i] {
			t.Fatal("RewrapAll mutated its input")
		}
		r := rewrapped[i]
		if r.Kid != keys[i].Kid || r.Kind != keys[i].Kind || r.State != keys[i].State {
			t.Fatalf("rewrapped key %d changed identity: %+v", i, r)
		}
		if r.Wrapped == keys[i].Wrapped {
			t.Fatalf("rewrapped key %d kept its old wrapping", i)
		}
	}
	if err := newSvc.LoadRing(rewrapped); err != nil {
		t.Fatalf("LoadRing(rewrapped): %v", err)
	}
	if got, err := newSvc.Decrypt(sealed); err != nil || got != "survives" {
		t.Fatalf("Decrypt after rewrap = %q, %v", got, err)
	}
	m := hmac.New(sha256.New, macRaw)
	m.Write([]byte("fp"))
	if newSvc.StableHash("fp") != hex.EncodeToString(m.Sum(nil)) {
		t.Fatal("fingerprints changed across a master re-wrap")
	}
}

func TestUnknownKidError(t *testing.T) {
	svc := newTestService(t, 14)
	other := newTestService(t, 14)
	loadTestRing(t, other)
	foreign, err := other.Encrypt("elsewhere")
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	foreignKid, _ := KidOf(foreign)

	_, err = svc.Decrypt(foreign)
	if !errors.Is(err, ErrUnknownKid) {
		t.Fatalf("no ring: error = %v, want ErrUnknownKid", err)
	}

	loadTestRing(t, svc)
	if svc.KnowsKid(foreignKid) {
		t.Fatal("KnowsKid reported a foreign kid")
	}
	_, err = svc.Decrypt(foreign)
	if !errors.Is(err, ErrUnknownKid) {
		t.Fatalf("error = %v, want ErrUnknownKid", err)
	}
	if !strings.Contains(err.Error(), foreignKid) {
		t.Fatalf("error %q does not name the kid", err)
	}
	body := strings.TrimPrefix(foreign, "enc:v2:"+foreignKid+":")
	if strings.Contains(err.Error(), body) {
		t.Fatal("error leaked the ciphertext")
	}
	v2a := strings.Replace(foreign, "enc:v2:", "enc:v2a:", 1)
	if _, err := svc.DecryptWithAAD(v2a, "secret:a"); !errors.Is(err, ErrUnknownKid) {
		t.Fatalf("v2a error = %v, want ErrUnknownKid", err)
	}
}

func TestIsEncryptedAllFormats(t *testing.T) {
	svc := newTestService(t, 15)
	v1, err := svc.Encrypt("a")
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	data, _, _ := loadTestRing(t, svc)
	v2, err := svc.Encrypt("b")
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	v2a, err := svc.EncryptWithAAD("c", "secret:x")
	if err != nil {
		t.Fatalf("EncryptWithAAD: %v", err)
	}

	for _, v := range []string{v1, v2, v2a} {
		if !IsEncrypted(v) {
			t.Fatalf("IsEncrypted(%q) = false", v)
		}
	}
	for _, v := range []string{"", "plain", "enc:v3:abc", "enc:v1", "ENC:v1:abc"} {
		if IsEncrypted(v) {
			t.Fatalf("IsEncrypted(%q) = true", v)
		}
	}

	formats := []struct{ v, kid, format string }{
		{v1, "", "v1"},
		{v2, data.Kid, "v2"},
		{v2a, data.Kid, "v2a"},
		{"plain", "", ""},
		{"enc:v2:" + base64.StdEncoding.EncodeToString([]byte("nokid")), "", ""},
	}
	for _, f := range formats {
		if kid, format := KidOf(f.v); kid != f.kid || format != f.format {
			t.Fatalf("KidOf(%q) = %q, %q; want %q, %q", f.v, kid, format, f.kid, f.format)
		}
	}
}
