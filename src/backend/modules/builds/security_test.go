// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// fakeVault holds secrets by environment; "" is the global scope a build must
// never fall through to.
type fakeVault struct {
	byEnv    map[string]map[string]string
	resolved []string
}

func (f *fakeVault) EnvironmentSecretExists(_ context.Context, envID, name string) (bool, error) {
	_, ok := f.byEnv[envID][name]
	return ok, nil
}

func (f *fakeVault) ResolveValue(_ context.Context, value string, scope secrets.ResolveScope, _ string) (string, error) {
	for _, name := range secretNames(value) {
		v, ok := f.byEnv[scope.EnvironmentID][name]
		if !ok {
			v, ok = f.byEnv[""][name]
		}
		if !ok {
			return "", &secrets.ErrUnresolved{Name: name}
		}
		f.resolved = append(f.resolved, name)
		value = strings.ReplaceAll(value, "${secret:"+name+"}", v)
	}
	return value, nil
}

func TestResolveRefusesASecretOutsideTheBuilderEnvironment(t *testing.T) {
	vault := &fakeVault{byEnv: map[string]map[string]string{
		"":            {"GLOBAL_TOKEN": "global-value"},
		"env-builder": {"NPM_TOKEN": "npm-value"},
	}}
	svc := &Service{secrets: vault}
	scope := secrets.ResolveScope{EnvironmentID: "env-builder"}
	logbuf := &runLog{}

	if _, err := svc.resolve(context.Background(), "${secret:GLOBAL_TOKEN}", scope, "gitToken", logbuf); !errors.Is(err, ErrSecretOutOfScope) {
		t.Fatalf("a global secret must not resolve for a build, got %v", err)
	}
	if len(vault.resolved) != 0 {
		t.Fatalf("the vault must not be read for an out-of-scope name, read %v", vault.resolved)
	}
	got, err := svc.resolve(context.Background(), "x-${secret:NPM_TOKEN}", scope, "buildArg:NPM", logbuf)
	if err != nil || got != "x-npm-value" {
		t.Fatalf("an environment secret must resolve, got %q, %v", got, err)
	}
}

func TestRunLogRedactsResolvedSecrets(t *testing.T) {
	vault := &fakeVault{byEnv: map[string]map[string]string{"env-builder": {"NPM_TOKEN": "s3cr3t-npm-value"}}}
	svc := &Service{secrets: vault}
	logbuf := &runLog{}
	if _, err := svc.resolve(context.Background(), "${secret:NPM_TOKEN}", secrets.ResolveScope{EnvironmentID: "env-builder"}, "buildArg:NPM_TOKEN", logbuf); err != nil {
		t.Fatal(err)
	}
	logbuf.write("Step 3/4 : RUN echo s3cr3t-npm-value\n")
	logbuf.printf("token is %s", "s3cr3t-npm-value")
	logbuf.mu.Lock()
	inMemory := logbuf.b.String()
	logbuf.mu.Unlock()
	if strings.Contains(inMemory, "s3cr3t-npm-value") {
		t.Fatalf("a secret reached the in-memory log:\n%s", inMemory)
	}
	// The daemon may split one value across two stream messages.
	logbuf.write("split s3cr3t-")
	logbuf.write("npm-value here\n")
	text, _ := logbuf.snapshot()
	if strings.Contains(text, "s3cr3t-npm-value") || strings.Count(text, redactedMarker) != 3 {
		t.Fatalf("the persisted log must carry no secret:\n%s", text)
	}
	if got := logbuf.redact("daemon said s3cr3t-npm-value"); strings.Contains(got, "s3cr3t") {
		t.Fatalf("the stored error must be redacted too, got %q", got)
	}
}

func TestRunLogKeepsABoundedTail(t *testing.T) {
	logbuf := &runLog{}
	line := strings.Repeat("x", 99) + "\n"
	for range (20 << 20) / len(line) {
		logbuf.write(line)
	}
	logbuf.printf("the last line")
	logbuf.mu.Lock()
	size := logbuf.b.Len()
	logbuf.mu.Unlock()
	if size > maxMemoryLogBytes {
		t.Fatalf("20 MiB of output must not stay in memory, buffer is %d bytes", size)
	}
	text, _ := logbuf.snapshot()
	if !strings.HasSuffix(text, "the last line\n") {
		t.Fatalf("the tail must be kept, got ...%q", text[len(text)-40:])
	}
}

func TestNormalizeRefusesALiteralCredentialArg(t *testing.T) {
	for _, name := range []string{"NPM_TOKEN", "db_password", "ApiKey", "AWS_SECRET", "REGISTRY_CREDENTIALS"} {
		in := validInput()
		in.BuildArgs = map[string]string{name: "plain-text"}
		if _, err := normalize(in); !errors.Is(err, ErrInvalidArg) {
			t.Errorf("a literal %s must be refused, got %v", name, err)
		}
		in.BuildArgs = map[string]string{name: "${secret:VALUE}"}
		if _, err := normalize(in); err != nil {
			t.Errorf("a reference for %s must be accepted, got %v", name, err)
		}
	}
	in := validInput()
	in.BuildArgs = map[string]string{"VERSION": "1.2.3", "NPM_TOKEN": ""}
	if _, err := normalize(in); err != nil {
		t.Fatalf("an ordinary literal and an empty credential arg are fine, got %v", err)
	}
}

// handlerRig is the handler over a real RBAC service; each user holds one role
// on one environment.
type handlerRig struct {
	h *Handler
}

func newHandlerRig(t *testing.T, grants map[string][2]string) *handlerRig {
	t.Helper()
	svc, database := newTestService(t)
	if err := rbac.UpsertCatalog(database); err != nil {
		t.Fatal(err)
	}
	for user, g := range grants {
		for _, q := range []struct {
			sql  string
			args []any
		}{
			{`INSERT INTO users (id, username, password_hash) VALUES (?, ?, 'x')`, []any{user, user}},
			{`INSERT INTO roles (id, name, permissions) VALUES (?, ?, ?)`, []any{"r-" + user, "r-" + user, g[1]}},
			{`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES (?, ?, ?, ?)`, []any{"ur-" + user, user, "r-" + user, g[0]}},
		} {
			if _, err := database.Exec(q.sql, q.args...); err != nil {
				t.Fatalf("seed %q: %v", q.sql, err)
			}
		}
	}
	for _, env := range []string{"env-builder", "env-host"} {
		if _, err := svc.FlagBuilder(context.Background(), env, "admin"); err != nil {
			t.Fatal(err)
		}
	}
	app := &router.AppDeps{RBACService: rbac.NewService(database), AuditLog: audit.NewLogger(database, "k"), Logger: slog.Default()}
	return &handlerRig{h: NewHandler(app, svc)}
}

func (rig *handlerRig) call(t *testing.T, user string, fn http.HandlerFunc, method string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, "/builds", &buf)
	req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: user, Username: user}))
	w := httptest.NewRecorder()
	fn(w, req)
	return w
}

func TestSavingASecretReferenceNeedsSecretsReveal(t *testing.T) {
	rig := newHandlerRig(t, map[string][2]string{
		"builder":  {"env-builder", `["builds.view","builds.manage"]`},
		"revealer": {"env-builder", `["builds.view","builds.manage","secrets.reveal"]`},
	})
	withRef := validInput()
	if w := rig.call(t, "builder", rig.h.HandleCreate, http.MethodPost, withRef); w.Code != http.StatusForbidden {
		t.Fatalf("builds.manage alone must not save a secret reference, got %d %s", w.Code, w.Body)
	}
	plain := validInput()
	plain.GitTokenRef = ""
	plain.BuildArgs = map[string]string{"VERSION": "1"}
	if w := rig.call(t, "builder", rig.h.HandleCreate, http.MethodPost, plain); w.Code != http.StatusCreated {
		t.Fatalf("a definition without references needs no reveal, got %d %s", w.Code, w.Body)
	}
	withRef.Name = "app-2"
	if w := rig.call(t, "revealer", rig.h.HandleCreate, http.MethodPost, withRef); w.Code != http.StatusCreated {
		t.Fatalf("secrets.reveal on the builder must allow it, got %d %s", w.Code, w.Body)
	}
}

func TestListsShowOnlyBuildersTheCallerMayView(t *testing.T) {
	rig := newHandlerRig(t, map[string][2]string{
		"viewer": {"env-builder", `["builds.view"]`},
	})
	ctx := context.Background()
	for _, env := range []string{"env-builder", "env-host"} {
		in := validInput()
		in.Name, in.BuilderEnvironmentID = "app-"+env, env
		if _, err := rig.h.service.Create(ctx, in, "u-admin", "admin"); err != nil {
			t.Fatal(err)
		}
	}
	var defs struct {
		Data []Definition `json:"data"`
	}
	w := rig.call(t, "viewer", rig.h.HandleList, http.MethodGet, nil)
	if err := json.Unmarshal(w.Body.Bytes(), &defs); err != nil {
		t.Fatal(err)
	}
	if len(defs.Data) != 1 || defs.Data[0].BuilderEnvironmentID != "env-builder" {
		t.Fatalf("builds.view on env-builder must list only its definitions, got %+v", defs.Data)
	}
	var builders struct {
		Data []Builder `json:"data"`
	}
	w = rig.call(t, "viewer", rig.h.HandleListBuilders, http.MethodGet, nil)
	if err := json.Unmarshal(w.Body.Bytes(), &builders); err != nil {
		t.Fatal(err)
	}
	if len(builders.Data) != 1 || builders.Data[0].EnvironmentID != "env-builder" {
		t.Fatalf("builds.view on env-builder must list only that builder, got %+v", builders.Data)
	}
}
