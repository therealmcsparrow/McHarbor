// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"net/http"
	"strings"
	"testing"
)

func TestAgentRotateTokenReachesItsRouteAndShowsARefusal(t *testing.T) {
	called := 0
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"POST /api/agents/env_1/rotate-token": func(w http.ResponseWriter, _ string) { called++; ok(w, nil) },
		"POST /api/agents/env_2/rotate-token": func(w http.ResponseWriter, _ string) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusConflict)
			if _, err := w.Write([]byte(`{"success":false,"code":"err.agent.rotate_unsupported","error":"This agent cannot rotate its token; update the agent first"}`)); err != nil {
				t.Error(err)
			}
		},
	})
	if code, _, stderr := run(t, f, goodKey, "agent", "rotate-token", "env_1", "--yes"); code != ExitOK || called != 1 {
		t.Fatalf("exit %d, called %d: %s", code, called, stderr)
	}
	if code, _, stderr := run(t, f, goodKey, "agent", "rotate-token", "env_2", "--yes"); code == ExitOK || !strings.Contains(stderr, "update the agent first") {
		t.Fatalf("a refusal: exit %d, %s", code, stderr)
	}
}
