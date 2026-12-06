// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package containers

import (
	"net/http"
	"testing"
)

const bindCleanupCall = "create::bind-cleanup"

func removeDoc(id, name, labels string, sources ...string) string {
	mounts := ""
	for i, s := range sources {
		if i > 0 {
			mounts += ","
		}
		mounts += `{"Type":"bind","Source":"` + s + `","Destination":"/d` + string(rune('0'+i)) + `","RW":true}`
	}
	return `{"Id":"` + id + `","Name":"/` + name + `","State":{"Status":"exited"},` +
		`"Config":{"Image":"alpine","Labels":{` + labels + `}},"HostConfig":{},"Mounts":[` + mounts + `],"NetworkSettings":{"Networks":{}}}`
}

// TestRemoveKeepsBindsUnderTheDataRoot is README section 7: removing a workload never deletes its
// folder under the root, while a bind outside the root keeps the pre-existing cleanup.
func TestRemoveKeepsBindsUnderTheDataRoot(t *testing.T) {
	cases := []struct {
		name        string
		labels      string
		sources     []string
		wantCleanup bool
	}{
		{"under root", "", []string{"/srv/r/web/config", "/srv/r/web/data/"}, false},
		{"the root itself", "", []string{"/srv/r"}, false},
		{"outside root still cleaned", "", []string{"/srv/other/web"}, true},
		{"sibling prefix is outside", "", []string{"/srv/rx/web"}, true},
		{"traversal out of root is outside", "", []string{"/srv/r/../other/web"}, true},
		{"mixed keeps cleaning the outside bind", "", []string{"/srv/r/web/config", "/srv/other/web"}, true},
		{"labelled container keeps every bind", `"` + dataRootLabel + `":"/srv/r"`, []string{"/srv/other/web"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newSPFixture(t)
			f.h.svc.SetDataRoot(rooted())
			f.other.docs = map[string]string{
				"web": removeDoc("1212121212120000000000000000000000000000000000000000000000000001", "web", tc.labels, tc.sources...),
			}
			if code, body := f.do(t, "ops", http.MethodDelete, "/containers/web?env=envB", ""); code != http.StatusNoContent {
				t.Fatalf("remove: HTTP %d %s", code, body)
			}
			if got := f.other.called(bindCleanupCall); got != tc.wantCleanup {
				t.Fatalf("bind cleanup ran = %v, want %v (calls %v)", got, tc.wantCleanup, f.other.calls)
			}
		})
	}
}
