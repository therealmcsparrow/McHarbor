// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	clusterc "github.com/therealmcsparrow/mcharbor/core/contracts/cluster"
	"github.com/therealmcsparrow/mcharbor/core/dbconfig"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/unseal"
)

const testDSN = "postgres://u:geheim@db/mch"

// masterInstall is one install: a database, and per server a data directory and its running process.
type masterInstall struct {
	t       *testing.T
	db      *sql.DB
	members []clusterc.Instance
	driver  string
	audited []string
	v1, v2  string
}

type masterServer struct {
	in     *masterInstall
	id     string
	dir    string
	envKey string
	enc    *encryption.Service
	ctl    *unseal.Controller
	svc    *Service
	m      *MasterChanger
	worker *Rekeyer
}

// boot starts the process the way the platform does: master, seal decision, ring.
func (s *masterServer) boot() error {
	s.in.t.Helper()
	key, src, err := encryption.LoadMaster(s.dir, s.envKey)
	if err != nil {
		return err
	}
	s.enc = encryption.NewSealed()
	if key != nil {
		if err := s.enc.InstallMaster(key); err != nil {
			return err
		}
	}
	if stored, err := dbconfig.Load(s.dir, s.enc); err != nil {
		return err
	} else if stored != nil && stored.DSN != testDSN {
		return errors.New("the database configuration lost its connection string")
	}
	ctx := context.Background()
	if s.ctl, err = unseal.Boot(ctx, unseal.BootDeps{DB: s.in.db, Enc: s.enc, DataDir: s.dir, NodeID: s.id, Driver: s.in.driver, MasterSource: src, Logger: quiet()}); err != nil {
		return err
	}
	store := NewStore(s.in.db)
	ring := NewReloader(store, s.enc, quiet())
	if !s.ctl.Sealed() {
		if err := ring.Boot(ctx, func(context.Context, bool) error { return nil }); err != nil {
			return err
		}
	}
	s.worker = NewRekeyer(store, s.in.db, s.enc, quiet(), nil, ring.Reload)
	source := MasterSourceDataDir
	if s.envKey != "" {
		source = MasterSourceFile
	}
	s.m = NewMasterChanger(MasterChangerDeps{DB: s.in.db, Enc: s.enc, Ring: ring, Rekeyer: s.worker, Control: s.ctl, NodeID: s.id, Source: source,
		Previous: func(ctx context.Context) (PreviousReport, error) { return s.svc.PreviousMasterReport(ctx) },
		Members: func(context.Context) ([]clusterc.Instance, error) {
			out := append([]clusterc.Instance(nil), s.in.members...)
			for i := range out {
				out[i].Self = out[i].ID == s.id
			}
			return out, nil
		},
		Audit:  func(_ context.Context, e audit.Entry) { s.in.audited = append(s.in.audited, e.Action) },
		Logger: quiet()})
	s.svc = NewService(ServiceDeps{DB: s.in.db, Enc: s.enc, Ring: ring, Rekeyer: s.worker, Switcher: NewSwitcher(ring, s.worker, nil, nil), Master: s.m, DataDir: s.dir})
	return nil
}

func (s *masterServer) mustBoot() {
	s.in.t.Helper()
	if err := s.boot(); err != nil {
		s.in.t.Fatalf("%s does not start: %v", s.id, err)
	}
}

func (s *masterServer) follow() {
	s.in.t.Helper()
	if err := s.m.Follow(context.Background()); err != nil {
		s.in.t.Fatalf("%s: %v", s.id, err)
	}
}

// opens proves the server reads a ring value and one sealed directly by the very first master.
func (s *masterServer) opens() {
	s.in.t.Helper()
	for name, v := range map[string]string{"ring value": s.in.v2, "old-format value": s.in.v1} {
		if got, err := s.enc.Decrypt(v); err != nil || got != name {
			s.in.t.Fatalf("%s: %s reads %q, %v", s.id, name, got, err)
		}
	}
}

func (s *masterServer) pending() bool {
	s.in.t.Helper()
	st, err := s.m.Status(context.Background())
	if err != nil {
		s.in.t.Fatal(err)
	}
	return st.Pending
}

func newMasterInstall(t *testing.T, envKey string, ids ...string) (*masterInstall, []*masterServer) {
	t.Helper()
	database, _ := migratedDB(t)
	in := &masterInstall{t: t, db: database, driver: "sqlite"}
	if len(ids) > 1 {
		in.driver = "postgres"
	}
	var servers []*masterServer
	for _, id := range ids {
		in.members = append(in.members, clusterc.Instance{ID: id, Hostname: id, Alive: true})
		s := &masterServer{in: in, id: id, dir: t.TempDir(), envKey: envKey}
		s.mustBoot()
		servers = append(servers, s)
	}
	var err error
	if in.v1, err = servers[0].enc.EncryptMaster("old-format value"); err != nil {
		t.Fatal(err)
	}
	if in.v2, err = servers[0].enc.Encrypt("ring value"); err != nil {
		t.Fatal(err)
	}
	return in, servers
}

func keyInUse(t *testing.T, s *masterServer) string {
	t.Helper()
	return base64.StdEncoding.EncodeToString(s.enc.KeyMaterial())
}

// TestMasterChangeLive: the key file in the data directory is replaced while McHarbor runs, every value
// stays readable, a restart needs nothing extra, and the data key follows.
func TestMasterChangeLive(t *testing.T) {
	in, servers := newMasterInstall(t, "", "a")
	s := servers[0]
	before, kid := keyInUse(t, s), s.enc.ActiveKid()
	res, err := s.m.Change(context.Background(), "admin", MasterChangeInput{})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Live || res.MasterKey != "" {
		t.Fatalf("a live change answered %+v; it must not reveal the key", res)
	}
	after := keyInUse(t, s)
	if after == before {
		t.Fatal("the master key did not change")
	}
	s.opens()
	s.mustBoot()
	if keyInUse(t, s) != after {
		t.Fatal("the restart does not use the new key file")
	}
	s.opens()
	s.follow()
	if s.pending() || s.enc.ActiveKid() == kid {
		t.Fatalf("pending=%v, data key rotated=%v", s.pending(), s.enc.ActiveKid() != kid)
	}
	if strings.Join(in.audited, ",") != ActionMasterChanged {
		t.Fatalf("audited %v", in.audited)
	}
}

// TestMasterChangeLiveInterrupted: a process that stops at any step starts again with every value readable.
func TestMasterChangeLiveInterrupted(t *testing.T) {
	for step, changed := range map[string]bool{"stored": false, "file": true} {
		t.Run(step, func(t *testing.T) {
			_, servers := newMasterInstall(t, "", "a")
			s := servers[0]
			before := keyInUse(t, s)
			s.m.afterStep = func(name string) error {
				if name == step {
					return errors.New("the power went out")
				}
				return nil
			}
			if _, err := s.m.Change(context.Background(), "admin", MasterChangeInput{}); err == nil {
				t.Fatal("the interrupted change reported success")
			}
			s.mustBoot()
			s.opens()
			if got := keyInUse(t, s) != before; got != changed {
				t.Fatalf("after the restart the key changed=%v, want %v", got, changed)
			}
			s.follow()
			if s.pending() {
				t.Fatal("the change still waits")
			}
			s.mustBoot()
			s.opens()
			if _, err := s.m.Change(context.Background(), "admin", MasterChangeInput{}); err != nil && !errors.Is(err, ErrRunActive) && !errors.Is(err, ErrMasterPreviousInUse) {
				t.Fatalf("a new attempt: %v", err)
			}
		})
	}
}

// TestMasterChangePrepared: with the key outside the data directory the old key keeps working until each
// server restarted with the new one, database.json included, and nobody sets ENCRYPTION_KEY_PREVIOUS.
func TestMasterChangePrepared(t *testing.T) {
	in, servers := newMasterInstall(t, masterA, "a", "b")
	a, b := servers[0], servers[1]
	for _, s := range servers {
		if err := dbconfig.Save(s.dir, s.enc, dbconfig.Stored{Driver: "postgres", DSN: testDSN}); err != nil {
			t.Fatal(err)
		}
	}
	kid := a.enc.ActiveKid()
	res, err := a.m.Change(context.Background(), "admin", MasterChangeInput{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Live || res.MasterKey == "" || res.MasterKey == masterA {
		t.Fatalf("a prepared change must return the new key once, got live=%v", res.Live)
	}
	if _, err := a.m.Change(context.Background(), "admin", MasterChangeInput{}); !errors.Is(err, ErrMasterPending) {
		t.Fatalf("a second change while one waits = %v", err)
	}
	b.follow()

	// Restarting on the old key changes nothing.
	a.mustBoot()
	a.follow()
	a.opens()

	a.envKey = res.MasterKey
	a.mustBoot()
	a.opens()
	a.follow()
	b.follow()
	b.opens()
	if !a.pending() || a.enc.ActiveKid() != kid {
		t.Fatal("the change finished, or the data key rotated, while server b runs on the old key")
	}
	if err := b.m.Cancel(context.Background()); !errors.Is(err, ErrMasterInUse) {
		t.Fatalf("cancelling after server a moved = %v", err)
	}

	b.envKey = res.MasterKey
	b.mustBoot()
	b.opens()
	b.follow()
	if b.pending() || b.enc.ActiveKid() == kid {
		t.Fatalf("pending=%v, rotated=%v after the last server followed", b.pending(), b.enc.ActiveKid() != kid)
	}
	a.follow()
	if strings.Join(in.audited, ",") != ActionMasterChanged {
		t.Fatalf("audited %v, want the end of the change once", in.audited)
	}
	for _, s := range servers {
		if err := s.svc.d.Ring.Reload(context.Background()); err != nil {
			t.Fatal(err)
		}
		s.opens()
		s.mustBoot()
	}
	old := &masterServer{in: in, id: "c", dir: t.TempDir(), envKey: masterA}
	if err := old.boot(); !errors.Is(err, ErrMasterKeyMismatch) {
		t.Fatalf("a server on the old key starts: %v", err)
	}
}

// TestMasterChangeCancel: a waiting change is dropped, the old key stays and the new one opens nothing.
func TestMasterChangeCancel(t *testing.T) {
	in, servers := newMasterInstall(t, masterA, "a")
	s := servers[0]
	if err := s.m.Cancel(context.Background()); !errors.Is(err, ErrMasterNoPending) {
		t.Fatalf("cancelling nothing = %v", err)
	}
	res, err := s.m.Change(context.Background(), "admin", MasterChangeInput{})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.m.Cancel(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s.pending() {
		t.Fatal("the cancelled change still waits")
	}
	s.mustBoot()
	s.opens()
	late := &masterServer{in: in, id: "a", dir: t.TempDir(), envKey: res.MasterKey}
	if err := late.boot(); !errors.Is(err, ErrMasterKeyMismatch) {
		t.Fatalf("the cancelled key starts a server: %v", err)
	}
}

// TestMasterChangeRefusals: with the vault seal on the seal keeps replacing the master itself, and an
// offline server has to be accepted, since it needs the new key before it can start.
func TestMasterChangeRefusals(t *testing.T) {
	in, servers := newMasterInstall(t, masterA, "a", "gone")
	in.members = in.members[:1]
	s := servers[0]
	ctx := context.Background()
	in.members = append(in.members, clusterc.Instance{ID: "b", Hostname: "b"})
	if _, err := s.m.Change(ctx, "admin", MasterChangeInput{}); !errors.Is(err, ErrMasterNodesOffline) {
		t.Fatalf("with a server offline = %v", err)
	}
	if _, err := s.m.Change(ctx, "admin", MasterChangeInput{AcceptOffline: true}); err != nil {
		t.Fatalf("with the offline server accepted = %v", err)
	}

	store := s.ctl.Store()
	cfg, err := store.Config(ctx)
	if err != nil {
		t.Fatal(err)
	}
	cfg.State, cfg.SealID = unseal.ConfigEnabled, unseal.NewID()
	if err := store.Tx(ctx, func(tx *sql.Tx) error { return store.SaveConfigTx(ctx, tx, &cfg) }); err != nil {
		t.Fatal(err)
	}
	before, err := s.m.store.Keys(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.m.Change(ctx, "admin", MasterChangeInput{}); !errors.Is(err, ErrMasterSealOn) {
		t.Fatalf("with the seal on = %v", err)
	}
	s.follow()
	st, err := s.m.Status(ctx)
	if err != nil || st.Supported || st.Pending {
		t.Fatalf("with the seal on the status offers %+v, %v", st, err)
	}
	row, err := s.m.store.latestMasterChange(ctx)
	if err != nil || row.Status != masterChangeCancelled {
		t.Fatalf("a change the seal overtook is %+v, %v", row, err)
	}
	after, err := s.m.store.Keys(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for i := range before {
		if before[i].Wrapped != after[i].Wrapped {
			t.Fatal("a refused change touched the key ring")
		}
	}
	s.m.d.Demo = func() bool { return true }
	if _, err := s.m.Change(ctx, "admin", MasterChangeInput{}); !errors.Is(err, ErrMasterDemo) {
		t.Fatalf("in demo mode = %v", err)
	}
	var none *MasterChanger
	if _, err := none.Change(ctx, "admin", MasterChangeInput{}); !errors.Is(err, ErrMasterUnavailable) {
		t.Fatalf("without the seal's controller = %v", err)
	}
}

// TestMasterChangeAfterARecreatedContainer: the row a replaced container leaves behind is not a second
// server, so the key file is still replaced at once and the change does not wait for it.
func TestMasterChangeAfterARecreatedContainer(t *testing.T) {
	in, servers := newMasterInstall(t, "", "new")
	s := servers[0]
	in.driver = "postgres"
	s.mustBoot()
	in.members = append([]clusterc.Instance{{ID: "old", Hostname: "old"}}, in.members...)
	in.members[0].HeartbeatAt = time.Now().Add(-25 * time.Hour).UTC().Format(time.RFC3339Nano)
	if st, err := s.m.Status(context.Background()); err != nil || !st.Live || len(st.Nodes) != 1 {
		t.Fatalf("a server silent for a day still counts: %+v, %v", st, err)
	}
	in.members[0].HeartbeatAt = time.Now().UTC().Format(time.RFC3339Nano)
	if st, err := s.m.Status(context.Background()); err != nil || st.Live {
		t.Fatalf("a server that just went offline is ignored: %+v, %v", st, err)
	}
	in.driver = "sqlite"
	in.members[0].Alive = true
	s.mustBoot()
	if _, err := s.m.Change(context.Background(), "admin", MasterChangeInput{}); err != nil {
		t.Fatal(err)
	}
	s.follow()
	if s.pending() {
		t.Fatal("on SQLite the change waits for a container that was replaced")
	}
}

// TestMasterRefusalCodes: every refusal answers 409 with its own code, never the generic failure.
func TestMasterRefusalCodes(t *testing.T) {
	seen := map[string]bool{}
	for _, err := range []error{ErrMasterSealOn, ErrMasterDemo, ErrMasterPending, ErrMasterNoPending, ErrMasterInUse, ErrMasterPreviousInUse,
		ErrMasterNodesOffline, ErrMasterBusy, ErrRunActive, ErrPendingSwitch, encryption.ErrNoRing} {
		w := httptest.NewRecorder()
		if !refuseMaster(w, httptest.NewRequest(http.MethodPost, "/", nil), err) || w.Code != http.StatusConflict {
			t.Fatalf("%v answered %d", err, w.Code)
		}
		if seen[w.Body.String()] {
			t.Fatalf("%v shares its message with another refusal", err)
		}
		seen[w.Body.String()] = true
	}
}
