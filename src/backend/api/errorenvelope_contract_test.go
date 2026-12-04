// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package api_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/requestid"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// acceptedEnvelopeVersions is the set of versions the contract accepts; the producer
// emits response.EnvelopeVersion, which must equal `version` in envelope.yaml.
var acceptedEnvelopeVersions = []int{1}

type envelopeSpec struct {
	Version int   `yaml:"version"`
	Accepts []int `yaml:"accepts"`
	Fields  map[string]struct {
		Type string `yaml:"type"`
	} `yaml:"fields"`
	NoConsumerPersistsDetail bool `yaml:"no_consumer_persists_detail"`
}

type envelopeCase struct {
	Name      string `yaml:"name"`
	Status    int    `yaml:"status"`
	Body      string `yaml:"body"`
	Error     string `yaml:"error"`
	Code      string `yaml:"code"`
	Detail    string `yaml:"detail"`
	RequestID string `yaml:"request_id"`
}

func readEnvelopeContract(t *testing.T) (envelopeSpec, []envelopeCase) {
	t.Helper()
	dir := filepath.Join("..", "..", "contracts", "errorenvelope")
	var spec envelopeSpec
	var cases struct {
		Cases []envelopeCase `yaml:"cases"`
	}
	for file, into := range map[string]any{"envelope.yaml": &spec, "cases.yaml": &cases} {
		raw, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			t.Fatal(err)
		}
		if err := yaml.Unmarshal(raw, into); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
	}
	return spec, cases.Cases
}

func TestErrorEnvelopeVersionAgreesWithContract(t *testing.T) {
	spec, _ := readEnvelopeContract(t)
	if len(spec.Accepts) != len(acceptedEnvelopeVersions) || spec.Accepts[0] != acceptedEnvelopeVersions[0] || spec.Version != response.EnvelopeVersion {
		t.Fatalf("contract accepts %v (version %d), producer states %v", spec.Accepts, spec.Version, acceptedEnvelopeVersions)
	}
	if !spec.NoConsumerPersistsDetail {
		t.Fatal("the contract must keep the GDPR finding no_consumer_persists_detail")
	}
}

// Every sample decodes through the producer's own type, unknown fields included, and
// re-encoding what the producer would send for it drops an empty detail and requestId.
func TestErrorEnvelopeCasesRoundTripThroughResponse(t *testing.T) {
	spec, cases := readEnvelopeContract(t)
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			var got response.APIResponse
			if err := json.Unmarshal([]byte(c.Body), &got); err != nil {
				t.Fatalf("body does not decode: %v", err)
			}
			if got.Success || got.Error != c.Error || got.Code != c.Code || got.Detail != c.Detail || got.RequestID != c.RequestID {
				t.Fatalf("decoded %+v, want error=%q code=%q detail=%q requestId=%q", got, c.Error, c.Code, c.Detail, c.RequestID)
			}
			out, err := json.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			var keys map[string]json.RawMessage
			if err := json.Unmarshal(out, &keys); err != nil {
				t.Fatal(err)
			}
			for k := range keys {
				if _, ok := spec.Fields[k]; !ok {
					t.Errorf("producer emits %q, which envelope.yaml does not declare", k)
				}
			}
			if _, present := keys["detail"]; present != (c.Detail != "") {
				t.Errorf("detail present=%v, want %v", present, c.Detail != "")
			}
			if _, present := keys["requestId"]; present != (c.RequestID != "") {
				t.Errorf("requestId present=%v, want %v", present, c.RequestID != "")
			}
		})
	}
}

// A real failure on an authenticated request carries detail, on a pre-auth one it does not,
// and both stamp the request id.
func TestErrorEnvelopeFromResponseCause(t *testing.T) {
	spec, _ := readEnvelopeContract(t)
	send := func(authed bool) (map[string]json.RawMessage, *httptest.ResponseRecorder) {
		h := requestid.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if authed {
				r = r.WithContext(response.WithDetail(r.Context()))
			}
			response.InternalErrorCause(w, r, i18n.ErrInternalServer, errors.New("dial tcp host-b.example.invalid:2376: refused"))
		}))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/x", nil))
		var keys map[string]json.RawMessage
		if err := json.Unmarshal(rec.Body.Bytes(), &keys); err != nil {
			t.Fatal(err)
		}
		return keys, rec
	}
	authed, _ := send(true)
	anon, _ := send(false)
	for _, k := range []string{"success", "error", "code", "detail", "requestId"} {
		if _, ok := authed[k]; !ok {
			t.Errorf("authenticated failure lacks %q", k)
		}
	}
	if _, ok := anon["detail"]; ok {
		t.Error("a pre-auth failure must not carry detail")
	}
	if _, ok := anon["requestId"]; !ok {
		t.Error("a pre-auth failure still carries requestId")
	}
	for _, m := range []map[string]json.RawMessage{authed, anon} {
		if string(m["version"]) != strconv.Itoa(spec.Version) {
			t.Errorf("envelope version = %s, want the contract's %d", m["version"], spec.Version)
		}
		for k := range m {
			if _, ok := spec.Fields[k]; !ok {
				t.Errorf("producer emits %q, which envelope.yaml does not declare", k)
			}
		}
	}
}

// Success envelopes carry the version too, so a reader never has to guess which kind it holds.
func TestErrorEnvelopeSuccessCarriesVersion(t *testing.T) {
	spec, _ := readEnvelopeContract(t)
	rec := httptest.NewRecorder()
	response.OK(rec, map[string]string{"k": "v"})
	var got response.APIResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if !got.Success || got.Version != spec.Version {
		t.Fatalf("success envelope = %+v, want version %d", got, spec.Version)
	}
}
