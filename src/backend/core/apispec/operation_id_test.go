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

// Two closures on one path with different verbs share the path-based name; the document must still
// give each its own operationId (the second gets its verb), or the generated clients reject it.
func TestClosureHandlersOnOnePathWithTwoVerbsGetDistinctOperationIDs(t *testing.T) {
	reg := NewRegistry()
	const closure = "x/modules/stacks.(*Handler).deployAsync.func1"
	reg.Add(Operation{Method: "GET", Path: "/api/stacks/{name}/restart", Module: "stacks", Handler: closure})
	reg.Add(Operation{Method: "POST", Path: "/api/stacks/{name}/restart", Module: "stacks", Handler: closure})
	paths, _ := Document(reg, "test")["paths"].(map[string]any)
	item, _ := paths["/api/stacks/{name}/restart"].(map[string]any)
	ids := map[string]bool{}
	for _, verb := range []string{"get", "post"} {
		obj, _ := item[verb].(map[string]any)
		id, _ := obj["operationId"].(string)
		if id == "" || ids[id] {
			t.Fatalf("%s operationId %q is empty or repeats one already given (%v)", verb, id, ids)
		}
		ids[id] = true
	}
	if !ids["stacksRestart"] {
		t.Fatalf("operationIds %v, want one of them stacksRestart", ids)
	}
}

// A closure on a path with no literal segment beyond the module (or no path at all) has no
// path-based name; it falls back to the verb so the id is never just the module or empty.
func TestClosureHandlerOnAnEmptyPathFallsBackToTheVerb(t *testing.T) {
	for _, c := range []struct{ method, path, module, want string }{
		{"POST", "/api/stacks", "stacks", "stacksPost"},
		{"GET", "/api/stacks/{name}", "stacks", "stacksGet"},
		{"DELETE", "", "stacks", "stacksDelete"},
		{"PUT", "", "", "put"},
	} {
		got := operationID(Operation{Method: c.method, Path: c.path, Module: c.module, Handler: "x/modules/stacks.glob..func3"})
		if got != c.want {
			t.Fatalf("%s %q in %q: operationId %q, want %q", c.method, c.path, c.module, got, c.want)
		}
	}
}
