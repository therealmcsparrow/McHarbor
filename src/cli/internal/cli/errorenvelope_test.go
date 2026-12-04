// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

var envelopeContractDir = filepath.Join("..", "..", "..", "contracts", "errorenvelope")

type envelopeCaseRow struct {
	Name      string `yaml:"name"`
	Status    int    `yaml:"status"`
	Body      string `yaml:"body"`
	Error     string `yaml:"error"`
	Code      string `yaml:"code"`
	Detail    string `yaml:"detail"`
	RequestID string `yaml:"request_id"`
}

func readEnvelopeCases(t *testing.T) []envelopeCaseRow {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(envelopeContractDir, "cases.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Cases []envelopeCaseRow `yaml:"cases"`
	}
	if err := yaml.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Cases) < 6 {
		t.Fatalf("expected every sample of the contract, got %d", len(f.Cases))
	}
	return f.Cases
}

func TestEnvelopeAcceptedVersionsAgreeWithContract(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(envelopeContractDir, "envelope.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Accepts []int `yaml:"accepts"`
	}
	if err := yaml.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	if len(spec.Accepts) != len(acceptedEnvelopeVersions) || spec.Accepts[0] != acceptedEnvelopeVersions[0] {
		t.Fatalf("contract accepts %v, the CLI states %v", spec.Accepts, acceptedEnvelopeVersions)
	}
}

// The CLI reads error, code and the X-Request-Id header from every sample, survives an
// absent detail or requestId, and prints the detail and request id after the message.
func TestAPIErrorReadsEverySharedEnvelope(t *testing.T) {
	for _, c := range readEnvelopeCases(t) {
		t.Run(c.Name, func(t *testing.T) {
			resp := &http.Response{StatusCode: c.Status, Header: http.Header{}}
			if c.RequestID != "" {
				resp.Header.Set("X-Request-Id", c.RequestID)
			}
			e := apiError("volumesRemove", resp, []byte(c.Body))
			if e.Message != c.Error || e.ServerCode != c.Code || e.RequestID != c.RequestID || e.Status != c.Status || e.Detail != c.Detail {
				t.Fatalf("got message=%q code=%q requestId=%q status=%d detail=%q", e.Message, e.ServerCode, e.RequestID, e.Status, e.Detail)
			}
			var buf bytes.Buffer
			writeHumanError(&buf, e)
			lines := strings.Split(strings.TrimRight(buf.String(), "\n"), "\n")
			if !strings.HasPrefix(lines[0], "Error: ") || strings.Contains(lines[0], "detail") && c.Detail != "" && strings.Contains(lines[0], c.Detail) {
				t.Fatalf("first line must be the message alone: %q", lines[0])
			}
			wantLines := 1
			if c.Detail != "" {
				wantLines++
				if !strings.Contains(buf.String(), "  detail: "+c.Detail+"\n") {
					t.Fatalf("human output lacks the detail:\n%s", buf.String())
				}
			}
			if c.RequestID != "" {
				wantLines++
				if !strings.Contains(buf.String(), "  request id: "+c.RequestID+"\n") {
					t.Fatalf("human output lacks the request id:\n%s", buf.String())
				}
			}
			if len(lines) != wantLines {
				t.Fatalf("human output has %d lines, want %d:\n%s", len(lines), wantLines, buf.String())
			}
			js, err := json.Marshal(e)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Contains(string(js), c.Detail); c.Detail != "" && !got {
				t.Fatalf("JSON output lacks detail %q: %s", c.Detail, js)
			}
			if strings.Contains(e.Error(), "detail") {
				t.Fatalf("Error() stays one line: %q", e.Error())
			}
		})
	}
}
