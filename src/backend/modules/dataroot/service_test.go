// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

// TestPutRefusesAnUnsafeResolvedPathFromTheAgent: the agent's Resolved is stored and later
// joined into stack paths, so a compromised or buggy agent answering ok with a relative,
// dotted, control-laden, oversized or "/" path is refused instead of trusted.
func TestPutRefusesAnUnsafeResolvedPathFromTheAgent(t *testing.T) {
	for _, bad := range []string{"relative/data", "/srv/../etc", "/srv/a\x01b", "/" + strings.Repeat("a", 600), "/"} {
		f := newRouteFixture(t)
		f.link.validate = ValidateResult{Resolved: bad, OK: true, Errors: []Check{}, Warnings: []Check{}}
		rec := f.call(t, userGlob, http.MethodPut, envAgent, SettingsUpdate{DataRoot: "/srv/data"})
		wantStatus(t, rec, http.StatusBadGateway, "resolved "+bad[:min(len(bad), 20)])
		if got := codeOf(t, rec); got != string(ErrDataRootAgentFailed) {
			t.Fatalf("code = %q", got)
		}
		if got := storedRoot(t, f, envAgent); got != "" {
			t.Fatalf("an unsafe resolved path was stored: %q", got)
		}
		for _, op := range f.link.opCalls() {
			if op == OpConfig {
				t.Fatal("an unsafe resolved path was pushed to the agent")
			}
		}
	}
}

// badConfigLink answers config with a fixed Resolved, as a compromised or buggy agent might.
type badConfigLink struct {
	*fakeLink
	resolved string
}

func (b *badConfigLink) DataRoot(ctx context.Context, op string, body []byte, timeout time.Duration, onProgress func([]byte)) ([]byte, error) {
	if op != OpConfig {
		return b.fakeLink.DataRoot(ctx, op, body, timeout, onProgress)
	}
	return json.Marshal(ConfigResult{Active: true, Resolved: b.resolved})
}

// TestApplyRefusesAnUnsafeResolvedPathFromConfig: config's Resolved becomes the applied root
// stack paths are joined under, so it is held to Set's check and recorded as a failed apply.
func TestApplyRefusesAnUnsafeResolvedPathFromConfig(t *testing.T) {
	for _, bad := range []string{"relative/data", "/srv/../etc", "/srv/a\x01b", "/" + strings.Repeat("a", 600), "/"} {
		f := newRouteFixture(t)
		f.svc.agents = func(string) agentLink { return &badConfigLink{fakeLink: f.link, resolved: bad} }
		rec := f.call(t, userGlob, http.MethodPut, envAgent, SettingsUpdate{DataRoot: "/srv/data"})
		wantStatus(t, rec, http.StatusOK, "PUT")
		row, err := f.svc.store.Get(context.Background(), envAgent)
		if err != nil {
			t.Fatal(err)
		}
		if row.AppliedRoot != "" || row.LastErrorCode != string(ErrDataRootApplyFailed) {
			t.Fatalf("config resolved %q: applied = %q, code = %q", bad[:min(len(bad), 20)], row.AppliedRoot, row.LastErrorCode)
		}
	}
}

// TestCommittedRootKeepsItsLastCheckForReports: the reporting plugin reads the filesystem and free
// space from the stored reading, so saving a root records one and a what-if validation does not.
func TestCommittedRootKeepsItsLastCheckForReports(t *testing.T) {
	f := newRouteFixture(t)
	f.link.validate = ValidateResult{Resolved: "/srv/data", OK: true, Errors: []Check{}, Warnings: []Check{}, FsType: "ext4", FreeBytes: 42 << 30}
	wantStatus(t, f.call(t, userGlob, http.MethodPut, envAgent, SettingsUpdate{DataRoot: "/srv/data"}), http.StatusOK, "PUT")
	got, err := f.svc.Settings(context.Background(), envAgent)
	if err != nil {
		t.Fatal(err)
	}
	if got.CheckFsType != "ext4" || got.CheckFreeBytes != 42<<30 || got.CheckedAt == "" {
		t.Fatalf("settings after PUT = %+v", got)
	}

	f.link.validate = ValidateResult{Resolved: "/mnt/other", OK: true, Errors: []Check{}, Warnings: []Check{}, FsType: "xfs", FreeBytes: 1}
	wantStatus(t, f.call(t, userGlob, http.MethodPost, envAgent+"/validate", Candidate{DataRoot: "/mnt/other"}), http.StatusOK, "validate")
	got, err = f.svc.Settings(context.Background(), envAgent)
	if err != nil {
		t.Fatal(err)
	}
	if got.CheckFsType != "ext4" {
		t.Fatalf("a what-if validation overwrote the committed reading: %+v", got)
	}

	f.link.validate = ValidateResult{Resolved: "/srv/data", OK: true, Errors: []Check{}, Warnings: []Check{}, FsType: "ext4", FreeBytes: 7 << 30}
	wantStatus(t, f.call(t, userGlob, http.MethodPost, envAgent+"/validate", Candidate{DataRoot: "/srv/data"}), http.StatusOK, "revalidate")
	got, err = f.svc.Settings(context.Background(), envAgent)
	if err != nil || got.CheckFreeBytes != 7<<30 {
		t.Fatalf("revalidating the committed root did not refresh the reading: %+v", got)
	}
}
