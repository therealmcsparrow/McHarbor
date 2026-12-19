// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const recordUID = "Abc123_-Def456Ghi789Jk"

// goodConfig is a device configuration with every key checkConfig requires; the values are
// placeholders, since the fake below never decrypts anything.
var goodConfig = base64.StdEncoding.EncodeToString([]byte(
	`{"clientId":"cid","privateKey":"PRIVATEKEYSECRET","appKey":"ak","hostname":"keepersecurity.eu"}`))

// fakeKSM stands in for the Keeper SDK, answering notation lookups for one record.
type fakeKSM struct {
	seen  *[]string
	delay time.Duration
	err   error
}

func (f fakeKSM) notation(n string) (string, error) {
	*f.seen = append(*f.seen, n)
	time.Sleep(f.delay)
	if f.err != nil {
		return "", classify(f.err)
	}
	switch n {
	case "keeper://" + recordUID + "/field/password":
		return "k-pass", nil
	case "keeper://" + recordUID + "/custom_field/API Key":
		return "k-api", nil
	}
	return "", classify(errors.New("Error: record " + recordUID + " not found (PRIVATEKEYSECRET)"))
}

func (f fakeKSM) list() error { return classify(f.err) }

func with(f fakeKSM) *handler {
	return &handler{open: func(config string) (ksmClient, error) {
		if _, err := checkConfig(config); err != nil {
			return nil, err
		}
		return f, nil
	}}
}

func hit(t *testing.T, h *handler, test bool, req request) (int, map[string]any, string) {
	t.Helper()
	payload, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/api/secrets-keeper/get", bytes.NewReader(payload))
	if test {
		h.handleTest(rec, r)
	} else {
		h.handleGet(rec, r)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("answer is not JSON: %s", rec.Body)
	}
	return rec.Code, body, rec.Body.String()
}

func val(body map[string]any) string {
	data, _ := body["data"].(map[string]any)
	s, _ := data["value"].(string)
	return s
}

func TestGetBuildsNotation(t *testing.T) {
	var seen []string
	h := with(fakeKSM{seen: &seen})
	if status, body, raw := hit(t, h, false, request{Credentials: goodConfig, Path: recordUID}); status != 200 || val(body) != "k-pass" {
		t.Errorf("default field: %d %s", status, raw)
	}
	if status, body, raw := hit(t, h, false, request{Credentials: goodConfig, Path: recordUID + "/custom_field", Field: "API Key"}); status != 200 || val(body) != "k-api" {
		t.Errorf("custom field: %d %s", status, raw)
	}
	if len(seen) != 2 {
		t.Errorf("notations %v", seen)
	}
}

func TestFailuresAreScrubbed(t *testing.T) {
	var seen []string
	h := with(fakeKSM{seen: &seen})
	status, body, raw := hit(t, h, false, request{Credentials: goodConfig, Path: recordUID, Field: "login"})
	if status != 404 || body["code"] != "secrets_keeper.not_found" || strings.Contains(raw, "PRIVATEKEY") || strings.Contains(raw, recordUID) {
		t.Errorf("missing field: %d %s", status, raw)
	}
	denied := with(fakeKSM{seen: &seen, err: errors.New(`{"result_code":"access_denied","message":"Signature is invalid"}`)})
	if status, body, _ := hit(t, denied, true, request{Credentials: goodConfig}); status != 403 || body["code"] != "secrets_keeper.denied" {
		t.Errorf("denied: %d %v", status, body)
	}
}

func TestASlowSDKCallIsBounded(t *testing.T) {
	var seen []string
	h := with(fakeKSM{seen: &seen, err: errors.New("dial tcp: i/o timeout")})
	if status, body, _ := hit(t, h, false, request{Credentials: goodConfig, Path: recordUID}); status != 504 || body["code"] != "secrets_keeper.timeout" {
		t.Errorf("timeout: %d %v", status, body)
	}
}

func TestRequestValidation(t *testing.T) {
	var seen []string
	h := with(fakeKSM{seen: &seen})
	cases := []struct {
		req  request
		code string
	}{
		{request{Credentials: "not-a-config", Path: recordUID}, "secrets_keeper.invalid_credentials"},
		{request{Credentials: base64.StdEncoding.EncodeToString([]byte(`{"clientId":"x"}`)), Path: recordUID}, "secrets_keeper.invalid_credentials"},
		{request{Credentials: goodConfig, Path: "short"}, "secrets_keeper.invalid_path"},
		{request{Credentials: goodConfig, Path: recordUID + "/files"}, "secrets_keeper.invalid_path"},
		{request{Credentials: goodConfig, Path: recordUID + "/custom_field"}, "secrets_keeper.invalid_path"},
	}
	for _, tc := range cases {
		if status, body, raw := hit(t, h, false, tc.req); status != 400 || body["code"] != tc.code {
			t.Errorf("%+v: %d %s", tc.req, status, raw)
		}
	}
	if len(seen) != 0 {
		t.Errorf("an invalid request reached the SDK: %v", seen)
	}
}
