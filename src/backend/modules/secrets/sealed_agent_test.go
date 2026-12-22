// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	coreagent "github.com/therealmcsparrow/mcharbor/core/agent"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/contracts/sealedsecrets"
	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
)

// fakeSealedAgent is a native agent answering from a scripted status; calls records every request
// in order so a test can see what reached the host.
type fakeSealedAgent struct {
	status   coreagent.SealedStoragePayload
	setup    coreagent.SealedStoragePayload
	err      error
	calls    []string
	onSetup  func()
	lastRoot string
	lastSize int64
}

func (a *fakeSealedAgent) SealedStorageSetup(_ context.Context, root string, size int64) (*coreagent.SealedStoragePayload, error) {
	a.calls = append(a.calls, "setup")
	a.lastRoot, a.lastSize = root, size
	if a.onSetup != nil {
		a.onSetup()
	}
	if a.err != nil {
		return nil, a.err
	}
	out := a.setup
	return &out, nil
}

func (a *fakeSealedAgent) SealedStorageStatus(_ context.Context, root string) (*coreagent.SealedStoragePayload, error) {
	a.calls = append(a.calls, "status")
	if a.err != nil {
		return nil, a.err
	}
	out := a.status
	out.Root = root
	return &out, nil
}

func allChecks() coreagent.SealedStoragePayload {
	return coreagent.SealedStoragePayload{TPM2Present: true, LUKSOpen: true, TPMKeyslot: true, Mounted: true, BeforeDocker: true, Marker: true}
}

// withAgent gives the fixture a native agent; nil leaves the environment without one.
func (f *sealedFix) withAgent(a *fakeSealedAgent) {
	f.h.agent = func(context.Context, string) sealedAgent {
		if a == nil {
			return nil
		}
		return a
	}
}

// withMarker answers the helper-container marker check: nil (seen), missing, or another error.
func (f *sealedFix) withMarker(err error) {
	f.h.checkRoot = func(context.Context, string, string) error { return err }
}

func storageStateOf(t *testing.T, raw json.RawMessage) SealedStorageState {
	t.Helper()
	var st SealedStorageState
	if err := json.Unmarshal(raw, &st); err != nil {
		t.Fatalf("decoding state: %v (%s)", err, raw)
	}
	return st
}

func TestVerifyStoresState(t *testing.T) {
	missing := fmt.Errorf("probe: %w", docker.ErrSealedRootMissing)
	broken := allChecks()
	broken.TPMKeyslot = false
	cases := []struct {
		name   string
		agent  *fakeSealedAgent
		marker error
		want   string
		by     string
	}{
		{"agent sees every check", &fakeSealedAgent{status: allChecks()}, nil, verificationVerified, verifiedByAgent},
		{"agent sees no tpm keyslot", &fakeSealedAgent{status: broken}, nil, verificationFailed, verifiedByAgent},
		{"no native agent, marker seen", nil, nil, verificationManual, verifiedByMarker},
		{"no native agent, marker missing", nil, missing, verificationFailed, verifiedByMarker},
		{"agent unsupported falls back to the marker", &fakeSealedAgent{status: coreagent.SealedStoragePayload{ErrorCode: coreagent.SealedStorageErrUnsupported}}, nil, verificationManual, verifiedByMarker},
		{"agent unreachable falls back to the marker", &fakeSealedAgent{err: errors.New("transport closed")}, nil, verificationManual, verifiedByMarker},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newSealedFix(t)
			f.withAgent(tc.agent)
			f.withMarker(tc.marker)
			if err := f.h.store.SetAtRest(context.Background(), "env1", sealedsecrets.AtRest{Mode: docker.AtRestTPM, Root: "/var/lib/mcharbor-sealed"}, "u1"); err != nil {
				t.Fatal(err)
			}
			rec, out := f.do(t, http.MethodPost, "/sealed-storage/env1/verify", "", false)
			if rec.Code != http.StatusOK {
				t.Fatalf("verify: %d %s", rec.Code, rec.Body)
			}
			st := storageStateOf(t, out.Data)
			if st.Verification == nil || st.Verification.State != tc.want || st.Verification.By != tc.by || st.Verification.Root != "/var/lib/mcharbor-sealed" {
				t.Fatalf("verification %+v, want %s by %s", st.Verification, tc.want, tc.by)
			}
			rec2, err := f.h.store.StorageRecord(context.Background(), "env1")
			if err != nil {
				t.Fatal(err)
			}
			if rec2.Verification.State != tc.want || rec2.Verification.At == "" {
				t.Fatalf("stored verification %+v, want %s", rec2.Verification, tc.want)
			}
			if tc.by == verifiedByAgent && rec2.Verification.Checks == nil {
				t.Fatal("the agent's checks were not stored")
			}
		})
	}
}

func TestVerifyInconclusiveMarkerStoresNothing(t *testing.T) {
	f := newSealedFix(t)
	f.withAgent(nil)
	f.withMarker(errors.New("daemon unreachable"))
	rec, out := f.do(t, http.MethodPost, "/sealed-storage/env1/verify", "", false)
	if rec.Code != http.StatusBadGateway || out.Code != string(ErrSealedVerifyFailed) {
		t.Fatalf("inconclusive verify: %d %s", rec.Code, rec.Body)
	}
	got, err := f.h.store.StorageRecord(context.Background(), "env1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Verification.State != "" {
		t.Fatalf("an inconclusive check stored %+v", got.Verification)
	}
}

func TestVerifyFailureDoesNotBlockDeploy(t *testing.T) {
	f := newSealedFix(t)
	ctx := context.Background()
	root := "/var/lib/mcharbor-sealed"
	if err := f.h.store.SetAtRest(ctx, "env1", sealedsecrets.AtRest{Mode: docker.AtRestTPM, Root: root}, "u1"); err != nil {
		t.Fatal(err)
	}
	if err := f.h.store.SetVerified(ctx, "env1", sealedStateOK, time.Now()); err != nil {
		t.Fatal(err)
	}
	broken := allChecks()
	broken.BeforeDocker = false
	f.withAgent(&fakeSealedAgent{status: broken})
	if rec, _ := f.do(t, http.MethodPost, "/sealed-storage/env1/verify", "", false); rec.Code != http.StatusOK {
		t.Fatalf("verify: %d %s", rec.Code, rec.Body)
	}
	got, err := f.h.store.StorageRecord(ctx, "env1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Verification.State != verificationFailed {
		t.Fatalf("verification %+v, want failed", got.Verification)
	}
	// The deploy funnel reads only the port's AtRest and its own marker check: a failed
	// verification must leave both the mode and the monitor's outage signal as they were.
	port := &sealedPort{store: f.h.store}
	at, err := port.AtRest(ctx, "env1")
	if err != nil || at.Mode != docker.AtRestTPM || at.Root != root {
		t.Fatalf("AtRest after a failed verification: %+v %v", at, err)
	}
	if got.VerifiedState != sealedStateOK {
		t.Fatalf("a failed verification changed the outage signal to %q", got.VerifiedState)
	}
	envs, err := f.h.store.TPMEnvironments(ctx)
	if err != nil || len(envs) != 1 || envs[0].VerifiedState != sealedStateOK {
		t.Fatalf("monitor view after a failed verification: %+v %v", envs, err)
	}
}

func TestSetupNeedsSudo(t *testing.T) {
	f := newSealedFix(t)
	a := &fakeSealedAgent{setup: coreagent.SealedStoragePayload{OK: true}, status: allChecks()}
	f.withAgent(a)
	f.h.sudo = func(*http.Request) error { return auth.ErrSudoRequired }
	rec, out := f.do(t, http.MethodPost, "/sealed-storage/env1/setup", `{}`, false)
	if rec.Code != http.StatusForbidden || out.Code != string(i18n.ErrSudoRequired) {
		t.Fatalf("setup without sudo: %d %s", rec.Code, rec.Body)
	}
	if len(a.calls) != 0 || f.auditCount(t, auditSealedStorageSetup) != 0 {
		t.Fatalf("setup without sudo reached the agent (%v) or wrote a setup row", a.calls)
	}
	if f.auditCount(t, auditSealedStorageDenied) != 1 {
		t.Fatal("the refusal was not audited")
	}
	f.h.sudo = func(*http.Request) error { return nil }
	rec, out = f.do(t, http.MethodPost, "/sealed-storage/env1/setup", `{}`, true)
	if rec.Code != http.StatusForbidden || out.Code != string(i18n.ErrSudoRequired) || len(a.calls) != 0 {
		t.Fatalf("setup by an API key: %d %s calls=%v", rec.Code, rec.Body, a.calls)
	}
}

func TestSetupAuditsBeforeTheAgentAndVerifies(t *testing.T) {
	f := newSealedFix(t)
	a := &fakeSealedAgent{setup: coreagent.SealedStoragePayload{OK: true}, status: allChecks()}
	a.onSetup = func() {
		if f.auditCount(t, auditSealedStorageSetup) != 1 {
			t.Error("the agent ran before the setup audit row was written")
		}
	}
	f.withAgent(a)
	rec, out := f.do(t, http.MethodPost, "/sealed-storage/env1/setup", `{}`, false)
	if rec.Code != http.StatusOK {
		t.Fatalf("setup: %d %s", rec.Code, rec.Body)
	}
	if a.lastRoot != sealedDefaultRoot || a.lastSize != sealedDefaultSize {
		t.Fatalf("setup sent %s %d, want the defaults", a.lastRoot, a.lastSize)
	}
	st := storageStateOf(t, out.Data)
	if st.Verification == nil || st.Verification.State != verificationVerified {
		t.Fatalf("setup did not verify: %+v", st.Verification)
	}
	if st.Mode != docker.AtRestPlain {
		t.Fatalf("setup changed the mode to %q; the opt-in stays a separate step", st.Mode)
	}
}

func TestSetupFailsClosedWhenTheAuditRowFails(t *testing.T) {
	f := newSealedFix(t)
	a := &fakeSealedAgent{setup: coreagent.SealedStoragePayload{OK: true}}
	f.withAgent(a)
	f.failAuditInserts(t, auditSealedStorageSetup)
	rec, _ := f.do(t, http.MethodPost, "/sealed-storage/env1/setup", `{}`, false)
	if rec.Code != http.StatusInternalServerError || len(a.calls) != 0 {
		t.Fatalf("setup with a failing audit: %d calls=%v", rec.Code, a.calls)
	}
}

func TestSetupRefusesABadRootOrSizeOrNoAgent(t *testing.T) {
	f := newSealedFix(t)
	a := &fakeSealedAgent{setup: coreagent.SealedStoragePayload{OK: true}}
	f.withAgent(a)
	for _, body := range []string{
		`{"root":"/etc/mcharbor"}`, `{"root":"/var/lib/../etc"}`, `{"root":"/var/lib/a b"}`, `{"root":"/var/lib/-x"}`,
		`{"root":"/var/lib/docker"}`, `{"root":"/var/lib/containerd"}`, `{"root":"/var/lib/mcharbor"}`, `{"root":"/var/lib/mcharbor-sealed/a/b"}`,
		`{"root":"/var/lib/mcharbor-sealed/.."}`, `{"root":"/var/lib/mcharbor-sealed/.x"}`, `{"root":"/var/lib/mcharbor-sealed-x"}`,
		`{"sizeBytes":1024}`, `{"sizeBytes":999999999999999}`,
	} {
		rec, out := f.do(t, http.MethodPost, "/sealed-storage/env1/setup", body, false)
		if rec.Code != http.StatusBadRequest || out.Code != string(ErrSealedSetupInvalid) {
			t.Fatalf("setup %s: %d %s", body, rec.Code, rec.Body)
		}
	}
	if len(a.calls) != 0 {
		t.Fatalf("a refused setup reached the agent: %v", a.calls)
	}
	f.withAgent(nil)
	rec, out := f.do(t, http.MethodPost, "/sealed-storage/env1/setup", `{}`, false)
	if rec.Code != http.StatusConflict || out.Code != string(ErrSealedSetupNeedsAgent) {
		t.Fatalf("setup without a native agent: %d %s", rec.Code, rec.Body)
	}
}

func TestSetupReportsTheAgentFailure(t *testing.T) {
	f := newSealedFix(t)
	f.withAgent(&fakeSealedAgent{setup: coreagent.SealedStoragePayload{Error: "setup-tpm.sh: no TPM2 device found"}})
	rec, out := f.do(t, http.MethodPost, "/sealed-storage/env1/setup", `{}`, false)
	if rec.Code != http.StatusConflict || out.Code != string(ErrSealedSetupFailed) {
		t.Fatalf("failed setup: %d %s", rec.Code, rec.Body)
	}
}

func TestTPMSupportAsksTheNativeAgent(t *testing.T) {
	f := newSealedFix(t)
	noTPM := allChecks()
	noTPM.TPM2Present = false
	f.withAgent(&fakeSealedAgent{status: noTPM})
	if ok, reason := f.h.tpmSupport(context.Background(), "env1", ""); ok || reason != tpmReasonNoTPM2 {
		t.Fatalf("agent without a TPM: %v %q", ok, reason)
	}
	f.withAgent(&fakeSealedAgent{status: allChecks()})
	if ok, _ := f.h.tpmSupport(context.Background(), "env1", ""); !ok {
		t.Fatal("agent with a TPM read as unsupported")
	}
	// An agent that cannot answer falls back to today's daemon rule, never to "supported" by default.
	f.withAgent(&fakeSealedAgent{err: errors.New("offline")})
	f.docker.info.OperatingSystem = "Docker Desktop"
	if ok, reason := f.h.tpmSupport(context.Background(), "env1", ""); ok || reason != tpmReasonDockerDesktop {
		t.Fatalf("fallback: %v %q", ok, reason)
	}
}

func TestValidSetupRootMatchesTheAgentRule(t *testing.T) {
	cases := map[string]bool{
		"/var/lib/mcharbor-sealed":           true,
		"/var/lib/mcharbor-sealed/prod":      false,
		"/var/lib/docker":                    false,
		"/var/lib/mcharbor":                  false,
		"/var/lib/mcharbor-sealed/":          false,
		"/var/lib/mcharbor-sealed/a/b":       false,
		"/var/lib/mcharbor-sealed/../docker": false,
		"/var/lib/mcharbor-sealed/-rf":       false,
		"/var/lib/mcharbor-sealed/.hidden":   false,
		"/var/lib/mcharbor-sealed2":          false,
	}
	for root, want := range cases {
		if got := validSetupRoot(root); got != want {
			t.Errorf("validSetupRoot(%q) = %v, want %v", root, got, want)
		}
	}
}

func TestSetupSingleFlightPerEnvironment(t *testing.T) {
	f := newSealedFix(t)
	a := &fakeSealedAgent{setup: coreagent.SealedStoragePayload{OK: true}, status: allChecks()}
	var second, other int
	a.onSetup = func() {
		if len(a.calls) > 1 {
			return
		}
		rec, out := f.do(t, http.MethodPost, "/sealed-storage/env1/setup", "", false)
		if rec.Code != http.StatusConflict || out.Code != string(ErrSealedSetupBusy) {
			t.Errorf("second setup while the first runs: %d %s", rec.Code, rec.Body)
		}
		second = rec.Code
		rec, _ = f.do(t, http.MethodPost, "/sealed-storage/env2/setup", "", false)
		other = rec.Code
	}
	f.withAgent(a)
	if rec, _ := f.do(t, http.MethodPost, "/sealed-storage/env1/setup", "", false); rec.Code != http.StatusOK {
		t.Fatalf("first setup: %d %s", rec.Code, rec.Body)
	}
	if second != http.StatusConflict || other != http.StatusOK {
		t.Fatalf("second=%d (want 409), other environment=%d (want 200)", second, other)
	}
	if rec, _ := f.do(t, http.MethodPost, "/sealed-storage/env1/setup", "", false); rec.Code != http.StatusOK {
		t.Fatalf("setup after the first finished: %d %s", rec.Code, rec.Body)
	}
}

func TestSetupAgentBusyIsAConflict(t *testing.T) {
	f := newSealedFix(t)
	f.withAgent(&fakeSealedAgent{setup: coreagent.SealedStoragePayload{ErrorCode: coreagent.SealedStorageErrBusy}})
	rec, out := f.do(t, http.MethodPost, "/sealed-storage/env1/setup", "", false)
	if rec.Code != http.StatusConflict || out.Code != string(ErrSealedSetupBusy) {
		t.Fatalf("agent busy: %d %s", rec.Code, rec.Body)
	}
}

// ctxAgent fails like a real transport does when its context ends before the agent answers.
type ctxAgent struct{ fakeSealedAgent }

func (a *ctxAgent) SealedStorageSetup(ctx context.Context, root string, size int64) (*coreagent.SealedStoragePayload, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return a.fakeSealedAgent.SealedStorageSetup(ctx, root, size)
}

func (a *ctxAgent) SealedStorageStatus(ctx context.Context, root string) (*coreagent.SealedStoragePayload, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return a.fakeSealedAgent.SealedStorageStatus(ctx, root)
}

func TestSetupOutcomeRecordedWhenTheClientGoesAway(t *testing.T) {
	f := newSealedFix(t)
	a := &ctxAgent{fakeSealedAgent{setup: coreagent.SealedStoragePayload{OK: true}, status: allChecks()}}
	f.h.agent = func(context.Context, string) sealedAgent { return a }
	req := httptest.NewRequest(http.MethodPost, "/sealed-storage/env1/setup", nil)
	ctx, cancel := context.WithCancel(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: "u1", Username: "alice"}))
	// The audit row and the agent lookup run before the client leaves; the browser drops while the
	// agent works, which is when the request context is cancelled.
	a.onSetup = cancel
	defer cancel()
	f.mux.ServeHTTP(httptest.NewRecorder(), req.WithContext(ctx))
	if len(a.calls) < 2 || a.calls[0] != "setup" || a.calls[1] != "status" {
		t.Fatalf("agent calls %v, want setup then the verification status", a.calls)
	}
	if n := f.auditCount(t, auditSealedStorageSetupFailed); n != 0 {
		t.Fatalf("a dropped client recorded %d setup failures", n)
	}
	got, err := f.h.store.StorageRecord(context.Background(), "env1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Verification.State != verificationVerified {
		t.Fatalf("verification after a dropped client: %+v", got.Verification)
	}
}
