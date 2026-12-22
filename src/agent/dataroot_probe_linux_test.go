// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func runProbeCLI(t *testing.T, body, origin string, roots ...string) (int, DataRootPayload) {
	t.Helper()
	args := []string{OpProbe, "--bind-origin", origin}
	for _, r := range roots {
		args = append(args, "--verify-bind", r)
	}
	var out, errOut strings.Builder
	code := runDataRootCLIWith(args, strings.NewReader(body), &out, &errOut, newDataRootFS)
	var p DataRootPayload
	if err := json.Unmarshal([]byte(out.String()), &p); err != nil {
		t.Fatalf("stdout %q: %v (stderr %s)", out.String(), err, errOut.String())
	}
	return code, p
}

func TestProbeLinuxWritesMeasuresAndCleansUp(t *testing.T) {
	v := newBindView(t)
	old := dataRootProbeBytes
	dataRootProbeBytes = 2 << 20
	t.Cleanup(func() { dataRootProbeBytes = old })
	code, p := runProbeCLI(t, `{"path":"`+v.root+`","throughput":true}`, "/", v.root)
	var res ProbeResult
	if err := json.Unmarshal(p.Body, &res); code != 0 || err != nil || len(res.Errors) != 0 || res.ThroughputBps <= 0 {
		t.Fatalf("probe = exit %d %s", code, p.Body)
	}
	left, err := os.ReadDir(v.root)
	if err != nil || len(left) != 0 {
		t.Fatalf("probe left %v (%v)", left, err)
	}
}

func TestProbeLinuxRefusesASymlinkedRootBeforeWriting(t *testing.T) {
	v := newBindView(t)
	if err := os.Symlink(t.TempDir(), v.originPath()); err != nil {
		t.Fatal(err)
	}
	code, p := runProbeCLI(t, `{"path":"`+v.root+`"}`, v.origin, v.root)
	if code != 1 || p.ErrorCode != dataRootCodeRootMismatch {
		t.Fatalf("symlinked host root: exit %d %+v", code, p)
	}
	if left, err := os.ReadDir(v.root); err != nil || len(left) != 0 {
		t.Fatalf("probe wrote before the bind was verified: %v", left)
	}
}
