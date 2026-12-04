// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"net/http"
	"strings"
	"testing"
)

func TestCapacityMountsListsEveryMount(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"GET /api/metrics/host/fs": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{
				"environmentId": "e1", "state": "ok", "path": "/", "totalBytes": 100, "usedBytes": 10, "percent": 10,
				"mounts": []map[string]any{
					{"path": "/", "fstype": "ext4", "total": 100, "used": 10, "percent": 10},
					{"path": "/var/lib/docker", "fstype": "xfs", "total": 2000, "used": 1900, "percent": 95, "inodesTotal": 640, "inodesUsed": 12},
				},
			})
		},
	})
	code, stdout, stderr := run(t, f, goodKey, "capacity", "mounts", "--env", "e1")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, want := range []string{"/var/lib/docker", "xfs", "95", "640", "ext4"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("output lacks %q:\n%s", want, stdout)
		}
	}
	if q := f.seen()[len(f.seen())-1].URL.Query().Get("env"); q != "e1" {
		t.Fatalf("env query = %q", q)
	}
}
