// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package identity

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

// TestPastedCiphertextNeverOpensAsAnotherSecret: an admin who pastes another column's sealed value
// into a provider's config (on create or update, into a secret or a plain field) gets that text
// back on use, never the plaintext it seals, so McHarbor cannot be made to send it to an IdP.
func TestPastedCiphertextNeverOpensAsAnotherSecret(t *testing.T) {
	svc := secretConfigService(t)
	loadIdentityRing(t, svc.encryption)
	ctx := context.Background()
	other, err := svc.encryption.Encrypt("registry-password-of-another-row")
	if err != nil {
		t.Fatal(err)
	}
	v1Other, err := svc.encryption.EncryptMaster("smtp-password-of-another-row")
	if err != nil {
		t.Fatal(err)
	}

	p, err := svc.Create(ctx, "", CreateProviderInput{Name: "dir", ProviderType: "ldap",
		Config: map[string]string{"bind_password": other, "host": v1Other}})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	assertNoForeignPlaintext(t, svc, p.ID, map[string]string{"bind_password": other, "host": v1Other})

	again, err := resealed(svc, other)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.Update(ctx, "", p.ID, UpdateProviderInput{Config: map[string]string{"bind_password": again}}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	assertNoForeignPlaintext(t, svc, p.ID, map[string]string{"bind_password": again, "host": v1Other})

	// Leaving the secret blank keeps the stored value, which still opens to what was saved.
	if _, _, err := svc.Update(ctx, "", p.ID, UpdateProviderInput{Config: map[string]string{"bind_password": "", "host": "ldap.example"}}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	assertNoForeignPlaintext(t, svc, p.ID, map[string]string{"bind_password": again, "host": "ldap.example"})
}

// resealed seals a second, distinct ciphertext of the same foreign value for the update step.
func resealed(svc *Service, v string) (string, error) {
	plain, err := svc.encryption.Decrypt(v)
	if err != nil {
		return "", err
	}
	return svc.encryption.Encrypt(plain)
}

func assertNoForeignPlaintext(t *testing.T, svc *Service, id string, want map[string]string) {
	t.Helper()
	stored, err := svc.storedConfig(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := svc.decryptConfigValues(stored)
	if err != nil {
		t.Fatalf("decryptConfigValues: %v", err)
	}
	for k, v := range want {
		if plain[k] != v {
			t.Errorf("config %s opens to %q; want the text that was saved, %q", k, plain[k], v)
		}
		if strings.Contains(plain[k], "-of-another-row") {
			t.Errorf("config %s opened another column's plaintext", k)
		}
	}
}

// TestUndecryptableRingValueIsNeverSentAsTheSecret: a well-formed v2 value that does not open (an
// unknown kid, or corrupt ciphertext) fails with ErrConfigUndecryptable instead of reaching the
// plugin as the secret; a plaintext that only looks like the v1 marker still passes through.
func TestUndecryptableRingValueIsNeverSentAsTheSecret(t *testing.T) {
	svc := secretConfigService(t)
	loadIdentityRing(t, svc.encryption)
	good, err := svc.encryption.Encrypt("pass")
	if err != nil {
		t.Fatal(err)
	}
	kid, _ := encryption.KidOf(good)
	corrupt := good[:len(good)-4] + "AAAA"
	unknown := strings.Replace(good, kid, "cunknownkid0000000000", 1)
	for name, v := range map[string]string{"corrupt": corrupt, "unknown kid": unknown, "corrupt v2a": "enc:v2a:" + kid + ":AAAA"} {
		out, err := svc.decryptConfigValues(map[string]string{"bind_password": v})
		if !errors.Is(err, ErrConfigUndecryptable) {
			t.Errorf("%s: err = %v, out = %v; want ErrConfigUndecryptable", name, err, out)
		}
		if out != nil && out["bind_password"] == v {
			t.Errorf("%s: the ciphertext was passed on as the secret", name)
		}
	}
	_, err = svc.decryptConfigValues(map[string]string{"bind_password": corrupt})
	if code, status, ok := linkErrorStatus(fmt.Errorf("building: %w", err)); !ok || code != ErrIdentityConfigUndecryptable || status != http.StatusConflict {
		t.Errorf("the refusal maps to %q/%d/%v; want its own i18n code", code, status, ok)
	}
	if _, err := svc.decryptConfigValues(map[string]string{"note": "enc:v1:enc:v1:@@not base64@@"}); err != nil {
		t.Fatalf("a v1-looking plaintext failed the config: %v; want it passed through as before", err)
	}
}
