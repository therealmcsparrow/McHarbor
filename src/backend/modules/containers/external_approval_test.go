// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package containers

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
	_ "modernc.org/sqlite"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// approvalVault keeps approvals the way the secrets module does, keyed by type, id and
// environment: approving records one only when canApprove (someone holding secrets.use), a resolve
// passes only an approved reference, and rebind and forget move or drop them.
type approvalVault struct {
	mu         sync.Mutex
	canApprove bool
	approvals  map[secrets.ExternalResource]bool
}

func (v *approvalVault) ResolveSlice(_ context.Context, env []string, scope secrets.ResolveScope) ([]string, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	out := make([]string, 0, len(env))
	for _, e := range env {
		for _, name := range secrets.ExternalReferences(e) {
			if !v.approvals[scope.ApprovalResource()] {
				return nil, &secrets.ExternalError{Ref: name, Reason: secrets.ReasonNotApproved}
			}
			e = strings.ReplaceAll(e, "${secret:"+name+"}", "fetched")
		}
		out = append(out, e)
	}
	return out, nil
}

func (v *approvalVault) ApproveExternalReferences(_ context.Context, res secrets.ExternalResource, values ...string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	for _, val := range values {
		for _, name := range secrets.ExternalReferences(val) {
			switch {
			case v.canApprove:
				v.approvals[res] = true
			case !v.approvals[res]:
				return &secrets.ExternalError{Ref: name, Reason: secrets.ReasonDenied}
			}
		}
	}
	return nil
}

func (v *approvalVault) RebindExternalApprovals(_ context.Context, resourceType, fromID, toID string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	for res := range v.approvals {
		if res.Type == resourceType && res.ID == fromID {
			delete(v.approvals, res)
			res.ID = toID
			v.approvals[res] = true
		}
	}
	return nil
}

func (v *approvalVault) ForgetExternalApprovals(_ context.Context, resourceType, resourceID string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	for res := range v.approvals {
		if res.Type == resourceType && res.ID == resourceID {
			delete(v.approvals, res)
		}
	}
	return nil
}

func (v *approvalVault) ids() []string {
	v.mu.Lock()
	defer v.mu.Unlock()
	out := []string{}
	for res := range v.approvals {
		out = append(out, res.ID+"@"+res.EnvironmentID)
	}
	return out
}

// createDaemon creates containers named "db" with a fresh id each time, inspects and removes them,
// and fails a create when failCreate is set.
type createDaemon struct {
	mu         sync.Mutex
	next       int
	failCreate bool
}

func (d *createDaemon) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	d.mu.Lock()
	defer d.mu.Unlock()
	path := r.URL.Path
	var body string
	switch {
	case r.Method == http.MethodPost && strings.HasSuffix(path, "/containers/create"):
		if d.failCreate {
			w.WriteHeader(http.StatusInternalServerError)
			body = `{"message":"create failed"}`
			break
		}
		d.next++
		w.WriteHeader(http.StatusCreated)
		body = `{"Id":"c` + strconv.Itoa(d.next) + `","Warnings":[]}`
	case r.Method == http.MethodGet && strings.HasSuffix(path, "/json") && strings.Contains(path, "/containers/c"):
		id := strings.TrimSuffix(path[strings.LastIndex(path, "/containers/")+len("/containers/"):], "/json")
		body = `{"Id":"` + id + `","Name":"/db","State":{"Running":false},"Config":{"Image":"postgres","Labels":{}},"HostConfig":{}}`
	case r.Method == http.MethodDelete:
		w.WriteHeader(http.StatusNoContent)
		return
	default:
		w.WriteHeader(http.StatusNotFound)
		body = `{"message":"not found"}`
	}
	if _, err := io.WriteString(w, body); err != nil {
		return
	}
}

func newApprovalFixture(t *testing.T) (*Service, *approvalVault, *createDaemon) {
	t.Helper()
	database, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "approve.db")+"?_pragma=foreign_keys(0)")
	if err != nil {
		t.Fatal(err)
	}
	database.SetMaxOpenConns(1)
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("closing test database: %v", err)
		}
	})
	if err := coredb.Migrate(database, coredb.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	daemon := &createDaemon{}
	srv := httptest.NewServer(daemon)
	t.Cleanup(srv.Close)
	cli, err := client.New(client.WithHost("tcp://"+strings.TrimPrefix(srv.URL, "http://")), client.WithAPIVersion("1.47"))
	if err != nil {
		t.Fatal(err)
	}
	pool := docker.NewClientPool(database, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	pool.SetClient("envA", cli)
	pool.SetClient("envB", cli)
	svc := NewService(pool, database, t.TempDir(), nil)
	vault := &approvalVault{approvals: map[secrets.ExternalResource]bool{}}
	svc.resolver = vault
	return svc, vault, daemon
}

func dbRequest() CreateRequest {
	return CreateRequest{Name: "db", Image: "postgres", Env: []string{"PGPASSWORD=${secret:ext://bao/app/db#password}"}}
}

// TestContainerApprovalBindsToTheDockerIDNotTheName: an approval made on create ends up under the
// id Docker assigned, in the container's environment. The same name in another environment, and
// the same name again after the container is removed, inherit nothing.
func TestContainerApprovalBindsToTheDockerIDNotTheName(t *testing.T) {
	svc, vault, _ := newApprovalFixture(t)
	ctx := context.Background()

	vault.canApprove = true
	resp, err := svc.Create(ctx, "envA", dbRequest())
	if err != nil {
		t.Fatalf("create as someone holding secrets.use: %v", err)
	}
	if got := vault.ids(); len(got) != 1 || got[0] != resp.ID+"@envA" {
		t.Fatalf("approvals = %v, want only %s@envA", got, resp.ID)
	}

	vault.canApprove = false
	var ext *secrets.ExternalError
	if _, err := svc.Create(ctx, "envB", dbRequest()); !errors.As(err, &ext) {
		t.Fatalf("the same name in another environment must not inherit the approval, got %v", err)
	}

	if err := svc.Remove(ctx, "envA", resp.ID, true, false); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if got := vault.ids(); len(got) != 0 {
		t.Fatalf("removing the container must drop its approvals, left %v", got)
	}
	if _, err := svc.Create(ctx, "envA", dbRequest()); !errors.As(err, &ext) {
		t.Fatalf("recreating the name after a removal must need a new approval, got %v", err)
	}
}

// sourceCaller stands in for the secrets module behind the real vault: approvals are kept per
// resource (type, id, environment); approving records one only for an approver, anyone else only
// re-saves one that exists; a fetch passes only for an approved resource.
type sourceCaller struct {
	mu        sync.Mutex
	approvers map[string]bool
	approved  map[secrets.ExternalResource]bool
}

func newSourceCaller(approvers ...string) *sourceCaller {
	c := &sourceCaller{approvers: map[string]bool{}, approved: map[secrets.ExternalResource]bool{}}
	for _, a := range approvers {
		c.approvers[a] = true
	}
	return c
}

func (c *sourceCaller) FetchExternal(_ context.Context, ref secrets.ExternalRef, scope secrets.ResolveScope) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.approved[scope.ApprovalResource()] {
		return "", &secrets.ExternalError{Ref: ref.Raw, Reason: secrets.ReasonNotApproved}
	}
	return "fetched-token", nil
}

func (c *sourceCaller) ApproveExternal(ctx context.Context, ref secrets.ExternalRef, res secrets.ExternalResource) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if u := auth.UserFromContext(ctx); u != nil && c.approvers[u.ID] {
		c.approved[res] = true
		return nil
	}
	if c.approved[res] {
		return nil
	}
	return &secrets.ExternalError{Ref: ref.Raw, Reason: secrets.ReasonDenied}
}

func (c *sourceCaller) SourceEnvironment(context.Context, string) (string, bool, error) {
	return "", true, nil
}

func (c *sourceCaller) RebindExternal(_ context.Context, resourceType, fromID, toID string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for res := range c.approved {
		if res.Type == resourceType && res.ID == fromID {
			delete(c.approved, res)
			res.ID = toID
			c.approved[res] = true
		}
	}
	return nil
}

func (c *sourceCaller) ForgetExternal(_ context.Context, resourceType, resourceID string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for res := range c.approved {
		if res.Type == resourceType && res.ID == resourceID {
			delete(c.approved, res)
		}
	}
	return nil
}

func (c *sourceCaller) ExternalApproved(_ context.Context, _ secrets.ExternalRef, res secrets.ExternalResource) (bool, error) {
	return c.has(res), nil
}

func (c *sourceCaller) RevokeExternal(_ context.Context, _ secrets.ExternalRef, res secrets.ExternalResource) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.approved, res)
	return nil
}

func (c *sourceCaller) has(res secrets.ExternalResource) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.approved[res]
}

// newExternalLinkService is newLinkService with the real vault reaching caller for `ext://`.
func newExternalLinkService(t *testing.T, d *hgDaemon, caller *sourceCaller) *Service {
	t.Helper()
	svc, _ := newLinkService(t, d)
	reg := secrets.NewCallerRegistry()
	if err := reg.Register(caller); err != nil {
		t.Fatal(err)
	}
	svc.resolver = secrets.NewServiceWithCallers(svc.db, nil, grantVault{}, reg)
	return svc
}

const extTokenRef = `{"T":"${secret:ext://vault/app#token}"}`

// TestUnattendedRecreateResolvesOnlyAnApprovedExternalReference: a recreate nobody started (the
// reconciler, an update) resolves an `ext://` reference only when it was approved for this very
// container; the approval then follows it onto the replacement's id.
func TestUnattendedRecreateResolvesOnlyAnApprovedExternalReference(t *testing.T) {
	d := newHGDaemon(nil)
	d.ctrs[hgOldID].Env = []string{"T=old-token"}
	d.ctrs[hgOldID].Labels = map[string]string{secretRefsLabel: extTokenRef}
	caller := newSourceCaller("u1")
	svc := newExternalLinkService(t, d, caller)
	var extErr *secrets.ExternalError
	if _, err := svc.Recreate(context.Background(), "envA", "web", RecreateRequest{Image: "nginx:1.27"}); !errors.As(err, &extErr) {
		t.Fatalf("an unapproved external reference was resolved unattended: %v", err)
	}

	old := secrets.ExternalResource{Type: "container", ID: hgOldID, EnvironmentID: "envA"}
	caller.approved[old] = true
	if _, err := svc.Recreate(context.Background(), "envA", "web", RecreateRequest{Image: "nginx:1.27"}); err != nil {
		t.Fatalf("an approved external reference: %v", err)
	}
	if env := replacementEnv(t, d); !slices.Contains(env, "T=fetched-token") {
		t.Fatalf("replacement env = %v", env)
	}
	if caller.has(old) || !caller.has(secrets.ExternalResource{Type: "container", ID: hgNewID, EnvironmentID: "envA"}) {
		t.Fatal("the approval did not follow the container onto its new id")
	}
}

// TestSelfRecreateParksItsApprovals: McHarbor's own recreate goes through a detached helper whose
// replacement this process never sees, so the approvals move to the self parking key when the
// helper is scheduled and come back to the container when scheduling fails (as it does on Windows,
// where the helper's socket lookup never matches). Either way nothing stays stranded or is lost.
func TestSelfRecreateParksItsApprovals(t *testing.T) {
	f := newSPFixture(t)
	svc := NewService(nil, nil, "/app/data", nil)
	svc.pool = f.poolFor(t)
	vault := &approvalVault{approvals: map[secrets.ExternalResource]bool{}}
	svc.resolver = vault
	own := secrets.ExternalResource{Type: "container", ID: spSelfID, EnvironmentID: "envA"}
	vault.approvals[own] = true

	parked := secrets.ExternalResource{Type: "container", ID: selfApprovalID("envA"), EnvironmentID: "envA"}

	// The helper is scheduled: the approvals wait under the parking key for the replacement.
	scheduled := 0
	svc.scheduleSelfUpdate = func(context.Context, *client.Client, container.InspectResponse, string, string, string, string,
		map[string]string, []string) (string, error) {
		scheduled++
		return "helper", nil
	}
	if _, err := svc.Recreate(context.Background(), "envA", "harbor", RecreateRequest{UnlockProtected: true}); err != nil || scheduled != 1 {
		t.Fatalf("self-recreate: %v (scheduled %d)", err, scheduled)
	}
	if !vault.approvals[parked] || vault.approvals[own] {
		t.Fatalf("a scheduled self-recreate must park the approvals: %v", vault.ids())
	}

	// The container that helper created claims them before resolving, so its own unattended
	// self-recreate still resolves the approved `ext://` variable, and parks them again.
	req := RecreateRequest{UnlockProtected: true, Env: []string{"T=${secret:ext://vault/app#token}"}}
	if _, err := svc.Recreate(context.Background(), "envA", "harbor", req); err != nil {
		t.Fatalf("McHarbor's own container did not claim its parked approval before resolving: %v (%v)", err, vault.ids())
	}
	if !vault.approvals[parked] || vault.approvals[own] {
		t.Fatalf("after the claim and a second schedule the approvals must be parked again: %v", vault.ids())
	}

	// The helper cannot be scheduled: the approvals go back to the container, not stranded.
	svc.scheduleSelfUpdate = func(context.Context, *client.Client, container.InspectResponse, string, string, string, string,
		map[string]string, []string) (string, error) {
		return "", errors.New("no helper")
	}
	if _, err := svc.Recreate(context.Background(), "envA", "harbor", RecreateRequest{UnlockProtected: true}); err == nil {
		t.Fatal("a failed schedule must fail the self-recreate")
	}
	if !vault.approvals[own] || vault.approvals[parked] {
		t.Fatalf("a self-recreate that was not scheduled must leave the approvals on the container: %v", vault.ids())
	}
}

// TestAForeignContainerCannotClaimTheParkedApprovals goes through the real recreate path: an
// ordinary container recreated unattended, with an `ext://` variable and approvals parked for
// McHarbor's own replacement, does not claim them and is refused.
func TestAForeignContainerCannotClaimTheParkedApprovals(t *testing.T) {
	d := newHGDaemon(nil)
	d.ctrs[hgOldID].Env = []string{"T=old-token"}
	d.ctrs[hgOldID].Labels = map[string]string{secretRefsLabel: extTokenRef}
	caller := newSourceCaller()
	svc := newExternalLinkService(t, d, caller)
	parked := secrets.ExternalResource{Type: "container", ID: selfApprovalID("envA"), EnvironmentID: "envA"}
	caller.approved[parked] = true

	var extErr *secrets.ExternalError
	if _, err := svc.Recreate(context.Background(), "envA", "web", RecreateRequest{Image: "nginx:1.27"}); !errors.As(err, &extErr) {
		t.Fatalf("a foreign container resolved with McHarbor's parked approval: %v", err)
	}
	if !caller.has(parked) || caller.has(secrets.ExternalResource{Type: "container", ID: hgOldID, EnvironmentID: "envA"}) {
		t.Fatal("a foreign container claimed the parked approvals")
	}
}

// TestOnlyMcHarborsOwnContainerClaimsParkedApprovals: the parking key is claimed by the container
// this process runs in, and by nothing else, whatever it is called or looks like.
func TestOnlyMcHarborsOwnContainerClaimsParkedApprovals(t *testing.T) {
	f := newSPFixture(t)
	svc := NewService(nil, nil, "/app/data", nil)
	svc.pool = f.poolFor(t)
	if !svc.isOwnContainer(context.Background(), "envA", spSelfID) {
		t.Fatal("McHarbor's own container was not recognised")
	}
	for _, id := range []string{"", "web", hgOldID} {
		if svc.isOwnContainer(context.Background(), "envA", id) {
			t.Fatalf("%q was taken for McHarbor's own container", id)
		}
	}
}

// TestFailedContainerCreateLeavesNoApproval: a create Docker refuses drops the one-off approval,
// so nothing is left for a later container to pick up.
func TestFailedContainerCreateLeavesNoApproval(t *testing.T) {
	svc, vault, daemon := newApprovalFixture(t)
	vault.canApprove = true
	daemon.failCreate = true
	if _, err := svc.Create(context.Background(), "envA", dbRequest()); err == nil {
		t.Fatal("the daemon refused the create; Create must fail")
	}
	if got := vault.ids(); len(got) != 0 {
		t.Fatalf("a failed create must leave no approval, left %v", got)
	}
}
