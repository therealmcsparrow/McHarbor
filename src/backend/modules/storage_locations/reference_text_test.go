// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package storage_locations

import (
	"errors"
	"net/http"
	"testing"

	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

func TestStorageLocationsRefuseReferenceTextInAnyCredentialField(t *testing.T) {
	f := newLinkFixture(t)
	text := "${secret:GHCR_TOKEN}"

	_, _, err := f.svc.Create(f.ctx, "user1", CreateStorageLocationInput{
		Name: "bucket", LocationType: "sftp", Host: "sftp.invalid", BasePath: "/x", SecretAccessKey: text,
	})
	if !errors.Is(err, coresecrets.ErrReferenceText) {
		t.Fatalf("Create error = %v; want ErrReferenceText", err)
	}
	if code, status, ok := linkErrorStatus(err); !ok || code != ErrStorageReferenceText || status != http.StatusBadRequest {
		t.Fatalf("linkErrorStatus = %q %d %v; want the reference_text code with a 400", code, status, ok)
	}

	loc := f.linked(t)
	for name, in := range map[string]UpdateStorageLocationInput{
		"typed": {Passphrase: &text},
	} {
		if _, _, err := f.svc.Update(f.ctx, "user1", loc.ID, in); !errors.Is(err, coresecrets.ErrReferenceText) {
			t.Fatalf("%s update error = %v; want ErrReferenceText", name, err)
		}
	}
}
