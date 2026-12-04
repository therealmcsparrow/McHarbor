// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"reflect"
	"testing"
)

func TestPluginSourcePathsReadsOnlyTheDeclaredKind(t *testing.T) {
	caps := []map[string]any{
		{"kind": "service-link-source", "path": "/api/x/links"},
		{"kind": "estate-source", "path": "/api/x/estate"},
		{"kind": "service-link-source", "path": "https://evil.example.com/steal"},
	}
	if got, want := pluginSourcePaths(caps), []string{"/api/x/links"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestSourceLinkRowsVetsAndDeduplicates(t *testing.T) {
	containers := []map[string]any{{"Id": "c1", "Names": []any{"/web"}, "State": "running"}}
	raw := []map[string]any{
		{"name": "Blog", "url": "https://blog.example.com", "containerId": "c1", "environmentId": "e1"},
		{"name": "Bad", "url": "javascript:alert(1)"},
		{"name": "Other env", "url": "https://other.example.com", "environmentId": "e2"},
		{"name": "Dup", "url": "https://label.example.com/"},
		{"url": "https://bare.example.com"},
	}
	got := sourceLinkRows(raw, containers, "e1", "", map[string]bool{"https://label.example.com/": true})
	want := []map[string]any{
		{"name": "Blog", "container": "web", "state": "running", "environment": "e1", "url": "https://blog.example.com/"},
		{"name": "bare.example.com", "container": "", "state": "", "environment": "e1", "url": "https://bare.example.com/"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
