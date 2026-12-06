// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func runCLIFake(t *testing.T, fsys *fakeDataRootFS, stdin string, args ...string) (int, DataRootPayload, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := runDataRootCLIWith(args, strings.NewReader(stdin), &out, &errOut, func(string) (dataRootFS, error) { return fsys, nil })
	var p DataRootPayload
	if out.Len() > 0 {
		if err := json.Unmarshal(out.Bytes(), &p); err != nil {
			t.Fatalf("stdout is not a payload: %q (%v)", out.String(), err)
		}
	}
	return code, p, errOut.String()
}

func TestDataRootCLIArgs(t *testing.T) {
	cases := []struct {
		argv []string
		ok   bool
	}{
		{[]string{"/usr/local/bin/mcharbor-agent", "dataroot", "validate"}, true},
		{[]string{"mcharbor-agent", "dataroot"}, true},
		{[]string{"mcharbor", "dataroot", "validate"}, false},
		{[]string{"mcharbor-agent"}, false},
		{[]string{"mcharbor-agent", "cli"}, false},
	}
	for _, tc := range cases {
		if _, ok := dataRootCLIArgs(tc.argv); ok != tc.ok {
			t.Errorf("%v = %v, want %v", tc.argv, ok, tc.ok)
		}
	}
}

func TestDataRootCLIValidate(t *testing.T) {
	fsys := newFakeDataRootFS()
	fsys.dir("/srv/data", 0, 0o755)
	code, p, _ := runCLIFake(t, fsys, `{"path":"/srv/data"}`, "validate", "--host-root", "/host")
	if code != 0 || p.ErrorCode != "" {
		t.Fatalf("exit %d payload %+v", code, p)
	}
	var res ValidateResult
	if err := json.Unmarshal(p.Body, &res); err != nil || !res.OK || res.Resolved != "/srv/data" || res.InstallKind != InstallKindNative {
		t.Fatalf("result %s (%v)", p.Body, err)
	}

	code, p, _ = runCLIFake(t, fsys, `{"path":"/srv/data"}`, "validate", "--install-kind", "container")
	var cres ValidateResult
	if err := json.Unmarshal(p.Body, &cres); code != 0 || err != nil || cres.OK || !hasCheck(cres.Errors, dataRootCodeNotMounted) {
		t.Fatalf("container validate exit %d result %s", code, p.Body)
	}
}

func TestDataRootCLIDenyFlag(t *testing.T) {
	fsys := newFakeDataRootFS()
	fsys.dir("/srv/mcharbor/data", 0, 0o755)
	_, p, _ := runCLIFake(t, fsys, `{"path":"/srv/mcharbor"}`, "validate", "--deny", "/srv/mcharbor/data")
	var res ValidateResult
	if err := json.Unmarshal(p.Body, &res); err != nil || res.OK || !hasCheck(res.Errors, dataRootCodeDeniedPath) {
		t.Fatalf("McHarbor's own data dir under the root was not denied: %s", p.Body)
	}
}

func TestDataRootCLIMkdirNeedsAValidRoot(t *testing.T) {
	fsys := newFakeDataRootFS()
	fsys.dir("/srv/data", 0, 0o755)
	code, p, _ := runCLIFake(t, fsys, `{"root":"/srv/data","rel":"web"}`, "mkdir", "--root", "/srv/data")
	if code != 0 || p.ErrorCode != "" {
		t.Fatalf("mkdir exit %d %+v", code, p)
	}
	if info, err := fsys.lstat("/srv/data/web"); err != nil || !info.Dir {
		t.Fatal("mkdir did not create the folder")
	}
	code, p, _ = runCLIFake(t, fsys, `{"root":"/srv/data","rel":"web"}`, "mkdir")
	if code != 1 || p.ErrorCode == "" {
		t.Fatalf("mkdir without --root = exit %d %+v", code, p)
	}
	fsys.dir("/etc", 0, 0o755)
	code, p, _ = runCLIFake(t, fsys, `{"root":"/etc","rel":"x"}`, "mkdir", "--root", "/etc")
	if code != 1 || p.ErrorCode != dataRootCodeDeniedPath {
		t.Fatalf("mkdir with --root /etc = exit %d %+v", code, p)
	}
}

func TestDataRootCLIRefusals(t *testing.T) {
	fsys := newFakeDataRootFS()
	for _, op := range []string{"config", "cancel", "nonsense"} {
		code, p, _ := runCLIFake(t, fsys, `{}`, op)
		if code != 1 || p.ErrorCode != dataRootCodeUnsupported {
			t.Errorf("%s = exit %d %+v", op, code, p)
		}
	}
	for _, op := range []string{"copy", "verify", "seal", "switched", "delete", "rollback", "journal"} {
		code, p, _ := runCLIFake(t, fsys, `{}`, op)
		if code != 1 || p.ErrorCode != dataRootCodeMissing || !strings.Contains(p.Error, "--data-dir") {
			t.Errorf("%s without --data-dir = exit %d %+v", op, code, p)
		}
	}
	if code, _, _ := runCLIFake(t, fsys, `{}`); code != 2 {
		t.Errorf("no op = exit %d, want 2", code)
	}
	if code, _, _ := runCLIFake(t, fsys, `{}`, "validate", "--install-kind", "vm"); code != 2 {
		t.Errorf("bad install kind = exit %d, want 2", code)
	}
	if code, _, _ := runCLIFake(t, fsys, `{}`, "validate", "--host-root", "relative"); code != 2 {
		t.Errorf("relative host root = exit %d, want 2", code)
	}
	if code, p, _ := runCLIFake(t, fsys, `not json`, "validate"); code != 1 || p.ErrorCode == "" {
		t.Errorf("bad stdin = exit %d %+v", code, p)
	}
}
