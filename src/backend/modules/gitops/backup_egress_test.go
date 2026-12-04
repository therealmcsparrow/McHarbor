// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// TestBackupRefusesALoopbackRepository guards the SSRF check on stack Git backups: a repository
// URL that resolves to this host is refused for both the backup clone and the restore clone,
// and no request ever reaches it.
func TestBackupRefusesALoopbackRepository(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	defer srv.Close()
	svc, deps, planID := newBackupService(t, srv.URL+"/r.git", "mcharbor")

	run, err := svc.RunBackupPlan(context.Background(), planID, BackupTriggerManual, WritebackAuthor{})
	refused := (err != nil && strings.Contains(err.Error(), "egress")) ||
		(run != nil && strings.Contains(run.Error, "egress"))
	if !refused {
		t.Fatalf("backup: err = %v, run = %+v; want an egress refusal", err, run)
	}

	plan, err := svc.BackupPlanByID(context.Background(), planID)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if _, _, _, err := svc.cloneBackupRepo(context.Background(), deps, plan); err == nil || !strings.Contains(err.Error(), "egress") {
		t.Fatalf("restore clone: err = %v, want an egress refusal", err)
	}
	if n := hits.Load(); n != 0 {
		t.Fatalf("the loopback repository was reached %d times", n)
	}
}
