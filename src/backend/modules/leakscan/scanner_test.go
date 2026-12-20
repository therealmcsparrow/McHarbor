// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package leakscan

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	leakscanc "github.com/therealmcsparrow/mcharbor/core/contracts/leakscan"
	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

// permAuthz grants each user a set of keys in every environment, or only in the listed ones.
type permAuthz struct {
	perms map[string][]rbac.Permission
	envs  map[string][]string
}

func (a permAuthz) HasPermission(_ context.Context, userID, envID string, perm rbac.Permission) (bool, error) {
	if envs, ok := a.envs[userID]; ok && perm == PermLeakscanView && !slices.Contains(envs, envID) {
		return false, nil
	}
	return slices.Contains(a.perms[userID], perm), nil
}

func (a permAuthz) RoleIDs(context.Context, string, string) ([]string, error) { return nil, nil }

var allKeys = []rbac.Permission{rbac.PermSecretsView, rbac.PermSecretsManage, rbac.PermSecretsManageGlobal, PermLeakscanView, PermLeakscanManage}

// applyModuleFile runs one of the secrets module's migrations, which this package cannot register.
func applyModuleFile(t *testing.T, database *sql.DB, name string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "secrets", "migrations", name))
	if err != nil {
		t.Fatal(err)
	}
	for _, stmt := range strings.Split(string(raw), ";") {
		var lines []string
		for _, line := range strings.Split(stmt, "\n") {
			if !strings.HasPrefix(strings.TrimSpace(line), "--") {
				lines = append(lines, line)
			}
		}
		if body := strings.TrimSpace(strings.Join(lines, "\n")); body != "" {
			if _, err := database.Exec(body); err != nil {
				t.Fatalf("applying %s: %v\n%s", name, err, body)
			}
		}
	}
}

type fixture struct {
	db      *sql.DB
	vault   *coresecrets.Service
	store   *Store
	scanner *Scanner
	svc     *Service
	sources []leakscanc.Source
	enc     *encryption.Service
}

func newFixture(t *testing.T, authz permAuthz) *fixture {
	t.Helper()
	if authz.perms == nil {
		authz.perms = map[string][]rbac.Permission{}
	}
	if _, ok := authz.perms["admin"]; !ok {
		authz.perms["admin"] = allKeys
	}
	dir := t.TempDir()
	database, err := coredb.OpenSQLite(filepath.Join(dir, "leak.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() }) //nolint:errcheck // test cleanup of a temp database
	if err := coredb.Migrate(database, coredb.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	applyModuleFile(t, database, "183_secret_lifecycle_folders.sql")
	applyModuleFile(t, database, "182_secret_sources.sql")
	applyModuleFile(t, database, "185_secret_leak_prints.sql")
	for _, id := range []string{"admin", "viewer", "outsider"} {
		if _, err := database.Exec("INSERT INTO users (id, username, password_hash) VALUES (?, ?, 'x')", id, id); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"envA", "envB"} {
		if _, err := database.Exec("INSERT INTO environments (id, name) VALUES (?, ?)", id, id); err != nil {
			t.Fatal(err)
		}
	}
	enc, err := encryption.New(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{db: database, enc: enc, vault: coresecrets.NewService(database, enc, authz), store: NewStore(database)}
	f.scanner = NewScanner(f.store, f.vault, nil)
	f.scanner.sources = func() []leakscanc.Source { return f.sources }
	f.svc = NewService(database, f.store, f.scanner, f.vault, authz)
	return f
}

func (f *fixture) secret(t *testing.T, name, value string) *coresecrets.Secret {
	t.Helper()
	sec, _, err := f.vault.Create(context.Background(), "admin", "", coresecrets.CreateRequest{Name: name, Scope: coresecrets.ScopeGlobal, Value: value})
	if err != nil {
		t.Fatal(err)
	}
	return sec
}

func (f *fixture) run(t *testing.T) Run {
	t.Helper()
	run, err := f.scanner.RunNow(context.Background(), "test", "admin")
	if err != nil {
		t.Fatal(err)
	}
	return run
}

func (f *fixture) findings(t *testing.T, filter FindingFilter) []Finding {
	t.Helper()
	rows, err := f.store.Findings(context.Background(), filter)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

// fakeSource emits fixed chunks, then returns err.
type fakeSource struct {
	kind   string
	chunks []leakscanc.Chunk
	err    error
	calls  *[]string
}

func (s fakeSource) Kind() string { return s.kind }

func (s fakeSource) Scan(ctx context.Context, scope leakscanc.Scope, emit func(leakscanc.Chunk) error) error {
	if s.calls != nil {
		*s.calls = append(*s.calls, s.kind)
	}
	for _, c := range s.chunks {
		if !scope.Reads(c.EnvironmentID, false) {
			continue
		}
		if err := emit(c); err != nil {
			return err
		}
	}
	return s.err
}

const leakValue = "Tr0ub4dor-and-3-horses"

// TestRunWithNoSourcesIsValid: an empty registry is a run that reads nothing and succeeds.
func TestRunWithNoSourcesIsValid(t *testing.T) {
	f := newFixture(t, permAuthz{})
	f.secret(t, "API_KEY", leakValue)
	run := f.run(t)
	if run.Status != RunDone || run.BytesScanned != 0 || run.Partial || len(run.Failed) != 0 {
		t.Fatalf("empty run = %+v", run)
	}
}

// TestSourceErrorDoesNotStopTheRun: a failing source is named in the run, and the sources after it
// still run and still find their leaks.
func TestSourceErrorDoesNotStopTheRun(t *testing.T) {
	f := newFixture(t, permAuthz{})
	f.secret(t, "API_KEY", leakValue)
	var calls []string
	f.sources = []leakscanc.Source{
		fakeSource{kind: leakscanc.KindBuildLogs, err: errors.New("daemon gone"), calls: &calls},
		fakeSource{kind: leakscanc.KindStackEnv, calls: &calls, chunks: []leakscanc.Chunk{
			{EnvironmentID: "envA", ResourceType: "stack", ResourceID: "s1", ResourceName: "shop", Location: "DB_URL", Field: "DB_URL", Text: []byte("postgres://u:" + leakValue + "@db")},
		}},
	}
	run := f.run(t)
	if !slices.Equal(calls, []string{leakscanc.KindBuildLogs, leakscanc.KindStackEnv}) {
		t.Fatalf("sources ran %v", calls)
	}
	if !slices.Equal(run.Failed, []string{leakscanc.KindBuildLogs}) || run.Status != RunDone {
		t.Fatalf("run = %+v", run)
	}
	if run.FindingsNew != 1 || len(f.findings(t, FindingFilter{})) != 1 {
		t.Fatalf("the source after the failure found nothing: %+v", run)
	}
}

// TestDeliveredVersusLeak: a container env value a recorded stack reference delivers is
// delivered; the same value in another container, or pasted in a stack variable, is a leak; a hit
// on a rotated-away version is old_value.
func TestDeliveredVersusLeak(t *testing.T) {
	f := newFixture(t, permAuthz{})
	sec := f.secret(t, "DB_PASS", leakValue)
	if _, err := f.db.Exec(`INSERT INTO secret_references (id, secret_id, resource_type, resource_id, resource_name, environment_id, field, ref_key)
		VALUES ('r1', ?, 'stack', 'stk1', 'shop', 'envA', 'DB_PASSWORD', 'k1')`, sec.ID); err != nil {
		t.Fatal(err)
	}
	f.sources = []leakscanc.Source{
		fakeSource{kind: leakscanc.KindContainerEnv, chunks: []leakscanc.Chunk{
			{EnvironmentID: "envA", ResourceType: "container", ResourceID: "shop-db-1", ResourceName: "shop-db-1", Location: "POSTGRES_PASSWORD", Field: "POSTGRES_PASSWORD", Stack: "shop", Text: []byte(leakValue)},
			{EnvironmentID: "envA", ResourceType: "container", ResourceID: "debug", ResourceName: "debug", Location: "PASS", Field: "PASS", Text: []byte(leakValue)},
		}},
		fakeSource{kind: leakscanc.KindStackEnv, chunks: []leakscanc.Chunk{
			{EnvironmentID: "envA", ResourceType: "stack", ResourceID: "stk1", ResourceName: "shop", Location: "POSTGRES_PASSWORD", Field: "POSTGRES_PASSWORD", Stack: "shop", Text: []byte(leakValue)},
		}},
	}
	f.run(t)
	classes := map[string]string{}
	for _, fd := range f.findings(t, FindingFilter{}) {
		classes[fd.Kind+"/"+fd.ResourceName] = fd.Class
	}
	want := map[string]string{
		leakscanc.KindContainerEnv + "/shop-db-1": ClassDelivered,
		leakscanc.KindContainerEnv + "/debug":     ClassLeak,
		leakscanc.KindStackEnv + "/shop":          ClassLeak,
	}
	for k, v := range want {
		if classes[k] != v {
			t.Errorf("%s = %q, want %q", k, classes[k], v)
		}
	}
	if _, _, err := f.vault.Rotate(context.Background(), "admin", "", sec.ID, coresecrets.RotateRequest{Value: "a-whole-new-Value-99"}); err != nil {
		t.Fatal(err)
	}
	f.run(t)
	for _, fd := range f.findings(t, FindingFilter{}) {
		if fd.ResourceName == "debug" && fd.Class != ClassOldValue {
			t.Errorf("a hit on the rotated-away value is %q, want old_value", fd.Class)
		}
	}
}

// TestNoSnippetIsStoredOrReturned is the sentinel test: the value and the text around it never reach
// any table, the run record or a findings response.
func TestNoSnippetIsStoredOrReturned(t *testing.T) {
	f := newFixture(t, permAuthz{perms: map[string][]rbac.Permission{"admin": allKeys}})
	const sentinel = "McHarborLeakSentinel-91c2-DO-NOT-STORE"
	const neighbour = "NeighbourCredential-7d1e-ALSO-SECRET"
	f.secret(t, "SENTINEL", sentinel)
	text := "line one\nexport TOKEN=" + sentinel + " OTHER=" + neighbour + "\n"
	f.sources = []leakscanc.Source{
		fakeSource{kind: leakscanc.KindBuildLogs, chunks: []leakscanc.Chunk{
			{EnvironmentID: "envA", ResourceType: "build_run", ResourceID: "b1", ResourceName: "web", Location: "log", History: true, Text: []byte(text)},
		}},
	}
	run := f.run(t)
	if run.FindingsNew != 1 {
		t.Fatalf("the sentinel was not found: %+v", run)
	}
	page, err := f.svc.Findings(context.Background(), "admin", FindingFilter{}, 1, 25)
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(page.Items)
	if err != nil {
		t.Fatal(err)
	}
	runs, err := f.svc.Runs(context.Background(), 10)
	if err != nil {
		t.Fatal(err)
	}
	runBody, err := json.Marshal(runs)
	if err != nil {
		t.Fatal(err)
	}
	for _, needle := range []string{sentinel, neighbour, "export TOKEN"} {
		if strings.Contains(string(body), needle) || strings.Contains(string(runBody), needle) {
			t.Errorf("a response carries %q", needle)
		}
	}
	if page.Items[0].Location.Line != 2 {
		t.Errorf("location = %+v, want line 2", page.Items[0].Location)
	}
	tables, err := f.db.Query("SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for tables.Next() {
		var n string
		if err := tables.Scan(&n); err != nil {
			t.Fatal(err)
		}
		names = append(names, n)
	}
	closeRows(tables)
	for _, table := range names {
		cols, err := f.db.Query("SELECT name FROM pragma_table_info(?)", table)
		if err != nil {
			t.Fatal(err)
		}
		var columns []string
		for cols.Next() {
			var c string
			if err := cols.Scan(&c); err != nil {
				t.Fatal(err)
			}
			columns = append(columns, c)
		}
		closeRows(cols)
		for _, col := range columns {
			for _, needle := range []string{sentinel, neighbour} {
				var hits int
				//nolint:gosec // G202: table and column names come from sqlite_master and pragma_table_info
				q := `SELECT COUNT(*) FROM "` + table + `" WHERE CAST("` + col + `" AS TEXT) LIKE ?`
				if err := f.db.QueryRow(q, "%"+needle+"%").Scan(&hits); err != nil {
					continue
				}
				if hits > 0 {
					t.Errorf("%s.%s stores %q", table, col, needle)
				}
			}
		}
	}
}

// TestEnvFindingsResolveAndLogFindingsStay: a literal removed from a stack variable resolves its
// finding on the next full run; a log finding stays open, because a log is history.
func TestEnvFindingsResolveAndLogFindingsStay(t *testing.T) {
	f := newFixture(t, permAuthz{})
	f.secret(t, "API_KEY", leakValue)
	stack := fakeSource{kind: leakscanc.KindStackEnv, chunks: []leakscanc.Chunk{
		{EnvironmentID: "envA", ResourceType: "stack", ResourceID: "s1", ResourceName: "shop", Location: "K", Field: "K", Text: []byte(leakValue)},
	}}
	logs := fakeSource{kind: leakscanc.KindContainerLogs, chunks: []leakscanc.Chunk{
		{EnvironmentID: "envA", ResourceType: "container", ResourceID: "c1", ResourceName: "c1", Location: "stdout", History: true, Text: []byte("token " + leakValue)},
	}}
	f.sources = []leakscanc.Source{stack, logs}
	f.run(t)
	f.store.now = func() time.Time { return time.Now().Add(2 * time.Second) }
	f.sources = []leakscanc.Source{fakeSource{kind: leakscanc.KindStackEnv}, fakeSource{kind: leakscanc.KindContainerLogs}}
	f.run(t)
	for _, fd := range f.findings(t, FindingFilter{}) {
		switch fd.Kind {
		case leakscanc.KindStackEnv:
			if fd.Status != StatusResolved {
				t.Errorf("the removed literal's finding is %s, want resolved", fd.Status)
			}
		case leakscanc.KindContainerLogs:
			if fd.Status != StatusOpen {
				t.Errorf("the log finding is %s, want open", fd.Status)
			}
		}
	}
}

// TestBudgetMakesTheRunPartial: a run that spends its byte budget stops and names what is left.
func TestBudgetMakesTheRunPartial(t *testing.T) {
	f := newFixture(t, permAuthz{})
	f.secret(t, "API_KEY", leakValue)
	f.scanner.budget = 10
	big := []leakscanc.Chunk{{EnvironmentID: "envA", ResourceType: "stack", ResourceID: "s", Location: "K", Text: []byte(strings.Repeat("x", 64))}}
	f.sources = []leakscanc.Source{fakeSource{kind: leakscanc.KindBuildLogs, chunks: big}, fakeSource{kind: leakscanc.KindStackEnv}}
	run := f.run(t)
	if !run.Partial || !slices.Equal(run.Remainder, []string{leakscanc.KindBuildLogs, leakscanc.KindStackEnv}) {
		t.Fatalf("run = %+v", run)
	}
}

// TestDefaultsAndAgentOptIn: container logs are on for local and direct environments, off over an
// agent unless that environment's own row turns them on; stored logs are opt-in.
func TestDefaultsAndAgentOptIn(t *testing.T) {
	none := enabledFunc(leakscanc.KindContainerLogs, nil)
	if !none("envA", false) || none("envA", true) {
		t.Fatal("container log defaults are wrong")
	}
	if enabledFunc(leakscanc.KindStoredLogs, nil)("envA", false) {
		t.Fatal("stored logs are on by default")
	}
	if !enabledFunc(leakscanc.KindContainerEnv, nil)("envA", true) {
		t.Fatal("container env is off over an agent")
	}
	kindOn := []SourceSetting{{Kind: leakscanc.KindContainerLogs, Enabled: true}}
	if enabledFunc(leakscanc.KindContainerLogs, kindOn)("envA", true) {
		t.Fatal("a kind-wide switch turned agent log scanning on")
	}
	envOn := []SourceSetting{kindOn[0], {Kind: leakscanc.KindContainerLogs, EnvironmentID: "envA", Enabled: true}}
	if !enabledFunc(leakscanc.KindContainerLogs, envOn)("envA", true) {
		t.Fatal("the per-environment opt-in did not turn agent log scanning on")
	}
	envOff := []SourceSetting{{Kind: leakscanc.KindStackEnv, EnvironmentID: "envB", Enabled: false}}
	if enabledFunc(leakscanc.KindStackEnv, envOff)("envB", false) || !enabledFunc(leakscanc.KindStackEnv, envOff)("envA", false) {
		t.Fatal("an environment row did not narrow the kind")
	}
}

// TestFindingsHonourViewAndSecretAccess: a reader sees a finding only with leakscan.view at its
// environment and view on the secret it names.
func TestFindingsHonourViewAndSecretAccess(t *testing.T) {
	authz := permAuthz{
		perms: map[string][]rbac.Permission{"admin": allKeys, "viewer": {rbac.PermSecretsView, PermLeakscanView}, "outsider": {PermLeakscanView}},
		envs:  map[string][]string{"viewer": {"envA"}},
	}
	f := newFixture(t, authz)
	f.secret(t, "API_KEY", leakValue)
	f.sources = []leakscanc.Source{fakeSource{kind: leakscanc.KindStackEnv, chunks: []leakscanc.Chunk{
		{EnvironmentID: "envA", ResourceType: "stack", ResourceID: "a", ResourceName: "a", Location: "K", Text: []byte(leakValue)},
		{EnvironmentID: "envB", ResourceType: "stack", ResourceID: "b", ResourceName: "b", Location: "K", Text: []byte(leakValue)},
	}}}
	f.run(t)
	count := func(user string) int {
		page, err := f.svc.Findings(context.Background(), user, FindingFilter{}, 1, 25)
		if err != nil {
			t.Fatal(err)
		}
		return page.Total
	}
	if count("admin") != 2 {
		t.Errorf("admin sees %d, want 2", count("admin"))
	}
	if count("viewer") != 1 {
		t.Errorf("viewer (envA only) sees %d, want 1", count("viewer"))
	}
	if count("outsider") != 0 {
		t.Errorf("a reader without secrets.view sees %d findings, want 0", count("outsider"))
	}
}

// TestAcknowledgeNeedsAReasonAndAccess: an acknowledgement needs ten characters of reason and a
// finding the caller may see; it records who and why.
func TestAcknowledgeNeedsAReasonAndAccess(t *testing.T) {
	authz := permAuthz{perms: map[string][]rbac.Permission{"admin": allKeys, "outsider": {PermLeakscanView, PermLeakscanManage}}}
	f := newFixture(t, authz)
	f.secret(t, "API_KEY", leakValue)
	f.sources = []leakscanc.Source{fakeSource{kind: leakscanc.KindBuildLogs, chunks: []leakscanc.Chunk{
		{EnvironmentID: "envA", ResourceType: "build_run", ResourceID: "b", ResourceName: "b", Location: "log", History: true, Text: []byte(leakValue)},
	}}}
	f.run(t)
	id := f.findings(t, FindingFilter{})[0].ID
	ctx := context.Background()
	if _, err := f.svc.Acknowledge(ctx, "admin", id, "short"); !errors.Is(err, ErrReasonRequired) {
		t.Fatalf("a short reason gave %v", err)
	}
	if _, err := f.svc.Acknowledge(ctx, "outsider", id, "the build was private anyway"); !errors.Is(err, ErrFindingNotFound) {
		t.Fatalf("a caller who may not see the secret gave %v", err)
	}
	got, err := f.svc.Acknowledge(ctx, "admin", id, "rotated at the provider already")
	if err != nil {
		t.Fatal(err)
	}
	if got.SecretName != "API_KEY" {
		t.Errorf("the acknowledged finding names %q", got.SecretName)
	}
	row := f.findings(t, FindingFilter{})[0]
	if row.Status != StatusAcknowledged || row.AckBy != "admin" || row.AckReason != "rotated at the provider already" {
		t.Fatalf("row = %+v", row)
	}
	f.run(t)
	if f.findings(t, FindingFilter{})[0].Status != StatusAcknowledged {
		t.Fatal("a later sighting reopened an acknowledged log finding")
	}
}

// TestOpenFindingsForAlerts: the alert reader lists open leak findings, not delivered ones, and
// flags a secret in a restricted folder.
func TestOpenFindingsForAlerts(t *testing.T) {
	f := newFixture(t, permAuthz{})
	sec := f.secret(t, "DB_PASS", leakValue)
	if _, err := f.db.Exec(`INSERT INTO secret_references (id, secret_id, resource_type, resource_id, resource_name, environment_id, field, ref_key)
		VALUES ('r1', ?, 'stack', 'stk1', 'shop', 'envA', 'P', 'k1')`, sec.ID); err != nil {
		t.Fatal(err)
	}
	f.sources = []leakscanc.Source{fakeSource{kind: leakscanc.KindContainerEnv, chunks: []leakscanc.Chunk{
		{EnvironmentID: "envA", ResourceType: "container", ResourceID: "x", ResourceName: "x", Location: "P", Field: "P", Stack: "shop", Text: []byte(leakValue)},
		{EnvironmentID: "envA", ResourceType: "container", ResourceID: "y", ResourceName: "y", Location: "Q", Field: "Q", Text: []byte(leakValue)},
	}}}
	f.run(t)
	open, err := f.svc.OpenFindings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(open) != 1 || open[0].ResourceName != "y" || open[0].SecretName != "DB_PASS" {
		t.Fatalf("open findings = %+v", open)
	}
}

// TestSettingsValidation: a bad cron or an unknown kind is refused; a valid change is stored.
func TestSettingsValidation(t *testing.T) {
	f := newFixture(t, permAuthz{})
	ctx := context.Background()
	if err := f.svc.SaveSchedule(ctx, "every six hours"); !errors.Is(err, ErrCronInvalid) {
		t.Fatalf("a bad cron gave %v", err)
	}
	if err := f.svc.SaveSchedule(ctx, "15 */4 * * *"); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.SaveSources(ctx, []SourceSetting{{Kind: "registry_dump", Enabled: true}}); !errors.Is(err, ErrSourceInvalid) {
		t.Fatalf("an unknown kind gave %v", err)
	}
	if err := f.svc.SaveSources(ctx, []SourceSetting{{Kind: leakscanc.KindContainerLogs, EnvironmentID: "nope", Enabled: true}}); !errors.Is(err, ErrSourceInvalid) {
		t.Fatalf("an unknown environment gave %v", err)
	}
	if err := f.svc.SaveSources(ctx, []SourceSetting{{Kind: leakscanc.KindContainerLogs, EnvironmentID: "envA", Enabled: true}}); err != nil {
		t.Fatal(err)
	}
	s, err := f.svc.ReadSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if s.Cron != "15 */4 * * *" || len(s.Sources) != 1 || s.NextRunAt == "" {
		t.Fatalf("settings = %+v", s)
	}
}
