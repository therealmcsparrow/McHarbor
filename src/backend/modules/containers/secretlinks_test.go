// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package containers

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/moby/moby/client"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	coredocker "github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

type grantVault struct{}

func (grantVault) HasPermission(context.Context, string, string, rbac.Permission) (bool, error) {
	return true, nil
}

// newLinkService is a containers service over the stateful test daemon, with a real vault.
func newLinkService(t *testing.T, d *hgDaemon) (*Service, *secrets.Service) {
	t.Helper()
	dir := t.TempDir()
	database, err := coredb.OpenSQLite(filepath.Join(dir, "links.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if cerr := database.Close(); cerr != nil {
			t.Log(cerr)
		}
	})
	if err := coredb.Migrate(database, coredb.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`INSERT INTO users (id, username, password_hash) VALUES ('u1', 'u1', 'x')`); err != nil {
		t.Fatal(err)
	}
	enc, err := encryption.New(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(d)
	t.Cleanup(srv.Close)
	cli, err := client.New(client.WithHost("tcp://"+strings.TrimPrefix(srv.URL, "http://")), client.WithAPIVersion("1.47"))
	if err != nil {
		t.Fatal(err)
	}
	pool := coredocker.NewClientPool(database, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	pool.SetClient("envA", cli)
	vault := secrets.NewService(database, enc, grantVault{})
	for name, value := range map[string]string{"DB": "db-value", "PROD": "prod-value"} {
		if _, _, err := vault.Create(context.Background(), "u1", "", secrets.CreateRequest{Name: name, Scope: secrets.ScopeGlobal, Value: value}); err != nil {
			t.Fatal(err)
		}
	}
	return NewService(pool, database, "/app/data", enc), vault
}

func replacementEnv(t *testing.T, d *hgDaemon) []string {
	t.Helper()
	c, ok := d.snapshot()[hgNewID]
	if !ok {
		t.Fatal("no replacement was created")
	}
	return c.Env
}

func asUser(ctx context.Context) context.Context {
	return context.WithValue(ctx, auth.UserContextKey, &auth.User{ID: "u1", Username: "op"})
}

func assertUnlinked(t *testing.T, err error, variable string) {
	t.Helper()
	var unlinked *SecretRefUnlinkedError
	if !errors.As(err, &unlinked) || unlinked.Variable != variable {
		t.Fatalf("err = %v, want SecretRefUnlinkedError naming %s", err, variable)
	}
}

// TestRecreateNeverResolvesALiteralReferenceFromTheRuntimeEnvironment: Compose turned a repository's
// `$${secret:PROD}` into a literal in the container. A recreate carries it on literally, and an
// editor save that sends it back is refused naming the variable.
func TestRecreateNeverResolvesALiteralReferenceFromTheRuntimeEnvironment(t *testing.T) {
	d := newHGDaemon(nil)
	d.ctrs[hgOldID].Env = []string{"X=${secret:PROD}"}
	svc, _ := newLinkService(t, d)
	if _, err := svc.Recreate(asUser(context.Background()), "envA", "web", RecreateRequest{Image: "nginx:1.27"}); err != nil {
		t.Fatal(err)
	}
	if env := replacementEnv(t, d); !slices.Contains(env, "X=${secret:PROD}") || slices.Contains(env, "X=prod-value") {
		t.Fatalf("replacement env = %v, want the literal carried on unresolved", env)
	}

	d2 := newHGDaemon(nil)
	d2.ctrs[hgOldID].Env = []string{"X=${secret:PROD}"}
	svc2, _ := newLinkService(t, d2)
	_, err := svc2.Recreate(asUser(context.Background()), "envA", "web", RecreateRequest{Image: "nginx:1.27", Env: []string{"X=${secret:PROD}"}})
	assertUnlinked(t, err, "X")
	if _, made := d2.snapshot()[hgNewID]; made {
		t.Fatal("a refused recreate created a container")
	}
}

// TestRecreateRefusesALabelReferenceMcHarborNeverRecorded: the refs label can be written by Compose
// or any Docker client, so it is not a record.
func TestRecreateRefusesALabelReferenceMcHarborNeverRecorded(t *testing.T) {
	d := newHGDaemon(nil)
	d.ctrs[hgOldID].Labels = map[string]string{secretRefsLabel: `{"X":"${secret:PROD}"}`}
	svc, _ := newLinkService(t, d)
	_, err := svc.Recreate(context.Background(), "envA", "web", RecreateRequest{Image: "nginx:1.27"})
	assertUnlinked(t, err, "X")
}

// TestRecreateResolvesALinkedReference: a reference McHarbor resolved for this container before
// still resolves.
func TestRecreateResolvesALinkedReference(t *testing.T) {
	d := newHGDaemon(nil)
	d.ctrs[hgOldID].Env = []string{"PASSWORD=db-value"}
	d.ctrs[hgOldID].Labels = map[string]string{secretRefsLabel: `{"PASSWORD":"${secret:DB}"}`}
	svc, vault := newLinkService(t, d)
	if _, err := vault.ResolveValue(context.Background(), "${secret:DB}",
		secrets.ResolveScope{ResourceType: "container", ResourceID: "web"}, "PASSWORD"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Recreate(context.Background(), "envA", "web", RecreateRequest{Image: "nginx:1.27"}); err != nil {
		t.Fatal(err)
	}
	if env := replacementEnv(t, d); !slices.Contains(env, "PASSWORD=db-value") {
		t.Fatalf("replacement env = %v, want the linked reference resolved", env)
	}
}

// TestRecreateRecoversAnUnrecordedReferenceForACallerWithSecretsUse: a variable with no recorded
// row is accepted, and from then on recorded, when the caller holds secrets.use; a variable that
// does have recorded rows only takes the recorded names, whoever asks.
func TestRecreateRecoversAnUnrecordedReferenceForACallerWithSecretsUse(t *testing.T) {
	allow := func(_ context.Context, userID, _ string) (bool, error) { return userID == "u1", nil }

	d := newHGDaemon(nil)
	d.ctrs[hgOldID].Env = []string{"PASSWORD=db-value"}
	d.ctrs[hgOldID].Labels = map[string]string{secretRefsLabel: `{"PASSWORD":"${secret:DB}"}`}
	svc, vault := newLinkService(t, d)
	svc.SetSecretUsePermission(allow)
	if _, err := svc.Recreate(asUser(context.Background()), "envA", "web", RecreateRequest{Image: "nginx:1.27"}); err != nil {
		t.Fatalf("recovery with secrets.use: %v", err)
	}
	if env := replacementEnv(t, d); !slices.Contains(env, "PASSWORD=db-value") {
		t.Fatalf("replacement env = %v", env)
	}
	// Rows are written under the name, then rebound onto the id Docker gave the replacement.
	if linked, err := vault.LinkedNames(context.Background(), "container", "web", hgNewID); err != nil || !slices.Equal(linked["PASSWORD"], []string{"DB"}) {
		t.Fatalf("the recovered link was not recorded: %v, %v", linked, err)
	}

	d2 := newHGDaemon(nil)
	d2.ctrs[hgOldID].Labels = map[string]string{secretRefsLabel: `{"PASSWORD":"${secret:PROD}"}`}
	svc2, vault2 := newLinkService(t, d2)
	svc2.SetSecretUsePermission(allow)
	if _, err := vault2.ResolveValue(context.Background(), "${secret:DB}",
		secrets.ResolveScope{ResourceType: "container", ResourceID: "web"}, "PASSWORD"); err != nil {
		t.Fatal(err)
	}
	_, err := svc2.Recreate(asUser(context.Background()), "envA", "web", RecreateRequest{Image: "nginx:1.27"})
	assertUnlinked(t, err, "PASSWORD")
}

// TestCreateNeedsSecretsUseForEveryReference: creating a container that references a secret is
// making a link, so it needs secrets.use where the secret lives, not containers.manage alone.
func TestCreateNeedsSecretsUseForEveryReference(t *testing.T) {
	req := CreateRequest{Name: "api", Image: "nginx:1.27", Env: []string{"PASSWORD=${secret:DB}"}}
	d := newHGDaemon(nil)
	svc, _ := newLinkService(t, d)
	svc.SetSecretUsePermission(func(context.Context, string, string) (bool, error) { return false, nil })
	_, err := svc.Create(asUser(context.Background()), "envA", req)
	assertUnlinked(t, err, "PASSWORD")
	if _, made := d.snapshot()[hgNewID]; made {
		t.Fatal("a refused create made a container")
	}
	// An external reference is decided by its source's approval, not the vault link rules: with no
	// source to approve it, the create fails naming the reference, and makes nothing.
	ext := CreateRequest{Name: "api", Image: "nginx:1.27", Env: []string{"T=${secret:ext://vault/app#token}"}}
	_, err = svc.Create(asUser(context.Background()), "envA", ext)
	var extErr *secrets.ExternalError
	if !errors.As(err, &extErr) || extErr.Ref != "ext://vault/app#token" {
		t.Fatalf("an unapproved external reference: %v", err)
	}
	if _, made := d.snapshot()[hgNewID]; made {
		t.Fatal("a refused create made a container")
	}
}

// TestAPermittedCreateRecordsItsLink: the links a create makes are what a later recreate relies on,
// so they are recorded against the id the container gets, named or not.
func TestAPermittedCreateRecordsItsLink(t *testing.T) {
	for _, name := range []string{"api", ""} {
		d := newHGDaemon(nil)
		svc, vault := newLinkService(t, d)
		svc.SetSecretUsePermission(func(context.Context, string, string) (bool, error) { return true, nil })
		resp, err := svc.Create(asUser(context.Background()), "envA",
			CreateRequest{Name: name, Image: "nginx:1.27", Env: []string{"PASSWORD=${secret:DB}"}})
		if err != nil {
			t.Fatalf("create %q: %v", name, err)
		}
		linked, err := vault.LinkedNames(context.Background(), "container", resp.ID)
		if err != nil || !slices.Equal(linked["PASSWORD"], []string{"DB"}) {
			t.Fatalf("create %q: links under %s = %v, %v; want PASSWORD=DB", name, resp.ID, linked, err)
		}
		if env := replacementEnv(t, d); !slices.Contains(env, "PASSWORD=db-value") {
			t.Fatalf("create %q: env = %v", name, env)
		}
	}
}

// TestAnExternalReferenceIsLeftToItsSourcesApproval: the vault link rules, and their global
// secrets.use stand-in, no longer judge an `ext://` reference; its source's per-source approval
// does, under the container's id. A malformed external reference is still refused outright.
func TestAnExternalReferenceIsLeftToItsSourcesApproval(t *testing.T) {
	var asked []string
	svc, _ := newLinkService(t, newHGDaemon(nil))
	svc.SetSecretUsePermission(func(_ context.Context, _, envID string) (bool, error) {
		asked = append(asked, envID)
		return true, nil
	})
	if err := svc.checkCreateSecrets(asUser(context.Background()), "envA", []string{"T=${secret:ext://vault/app#token}"}); err != nil {
		t.Fatalf("an external reference was judged by the vault link rules: %v", err)
	}
	if len(asked) != 0 {
		t.Fatalf("secrets.use was asked at %v for an external reference; its source decides", asked)
	}
	for _, bad := range []string{"T=${secret:ext://}", "T=${secret:ext://Vault/app}", "T=${secret:ext://vault/../app}"} {
		if err := svc.checkCreateSecrets(asUser(context.Background()), "envA", []string{bad}); err == nil {
			t.Fatalf("a malformed external reference was accepted: %s", bad)
		}
	}
}

// TestRecreateLetsAnOperatorLinkANewReferenceWithSecretsUse: a reference typed into this request
// is a new link, which needs a signed-in caller holding secrets.use where the secret lives.
func TestRecreateLetsAnOperatorLinkANewReferenceWithSecretsUse(t *testing.T) {
	req := RecreateRequest{Image: "nginx:1.27", Env: []string{"PASSWORD=${secret:DB}"}}

	d := newHGDaemon(nil)
	svc, _ := newLinkService(t, d)
	svc.SetSecretUsePermission(func(context.Context, string, string) (bool, error) { return true, nil })
	_, err := svc.Recreate(context.Background(), "envA", "web", req)
	assertUnlinked(t, err, "PASSWORD")

	d2 := newHGDaemon(nil)
	svc2, _ := newLinkService(t, d2)
	svc2.SetSecretUsePermission(func(context.Context, string, string) (bool, error) { return false, nil })
	_, err = svc2.Recreate(asUser(context.Background()), "envA", "web", req)
	assertUnlinked(t, err, "PASSWORD")

	d3 := newHGDaemon(nil)
	svc3, _ := newLinkService(t, d3)
	svc3.SetSecretUsePermission(func(_ context.Context, userID, envID string) (bool, error) {
		return userID == "u1" && envID == "", nil
	})
	if _, err := svc3.Recreate(asUser(context.Background()), "envA", "web", req); err != nil {
		t.Fatal(err)
	}
	if env := replacementEnv(t, d3); !slices.Contains(env, "PASSWORD=db-value") {
		t.Fatalf("replacement env = %v, want the new link resolved", env)
	}
}
