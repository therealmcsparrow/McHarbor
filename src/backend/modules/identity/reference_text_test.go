// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package identity

import (
	"errors"
	"net/http"
	"testing"

	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

func TestIdentityRefusesReferenceTextAsClientSecret(t *testing.T) {
	f, svc := ldapFixture(t)
	text := "${secret:IDP_SECRET}"

	_, err := svc.Create(f.ctx, "user1", CreateProviderInput{
		Name: "dir", ProviderType: "ldap", ClientID: "cid", ClientSecret: text,
	})
	if !errors.Is(err, coresecrets.ErrReferenceText) {
		t.Fatalf("Create error = %v; want ErrReferenceText", err)
	}
	if code, status, ok := linkErrorStatus(err); !ok || code != ErrIdentityReferenceText || status != http.StatusBadRequest {
		t.Fatalf("linkErrorStatus = %q %d %v; want the reference_text code with a 400", code, status, ok)
	}
	p, err := svc.Create(f.ctx, "user1", CreateProviderInput{
		Name: "dir", ProviderType: "ldap", ClientID: "cid", ClientSecret: "own-client",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	for name, in := range map[string]UpdateProviderInput{
		"typed": {ClientSecret: &text},
	} {
		if _, _, err := svc.Update(f.ctx, "user1", p.ID, in); !errors.Is(err, coresecrets.ErrReferenceText) {
			t.Fatalf("%s update error = %v; want ErrReferenceText", name, err)
		}
	}
	if got, err := f.sentConfig(t, p.ID); err != nil || got["client_secret"] != "own-client" {
		t.Fatalf("a refused save changed the client secret to %q (%v)", got["client_secret"], err)
	}
}
