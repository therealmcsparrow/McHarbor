// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"net/http"
	"strings"
	"testing"
)

func mcpServer(t *testing.T) *fakeServer {
	t.Helper()
	return groupServer(t, map[string]func(http.ResponseWriter, string){
		"GET /api/ai-assistant/mcp/settings": func(w http.ResponseWriter, _ string) { ok(w, map[string]any{"enabled": true}) },
	})
}

func TestMCPConfigNeverPrintsTheKey(t *testing.T) {
	f := mcpServer(t)
	code, stdout, stderr := run(t, f, goodKey, "mcp", "config")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if !strings.Contains(stdout, "/api/mcp") || !strings.Contains(stdout, "<api-key>") || strings.Contains(stdout, goodKey) {
		t.Fatalf("config must show the endpoint and a placeholder, never the key:\n%s", stdout)
	}
	if n := len(f.seen()); n != 0 {
		t.Fatalf("config must not call the server, saw %d requests", n)
	}
}

func TestMCPStatusWorksWithAKey(t *testing.T) {
	f := mcpServer(t)
	code, stdout, stderr := run(t, f, goodKey, "mcp", "status")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if !strings.Contains(stdout, "yes") {
		t.Fatalf("output:\n%s", stdout)
	}
}

// The consent steps are refused to every API key by the server, and the CLI holds
// only keys, so each one must say where to go instead and never send the request.
func TestMCPSessionOnlySubcommandsRefuseWithoutCallingTheServer(t *testing.T) {
	for _, args := range [][]string{
		{"mcp", "on", "--yes"},
		{"mcp", "off"},
		{"mcp", "actions"},
		{"mcp", "approve", "a1", "--yes"},
		{"mcp", "deny", "a1"},
	} {
		f := mcpServer(t)
		code, stdout, stderr := run(t, f, goodKey, args...)
		if code != ExitForbidden {
			t.Fatalf("%v: want exit %d, got %d (%s%s)", args, ExitForbidden, code, stdout, stderr)
		}
		if !strings.Contains(stderr, "Settings, AI, MCP server") || !strings.Contains(stderr, mcpSessionRequired) {
			t.Fatalf("%v: the refusal must point to the web interface and carry the server code:\n%s", args, stderr)
		}
		if n := len(f.seen()); n != 0 {
			t.Fatalf("%v: must not reach the server, saw %d requests", args, n)
		}
	}
}

func TestMCPSessionOnlySubcommandsStayOutOfHelp(t *testing.T) {
	f := mcpServer(t)
	_, stdout, _ := run(t, f, goodKey, "mcp", "--help")
	for _, use := range []string{"approve", "deny", "actions"} {
		if strings.Contains(stdout, "  "+use+" ") {
			t.Fatalf("help must not offer %q, which cannot work from the CLI:\n%s", use, stdout)
		}
	}
	if !strings.Contains(stdout, "status") || !strings.Contains(stdout, "config") {
		t.Fatalf("help lost the working subcommands:\n%s", stdout)
	}
}
