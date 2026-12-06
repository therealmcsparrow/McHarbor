// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"encoding/json"
	"testing"
)

func TestValidateWithoutTheWriteProbeLeavesItPending(t *testing.T) {
	fsys := newFakeDataRootFS()
	fsys.dir("/srv/data", 0, 0o755)
	fsys.probeErr = &dataRootOpError{Code: dataRootCodeNotWritable}

	res := validateDataRoot(fsys, dataRootValidateOptions{InstallKind: InstallKindNative, NoWriteProbe: true}, "/srv/data")
	if !res.OK || len(fsys.probed) != 0 || !hasCheck(res.Warnings, dataRootWarnWriteProbePending) {
		t.Fatalf("no-write-probe validate = %+v, probed %v", res, fsys.probed)
	}
	res = validateFake(fsys, "/srv/data")
	if res.OK || !hasCheck(res.Errors, dataRootCodeNotWritable) || hasCheck(res.Warnings, dataRootWarnWriteProbePending) {
		t.Fatalf("plain validate must still probe: %+v", res)
	}

	fsys.dir("/etc", 0, 0o755)
	res = validateDataRoot(fsys, dataRootValidateOptions{InstallKind: InstallKindNative, NoWriteProbe: true}, "/etc")
	if res.OK || !hasCheck(res.Errors, dataRootCodeDeniedPath) {
		t.Fatalf("skipping the write probe skipped a safety check: %+v", res)
	}
}

func TestDataRootCLINoWriteProbe(t *testing.T) {
	fsys := newFakeDataRootFS()
	fsys.dir("/srv/data", 0, 0o755)
	fsys.probeErr = &dataRootOpError{Code: dataRootCodeNotWritable}
	code, p, _ := runCLIFake(t, fsys, `{"path":"/srv/data"}`, "validate", "--host-root", "/host", "--no-write-probe")
	var res ValidateResult
	if err := json.Unmarshal(p.Body, &res); code != 0 || err != nil || !res.OK || !hasCheck(res.Warnings, dataRootWarnWriteProbePending) {
		t.Fatalf("exit %d result %s", code, p.Body)
	}
	if code, _, _ := runCLIFake(t, fsys, `{"path":"/srv/data"}`, "validate", "--no-write-probe"); code != 2 {
		t.Fatalf("--no-write-probe on the host's own / = exit %d, want 2", code)
	}
}

func TestDataRootCLIProbeNeedsAVerifiedBind(t *testing.T) {
	fsys := newFakeDataRootFS()
	fsys.dir("/srv/data", 0, 0o755)
	code, p, _ := runCLIFake(t, fsys, `{"path":"/srv/data"}`, OpProbe)
	if code != 1 || p.ErrorCode != dataRootCodeMissing || len(fsys.probed) != 0 {
		t.Fatalf("probe without --verify-bind = exit %d %+v, probed %v", code, p, fsys.probed)
	}
	for _, body := range []string{`{"path":"/srv/other"}`, `{"path":"/srv/data/../x"}`, `{"path":""}`} {
		res, err := probeRoot(t.Context(), &dataRootState{hostRoot: "/", newFS: func(string) (dataRootFS, error) { return fsys, nil }}, []byte(body), []string{"/srv/data"})
		if err == nil || dataRootCodeOf(err) != dataRootCodeDeniedPath || len(fsys.probed) != 0 {
			t.Fatalf("probe of %s outside the verified bind = %+v, %v", body, res, err)
		}
	}
}

func TestProbeReportsTheWriteProbe(t *testing.T) {
	fsys := newFakeDataRootFS()
	fsys.dir("/srv/data", 0, 0o755)
	s := &dataRootState{hostRoot: "/", newFS: func(string) (dataRootFS, error) { return fsys, nil }}
	res, err := probeRoot(t.Context(), s, []byte(`{"path":"/srv/data"}`), []string{"/srv/data"})
	if err != nil || len(res.Errors) != 0 || len(fsys.probed) != 1 || fsys.probed[0] != "/srv/data" {
		t.Fatalf("probe = %+v, %v, probed %v", res, err, fsys.probed)
	}
	fsys.probeErr = &dataRootOpError{Code: dataRootCodeNotWritable}
	res, err = probeRoot(t.Context(), s, []byte(`{"path":"/srv/data"}`), []string{"/srv/data"})
	if err != nil || !hasCheck(res.Errors, dataRootCodeNotWritable) {
		t.Fatalf("read-only probe = %+v, %v", res, err)
	}
}
