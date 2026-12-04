// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package bootstrap

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/rand"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/modules/alerts"
	"github.com/therealmcsparrow/mcharbor/modules/configsync"
	"github.com/therealmcsparrow/mcharbor/modules/roles"
	"github.com/therealmcsparrow/mcharbor/modules/updates"
)

func configSyncDB(t *testing.T) *sql.DB {
	t.Helper()
	database, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "cs.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("closing test database: %v", err)
		}
	})
	if err := coredb.Migrate(database, coredb.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	return database
}

func allowEverything(context.Context, string, rbac.Permission) (bool, error) { return true, nil }

var (
	scanGates  = []string{"off", "no_new_critical", "no_new_high"}
	strategies = []string{"latest", "digest", "semver"}
	hostConds  = []string{"cpu", "memory", "load1"}
	operators  = []string{">", ">="}
	severities = []string{"info", "warning", "critical"}
)

// seedRandom fills the database with generated policies and alert rules
// through the owning services, so they are stored exactly as the UI stores them.
func seedRandom(t *testing.T, r *rand.Rand, pol *updates.Service, al *alerts.Service) {
	t.Helper()
	ctx := context.Background()
	for i := 0; i < 1+r.Intn(5); i++ {
		p, err := pol.Create(ctx, updates.CreatePolicyInput{
			Name: fmt.Sprintf("policy-%d", i), ContainerMatch: fmt.Sprintf("web-%d*", r.Intn(9)),
			Schedule: fmt.Sprintf("%d %d * * *", r.Intn(60), r.Intn(24)), Strategy: strategies[r.Intn(3)],
			AutoRestart: r.Intn(2) == 1, MinImageAgeHours: r.Intn(721), ScanGate: scanGates[r.Intn(3)],
		})
		if err != nil {
			t.Fatal(err)
		}
		if r.Intn(3) == 0 {
			off := false
			if _, err := pol.Update(ctx, p.ID, updates.UpdatePolicyInput{Enabled: &off}); err != nil {
				t.Fatal(err)
			}
		}
	}
	for i := 0; i < 1+r.Intn(5); i++ {
		recovery := r.Intn(2) == 1
		_, err := al.Create(ctx, alerts.CreateAlertInput{
			Name: fmt.Sprintf("rule-%d", i), Severity: severities[r.Intn(3)], SourceType: "host",
			ConditionKey: hostConds[r.Intn(3)],
			Condition:    alerts.ConditionConfig{Operator: operators[r.Intn(2)], Threshold: float64(1 + r.Intn(99)), ForSeconds: r.Intn(600)},
			Target:       "*", SendInApp: true, CooldownSeconds: r.Intn(3600), NotifyOnRecovery: &recovery,
			MessageTemplate: fmt.Sprintf("{{.Name}} %d", r.Intn(100)),
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func newSyncService(database *sql.DB) (*configsync.Service, *updates.Service, *alerts.Service) {
	pol, al := updates.NewService(database), alerts.NewService(database)
	names := nameIndex{}
	return configsync.NewService(roleKind{svc: roles.NewService(database)}, policyKind{svc: pol}, alertKind{svc: al, names: names}), pol, al
}

func encodeDecode(t *testing.T, docs []configsync.Doc) []configsync.Doc {
	t.Helper()
	raw, err := configsync.EncodeStream(docs)
	if err != nil {
		t.Fatal(err)
	}
	back, err := configsync.DecodeStream(raw)
	if err != nil {
		t.Fatal(err)
	}
	return back
}

// TestConfigSyncRoundTripIsANoOp is the T2.4 property: whatever policies and
// rules exist, exporting them and importing the files back plans no change.
func TestConfigSyncRoundTripIsANoOp(t *testing.T) {
	for seed := int64(1); seed <= 12; seed++ {
		r := rand.New(rand.NewSource(seed))
		svc, pol, al := newSyncService(configSyncDB(t))
		seedRandom(t, r, pol, al)
		docs, err := svc.Export(context.Background(), nil, allowEverything)
		if err != nil {
			t.Fatal(err)
		}
		plan, err := svc.Plan(context.Background(), encodeDecode(t, docs), true, allowEverything)
		if err != nil {
			t.Fatal(err)
		}
		if len(plan.Steps) != 0 {
			t.Fatalf("seed %d: the round trip planned changes: %+v", seed, plan.Steps)
		}
	}
}

// TestConfigSyncImportRecreatesTheExport applies an export to an empty
// instance, then checks the new instance exports the same files.
func TestConfigSyncImportRecreatesTheExport(t *testing.T) {
	r := rand.New(rand.NewSource(99))
	src, pol, al := newSyncService(configSyncDB(t))
	seedRandom(t, r, pol, al)
	docs, err := src.Export(context.Background(), nil, allowEverything)
	if err != nil {
		t.Fatal(err)
	}
	files := encodeDecode(t, docs)

	dst, _, _ := newSyncService(configSyncDB(t))
	plan, err := dst.Plan(context.Background(), files, false, allowEverything)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Summary.Create != len(docs) || plan.Summary.Invalid != 0 {
		t.Fatalf("an empty instance must plan one create per document: %+v %+v", plan.Summary, plan.Steps)
	}
	res, err := dst.Apply(context.Background(), files, false, plan.Fingerprint, allowEverything, nil)
	if err != nil || res.Failed != 0 {
		t.Fatalf("apply: %v %+v", err, res.Results)
	}
	again, err := dst.Plan(context.Background(), files, true, allowEverything)
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Steps) != 0 {
		t.Fatalf("after apply the same files must plan nothing: %+v", again.Steps)
	}
}

func TestStackImportRefusesSecretLiterals(t *testing.T) {
	k := stackKind{}
	compose := "services:\n  db:\n    image: postgres:16\n    environment:\n      POSTGRES_PASSWORD: %s\n"
	cases := []struct {
		name   string
		spec   map[string]any
		reason string
	}{
		{"literal in env", map[string]any{"compose": fmt.Sprintf(compose, "${secret:PG}"), "env": map[string]any{"DB_PASSWORD": "hunter2hunter2"}}, configsync.ReasonSecretLiteral},
		{"literal in compose", map[string]any{"compose": fmt.Sprintf(compose, "s3cretValue99")}, configsync.ReasonSecretLiteral},
		{"marker in env", map[string]any{"compose": fmt.Sprintf(compose, "${secret:PG}"), "env": map[string]any{"DB_PASSWORD": "••••••••"}}, configsync.ReasonMaskedValue},
		{"references only", map[string]any{"compose": fmt.Sprintf(compose, "${secret:PG}"), "env": map[string]any{"DB_PASSWORD": "${secret:DB_PASSWORD}", "PORT": "5432"}}, ""},
	}
	for _, c := range cases {
		_, err := k.Prepare(context.Background(), "db", c.spec)
		var se *configsync.SpecError
		got := ""
		if err != nil {
			if !asSpecError(err, &se) {
				t.Fatalf("%s: unexpected error %v", c.name, err)
			}
			got = se.Reason
		}
		if got != c.reason {
			t.Fatalf("%s: want reason %q, got %q", c.name, c.reason, got)
		}
	}
}

func TestStackExportKeepsReferencesAndMasksLiterals(t *testing.T) {
	k := stackKind{}
	masked := k.maskCompose("services:\n  db:\n    environment:\n      POSTGRES_PASSWORD: s3cretValue99\n      API_TOKEN: ${secret:API_TOKEN}\n")
	if want := "services:\n  db:\n    environment:\n      POSTGRES_PASSWORD: ••••••••\n      API_TOKEN: ${secret:API_TOKEN}\n"; masked != want {
		t.Fatalf("masked compose:\n%s", masked)
	}
	if got := k.envValue("DB_PASSWORD", "hunter2hunter2", false); got != "${secret:DB_PASSWORD}" {
		t.Fatalf("a secret variable must export as a reference, got %q", got)
	}
	if got := k.envValue("PORT", "5432", false); got != "5432" {
		t.Fatalf("a plain variable must export as is, got %q", got)
	}
}

func asSpecError(err error, target **configsync.SpecError) bool {
	return errors.As(err, target)
}
