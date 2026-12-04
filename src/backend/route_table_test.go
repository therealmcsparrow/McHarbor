// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// routeGoldenUpdateEnv rewrites the golden after a reviewed route change.
const routeGoldenUpdateEnv = "MCHARBOR_UPDATE_ROUTE_GOLDEN"

// TestRouteTableGolden boots the real binary on an empty data directory, has it
// write the fully built router's table and exit, and compares it with the golden:
// a module mounted twice, not at all, or with other middleware is a diff here.
func TestRouteTableGolden(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and boots the server binary")
	}
	golden := filepath.Join("testdata", "routes_"+runtime.GOOS+".golden")
	got := bootRouteTable(t, nil)
	if os.Getenv(routeGoldenUpdateEnv) == "1" {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(golden)
	if os.IsNotExist(err) {
		t.Skipf("no golden for %s; run with %s=1 to record one", runtime.GOOS, routeGoldenUpdateEnv)
	}
	if err != nil {
		t.Fatal(err)
	}
	want = closureName(bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n")))
	got = closureName(got)
	if !bytes.Equal(want, got) {
		t.Fatalf("route table differs from %s:\n%s", golden, lineDiff(string(want), string(got)))
	}
}

// closureSuffix matches the two spellings the compiler gives one closure: f.func1 when it
// is compiled in f, f.1 when f was inlined into its caller. Which one appears depends on
// the call site, not on the route, so the comparison reads both as the same name.
var closureSuffix = regexp.MustCompile(`\.func(\d+)`)

func closureName(table []byte) []byte { return closureSuffix.ReplaceAll(table, []byte(".$1")) }

// bootRouteTable builds the server with tags, boots it with routeDumpEnv set and
// returns the table it wrote.
func bootRouteTable(t *testing.T, tags []string) []byte {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "mcharbor-routes")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	args := []string{"build"}
	if len(tags) > 0 {
		args = append(args, "-tags", strings.Join(tags, ","))
	}
	args = append(args, "-o", bin, ".")
	build := exec.Command("go", args...)
	build.Env = os.Environ()
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build %v: %v\n%s", tags, err, out)
	}
	dataDir := filepath.Join(dir, "data")
	out := filepath.Join(dir, "routes.txt")
	run := exec.Command(bin)
	run.Env = append(os.Environ(), "DATA_DIR="+dataDir, routeDumpEnv+"="+out, "MCHARBOR_LOG_LEVEL=error")
	if log, err := run.CombinedOutput(); err != nil {
		t.Fatalf("boot with %s: %v\n%s", routeDumpEnv, err, log)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// lineDiff lists the lines only one side has, which is what a route change looks like.
func lineDiff(want, got string) string {
	in := func(s string) map[string]bool {
		m := map[string]bool{}
		for _, l := range strings.Split(s, "\n") {
			m[l] = true
		}
		return m
	}
	w, g := in(want), in(got)
	var b strings.Builder
	for _, l := range strings.Split(want, "\n") {
		if !g[l] {
			b.WriteString("- " + l + "\n")
		}
	}
	for _, l := range strings.Split(got, "\n") {
		if !w[l] {
			b.WriteString("+ " + l + "\n")
		}
	}
	return b.String()
}

// TestEditionBootsWithoutGitopsAndScim builds with -tags no_gitops,no_scim (decision D4: an
// edition is a modularity test) and boots it: the host must come up, every route it serves
// must be one the full build serves, and no gitops or scim handler may be among them.
func TestEditionBootsWithoutGitopsAndScim(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and boots the server binary twice")
	}
	full := closureName(bootRouteTable(t, nil))
	edition := closureName(bootRouteTable(t, []string{"no_gitops", "no_scim"}))
	inFull := map[string]bool{}
	for _, l := range strings.Split(string(full), "\n") {
		inFull[l] = true
	}
	lines := strings.Split(strings.TrimSpace(string(edition)), "\n")
	for _, l := range lines {
		if !inFull[l] {
			t.Errorf("the edition serves a route the full build does not: %s", l)
		}
		if strings.Contains(l, "/modules/gitops.") || strings.Contains(l, "/modules/scim.") {
			t.Errorf("the edition still serves an excluded module: %s", l)
		}
	}
	if gone := len(inFull) - 1 - len(lines); gone <= 0 {
		t.Fatalf("the edition serves %d routes, the full build %d: nothing was left out", len(lines), len(inFull)-1)
	}
}
