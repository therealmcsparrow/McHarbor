// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/container"

	coreagent "github.com/therealmcsparrow/mcharbor/core/agent"
)

// fakeHelpers records every helper the runner would start and answers each with reply.
type fakeHelpers struct {
	started []*container.HostConfig
	cfgs    []*container.Config
	reply   func(cfg *container.Config) []byte
}

func (f *fakeHelpers) run(cfg *container.Config, host *container.HostConfig) ([]byte, error) {
	f.started, f.cfgs = append(f.started, host), append(f.cfgs, cfg)
	return f.reply(cfg), nil
}

func payload(t *testing.T, body any) []byte {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(coreagent.DataRootPayload{Body: raw})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func validated(t *testing.T, out []byte) ValidateResult {
	t.Helper()
	body, err := decodeRunnerOutput(out)
	if err != nil {
		t.Fatalf("reply %s: %v", out, err)
	}
	var res ValidateResult
	if err := json.Unmarshal(body, &res); err != nil {
		t.Fatal(err)
	}
	return res
}

func phaseOne(t *testing.T, res ValidateResult) []byte {
	t.Helper()
	res.Warnings = append(res.Warnings, Check{Code: CheckWriteProbePending, Detail: res.Resolved})
	return payload(t, res)
}

func hasCode(checks []Check, code string) bool {
	return slices.ContainsFunc(checks, func(c Check) bool { return c.Code == code })
}

func TestLocalValidatePhaseOneSkipsTheWriteProbe(t *testing.T) {
	mounts := []container.MountPoint{{Type: "bind", Source: "/srv/mcharbor-data", Destination: "/app/data"}}
	if got := helperArgs(OpValidate, mounts, "/app/data", "", ""); !slices.Contains(got, "--no-write-probe") {
		t.Fatalf("validate argv = %v, want --no-write-probe", got)
	}
	if got := helperArgs(OpMkdir, mounts, "/app/data", "", "/srv/data"); slices.Contains(got, "--no-write-probe") {
		t.Fatalf("mkdir argv = %v carries --no-write-probe", got)
	}
}

func TestLocalValidateProbesAPassedRootInASecondHelper(t *testing.T) {
	f := &fakeHelpers{reply: func(*container.Config) []byte { return payload(t, ProbeResult{Errors: []Check{}}) }}
	out, err := finishValidate(phaseOne(t, ValidateResult{Resolved: "/srv/data", OK: true, Errors: []Check{}, Warnings: []Check{}}), "sha256:img", f.run)
	if err != nil {
		t.Fatal(err)
	}
	res := validated(t, out)
	if !res.OK || hasCode(res.Warnings, CheckWriteProbePending) || len(f.started) != 1 {
		t.Fatalf("validate = %+v after %d helpers", res, len(f.started))
	}
	host, cfg := f.started[0], f.cfgs[0]
	if !slices.Equal(host.Binds, []string{"/:/host:ro", "/srv/data:/srv/data:rw"}) {
		t.Fatalf("probe binds = %v, want the host read-only and only the resolved root writable", host.Binds)
	}
	if !slices.Contains(cfg.Entrypoint, OpProbe) || argAfter(cfg.Entrypoint, "--bind-origin") != helperHostRoot || argAfter(cfg.Entrypoint, "--verify-bind") != "/srv/data" {
		t.Fatalf("probe argv = %v", cfg.Entrypoint)
	}
	if !host.ReadonlyRootfs || host.NetworkMode != "none" || !slices.Equal(host.CapDrop, []string{"ALL"}) {
		t.Fatalf("the probe helper is not confined: %+v", host)
	}
}

func TestLocalValidateReportsTheProbeHelpersFinding(t *testing.T) {
	for code, reply := range map[string]func(t *testing.T) []byte{
		"not_writable": func(t *testing.T) []byte {
			return payload(t, ProbeResult{Errors: []Check{{Code: "not_writable", Detail: "/srv/data"}}})
		},
		"root_mismatch": func(*testing.T) []byte { return []byte(`{"errorCode":"root_mismatch","error":"swapped"}`) },
	} {
		f := &fakeHelpers{reply: func(*container.Config) []byte { return reply(t) }}
		out, err := finishValidate(phaseOne(t, ValidateResult{Resolved: "/srv/data", OK: true, Errors: []Check{}, Warnings: []Check{}}), "sha256:img", f.run)
		if err != nil {
			t.Fatal(err)
		}
		if res := validated(t, out); res.OK || !hasCode(res.Errors, code) || hasCode(res.Warnings, CheckWriteProbePending) {
			t.Fatalf("%s: validate = %+v", code, res)
		}
	}
}

func TestLocalValidateNeverMountsARefusedRootWritable(t *testing.T) {
	f := &fakeHelpers{reply: func(*container.Config) []byte { t.Fatal("a refused root reached the probe helper"); return nil }}
	refused := phaseOne(t, ValidateResult{Resolved: "/etc", OK: false, Errors: []Check{{Code: "denied_path", Detail: "/etc"}}, Warnings: []Check{}})
	out, err := finishValidate(refused, "sha256:img", f.run)
	if err != nil {
		t.Fatal(err)
	}
	if res := validated(t, out); res.OK || !hasCode(res.Errors, "denied_path") || hasCode(res.Warnings, CheckWriteProbePending) {
		t.Fatalf("refused validate = %+v", res)
	}
	refusal := []byte(`{"errorCode":"symlink_in_path","error":"/srv/link"}`)
	if out, err := finishValidate(refusal, "sha256:img", f.run); err != nil || string(out) != string(refusal) {
		t.Fatalf("an agent refusal must pass through untouched: %s, %v", out, err)
	}
	for _, bad := range []string{"/", "srv", "/srv/a:b", "/srv/../etc"} {
		if _, err := finishValidate(phaseOne(t, ValidateResult{Resolved: bad, OK: true, Errors: []Check{}, Warnings: []Check{}}), "sha256:img", f.run); err == nil {
			t.Fatalf("resolved %q was accepted for a writable bind", bad)
		}
	}
	if len(f.started) != 0 {
		t.Fatalf("%d probe helpers started", len(f.started))
	}
}

func TestLocalPlanMeasuresThroughputInTheProbeHelper(t *testing.T) {
	f := &fakeHelpers{reply: func(*container.Config) []byte { return payload(t, ProbeResult{Errors: []Check{}, ThroughputBps: 42}) }}
	plan := payload(t, PlanResult{Items: []PlanItemResult{{ID: "x"}}, FreeBytes: 1 << 30, FsType: "ext4"})
	out, err := planThroughput(plan, "/srv/new", "sha256:img", f.run)
	if err != nil {
		t.Fatal(err)
	}
	body, err := decodeRunnerOutput(out)
	if err != nil {
		t.Fatal(err)
	}
	var res PlanResult
	if err := json.Unmarshal(body, &res); err != nil || res.ThroughputBps != 42 || len(res.Items) != 1 || res.FreeBytes != 1<<30 {
		t.Fatalf("plan = %+v, %v", res, err)
	}
	if len(f.started) != 1 || !slices.Equal(f.started[0].Binds, []string{"/:/host:ro", "/srv/new:/srv/new:rw"}) {
		t.Fatalf("throughput helper binds = %v", f.started)
	}
	var probe ProbeBody
	for _, e := range f.cfgs[0].Env {
		if v, ok := strings.CutPrefix(e, helperBodyEnv+"="); ok {
			if err := json.Unmarshal([]byte(v), &probe); err != nil {
				t.Fatal(err)
			}
		}
	}
	if probe.Path != "/srv/new" || !probe.Throughput {
		t.Fatalf("probe body = %+v", probe)
	}

	refused := []byte(`{"errorCode":"denied_path","error":"no"}`)
	if out, err := planThroughput(refused, "/srv/new", "sha256:img", f.run); err != nil || string(out) != string(refused) || len(f.started) != 1 {
		t.Fatalf("a refused plan must not reach the probe helper: %s, %v", out, err)
	}
}
