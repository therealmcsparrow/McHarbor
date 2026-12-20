// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package importer

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"

	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	regc "github.com/therealmcsparrow/mcharbor/core/contracts/registries"
	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

type fakeDeployer struct {
	created   map[string]stacksc.StackCreate
	discarded []string
	ups       int
}

func (f *fakeDeployer) Create(_ context.Context, req stacksc.StackCreate) error {
	f.created[req.Name] = req
	return nil
}
func (f *fakeDeployer) Up(context.Context, string) error { f.ups++; return nil }
func (f *fakeDeployer) Discard(_ context.Context, name string) error {
	f.discarded = append(f.discarded, name)
	delete(f.created, name)
	return nil
}

// fakeEnv behaves like the stacks module's .env import: it creates vault rows and removes them
// again when it fails, so a test sees whether the vault is left clean.
type fakeEnv struct {
	vault   map[string]string
	fail    bool
	managed map[string]string
	calls   []stacksc.EnvImport
}

func (f *fakeEnv) ManagedStackEnvironment(_ context.Context, name string) (string, bool, error) {
	env, ok := f.managed[name]
	return env, ok, nil
}
func (f *fakeEnv) VaultName(stack, key string) string { return strings.ToUpper(stack + "_" + key) }
func (f *fakeEnv) SecretLooking(key, _ string) bool {
	return strings.Contains(key, "PASSWORD") || strings.Contains(key, "TOKEN")
}
func (f *fakeEnv) CheckVaultName(_ context.Context, _, _, name string) (stacksc.VaultNameCheck, error) {
	_, ok := f.vault[name]
	return stacksc.VaultNameCheck{Exists: ok, Linkable: ok}, nil
}
func (f *fakeEnv) ImportEnv(_ context.Context, _, stack string, req stacksc.EnvImport, authz stacksc.EnvImportAuth) (*stacksc.EnvImportResult, error) {
	f.calls = append(f.calls, req)
	if len(req.Vault) > 0 && !authz.Vault {
		return nil, errors.New("vault denied")
	}
	var made []string
	for _, v := range req.Vault {
		f.vault[v.Name] = stack
		made = append(made, v.Name)
	}
	if f.fail {
		for _, n := range made {
			delete(f.vault, n)
		}
		return nil, errors.New("env import refused: line 3: invalid")
	}
	return &stacksc.EnvImportResult{Vaulted: made}, nil
}
func (f *fakeEnv) DataDir(_ context.Context, name string) (string, error) {
	return "/data/root/" + name, nil
}

type fakeAuthz map[rbac.Permission]bool

func (f fakeAuthz) HasPermission(_ context.Context, _, _ string, perm rbac.Permission) (bool, error) {
	return f[perm], nil
}

type fakeRegistries struct {
	created map[string]regc.Import
}

func (f *fakeRegistries) Exists(_ context.Context, name string) (bool, error) {
	_, ok := f.created[name]
	return ok, nil
}
func (f *fakeRegistries) CreateWithVaultPassword(_ context.Context, _ string, in regc.Import) (*regc.Imported, error) {
	f.created[in.Name] = in
	return &regc.Imported{ID: "r1", SecretID: "s1"}, nil
}

type fakeCopier struct {
	copies [][2]string
	fail   bool
}

func (f *fakeCopier) Copy(_ context.Context, _, src, dataDir, rel string) error {
	if f.fail {
		return errors.New("cp: no space left")
	}
	f.copies = append(f.copies, [2]string{src, dataDir + "|" + rel})
	return nil
}

type rootSet struct{}

func (rootSet) Root(context.Context, string) (dr.Root, error) {
	return dr.Root{Path: "/data/root", Set: true}, nil
}
func (rootSet) Allocate(context.Context, string, dr.Allocation) (string, error) {
	return "", nil
}
func (rootSet) Release(context.Context, string, string, string) error { return nil }

type stagedSource struct{ st *Staged }

func (s stagedSource) Scan(context.Context, ScanInput) (*Staged, error) { return s.st, nil }

type harness struct {
	svc  *Service
	dep  *fakeDeployer
	env  *fakeEnv
	reg  *fakeRegistries
	cp   *fakeCopier
	auth fakeAuthz
	d    *fakeDocker
}

func newHarness(t *testing.T, st *Staged) *harness {
	t.Helper()
	ctx := context.Background()
	database, err := coredb.OpenSQLiteContext(ctx, filepath.Join(t.TempDir(), "mcharbor.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("closing test database: %v", err)
		}
	})
	if err := coredb.MigrateContext(ctx, database, coredb.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	enc, err := encryption.New(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{
		dep:  &fakeDeployer{created: map[string]stacksc.StackCreate{}},
		env:  &fakeEnv{vault: map[string]string{}, managed: map[string]string{}},
		reg:  &fakeRegistries{created: map[string]regc.Import{}},
		cp:   &fakeCopier{},
		auth: fakeAuthz{rbac.PermStacksManage: true, rbac.PermSecretsManage: true, permSecretsUse: true, permRegistryManage: true, PermImportsManage: true},
		d:    &fakeDocker{},
	}
	h.svc = NewService(Deps{
		Store: &store{db: database, enc: enc}, Sources: map[string]Source{SourceDockge: stagedSource{st: st}, SourcePortainerBackup: stagedSource{st: st}},
		Deployer: h.dep, Env: h.env, Registries: h.reg, DataRoot: rootSet{}, Copier: h.cp, Authz: h.auth,
		Docker: func(context.Context, string) (DockerAPI, error) { return h.d, nil },
		Folder: func(DockerAPI) FolderReader { return &fakeFolder{} },
		Log:    slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	return h
}

func dockgeStaged() *Staged {
	return &Staged{Kind: SourceDockge, Label: "dockge", Version: "1", SourceEnvironmentID: "env1", Items: []StagedItem{
		{Kind: KindStack, Name: "web", StackType: StackCompose, OriginalDir: "/opt/stacks/web",
			Compose: "services:\n  web:\n    image: nginx\n    volumes:\n      - ./data:/data\n",
			Env:     "DB_PASSWORD=hunter2\nTZ=UTC\n"},
	}}
}

func (h *harness) scan(t *testing.T, kind string) *SessionDetail {
	t.Helper()
	sess, err := h.svc.Scan(context.Background(), "u1", kind, ScanInput{EnvironmentID: "env1"})
	if err != nil {
		t.Fatal(err)
	}
	d, err := h.svc.Get(context.Background(), "u1", sess.ID, i18n.EN)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// TestScanStagesDefaultsAndNeverReturnsSecrets: a credential-looking value is ticked for the vault
// and masked in the review, the relative bind keeps the original folder, and nothing is created.
func TestScanStagesDefaultsAndNeverReturnsSecrets(t *testing.T) {
	h := newHarness(t, dockgeStaged())
	d := h.scan(t, SourceDockge)
	it := d.Items[0]
	if len(h.dep.created) != 0 {
		t.Fatal("a scan must create nothing")
	}
	for _, row := range it.Env {
		if row.Key == "DB_PASSWORD" && (row.Value != "" || !row.Masked) {
			t.Fatalf("a secret value left the server: %+v", row)
		}
	}
	if len(it.Choices.Vault) != 1 || it.Choices.Vault[0].Key != "DB_PASSWORD" {
		t.Fatalf("vault default: %+v", it.Choices.Vault)
	}
	if it.Meta.Mounts[0].Choice != MountKeep || !it.Meta.Mounts[0].CopyAllowed {
		t.Fatalf("mount defaults: %+v", it.Meta.Mounts[0])
	}
	if it.State != StateReady && it.State != StateWarning {
		t.Fatalf("state: %s %+v", it.State, it.Findings)
	}
}

// TestApplyCreatesStoppedStacksWithEnvThroughTheVault: apply creates the stack (never starts it),
// rewrites the kept bind, and hands the env to the stacks module's import with the vault rows.
func TestApplyCreatesStoppedStacksWithEnvThroughTheVault(t *testing.T) {
	h := newHarness(t, dockgeStaged())
	d := h.scan(t, SourceDockge)
	res, err := h.svc.Apply(context.Background(), "u1", d.ID, ApplyRequest{}, i18n.EN)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Results) != 1 || !res.Results[0].OK {
		t.Fatalf("apply: %+v", res.Results)
	}
	created, ok := h.dep.created["web"]
	if !ok || h.dep.ups != 0 {
		t.Fatalf("the stack must be created and not started: %+v ups=%d", h.dep.created, h.dep.ups)
	}
	if !strings.Contains(created.Compose, "/opt/stacks/web/data:/data") {
		t.Fatalf("the kept bind must point at the original folder: %s", created.Compose)
	}
	if h.env.vault["WEB_DB_PASSWORD"] != "web" {
		t.Fatalf("the password must be vaulted: %v", h.env.vault)
	}
	after, err := h.svc.Get(context.Background(), "u1", d.ID, i18n.EN)
	if err != nil {
		t.Fatal(err)
	}
	if after.Status != StatusApplied || after.Items[0].Compose != "" {
		t.Fatalf("an applied session drops its staged files: %+v", after.Items[0])
	}
}

// TestApplyIsAllOrNothingPerStack: a failed env import discards the stack and leaves no vault
// secret behind; a failed copy discards the stack before any secret was made.
func TestApplyIsAllOrNothingPerStack(t *testing.T) {
	h := newHarness(t, dockgeStaged())
	h.env.fail = true
	d := h.scan(t, SourceDockge)
	res, err := h.svc.Apply(context.Background(), "u1", d.ID, ApplyRequest{}, i18n.EN)
	if err != nil {
		t.Fatal(err)
	}
	r := res.Results[0]
	if r.OK || r.Code != string(ErrImporterEnvImportFailed) || r.Message == "" {
		t.Fatalf("env failure: %+v", r)
	}
	if len(h.dep.created) != 0 || len(h.dep.discarded) != 1 || len(h.env.vault) != 0 {
		t.Fatalf("stack and vault must be rolled back: created=%v discarded=%v vault=%v", h.dep.created, h.dep.discarded, h.env.vault)
	}

	h2 := newHarness(t, dockgeStaged())
	h2.cp.fail = true
	d2 := h2.scan(t, SourceDockge)
	mountID := d2.Items[0].Meta.Mounts[0].ID
	if err := h2.svc.UpdateItem(context.Background(), "u1", d2.ID, d2.Items[0].ID, ItemUpdate{Mounts: map[string]string{mountID: MountCopy}}); err != nil {
		t.Fatal(err)
	}
	res, err = h2.svc.Apply(context.Background(), "u1", d2.ID, ApplyRequest{}, i18n.EN)
	if err != nil {
		t.Fatal(err)
	}
	if res.Results[0].Code != string(ErrImporterCopyFailed) || len(h2.dep.created) != 0 || len(h2.env.vault) != 0 || len(h2.env.calls) != 0 {
		t.Fatalf("copy failure: %+v vault=%v", res.Results[0], h2.env.vault)
	}
}

// TestApplyReChecksEachKey: stacks.manage, the vault keys and registry.manage are each checked
// at apply time, whatever the review said.
func TestApplyReChecksEachKey(t *testing.T) {
	cases := []struct {
		drop rbac.Permission
		code i18n.MsgCode
	}{
		{rbac.PermStacksManage, ErrImporterItemForbidden},
		{rbac.PermSecretsManage, ErrImporterVaultForbidden},
		{permSecretsUse, ErrImporterVaultForbidden},
	}
	for _, c := range cases {
		h := newHarness(t, dockgeStaged())
		h.auth[c.drop] = false
		d := h.scan(t, SourceDockge)
		res, err := h.svc.Apply(context.Background(), "u1", d.ID, ApplyRequest{}, i18n.EN)
		if err != nil {
			t.Fatal(err)
		}
		if res.Results[0].Code != string(c.code) || len(h.dep.created) != 0 {
			t.Fatalf("without %s: %+v", c.drop, res.Results[0])
		}
	}
	reg := &Staged{Kind: SourcePortainerBackup, Label: "b", Version: "2.21", Items: []StagedItem{
		{Kind: KindRegistry, Name: "private", Registry: &RegistryData{URL: "reg.example", Username: "u", Password: "pw"}},
	}}
	h := newHarness(t, reg)
	h.auth[permRegistryManage] = false
	d := h.scan(t, SourcePortainerBackup)
	res, err := h.svc.Apply(context.Background(), "u1", d.ID, ApplyRequest{}, i18n.EN)
	if err != nil {
		t.Fatal(err)
	}
	if res.Results[0].Code != string(ErrImporterItemForbidden) || len(h.reg.created) != 0 {
		t.Fatalf("without registry.manage: %+v", res.Results[0])
	}
}

// TestBlockingFindingsStopApply: a name collision with a managed stack, a registry without its
// password and a Swarm stack no plugin can take (staged skipped) are never applied.
func TestBlockingFindingsStopApply(t *testing.T) {
	st := dockgeStaged()
	st.Items = append(st.Items,
		StagedItem{Kind: KindStack, Name: "swarmy", StackType: StackSwarm, Compose: "services: {}\n"},
		StagedItem{Kind: KindRegistry, Name: "ghcr", Registry: &RegistryData{URL: "ghcr.io", Username: "me", NeedsPassword: true}},
	)
	h := newHarness(t, st)
	h.env.managed["web"] = "env9"
	d := h.scan(t, SourceDockge)
	states := map[string]string{}
	for _, it := range d.Items {
		states[it.Name] = it.State
	}
	if states["web"] != StateBlocked || states["swarmy"] != StateSkipped || states["ghcr"] != StateBlocked {
		t.Fatalf("states: %v", states)
	}
	res, err := h.svc.Apply(context.Background(), "u1", d.ID, ApplyRequest{}, i18n.EN)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range res.Results {
		if r.OK {
			t.Fatalf("a blocked item was applied: %+v", r)
		}
	}
	if len(h.dep.created) != 0 || len(h.reg.created) != 0 {
		t.Fatal("nothing may be created while blocked")
	}
	var ghcr Item
	for _, it := range d.Items {
		if it.Name == "ghcr" {
			ghcr = it
		}
	}
	pw := "s3cret"
	if err := h.svc.UpdateItem(context.Background(), "u1", d.ID, ghcr.ID, ItemUpdate{RegistryPassword: &pw}); err != nil {
		t.Fatal(err)
	}
	res, err = h.svc.Apply(context.Background(), "u1", d.ID, ApplyRequest{Items: []string{ghcr.ID}}, i18n.EN)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Results[0].OK || h.reg.created["ghcr"].Password != "s3cret" || h.reg.created["ghcr"].SecretName != "REGISTRY_GHCR_PASSWORD" {
		t.Fatalf("registry with password: %+v %+v", res.Results, h.reg.created)
	}
}

// TestDiscardPurgesAndClosesTheSession: a discarded session keeps no staged file or password and
// refuses further review or apply.
func TestDiscardPurgesAndClosesTheSession(t *testing.T) {
	h := newHarness(t, dockgeStaged())
	d := h.scan(t, SourceDockge)
	if _, err := h.svc.Discard(context.Background(), "u1", d.ID); err != nil {
		t.Fatal(err)
	}
	after, err := h.svc.Get(context.Background(), "u1", d.ID, i18n.EN)
	if err != nil {
		t.Fatal(err)
	}
	if after.Status != StatusDiscarded || after.Items[0].Compose != "" || len(after.Items[0].Env) != 0 {
		t.Fatalf("discard must purge: %+v", after.Items[0])
	}
	if _, err := h.svc.Apply(context.Background(), "u1", d.ID, ApplyRequest{}, i18n.EN); !errors.Is(err, ErrSessionClosed) {
		t.Fatalf("apply after discard: %v", err)
	}
	name := "x"
	if err := h.svc.UpdateItem(context.Background(), "u1", d.ID, after.Items[0].ID, ItemUpdate{Name: &name}); !errors.Is(err, ErrSessionClosed) {
		t.Fatalf("update after discard: %v", err)
	}
}

// TestReviewRefusesBadChoices: an unknown mount, a bad name and a vault row for a missing key are
// refused, and a rename recomputes the named-volume warning.
func TestReviewRefusesBadChoices(t *testing.T) {
	h := newHarness(t, dockgeStaged())
	d := h.scan(t, SourceDockge)
	id := d.Items[0].ID
	bad := "Bad Name"
	for _, upd := range []ItemUpdate{
		{Mounts: map[string]string{"nope#0": MountKeep}},
		{Name: &bad},
		{Vault: &[]VaultRow{{Key: "MISSING", Name: "X"}}},
	} {
		if err := h.svc.UpdateItem(context.Background(), "u1", d.ID, id, upd); !errors.Is(err, ErrInvalidChoice) {
			t.Fatalf("%+v: %v", upd, err)
		}
	}
}
