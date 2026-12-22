// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package envmigrate

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	containersc "github.com/therealmcsparrow/mcharbor/core/contracts/containers"
	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// fakeVol is one volume or folder on a fake host.
type fakeVol struct {
	files, bytes int64
	labels       map[string]string
	// opts marks a volume created with driver options, as a TPM-mode sealed volume is.
	opts bool
}

// fakeStack is a compose stack the fake hosts run: its record's environment, and per host whether
// its containers exist and run.
type fakeStack struct {
	id       string
	env      string
	services []ContainerInfo
	deployed map[string]bool
	running  map[string]bool
}

// world is two fake Docker hosts, the stack records and the vault, behind every contract the
// service uses. fail injects an error at a named step ("stop:web", "up:dst:web", "copy:web_data").
type world struct {
	mu         sync.Mutex
	arch       map[string]string
	stacks     map[string]*fakeStack
	extra      map[string][]ContainerInfo
	volumes    map[string]map[string]*fakeVol
	folders    map[string]map[string]*fakeVol
	networks   map[string]map[string]string
	images     map[string]map[string]ImageInfo
	fail       map[string]error
	mismatch   map[string]bool
	unhealthy  map[string]bool
	deny       map[string]bool
	log        []string
	maintIn    map[string]bool
	moved      map[string]string
	route      string
	secretUses []secrets.StackSecretUse
	copiedSecs []string
	// held are the stacks a migration holds; heldDuringCopy records, per copied volume, what was held.
	held           map[string]bool
	heldDuringCopy map[string][]string
	// policies are the containers' restart policies per host; symlinks the linked paths per host;
	// sticky the containers a removal reports done for but leaves in place.
	policies map[string]map[string]RestartPolicy
	symlinks map[string]map[string]bool
	sticky   map[string]bool
	audits   []string
	// topLinks maps a top-level folder that is a link to its target, per host.
	topLinks map[string]map[string]string
	// restartedBehindStop are stacks something starts again right after the stop (a racing deploy).
	restartedBehindStop map[string]bool
	// breakAfterRemove makes the old host unreadable once a removal succeeded (a crash mid-commit).
	breakAfterRemove bool
	// dataRootMoving are the workloads a running data-root move holds on the source.
	dataRootMoving []dr.Workload
	// afterRemove runs after each successful removal on the old host (a lock takeover mid-commit).
	afterRemove func()
}

// MovingWorkloads is the data-root move activity on the source.
func (w *world) MovingWorkloads(_ context.Context, envID string) ([]dr.Workload, error) {
	if err := w.fail["moves:"+envID]; err != nil {
		return nil, err
	}
	if envID != "src" {
		return nil, nil
	}
	return w.dataRootMoving, nil
}

func newWorld() *world {
	w := &world{
		arch:      map[string]string{"src": "amd64", "dst": "amd64"},
		stacks:    map[string]*fakeStack{},
		extra:     map[string][]ContainerInfo{},
		volumes:   map[string]map[string]*fakeVol{"src": {}, "dst": {}},
		folders:   map[string]map[string]*fakeVol{"src": {}, "dst": {}},
		networks:  map[string]map[string]string{"src": {"bridge": ""}, "dst": {"bridge": ""}},
		images:    map[string]map[string]ImageInfo{"src": {}, "dst": {}},
		fail:      map[string]error{},
		mismatch:  map[string]bool{},
		unhealthy: map[string]bool{},
		deny:      map[string]bool{},
		maintIn:   map[string]bool{},
		moved:     map[string]string{},
		route:     containersc.RouteDirectAgent,

		held:           map[string]bool{},
		heldDuringCopy: map[string][]string{},
		policies:       map[string]map[string]RestartPolicy{"src": {}, "dst": {}},
		symlinks:       map[string]map[string]bool{"src": {}, "dst": {}},
		sticky:         map[string]bool{},
		topLinks:       map[string]map[string]string{"src": {}, "dst": {}},

		restartedBehindStop: map[string]bool{},
	}
	return w
}

// --- stacks.Rehomer: Hold and Release ---

func (w *world) Hold(_ context.Context, name, _ string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.failing("hold:" + name); err != nil {
		return err
	}
	if w.held[name] {
		return stacksc.ErrScaleBusy
	}
	w.held[name] = true
	w.record("hold:" + name)
	return nil
}

func (w *world) Release(_ context.Context, name, _ string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.held[name] {
		delete(w.held, name)
		w.record("release:" + name)
	}
}

// --- Hosts: restart policies and symlinks ---

func (w *world) DisableRestart(_ context.Context, envID string, ids []string) (map[string]RestartPolicy, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := map[string]RestartPolicy{}
	for _, id := range ids {
		p, ok := w.policies[envID][id]
		if !ok {
			p = RestartPolicy{Name: "unless-stopped"}
		}
		out[id] = p
		w.policies[envID][id] = RestartPolicy{Name: "no"}
		w.record("norestart:" + envID + ":" + id)
	}
	return out, nil
}

func (w *world) RestoreRestart(_ context.Context, envID string, policies map[string]RestartPolicy) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	for id, p := range policies {
		w.policies[envID][id] = p
		w.record("restart:" + envID + ":" + id + "=" + p.Name)
	}
	return nil
}

func (w *world) Symlinked(_ context.Context, envID, path string) (bool, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.symlinks[envID][path], nil
}

// ResolveTop follows topLinks like the helper script: up to eight hops, every landing returned.
func (w *world) ResolveTop(_ context.Context, envID, p string) ([]string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := []string{p}
	cur := p
	for hops := 0; ; hops++ {
		moved := false
		for link, target := range w.topLinks[envID] {
			if cur == link || strings.HasPrefix(cur, link+"/") {
				cur = target + strings.TrimPrefix(cur, link)
				moved = true
				break
			}
		}
		if !moved {
			return out, nil
		}
		if hops >= maxLinkHops {
			return nil, errors.New("too many links")
		}
		out = append(out, cur)
	}
}

func (w *world) heldNames() []string {
	var out []string
	for n := range w.held {
		out = append(out, n)
	}
	return out
}

// addStack puts a running stack called name on the source with one service using vol.
func (w *world) addStack(name, vol string, ports ...string) *fakeStack {
	st := &fakeStack{id: "stk-" + name, env: "src", deployed: map[string]bool{"src": true}, running: map[string]bool{"src": true}}
	svc := ContainerInfo{ID: name + "-1", Name: name + "-app-1", Image: "nginx:1", Project: name, Ports: ports}
	if vol != "" {
		svc.Mounts = append(svc.Mounts, MountInfo{Type: "volume", Name: vol, Destination: "/data"})
		w.volumes["src"][vol] = &fakeVol{files: 3, bytes: 300, labels: map[string]string{}}
	}
	st.services = []ContainerInfo{svc}
	w.stacks[name] = st
	w.images["src"]["nginx:1"] = ImageInfo{Ref: "nginx:1", Present: true, Arch: "amd64"}
	return st
}

func (w *world) record(s string) { w.log = append(w.log, s) }

func (w *world) failing(key string) error { return w.fail[key] }

// --- stacks.Rehomer ---

func (w *world) MigratableStacks(_ context.Context, envID string) ([]stacksc.MigratableStack, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	var out []stacksc.MigratableStack
	for name, st := range w.stacks {
		if st.env == envID {
			out = append(out, stacksc.MigratableStack{ID: st.id, Name: name, EnvironmentID: envID, Orchestrator: "compose"})
		}
	}
	return out, nil
}

func (w *world) Stop(_ context.Context, ref stacksc.Ref) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.failing("stop:" + ref.EnvironmentID + ":" + ref.Name); err != nil {
		return err
	}
	st := w.stacks[ref.Name]
	if st == nil || st.env != ref.EnvironmentID {
		return stacksc.ErrRehomeMismatch
	}
	if !w.restartedBehindStop[ref.Name] {
		st.running[ref.EnvironmentID] = false
	}
	w.record("stop:" + ref.EnvironmentID + ":" + ref.Name)
	return nil
}

func (w *world) Rehome(_ context.Context, name, from, to string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.failing("rehome:" + to + ":" + name); err != nil {
		return err
	}
	st := w.stacks[name]
	if st == nil || st.env != from {
		return stacksc.ErrRehomeMismatch
	}
	st.env = to
	w.record("rehome:" + to + ":" + name)
	return nil
}

func (w *world) Up(_ context.Context, ref stacksc.Ref) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.failing("up:" + ref.EnvironmentID + ":" + ref.Name); err != nil {
		return err
	}
	st := w.stacks[ref.Name]
	if st == nil || st.env != ref.EnvironmentID {
		return stacksc.ErrRehomeMismatch
	}
	st.deployed[ref.EnvironmentID] = true
	st.running[ref.EnvironmentID] = true
	w.record("up:" + ref.EnvironmentID + ":" + ref.Name)
	return nil
}

// --- containers.DataCopier and ContainerMover ---

func (w *world) store(env string, src containersc.Source) map[string]*fakeVol {
	if src.Volume != "" {
		return w.volumes[env]
	}
	return w.folders[env]
}

func key(src containersc.Source) string {
	if src.Volume != "" {
		return src.Volume
	}
	return src.Path
}

func (w *world) Copy(_ context.Context, c containersc.CopySpec, progress func(containersc.Progress)) (containersc.CopyResult, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	k := key(c.From)
	if err := w.failing("copy:" + k); err != nil {
		return containersc.CopyResult{}, err
	}
	from := w.store(c.SourceEnv, c.From)[k]
	if from == nil {
		return containersc.CopyResult{}, errors.New("no source " + k)
	}
	dst := w.store(c.TargetEnv, c.To)
	to := dst[k]
	if to == nil {
		if c.To.Volume != "" {
			return containersc.CopyResult{}, errors.New("no target volume " + k)
		}
		to = &fakeVol{labels: map[string]string{}}
		dst[k] = to
	}
	to.files, to.bytes = from.files, from.bytes
	if w.mismatch[k] {
		to.files--
	}
	if progress != nil {
		progress(containersc.Progress{Bytes: from.bytes})
	}
	w.heldDuringCopy[k] = w.heldNames()
	w.record("copy:" + k)
	return containersc.CopyResult{Route: w.route, Bytes: from.bytes}, nil
}

func (w *world) Measure(_ context.Context, envID string, src containersc.Source) (int64, int64, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	v := w.store(envID, src)[key(src)]
	if v == nil {
		return 0, 0, nil
	}
	return v.files, v.bytes, nil
}

func (w *world) Checksum(ctx context.Context, envID string, src containersc.Source) (string, error) {
	files, bytes, err := w.Measure(ctx, envID, src)
	return time.Duration(files*1000 + bytes).String(), err
}

func (w *world) Route(context.Context, string, string) string { return w.route }

func (w *world) TransferImage(_ context.Context, sourceEnv, targetEnv, ref string, _ func(containersc.Progress)) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.images[targetEnv][ref] = w.images[sourceEnv][ref]
	w.record("transfer:" + ref)
	return nil
}

func (w *world) MoveWithProgress(_ context.Context, m containersc.MoveSpec, _ func(containersc.Progress)) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.failing("move:" + m.ContainerID); err != nil {
		return "", err
	}
	for i, c := range w.extra[m.SourceEnv] {
		if c.ID == m.ContainerID {
			w.extra[m.SourceEnv][i].Running = false
			moved := c
			moved.ID = c.ID + "-moved"
			moved.Running = true
			w.extra[m.TargetEnv] = append(w.extra[m.TargetEnv], moved)
			w.moved[c.ID] = moved.ID
			w.record("move:" + c.ID)
			return moved.ID, nil
		}
	}
	return "", errors.New("no such container")
}

// --- Hosts ---

func (w *world) Inventory(_ context.Context, envID string) (HostInventory, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.failing("inventory:" + envID); err != nil {
		return HostInventory{}, err
	}
	inv := HostInventory{Arch: w.arch[envID], Volumes: map[string]VolumeInfo{}, Networks: map[string]string{}}
	for name, st := range w.stacks {
		if !st.deployed[envID] {
			continue
		}
		for _, svc := range st.services {
			c := svc
			c.Running = st.running[envID]
			if envID == "dst" && w.unhealthy[name] {
				c.Health = "unhealthy"
			}
			inv.Containers = append(inv.Containers, c)
		}
	}
	inv.Containers = append(inv.Containers, w.extra[envID]...)
	for n, v := range w.volumes[envID] {
		inv.Volumes[n] = VolumeInfo{Name: n, Driver: "local", Labels: v.labels, HasOptions: v.opts}
	}
	for n, p := range w.networks[envID] {
		inv.Networks[n] = p
	}
	return inv, nil
}

func (w *world) Image(_ context.Context, envID, ref string) (ImageInfo, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.images[envID][ref], nil
}

func (w *world) PullImage(_ context.Context, envID, ref string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.failing("pull:" + ref); err != nil {
		return err
	}
	w.images[envID][ref] = ImageInfo{Ref: ref, Present: true}
	w.record("pull:" + envID + ":" + ref)
	return nil
}

func (w *world) VolumeState(_ context.Context, envID, name string) (bool, bool, string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	v := w.volumes[envID][name]
	if v == nil {
		return false, true, "", nil
	}
	return true, v.files == 0, v.labels[MigrationLabel], nil
}

func (w *world) FolderEmpty(_ context.Context, envID, path string) (bool, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	v := w.folders[envID][path]
	return v == nil || v.files == 0, nil
}

func (w *world) CreateVolume(_ context.Context, envID string, like VolumeInfo, migrationID string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	labels := map[string]string{MigrationLabel: migrationID}
	w.volumes[envID][like.Name] = &fakeVol{labels: labels}
	w.record("create:" + envID + ":" + like.Name)
	return nil
}

func (w *world) EmptyVolume(_ context.Context, envID, name string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if v := w.volumes[envID][name]; v != nil {
		v.files, v.bytes = 0, 0
	}
	w.record("empty:" + envID + ":" + name)
	return nil
}

func (w *world) RemoveVolume(_ context.Context, envID, name string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.volumes[envID], name)
	w.record("rmvol:" + envID + ":" + name)
	return nil
}

func (w *world) FillVolume(_ context.Context, envID, name string, mib int) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.volumes[envID][name].files, w.volumes[envID][name].bytes = 1, int64(mib)<<20
	return nil
}

func (w *world) StartContainer(_ context.Context, envID, id string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	for i := range w.extra[envID] {
		if w.extra[envID][i].ID == id {
			w.extra[envID][i].Running = true
		}
	}
	w.record("start:" + envID + ":" + id)
	return nil
}

func (w *world) RemoveContainer(_ context.Context, envID, id string) error {
	// The hook runs after the mutex is released, so it may call back into the service.
	var hook func()
	defer func() {
		if hook != nil {
			hook()
		}
	}()
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.failing("rm:" + envID + ":" + id); err != nil {
		return err
	}
	if w.sticky[id] {
		w.record("rm-ignored:" + envID + ":" + id)
		return nil
	}
	for _, st := range w.stacks {
		for _, svc := range st.services {
			if svc.ID == id {
				st.deployed[envID] = false
			}
		}
	}
	kept := w.extra[envID][:0]
	for _, c := range w.extra[envID] {
		if c.ID != id {
			kept = append(kept, c)
		}
	}
	w.extra[envID] = kept
	w.record("rm:" + envID + ":" + id)
	if w.breakAfterRemove {
		w.fail["inventory:"+envID] = errors.New("connection reset: the node went down")
		w.fail["rm:"+envID+":web-1"] = errors.New("connection reset: the node went down")
	}
	hook = w.afterRemove
	return nil
}

// --- Authorizer, Vault, maintenance.Switch, Auditor ---

func (w *world) HasPermission(_ context.Context, _ string, envID string, perm rbac.Permission) (bool, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return !w.deny[envID+"|"+string(perm)], nil
}

func (w *world) ReferencedByStacks(context.Context, []string) ([]secrets.StackSecretUse, error) {
	return w.secretUses, nil
}

func (w *world) EnvironmentSecretExists(context.Context, string, string) (bool, error) {
	return false, nil
}

func (w *world) CopyToEnvironment(_ context.Context, _ string, secretID, _ string) (*secrets.Secret, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.copiedSecs = append(w.copiedSecs, secretID)
	return &secrets.Secret{ID: "copy-" + secretID}, nil
}

func (w *world) RecordContext(_ context.Context, _, _ string, e audit.Entry) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.audits = append(w.audits, e.Action+" "+e.Details)
	return nil
}

func (w *world) audited(action string) []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	var out []string
	for _, a := range w.audits {
		if strings.HasPrefix(a, action+" ") {
			out = append(out, a)
		}
	}
	return out
}

func (w *world) Enter(_ context.Context, envID, _, _ string) (bool, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.maintIn[envID] {
		return false, nil
	}
	w.maintIn[envID] = true
	w.record("maint-on:" + envID)
	return true, nil
}

func (w *world) Exit(_ context.Context, envID, _ string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.maintIn[envID] = false
	w.record("maint-off:" + envID)
	return nil
}

// fixture is a Service over a migrated SQLite database and a world.
type fixture struct {
	svc   *Service
	w     *world
	admin Actor
}

func newFixture(t *testing.T, w *world, opts ...func(*Deps)) *fixture {
	t.Helper()
	database, err := coredb.OpenSQLite(filepath.Join(t.TempDir(), "m.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeutil.Report(database.Close(), "database") })
	if err := coredb.Migrate(database, coredb.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`INSERT INTO environments (id, name) VALUES ('src', 'Old host'), ('dst', 'New host')`); err != nil {
		t.Fatal(err)
	}
	d := Deps{
		DB: database, Stacks: w, Copier: w, Mover: w, Hosts: w, Vault: w, Maint: w, Authz: w, Audit: w, Moves: w,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), VerifyTimeout: 40 * time.Millisecond, PollInterval: 5 * time.Millisecond,
		NodeID: "node-a",
	}
	for _, o := range opts {
		o(&d)
	}
	return &fixture{svc: NewService(d), w: w, admin: Actor{ID: "u1", Username: "alice"}}
}

// plan plans src -> dst with the probe skipped.
func (f *fixture) plan(t *testing.T, req PlanRequest) *Migration {
	t.Helper()
	req.SourceEnv, req.TargetEnv, req.SkipProbe = "src", "dst", true
	m, err := f.svc.Plan(context.Background(), f.admin, req)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// run starts m and drives it to the end synchronously.
func (f *fixture) run(t *testing.T, m *Migration) *Migration {
	t.Helper()
	ctx := context.Background()
	if _, err := f.svc.Start(ctx, f.admin, m.ID); err != nil {
		t.Fatal(err)
	}
	f.svc.drive(ctx, m.ID)
	out, err := f.svc.d.Store.get(ctx, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func codes(p Plan) map[string]string {
	out := map[string]string{}
	for _, f := range p.Findings {
		out[f.Code] = f.Severity
	}
	return out
}

func itemFor(m *Migration, ref string) Item {
	for _, it := range m.Items {
		if it.Ref == ref {
			return it
		}
	}
	return Item{}
}
