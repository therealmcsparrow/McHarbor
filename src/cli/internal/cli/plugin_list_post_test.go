// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// lokiQuerySpec mirrors the `loki query` declaration of the logging-loki plugin: a list whose route
// is a POST, with its filters in the JSON body and a default range.
func lokiQuerySpec() pluginSpec {
	return pluginSpec{
		Build: "202612200000",
		Roots: []pluginRoot{{Slug: "logging-loki", Name: "loki", Short: "Log store"}},
		Commands: []pluginCLICommand{{
			Slug: "logging-loki", Path: []string{"query"}, Kind: "list",
			Method: http.MethodPost, Route: "/api/loki/query", Needs: "loki.query", Risk: "safe",
			Body: "flags", EnvScoped: true,
			Flags: []pluginFlag{
				{Name: "since", Type: "string", Target: "body", Field: "since", Default: "1h"},
				{Name: "container", Type: "string", Target: "body", Field: "labels.container"},
				{Name: "text", Type: "string", Target: "body", Field: "text"},
				{Name: "limit", Type: "int", Target: "body", Field: "limit"},
			},
			Columns: []pluginColumn{{Header: "TIME", Path: "ts"}, {Header: "CONTAINER", Path: "labels.container"}, {Header: "LINE", Path: "line"}},
		}},
	}
}

// TestPluginPostListSendsItsFiltersAndRendersTheLines: the filters reach the route as a JSON body,
// the unset limit is left out so the plugin's own default applies, the default range is sent, and
// the `lines` array of the answer is what is printed.
func TestPluginPostListSendsItsFiltersAndRendersTheLines(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"POST /api/loki/query": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{
				"lines": []any{map[string]any{"ts": "2026-12-20T10:00:00Z", "line": "disk full", "labels": map[string]any{"container": "web"}}},
			})
		},
	})
	code, out, stderr := runWithSpec(t, f, lokiQuerySpec(), "loki", "query", "--env", "e1", "--container", "web", "--text", "disk")
	if code != ExitOK {
		t.Fatalf("exit %d, %q %q", code, out, stderr)
	}
	if !strings.Contains(out, "disk full") || !strings.Contains(out, "web") {
		t.Fatalf("the lines must render: %q", out)
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(f.bodies["POST /api/loki/query"]), &body); err != nil {
		t.Fatal(err)
	}
	labels, _ := body["labels"].(map[string]any)
	if body["since"] != "1h" || body["text"] != "disk" || labels["container"] != "web" {
		t.Fatalf("body = %v", body)
	}
	if _, set := body["limit"]; set {
		t.Fatalf("an unset --limit must not be sent: %v", body)
	}
	if env := f.seen()[len(f.seen())-1].URL.Query().Get("env"); env != "e1" {
		t.Fatalf("env = %q", env)
	}
}
