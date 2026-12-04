// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

const sbomDoc = `{"bomFormat":"CycloneDX","components":[]}`

func sbomServer(t *testing.T) *fakeServer {
	t.Helper()
	return groupServer(t, map[string]func(http.ResponseWriter, string){
		"POST /api/scans/sbom": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{"id": "s1", "format": "cyclonedx-json", "packageCount": 0})
		},
		"GET /api/scans/sbom/document": func(w http.ResponseWriter, _ string) {
			w.Header().Set("Content-Type", "application/vnd.cyclonedx+json")
			_, err := w.Write([]byte(sbomDoc))
			if err != nil {
				t.Error(err)
			}
		},
		"GET /api/scans/sbom/search": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{
				"hits": []any{map[string]any{
					"name": "log4j-core", "version": "2.14.1", "type": "maven", "imageRef": "app:1",
					"imageDigest": "sha256:abcdef0123456789",
					"containers":  []any{map[string]any{"environmentName": "prod", "containerName": "web"}},
				}},
				"unreachable": []any{"lab"},
			})
		},
	})
}

func TestImageSBOMGenerateThenDownload(t *testing.T) {
	f := sbomServer(t)
	code, stdout, stderr := run(t, f, goodKey, "image", "sbom", "nginx:1.27", "--format", "spdx", "--generate", "--yes")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if strings.TrimSpace(stdout) != sbomDoc {
		t.Fatalf("stdout = %q, want the raw document", stdout)
	}
	var body map[string]string
	if err := json.Unmarshal([]byte(f.bodies["POST /api/scans/sbom"]), &body); err != nil {
		t.Fatal(err)
	}
	if body["imageRef"] != "nginx:1.27" || body["format"] != "spdx-json" {
		t.Fatalf("generate body = %v", body)
	}
}

func TestImageSBOMRefusesAnUnknownFormatBeforeAnyRequest(t *testing.T) {
	f := sbomServer(t)
	if code, _, _ := run(t, f, goodKey, "image", "sbom", "nginx", "--format", "xml"); code != ExitUsage {
		t.Fatalf("exit %d, want usage", code)
	}
	if n := len(f.seen()); n != 0 {
		t.Fatalf("a refused command reached the server %d times", n)
	}
}

func TestSBOMSearchListsWhereAPackageRuns(t *testing.T) {
	f := sbomServer(t)
	code, stdout, stderr := run(t, f, goodKey, "sbom", "search", "log4j", "--below", "2.17.1")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, want := range []string{"log4j-core", "2.14.1", "prod/web"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("stdout missing %q:\n%s", want, stdout)
		}
	}
	if !strings.Contains(stderr, "lab") {
		t.Fatalf("unreachable environments must be reported on stderr, got %q", stderr)
	}
}
