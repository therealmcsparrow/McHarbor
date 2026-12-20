// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/plugin"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
)

// draftDB is the plugin DB handle over a real SQLite file.
type draftDB struct{ db *sql.DB }

func (h draftDB) Exec(ctx context.Context, query string, args ...any) (int64, error) {
	res, err := h.db.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (h draftDB) Query(ctx context.Context, query string, args ...any) (plugin.Rows, error) {
	return h.db.QueryContext(ctx, query, args...)
}

func (draftDB) KV() plugin.KVStore { return nil }

// markEnc is a reversible stand-in for the host's encryption, so a test can see a sealed value.
type markEnc struct{}

func (markEnc) EncryptString(plain string) (string, error) { return "sealed:" + plain, nil }
func (markEnc) DecryptString(c string) (string, error) {
	plain, ok := strings.CutPrefix(c, "sealed:")
	if !ok {
		return "", errors.New("not sealed")
	}
	return plain, nil
}

// countingPool records every Docker client request, so a test can prove nothing reached the daemon.
type countingPool struct{ calls int }

func (p *countingPool) Get(string) (any, error) {
	p.calls++
	return nil, errors.New("no docker in this test")
}

type silentLogger struct{}

func (silentLogger) Info(string, ...any)  {}
func (silentLogger) Warn(string, ...any)  {}
func (silentLogger) Error(string, ...any) {}
func (silentLogger) Debug(string, ...any) {}

func newDraftStore(t *testing.T) (*draftStore, *sql.DB) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "swarm.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	s := &draftStore{db: draftDB{db: db}, enc: markEnc{}}
	if err := s.ensureSchema(context.Background()); err != nil {
		t.Fatal(err)
	}
	return s, db
}

const draftCompose = "services:\n  web:\n    image: nginx:${TAG:-1.27}\n    environment:\n      DB_PASSWORD: ${DB_PASSWORD}\n"

// TestStackImportRecordsWithoutDeploying: the import route stores the draft with its env sealed,
// answers with the draft id, and never asks for a Docker client.
func TestStackImportRecordsWithoutDeploying(t *testing.T) {
	store, db := newDraftStore(t)
	pool := &countingPool{}
	h := &Handler{svc: NewService(pool, silentLogger{}), logger: silentLogger{}, drafts: store}
	body, _ := json.Marshal(stackImportRequest{Name: "shop", Content: draftCompose, Env: "DB_PASSWORD=hunter2\n", Origin: "Imported from portainer"})
	req := httptest.NewRequest(http.MethodPost, "/api/swarm/stacks/import?env=env1", strings.NewReader(string(body)))
	req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: "u1", Username: "u1"}))
	rec := httptest.NewRecorder()
	h.HandleStackImport(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("import answered %d: %s", rec.Code, rec.Body.String())
	}
	var reply struct {
		Data stackImportReply `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &reply); err != nil || reply.Data.Ref == "" || reply.Data.Name != "shop" {
		t.Fatalf("reply %s (%v)", rec.Body.String(), err)
	}
	if pool.calls != 0 {
		t.Fatalf("an import must not reach the daemon, it asked %d times", pool.calls)
	}
	var sealed string
	if err := db.QueryRow(`SELECT env_enc FROM `+draftsTable+` WHERE id = ?`, reply.Data.Ref).Scan(&sealed); err != nil {
		t.Fatal(err)
	}
	if sealed != "sealed:DB_PASSWORD=hunter2\n" {
		t.Fatalf("the env must be stored sealed, got %q", sealed)
	}
	list, err := store.list(context.Background(), "env1")
	if err != nil || len(list) != 1 || list[0].EnvKeys[0] != "DB_PASSWORD" || list[0].CreatedBy != "u1" {
		t.Fatalf("list %+v (%v)", list, err)
	}
	if other, _ := store.list(context.Background(), "env2"); len(other) != 0 {
		t.Fatal("a draft belongs to the environment it was imported into")
	}
}

// TestStackDraftRefusals: a duplicate name on one environment, a bad name, an empty file and a
// file that is not YAML are refused; a missing draft is not found.
func TestStackDraftRefusals(t *testing.T) {
	store, _ := newDraftStore(t)
	ctx := context.Background()
	if _, err := store.create(ctx, "env1", "shop", draftCompose, "", "", "u1"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.create(ctx, "env1", "shop", draftCompose, "", "", "u1"); !errors.Is(err, ErrDraftExists) {
		t.Fatalf("duplicate: %v", err)
	}
	if _, err := store.create(ctx, "env2", "shop", draftCompose, "", "", "u1"); err != nil {
		t.Fatalf("the same name on another environment is its own draft: %v", err)
	}
	for name, in := range map[string][2]string{
		"bad name": {"Shop!", draftCompose}, "empty file": {"shop2", "  "}, "not yaml": {"shop3", "services: [\n"},
	} {
		if _, err := store.create(ctx, "env1", in[0], in[1], "", "", "u1"); !errors.Is(err, ErrDraftInvalid) {
			t.Errorf("%s: want ErrDraftInvalid, got %v", name, err)
		}
	}
	if _, err := store.get(ctx, "env1", "nope"); !errors.Is(err, ErrDraftNotFound) {
		t.Fatalf("missing draft: %v", err)
	}
	if err := store.remove(ctx, "env1", "nope"); !errors.Is(err, ErrDraftNotFound) {
		t.Fatalf("missing draft remove: %v", err)
	}
	var nilStore *draftStore
	if _, err := nilStore.list(ctx, "env1"); !errors.Is(err, ErrDraftStore) {
		t.Fatalf("no database: %v", err)
	}
}

// TestInterpolateLikeStackDeploy: the env reaches the file the way `docker stack deploy` would.
func TestInterpolateLikeStackDeploy(t *testing.T) {
	env := map[string]string{"TAG": "", "DB_PASSWORD": "pw", "NAME": "web"}
	for in, want := range map[string]string{
		"image: nginx:${TAG:-1.27}": "image: nginx:1.27",
		"image: nginx:${TAG-1.27}":  "image: nginx:",
		"p: ${DB_PASSWORD}":         "p: pw",
		"n: $NAME-x":                "n: web-x",
		"cost: $$5":                 "cost: $5",
		"u: ${UNSET}":               "u: ",
		"u: ${UNSET-def}":           "u: def",
		"tail $":                    "tail $",
	} {
		got, err := interpolate(in, env)
		if err != nil || got != want {
			t.Errorf("%q: got %q (%v), want %q", in, got, err, want)
		}
	}
	if _, err := interpolate("x: ${OPEN", env); err == nil {
		t.Error("an unclosed ${ must be refused")
	}
}

// TestStackImportCapabilityIsDeclaredAndGated: the manifest's stack-import parses with the host's
// own validator, and every draft route carries the Swarm stacks key the host re-checks.
func TestStackImportCapabilityIsDeclaredAndGated(t *testing.T) {
	raw, err := os.ReadFile("../plugin.yaml")
	if err != nil {
		t.Fatal(err)
	}
	caps, err := plugincaps.Parse("addon-swarm", raw)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range caps {
		if c.Kind == plugincaps.KindStackImport {
			found = true
			if c.SubjectType != plugincaps.StackImportSwarm || c.RoutePermissions["import"] != "swarm_stacks.manage" {
				t.Fatalf("stack-import: %+v", c)
			}
		}
	}
	if !found {
		t.Fatal("no stack-import capability declared")
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	for route, key := range map[string]string{
		`path: "/api/swarm/stacks/import"`:                                  "swarm_stacks.manage",
		`path: "/api/swarm/stack-drafts"`:                                   "swarm_stacks.view",
		`path: "/api/swarm/stack-drafts/{id}/deploy"`:                       "swarm_stacks.manage",
		"- method: DELETE\n      " + `path: "/api/swarm/stack-drafts/{id}"`: "swarm_stacks.manage",
	} {
		at := strings.Index(text, route+"\n")
		if at < 0 {
			t.Errorf("%s is not declared", route)
			continue
		}
		if !strings.HasPrefix(text[at+len(route)+1:], `      requires_permission: "`+key+`"`) {
			t.Errorf("%s is not gated by %s", route, key)
		}
	}
	if !strings.Contains(text, `"migrations/0001_stack_drafts.sql"`) {
		t.Error("the drafts migration is not declared")
	}
}
