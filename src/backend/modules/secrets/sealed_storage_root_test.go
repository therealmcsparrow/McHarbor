// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"net/http"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/docker"
)

// TestSealedStoragePutConfinesTheRoot is final-review finding 6: the mode change accepts only the
// roots setup accepts, only /var/lib/mcharbor-sealed (one sealed root per host), so a TPM root can never be
// pointed at a system data directory.
func TestSealedStoragePutConfinesTheRoot(t *testing.T) {
	f := newSealedFix(t)
	for _, root := range []string{"/var/lib/docker", "/srv/sealed", "/etc", "/var/lib/mcharbor-sealed/a/b", "/var/lib/mcharbor-sealed/prod", "/var/lib/mcharbor-sealed-x", "/var/lib/mcharbor-sealed/.."} {
		rec, out := f.do(t, http.MethodPut, "/sealed-storage/env1", `{"mode":"tpm","root":"`+root+`"}`, false)
		if rec.Code != http.StatusBadRequest || out.Code != string(ErrSealedStorageModeInvalid) {
			t.Errorf("root %s: status %d code %q, want 400 %s", root, rec.Code, out.Code, ErrSealedStorageModeInvalid)
		}
	}
	at, err := f.h.store.AtRest(t.Context(), "env1")
	if err != nil || at.Mode == docker.AtRestTPM {
		t.Fatalf("a refused root was stored: %+v, %v", at, err)
	}
	for _, root := range []string{"/var/lib/mcharbor-sealed"} {
		rec, out := f.do(t, http.MethodPut, "/sealed-storage/env1", `{"mode":"tpm","root":"`+root+`"}`, false)
		if rec.Code != http.StatusOK {
			t.Errorf("root %s: status %d code %q, want 200", root, rec.Code, out.Code)
		}
	}
}

// TestVerifyConfinesTheRoot is review finding 2: verify needs no step-up and may fall back to a
// root helper that bind-mounts the root, so it accepts only the root setup accepts and stores none other.
func TestVerifyConfinesTheRoot(t *testing.T) {
	f := newSealedFix(t)
	f.withAgent(nil)
	f.withMarker(nil)
	for _, root := range []string{"/etc", "/var/lib/docker", "/var/lib/mcharbor-sealed/prod", "/"} {
		rec, out := f.do(t, http.MethodPost, "/sealed-storage/env1/verify", `{"root":"`+root+`"}`, false)
		if rec.Code != http.StatusBadRequest || out.Code != string(ErrSealedStorageModeInvalid) {
			t.Errorf("verify root %s: status %d code %q, want 400 %s", root, rec.Code, out.Code, ErrSealedStorageModeInvalid)
		}
	}
	got, err := f.h.store.StorageRecord(t.Context(), "env1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Verification.State != "" || got.Verification.Root != "" {
		t.Fatalf("a refused root was verified and stored: %+v", got.Verification)
	}
}
