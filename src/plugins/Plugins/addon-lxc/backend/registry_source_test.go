// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"database/sql"
	"errors"
	"testing"
)

// fakeRegistryVault is a host secrets view that also resolves stored registry logins.
type fakeRegistryVault struct {
	fakeVault
	code  string
	asked []string
}

// registryRefusal mimics the host's SecretError without importing it.
type registryRefusal string

func (r registryRefusal) Error() string      { return "registry " + string(r) }
func (r registryRefusal) SecretCode() string { return string(r) }

func (v *fakeRegistryVault) ResolveRegistry(_ context.Context, userID, envID, registryID, imageRef, resourceID, resourceName string) (string, string, error) {
	v.asked = append(v.asked, userID+"|"+envID+"|"+registryID+"|"+imageRef+"|"+resourceName)
	if resourceID == "" {
		return "", "", errors.New("the host must be told which container uses the login")
	}
	if v.code != "" {
		return "", "", registryRefusal(v.code)
	}
	return "robot", "t0ken", nil
}

func registryRequest() CreateRequest {
	req := ociRequest()
	req.OCI.RegistrySecret = ""
	req.OCI.RegistryID = "reg-1"
	return req
}

func lxcRowCount(t *testing.T, db *sql.DB) int {
	t.Helper()
	var rows int
	if err := db.QueryRow(`SELECT COUNT(*) FROM plugin_addon_lxc_containers`).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestCreateFromOCIUsesAStoredRegistryLogin(t *testing.T) {
	rpc := &fakeRPC{canRun: true}
	rpc.reply = ociReply(InitNone, []string{"/.mcharbor/oci-run"})
	svc, _ := newTestService(t, rpc)
	vault := &fakeRegistryVault{}
	svc.setVault(vault)
	// A stored login needs registry.view, which the host checks; secrets.reveal is
	// for vault values only, so a requester without it must still get through.
	svc.reveal = fakeReveal{allow: false}

	if _, err := svc.Create(context.Background(), registryRequest()); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if len(vault.asked) != 1 || vault.asked[0] != "user-1|env-a|reg-1|ghcr.io/acme/app:1.2|web" {
		t.Fatalf("the host was asked %v, want the requester, the environment, the row and the image", vault.asked)
	}
	sent, ok := rpc.last(msgCTCreate)
	if !ok || sent.OCI == nil || sent.OCI.Username != "robot" || sent.OCI.Password != "t0ken" {
		t.Fatalf("ct_create oci = %+v", sent.OCI)
	}
	if len(vault.reads) != 0 {
		t.Fatal("a stored registry login also read a vault secret")
	}
}

func TestCreateFromOCIRefusesARegistryLoginBeforeTheHost(t *testing.T) {
	cases := map[string]struct {
		code string
		want error
	}{
		"denied":        {"denied", ErrRegistryDenied},
		"not found":     {"not_found", ErrRegistryNotFound},
		"host mismatch": {"host_mismatch", ErrRegistryHostMismatch},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			rpc := &fakeRPC{canRun: true}
			svc, db := newTestService(t, rpc)
			svc.setVault(&fakeRegistryVault{code: tc.code})
			_, err := svc.Create(context.Background(), registryRequest())
			if !errors.Is(err, tc.want) {
				t.Fatalf("Create = %v, want %v", err, tc.want)
			}
			if _, sent := rpc.last(msgCTCreate); sent {
				t.Fatal("ct_create reached the host after the login was refused")
			}
			if rows := lxcRowCount(t, db); rows != 0 {
				t.Fatalf("a refused create left %d row(s)", rows)
			}
		})
	}
}

func TestCreateFromOCIRegistryLoginOnAnOlderHost(t *testing.T) {
	rpc := &fakeRPC{canRun: true}
	svc, db := newTestService(t, rpc)
	svc.setVault(&fakeVault{})
	_, err := svc.Create(context.Background(), registryRequest())
	if !errors.Is(err, ErrRegistryUnavailable) {
		t.Fatalf("Create = %v, want ErrRegistryUnavailable", err)
	}
	if _, sent := rpc.last(msgCTCreate); sent || lxcRowCount(t, db) != 0 {
		t.Fatal("a host without ResolveRegistry still built or kept something")
	}
}

func TestOCISourceTakesOneCredentialKind(t *testing.T) {
	both := registryRequest()
	both.OCI.RegistrySecret = "acme-pull"
	code, ok := validationCode(validateCreate(both))
	if !ok || code != codeOCISourceConflict {
		t.Fatalf("a secret and a registry together: %q, want %q", code, codeOCISourceConflict)
	}
	if err := validateOCI(&OCISource{Image: "a", RegistryID: "x\ny"}); err == nil {
		t.Error("a registry id with a newline must be refused")
	}
}
