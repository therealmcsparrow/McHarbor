// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package appstore

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"

	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
)

const noRootGoldenPath = "testdata/compose_no_root_golden.json"

// composeDigest hashes the generated compose of one app with its lines sorted, because the
// generated (non-override) form writes environment entries in map order.
func composeDigest(app AppTemplate) string {
	req := InstallRequest{}
	ports, volumes, envVars := mergeOverrides(app, req)
	lines := strings.Split(generateCompose(app, app.Slug, ports, volumes, envVars, nil), "\n")
	sort.Strings(lines)
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	return hex.EncodeToString(sum[:8])
}

// TestNoRootComposeIsByteIdenticalToTheGolden is AC 6's second half: with no data root the
// compose generated for every bundled app is the one recorded before the data root existed.
// MCHARBOR_UPDATE_GOLDEN=1 re-records it and must only be used on code that predates the change.
func TestNoRootComposeIsByteIdenticalToTheGolden(t *testing.T) {
	catalog, err := loadBundledCatalog()
	if err != nil {
		t.Fatalf("loadBundledCatalog: %v", err)
	}
	got := make(map[string]string, len(catalog.Apps))
	for _, app := range catalog.Apps {
		got[app.Slug] = composeDigest(app)
	}
	if os.Getenv("MCHARBOR_UPDATE_GOLDEN") == "1" {
		data, err := json.MarshalIndent(got, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(noRootGoldenPath, append(data, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	raw, err := os.ReadFile(noRootGoldenPath)
	if err != nil {
		t.Fatalf("reading golden: %v", err)
	}
	var want map[string]string
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatalf("parsing golden: %v", err)
	}
	if len(got) != len(want) {
		t.Fatalf("catalog has %d apps, golden has %d", len(got), len(want))
	}
	for slug, digest := range got {
		if want[slug] != digest {
			t.Errorf("app %q: compose changed with no root set (digest %s, golden %s)", slug, digest, want[slug])
		}
	}
}

// fakeRoot is the data-root contract with a fixed root; it records every claim.
type fakeRoot struct {
	root     dr.Root
	allocs   []dr.Allocation
	err      error
	released []string
}

func (f *fakeRoot) Release(_ context.Context, _ string, kind, name string) error {
	f.released = append(f.released, kind+"/"+name)
	return nil
}

func (f *fakeRoot) Root(context.Context, string) (dr.Root, error) { return f.root, nil }

func (f *fakeRoot) Allocate(_ context.Context, _ string, a dr.Allocation) (string, error) {
	f.allocs = append(f.allocs, a)
	if f.err != nil {
		return "", f.err
	}
	return f.root.Path + "/" + a.Name, nil
}

func TestRewriteAppDataSource(t *testing.T) {
	cases := []struct {
		name, src, want string
		kind            appDataKind
	}{
		{"own sub", "/opt/appdata/whoami/data", "/srv/r/web/web/data", appDataOwn},
		{"own root", "/opt/appdata/whoami", "/srv/r/web/web", appDataOwn},
		{"own deeper", "/opt/appdata/whoami/a/b", "/srv/r/web/web/a/b", appDataOwn},
		{"other slug is shared", "/opt/appdata/adguard/conf", "/opt/appdata/adguard/conf", appDataShared},
		{"prefix of own slug is another app", "/opt/appdata/whoami-beta/x", "/opt/appdata/whoami-beta/x", appDataShared},
		{"not appdata", "/srv/media", "/srv/media", appDataNone},
		{"named volume", "pgdata", "pgdata", appDataNone},
		{"traversal never escapes the root", "/opt/appdata/whoami/../../etc", "/opt/appdata/whoami/../../etc", appDataNone},
		{"relative", "./config", "./config", appDataNone},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, kind := rewriteAppDataSource(tc.src, "whoami", "web", "/srv/r/web")
			if got != tc.want || kind != tc.kind {
				t.Fatalf("rewriteAppDataSource(%q) = %q, %v; want %q, %v", tc.src, got, kind, tc.want, tc.kind)
			}
		})
	}
}

func TestGenerateComposeRootedRewritesDefaultsOnly(t *testing.T) {
	app := AppTemplate{Slug: "whoami", Image: "traefik/whoami"}
	vols := []VolumeMount{
		{Host: "/opt/appdata/whoami/data", Container: "/data", UseDefault: true},
		{Host: "/opt/appdata/whoami/cfg", Container: "/cfg"},
		{Host: "/opt/appdata/other/x", Container: "/x", UseDefault: true},
	}
	compose, shared := generateComposeRooted(app, "web", nil, vols, nil, nil, "/srv/r/web")
	for _, want := range []string{"/srv/r/web/web/data:/data", "/opt/appdata/whoami/cfg:/cfg", "/opt/appdata/other/x:/x"} {
		if !strings.Contains(compose, want) {
			t.Errorf("compose lacks %q:\n%s", want, compose)
		}
	}
	if !reflect.DeepEqual(shared, []string{"/opt/appdata/other/x"}) {
		t.Fatalf("shared = %v", shared)
	}
}

func TestGenerateComposeRootedAppDataPathToken(t *testing.T) {
	app := AppTemplate{Slug: "svc", Image: "img", ComposeOverride: "services:\n  {{serviceName}}:\n    image: {{image}}\n    volumes:\n      - {{appDataPath}}/db:/db\n    environment:\n      - HOME_DIR={{appDataPath}}\n"}
	got, _ := generateComposeRooted(app, "svc", nil, nil, nil, nil, "/srv/r/svc")
	if !strings.Contains(got, "/srv/r/svc/svc/db:/db") || !strings.Contains(got, "/srv/r/svc/svc") || strings.Contains(got, "/opt/appdata") {
		t.Fatalf("appDataPath not rooted:\n%s", got)
	}
}

// TestRootedComposeIsTheLegacyComposeWithOnePrefixSwapped is the property over the whole
// catalog: with no root nothing differs (identity), and with a root the only difference is
// the own-slug /opt/appdata prefix, so no volume, port or variable is lost or invented.
func TestRootedComposeIsTheLegacyComposeWithOnePrefixSwapped(t *testing.T) {
	catalog, err := loadBundledCatalog()
	if err != nil {
		t.Fatalf("loadBundledCatalog: %v", err)
	}
	sortedLines := func(s string) string {
		lines := strings.Split(s, "\n")
		sort.Strings(lines)
		return strings.Join(lines, "\n")
	}
	var shared, rooted int
	for _, app := range catalog.Apps {
		ports, volumes, envVars := mergeOverrides(app, InstallRequest{})
		legacy := generateCompose(app, app.Slug, ports, volumes, envVars, nil)

		identity, none := generateComposeRooted(app, app.Slug, ports, volumes, envVars, nil, "")
		if sortedLines(identity) != sortedLines(legacy) || len(none) != 0 {
			t.Fatalf("app %q: an empty root changed the compose", app.Slug)
		}

		defaulted := make([]VolumeMount, len(volumes))
		for i, v := range volumes {
			v.UseDefault = true
			defaulted[i] = v
		}
		got, kept := generateComposeRooted(app, app.Slug, ports, defaulted, envVars, nil, "/srv/r/"+app.Slug)
		shared += len(kept)
		own := regexp.MustCompile(regexp.QuoteMeta("/opt/appdata/"+app.Slug) + `($|[/:"'\s])`)
		want := own.ReplaceAllString(legacy, "/srv/r/"+app.Slug+"/"+app.Slug+"$1")
		if sortedLines(got) != sortedLines(want) {
			t.Fatalf("app %q: rooted compose is not the legacy one with the prefix swapped\n--- got\n%s\n--- want\n%s", app.Slug, got, want)
		}
		if got != legacy {
			rooted++
		}
	}
	if rooted == 0 {
		t.Fatal("no bundled app was rewritten; the property proved nothing")
	}
	t.Logf("%d apps rewritten, %d shared-path volumes left alone", rooted, shared)
}

func newRootedService() *Service {
	return NewService(nil, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func TestPlanInstallAllocatesUnderTheRoot(t *testing.T) {
	svc := newRootedService()
	res := &fakeRoot{root: dr.Root{Path: "/srv/r", Set: true}}
	svc.SetDataRoot(res)
	app := AppTemplate{Slug: "whoami", Image: "i", Volumes: []VolumeMount{{Host: "/opt/appdata/whoami/data", Container: "/data"}}}

	plan, err := svc.planInstall(context.Background(), app, InstallRequest{Slug: "whoami", Name: "My App", EnvironmentID: "env1"})
	if err != nil {
		t.Fatal(err)
	}
	if plan.DataDir != "/srv/r/my-app" {
		t.Fatalf("DataDir = %q", plan.DataDir)
	}
	if want := []dr.Allocation{{Name: "my-app", Kind: "stack", Ref: "my-app"}}; !reflect.DeepEqual(res.allocs, want) {
		t.Fatalf("allocations = %+v", res.allocs)
	}
	if !strings.Contains(plan.Compose, "/srv/r/my-app/my-app/data:/data") {
		t.Fatalf("untouched volume rows default to the root:\n%s", plan.Compose)
	}
}

func TestPlanInstallWithoutARootIsTheLegacyInstall(t *testing.T) {
	app := AppTemplate{Slug: "whoami", Image: "i", Volumes: []VolumeMount{{Host: "/opt/appdata/whoami/data", Container: "/data"}}}
	req := InstallRequest{Slug: "whoami", Name: "web", EnvironmentID: "env1"}
	ports, volumes, envVars := mergeOverrides(app, req)
	legacy := generateCompose(app, "web", ports, volumes, envVars, nil)

	for name, res := range map[string]dr.Resolver{"nil": nil, "unset": &fakeRoot{}} {
		t.Run(name, func(t *testing.T) {
			svc := newRootedService()
			svc.SetDataRoot(res)
			plan, err := svc.planInstall(context.Background(), app, req)
			if err != nil {
				t.Fatal(err)
			}
			if plan.DataDir != "" || plan.Compose != legacy {
				t.Fatalf("plan = %+v, want the legacy compose and no data dir", plan)
			}
		})
	}
}

func TestPlanInstallOptOutKeepsExplicitPaths(t *testing.T) {
	svc := newRootedService()
	svc.SetDataRoot(&fakeRoot{root: dr.Root{Path: "/srv/r", Set: true}})
	app := AppTemplate{Slug: "whoami", Image: "i"}
	req := InstallRequest{Slug: "whoami", Name: "web", EnvironmentID: "env1",
		Volumes: []VolumeMount{{Host: "/opt/appdata/whoami/data", Container: "/data"}, {Host: "/srv/media", Container: "/m", UseDefault: true}}}
	plan, err := svc.planInstall(context.Background(), app, req)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(plan.Compose, "/opt/appdata/whoami/data:/data") || !strings.Contains(plan.Compose, "/srv/media:/m") {
		t.Fatalf("explicit rows must keep their paths:\n%s", plan.Compose)
	}
}

func TestPlanInstallSurfacesANameClash(t *testing.T) {
	svc := newRootedService()
	svc.SetDataRoot(&fakeRoot{root: dr.Root{Path: "/srv/r", Set: true}, err: dr.ErrNameTaken})
	_, err := svc.planInstall(context.Background(), AppTemplate{Slug: "whoami", Image: "i"}, InstallRequest{Slug: "whoami", Name: "web", EnvironmentID: "env1"})
	if !errors.Is(err, dr.ErrNameTaken) {
		t.Fatalf("err = %v", err)
	}
}

func TestDataRootNameMatchesTheStackSanitiser(t *testing.T) {
	for in, want := range map[string]string{"My App": "my-app", "web": "web", "a_b-c": "a_b-c", "--x--": "x", "": "stack", "ÄÖ": "stack"} {
		if got := dataRootName(in); got != want {
			t.Errorf("dataRootName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRootedComposeMovesUntouchedEnvDefaultsOnly(t *testing.T) {
	app := AppTemplate{Slug: "drupal", Image: "i",
		EnvVars:         []EnvVarDef{{Key: "DATA", Default: "/opt/appdata/drupal/html"}, {Key: "DB", Default: "/opt/appdata/drupal/db"}},
		ComposeOverride: "services:\n  {{serviceName}}:\n    image: {{image}}\n    volumes:\n      - {{env.DATA}}:/a\n      - {{env.DB}}:/b\n"}
	envVars := map[string]string{"DATA": "/opt/appdata/drupal/html", "DB": "/mnt/fast/db"}
	got, _ := generateComposeRooted(app, "drupal", nil, nil, envVars, nil, "/srv/r/drupal")
	if !strings.Contains(got, "/srv/r/drupal/drupal/html:/a") || !strings.Contains(got, "/mnt/fast/db:/b") {
		t.Fatalf("an untouched default must follow the root and an operator value must not:\n%s", got)
	}
}

func TestRootedComposeRewritesALiteralOwnSlugInAnOverride(t *testing.T) {
	app := AppTemplate{Slug: "mcp", Image: "i",
		ComposeOverride: "services:\n  {{serviceName}}:\n    image: {{image}}\n    volumes:\n      - /opt/appdata/mcp/logs:/l\n      - /opt/appdata/mcp-beta/x:/x\n"}
	got, _ := generateComposeRooted(app, "mcp", nil, nil, nil, nil, "/srv/r/mcp")
	if !strings.Contains(got, "/srv/r/mcp/mcp/logs:/l") || !strings.Contains(got, "/opt/appdata/mcp-beta/x:/x") {
		t.Fatalf("literal own path must move and a longer slug must not:\n%s", got)
	}
}
