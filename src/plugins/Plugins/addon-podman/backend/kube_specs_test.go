// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
	"github.com/therealmcsparrow/mcharbor/core/plugin/services"
)

// sqliteDB lets the real migration and the real statements run against an in-memory database.
type sqliteDB struct{ db *sql.DB }

func (s sqliteDB) Exec(ctx context.Context, q string, args ...any) (int64, error) {
	res, err := s.db.ExecContext(ctx, q, args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s sqliteDB) Query(ctx context.Context, q string, args ...any) (services.Rows, error) {
	return s.db.QueryContext(ctx, q, args...)
}

func (s sqliteDB) KV() services.KVStore { return nil }

var _ plugin.DBHandle = sqliteDB{}

func migratedDB(t *testing.T) plugin.DBHandle {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	files, err := filepath.Glob(filepath.Join("..", "migrations", "*.sql"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no migrations: %v", err)
	}
	sort.Strings(files)
	for _, f := range files {
		body, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(body)); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
	}
	return sqliteDB{db: db}
}

// fakeEnc is a reversible stand-in for the host EncryptionHandle; fail makes Decrypt error.
type fakeEnc struct{ fail bool }

func (fakeEnc) EncryptString(p string) (string, error) {
	return "enc:" + hex.EncodeToString([]byte(p)), nil
}

func (f fakeEnc) DecryptString(c string) (string, error) {
	if f.fail || !strings.HasPrefix(c, "enc:") {
		return "", errors.New("cipher refused")
	}
	b, err := hex.DecodeString(strings.TrimPrefix(c, "enc:"))
	return string(b), err
}

type recLogger struct{ errs int }

func (l *recLogger) Info(string, ...any)  {}
func (l *recLogger) Warn(string, ...any)  {}
func (l *recLogger) Error(string, ...any) { l.errs++ }
func (l *recLogger) Debug(string, ...any) {}

const secretYAML = "apiVersion: v1\nkind: Pod\nmetadata:\n  name: web\nspec:\n  containers:\n  - name: c\n    env:\n    - name: DB_PASSWORD\n      value: hunter2-s3cret\n"

func rawYAML(t *testing.T, db plugin.DBHandle) string {
	t.Helper()
	rows, err := db.Query(context.Background(), `SELECT yaml_enc FROM plugin_addon_podman_kube_specs LIMIT 1`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var raw string
	if !rows.Next() {
		t.Fatal("no row")
	}
	if err := rows.Scan(&raw); err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestKubeSpecStoredBytesAreNotPlaintext(t *testing.T) {
	db := migratedDB(t)
	store := newKubeSpecStore(db, fakeEnc{})
	if err := store.Put(context.Background(), "e1", "web", "id1", secretYAML); err != nil {
		t.Fatal(err)
	}
	raw := rawYAML(t, db)
	if strings.Contains(raw, "hunter2") || strings.Contains(raw, "DB_PASSWORD") || raw == secretYAML {
		t.Fatalf("plaintext reached the table: %q", raw)
	}
	got, ok, err := store.Get(context.Background(), "e1", "web")
	if err != nil || !ok || got.YAML != secretYAML {
		t.Fatalf("round trip: %+v %v %v", got, ok, err)
	}
}

func TestKubeSpecWithoutEncryptionIsNeverStored(t *testing.T) {
	db := migratedDB(t)
	store := newKubeSpecStore(db, nil)
	if err := store.Put(context.Background(), "e1", "web", "id1", secretYAML); err == nil {
		t.Fatal("Put without an encryption handle must refuse")
	}
	if _, ok, _ := newKubeSpecStore(db, fakeEnc{}).Get(context.Background(), "e1", "web"); ok {
		t.Fatal("a refused spec left a row")
	}
}

func TestUndecryptableSpecIsUnknownNotAnError(t *testing.T) {
	db := migratedDB(t)
	if err := newKubeSpecStore(db, fakeEnc{}).Put(context.Background(), "e1", "web", "id1", secretYAML); err != nil {
		t.Fatal(err)
	}
	log := &recLogger{}
	svc := &Service{specs: newKubeSpecStore(db, fakeEnc{fail: true}), log: log}
	text, known, err := svc.podSpec(context.Background(), "e1", "web", "id1")
	if err != nil || known || text != "" {
		t.Fatalf("want unknown without error, got %q %v %v", text, known, err)
	}
	if log.errs != 1 {
		t.Fatalf("decrypt failure must be logged once, got %d", log.errs)
	}
}

// withSpecs gives the rig's service a real store.
func withSpecs(t *testing.T, r *rig) kubeSpecStore {
	t.Helper()
	store := newKubeSpecStore(migratedDB(t), fakeEnc{})
	r.handler.svc.specs = store
	return store
}

func TestKubeSpecStoreRoundTrip(t *testing.T) {
	ctx := context.Background()
	store := newKubeSpecStore(migratedDB(t), fakeEnc{})
	if _, ok, err := store.Get(ctx, "e1", "web"); err != nil || ok {
		t.Fatalf("empty store: %v %v", ok, err)
	}
	if err := store.Put(ctx, "e1", "web", "id1", "yaml-one"); err != nil {
		t.Fatal(err)
	}
	if err := store.Put(ctx, "e1", "web", "id2", "yaml-two"); err != nil {
		t.Fatal(err)
	}
	if err := store.Put(ctx, "e2", "web", "id3", "other-env"); err != nil {
		t.Fatal(err)
	}
	got, ok, err := store.Get(ctx, "e1", "web")
	if err != nil || !ok || got.PodID != "id2" || got.YAML != "yaml-two" {
		t.Fatalf("put replaces the row for the same pod: %+v %v %v", got, ok, err)
	}
	if got, _, _ := store.Get(ctx, "e2", "web"); got.YAML != "other-env" {
		t.Fatalf("rows are per environment: %+v", got)
	}
	if err := store.Delete(ctx, "e1", "web"); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := store.Get(ctx, "e1", "web"); ok {
		t.Fatal("deleted row still found")
	}
}

func TestSinglePodName(t *testing.T) {
	pod := func(n string) string {
		return "apiVersion: v1\nkind: Pod\nmetadata:\n  name: " + n + "\nspec:\n  containers: []\n"
	}
	for _, c := range []struct{ name, yaml, want string }{
		{"pod", pod("web"), "web"},
		{"deployment", "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: api\nspec: {}\n", "api-pod"},
		{"pod with its claim and config", pod("web") + "---\napiVersion: v1\nkind: PersistentVolumeClaim\nmetadata:\n  name: data\n---\napiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: cfg\n", "web"},
		{"two pods", pod("a") + "---\n" + pod("b"), ""},
		{"a job", "apiVersion: batch/v1\nkind: Job\nmetadata:\n  name: j\n", ""},
		{"no pod", "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: cfg\n", ""},
		{"unparsable", "kind: [", ""},
	} {
		if got := singlePodName(c.yaml); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestPlayKubeKeepsTheYAMLItCreatedTheOnePodFrom(t *testing.T) {
	r := newRig(t, podLib(), nil)
	store := withSpecs(t, r)
	text := kubeWithHostPath("web", "/srv/data/web/app/data")
	if _, err := r.handler.svc.PlayKube(context.Background(), "e1", KubeRequest{YAML: text}); err != nil {
		t.Fatal(err)
	}
	got, ok, err := store.Get(context.Background(), "e1", "web")
	if err != nil || !ok || got.YAML != text || got.PodID != "p9" {
		t.Fatalf("stored %+v %v %v", got, ok, err)
	}
}

func TestPlayKubeKeepsNothingItCannotTieToOnePod(t *testing.T) {
	two := kubeWithHostPath("a", "/srv/data/a") + "---\n" + kubeWithHostPath("b", "/srv/data/b")
	r := newRig(t, podLib(), nil)
	store := withSpecs(t, r)
	if _, err := r.handler.svc.PlayKube(context.Background(), "e1", KubeRequest{YAML: two}); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"a", "b"} {
		if _, ok, _ := store.Get(context.Background(), "e1", n); ok {
			t.Errorf("%s: a replay of two pods would restart the other one too", n)
		}
	}
}

func seedSpec(t *testing.T, store kubeSpecStore, name, podID, yaml string) {
	t.Helper()
	if err := store.Put(context.Background(), "e1", name, podID, yaml); err != nil {
		t.Fatal(err)
	}
}

func TestDataRootListsAPodWithoutAKnownSpecAsNotMovable(t *testing.T) {
	r := newRig(t, podLib(), nil)
	r.handler.perms = moveGrants()
	store := withSpecs(t, r)
	seedSpec(t, store, "web", "p1", kubeWithHostPath("web", "/srv/data/web/app/data"))
	seedSpec(t, store, "systemd-data", "stale-id", kubeWithHostPath("systemd-data", "/srv/data/data/app"))
	code, body := r.do(t, http.MethodGet, "/api/podman/data-root?env=e1&root=/srv/data", "")
	if code != http.StatusOK {
		t.Fatalf("%d %v", code, body)
	}
	byRef := map[string]DataRootWorkload{}
	for _, w := range workloads(t, body) {
		byRef[w.Ref] = w
	}
	if w := byRef["pod:web"]; !w.Movable || w.Reason != "" {
		t.Errorf("web has its spec: %+v", w)
	}
	if w := byRef["pod:systemd-data"]; w.Movable || w.Reason != reasonPodSpecUnknown {
		t.Errorf("a recreated pod (id differs) is unknown: %+v", w)
	}
}

func TestDataRootListsEveryPodAsUnknownWithoutAStore(t *testing.T) {
	r := newRig(t, podLib(), nil)
	r.handler.perms = moveGrants()
	_, body := r.do(t, http.MethodGet, "/api/podman/data-root?env=e1&root=/srv/data", "")
	for _, w := range workloads(t, body) {
		if w.Movable || w.Reason != reasonPodSpecUnknown {
			t.Errorf("%+v", w)
		}
	}
}

func TestDataRootRepointRefusesAPodWhoseSpecIsUnknown(t *testing.T) {
	lib := podLib()
	r := newRig(t, lib, nil)
	r.handler.perms = moveGrants()
	withSpecs(t, r)
	code, body := r.do(t, http.MethodPost, "/api/podman/data-root/repoint?env=e1",
		`{"ref":"pod:web","oldPrefix":"/srv/data","newPrefix":"/mnt/new"}`)
	if code != http.StatusConflict || body["code"] != "podman.data_root_pod_spec_unknown" {
		t.Fatalf("%d %v", code, body)
	}
	if len(lib.mutations()) != 0 {
		t.Fatalf("a pod with no known spec was replayed: %v", lib.mutations())
	}
}

func TestDataRootRepointReplaysTheStoredYAMLNotTheGeneratedOne(t *testing.T) {
	lib := podLib()
	lib.kubeByName["web"] = generatedKube
	r := newRig(t, lib, nil)
	r.handler.perms = moveGrants()
	store := withSpecs(t, r)
	stored := kubeWithHostPath("web", "/srv/data/web/app/data") + "# restartPolicy kept\n"
	seedSpec(t, store, "web", "p1", stored)
	code, body := r.do(t, http.MethodPost, "/api/podman/data-root/repoint?env=e1",
		`{"ref":"pod:web","oldPrefix":"/srv/data","newPrefix":"/mnt/new"}`)
	if code != http.StatusOK {
		t.Fatalf("%d %v", code, body)
	}
	for _, c := range lib.seen() {
		if c.Path == "/v4.0.0/libpod/generate/kube" {
			t.Fatalf("repoint must not read generated YAML: %v", lib.seen())
		}
	}
	muts := lib.mutations()
	if len(muts) != 1 || muts[0].Query != "replace=true&start=false" {
		t.Fatalf("mutations %+v", muts)
	}
	paths, err := kubeHostPaths(muts[0].Body)
	if err != nil || len(paths) != 1 || paths[0] != "/mnt/new/web/app/data" {
		t.Fatalf("replayed paths %v %v", paths, err)
	}
	got, ok, _ := store.Get(context.Background(), "e1", "web")
	if !ok || got.PodID != "p9" || got.YAML != muts[0].Body {
		t.Fatalf("the replayed YAML and the new pod id are what the next move needs: %+v", got)
	}
}

func TestRemovePodDropsItsStoredSpec(t *testing.T) {
	ctx := context.Background()
	r := newRig(t, podLib(), nil)
	store := withSpecs(t, r)
	seedSpec(t, store, "web", "p1", "y")
	seedSpec(t, store, "other", "p2", "y")
	if err := r.handler.svc.RemovePod(ctx, "e1", "web", true); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := store.Get(ctx, "e1", "web"); ok {
		t.Fatal("the removed pod's encrypted spec was kept")
	}
	if _, ok, _ := store.Get(ctx, "e1", "other"); !ok {
		t.Fatal("another pod's spec was dropped")
	}
}

func TestDownKubeDropsTheStoredSpecOfItsPod(t *testing.T) {
	ctx := context.Background()
	r := newRig(t, podLib(), nil)
	store := withSpecs(t, r)
	text := kubeWithHostPath("web", "/srv/data/web/app/data")
	seedSpec(t, store, "web", "p9", text)
	if _, err := r.handler.svc.DownKube(ctx, "e1", KubeRequest{YAML: text}); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := store.Get(ctx, "e1", "web"); ok {
		t.Fatal("kube down left the encrypted spec behind")
	}
}

func TestPodListSweepsSpecsOfPodsThatAreGone(t *testing.T) {
	ctx := context.Background()
	old := specSweepGrace
	specSweepGrace = 0
	t.Cleanup(func() { specSweepGrace = old })
	r := newRig(t, podLib(), nil)
	store := withSpecs(t, r)
	seedSpec(t, store, "web", "p1", "y")
	seedSpec(t, store, "gone", "p7", "y")
	seedSpec(t, store, "other-env", "p8", "y")
	if err := store.Put(ctx, "e2", "gone", "p7", "y"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.handler.svc.Pods(ctx, "e1"); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := store.Get(ctx, "e1", "gone"); ok {
		t.Fatal("a spec whose pod no longer exists survived the list")
	}
	if _, ok, _ := store.Get(ctx, "e1", "web"); !ok {
		t.Fatal("the live pod's spec was swept")
	}
	if _, ok, _ := store.Get(ctx, "e2", "gone"); !ok {
		t.Fatal("another environment's spec was swept")
	}
}

func TestPodListKeepsAFreshSpecWhoseListRacedTheRecord(t *testing.T) {
	ctx := context.Background()
	r := newRig(t, podLib(), nil)
	store := withSpecs(t, r)
	seedSpec(t, store, "gone", "p7", "y")
	if _, err := r.handler.svc.Pods(ctx, "e1"); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := store.Get(ctx, "e1", "gone"); !ok {
		t.Fatal("a spec recorded seconds ago was swept before its pod could show in a list")
	}
}

func TestRepointRecordsTheNewPodEvenWhenLibpodReportsTheReplacedOne(t *testing.T) {
	lib := podLib()
	lib.playBody = `{"Pods":[{"ID":"p9","ContainerErrors":null}],"RmReport":[{"Id":"p1"}],"StopReport":[{"Id":"p1"}],"VolumeRmReport":[]}`
	r := newRig(t, lib, nil)
	r.handler.perms = moveGrants()
	store := withSpecs(t, r)
	seedSpec(t, store, "web", "p1", kubeWithHostPath("web", "/srv/data/web/app/data"))
	code, body := r.do(t, http.MethodPost, "/api/podman/data-root/repoint?env=e1",
		`{"ref":"pod:web","oldPrefix":"/srv/data","newPrefix":"/mnt/new"}`)
	if code != http.StatusOK {
		t.Fatalf("%d %v", code, body)
	}
	got, ok, err := store.Get(context.Background(), "e1", "web")
	paths, _ := kubeHostPaths(got.YAML)
	if err != nil || !ok || got.PodID != "p9" || len(paths) != 1 || paths[0] != "/mnt/new/web/app/data" {
		t.Fatalf("the new pod id with the rewritten YAML must be recorded: %+v %v %v", got, ok, err)
	}
}
