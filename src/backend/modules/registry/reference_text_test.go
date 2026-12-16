// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package registry

import (
	"errors"
	"net/http"
	"testing"

	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

func TestRegistryRefusesReferenceTextAsPassword(t *testing.T) {
	f := newLinkFixture(t)

	_, err := f.svc.Create(f.context, "user1", CreateRegistryInput{
		Name: "ghcr", URL: "https://ghcr.test", Password: "${secret:GHCR_TOKEN}",
	})
	if !errors.Is(err, coresecrets.ErrReferenceText) {
		t.Fatalf("Create error = %v; want ErrReferenceText", err)
	}
	if code, status, ok := linkErrorStatus(err); !ok || code != ErrRegistryReferenceText || status != http.StatusBadRequest {
		t.Fatalf("linkErrorStatus = %q %d %v; want the reference_text code with a 400", code, status, ok)
	}
	var rows int
	if err := f.db.QueryRow("SELECT COUNT(*) FROM registries").Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("a refused create left %d rows (%v)", rows, err)
	}

	reg, err := f.svc.Create(f.context, "user1", CreateRegistryInput{Name: "ghcr", URL: "https://ghcr.test", Password: "own"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	text := " ${secret:GHCR_TOKEN} "
	if _, _, err := f.svc.Update(f.context, "user1", reg.ID, UpdateRegistryInput{Password: &text}); !errors.Is(err, coresecrets.ErrReferenceText) {
		t.Fatalf("Update error = %v; want ErrReferenceText", err)
	}
	if _, pass, _, err := f.svc.CredentialsByID(f.context, reg.ID); err != nil || pass != "own" {
		t.Fatalf("a refused update changed the password to %q (%v)", pass, err)
	}
}
