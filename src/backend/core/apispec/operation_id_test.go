// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package apispec

import "testing"

// Closures share a generated name, so three POST routes of one module built
// from the same wrapper used to get one operationId and broke the generated
// clients. Their IDs now come from the path.
func TestClosureHandlersGetPathBasedOperationIDs(t *testing.T) {
	seen := map[string]string{}
	for _, path := range []string{"/api/stacks/{name}/restart", "/api/stacks/{name}/up", "/api/stacks/{name}/update"} {
		op := Operation{Method: "POST", Path: path, Module: "stacks",
			Handler: "github.com/therealmcsparrow/mcharbor/modules/stacks.(*Handler).deployAsync.func1.1"}
		id := operationID(op)
		if other, dup := seen[id]; dup {
			t.Fatalf("%s and %s share operationId %q", other, path, id)
		}
		seen[id] = path
	}
	if got := operationID(Operation{Method: "POST", Path: "/api/stacks/{name}/restart", Module: "stacks",
		Handler: "x/modules/stacks.(*Handler).deployAsync.func1"}); got != "stacksRestart" {
		t.Fatalf("closure id = %q, want stacksRestart", got)
	}
	if got := operationID(Operation{Method: "GET", Path: "/api/stacks", Module: "stacks",
		Handler: "x/modules/stacks.(*Handler).HandleList"}); got != "stacksList" {
		t.Fatalf("named handler id = %q, want stacksList (unchanged)", got)
	}
}
