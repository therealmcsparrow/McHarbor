// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const secretID = "3f2b8f2e-1c4d-4e5f-9a8b-7c6d5e4f3a2b"

// encrypt builds a type-2 EncString the way a Bitwarden client does, so the fake can serve
// values the plugin must really decrypt.
func encrypt(t *testing.T, plain []byte, key symmetricKey) string {
	t.Helper()
	pad := aes.BlockSize - len(plain)%aes.BlockSize
	padded := append(append([]byte{}, plain...), bytes.Repeat([]byte{byte(pad)}, pad)...)
	iv := make([]byte, aes.BlockSize)
	if _, err := rand.Read(iv); err != nil {
		t.Fatal(err)
	}
	block, err := aes.NewCipher(key.enc)
	if err != nil {
		t.Fatal(err)
	}
	ct := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(ct, padded)
	m := hmac.New(sha256.New, key.mac)
	m.Write(iv)
	m.Write(ct)
	b := base64.StdEncoding.EncodeToString
	return "2." + b(iv) + "|" + b(ct) + "|" + b(m.Sum(nil))
}

type fixture struct {
	srv     *httptest.Server
	token   string
	tamper  bool
	orgKey  symmetricKey
	payload string
}

// newFixture serves identity's /connect/token and the API's /secrets/{id} from one server.
func newFixture(t *testing.T) *fixture {
	t.Helper()
	tokenSecret := bytes.Repeat([]byte{7}, 16)
	tokenKey, err := accessTokenKey(tokenSecret)
	if err != nil {
		t.Fatal(err)
	}
	orgRaw := make([]byte, 64)
	if _, err := rand.Read(orgRaw); err != nil {
		t.Fatal(err)
	}
	orgKey, err := keyFrom64(orgRaw)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(map[string]string{"encryptionKey": base64.StdEncoding.EncodeToString(orgRaw)})
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{
		token:   "0.mach-1.CLIENTSECRET:" + base64.StdEncoding.EncodeToString(tokenSecret),
		orgKey:  orgKey,
		payload: encrypt(t, payload, tokenKey),
	}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/connect/token":
			if err := r.ParseForm(); err != nil || r.Form.Get("client_secret") != "CLIENTSECRET" || r.Form.Get("scope") != "api.secrets" {
				http.Error(w, `{"error":"invalid_client `+r.Form.Get("client_secret")+`"}`, http.StatusBadRequest)
				return
			}
			p := f.payload
			if f.tamper {
				p = p[:len(p)-4] + "AAA="
			}
			send(t, w, map[string]any{"access_token": "bearer-1", "encrypted_payload": p})
		case "/secrets/" + secretID:
			if r.Header.Get("Authorization") != "Bearer bearer-1" {
				http.Error(w, "no", http.StatusUnauthorized)
				return
			}
			send(t, w, map[string]any{"id": secretID, "key": encrypt(t, []byte("DB_PASSWORD"), f.orgKey),
				"value": encrypt(t, []byte("p@ss-word"), f.orgKey), "note": encrypt(t, []byte("rotated monthly"), f.orgKey)})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func send(t *testing.T, w http.ResponseWriter, v any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		t.Errorf("encoding fake answer: %v", err)
	}
}

// config opts into loopback and plain HTTP, because the httptest fake listens on http://127.0.0.1.
func (f *fixture) config() map[string]string {
	return map[string]string{"region": "custom", "api_url": f.srv.URL, "identity_url": f.srv.URL,
		"allow_loopback": "true", "allow_insecure_http": "true"}
}

// TestLoopbackAndPlainHTTPNeedOptIns: without the opt-ins an http server is refused before any
// dial, and the host itself is refused at the dial.
func TestLoopbackAndPlainHTTPNeedOptIns(t *testing.T) {
	f := newFixture(t)
	strict := map[string]string{"region": "custom", "api_url": f.srv.URL, "identity_url": f.srv.URL}
	if status, body, raw := f.call(t, true, request{Config: strict, Credentials: f.token}); status != 400 || body["code"] != "secrets_bitwarden.insecure_http_refused" {
		t.Fatalf("plain http without opt-in: %d %s", status, raw)
	}
	strict["allow_insecure_http"] = "true"
	if status, _, raw := f.call(t, true, request{Config: strict, Credentials: f.token}); status != 502 {
		t.Fatalf("loopback without opt-in: %d %s", status, raw)
	}
}

func (f *fixture) call(t *testing.T, test bool, req request) (int, map[string]any, string) {
	t.Helper()
	h := &handler{client: newBWClient()}
	payload, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/api/secrets-bitwarden/get", bytes.NewReader(payload))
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

func dataValue(body map[string]any) string {
	data, _ := body["data"].(map[string]any)
	s, _ := data["value"].(string)
	return s
}

// TestHKDFExpandKnownAnswer pins the expand step to RFC 5869 test case 1.
func TestHKDFExpandKnownAnswer(t *testing.T) {
	prk, _ := hex.DecodeString("077709362c2e32df0ddc3f0dc47bba6390b6c73bb50f9c3122ec844ad7c2b3e5")
	info, _ := hex.DecodeString("f0f1f2f3f4f5f6f7f8f9")
	want := "3cb25f25faacd57a90434f64d0362f2a2d2d0a90cf1a5a4c5db02d56ecc4c5bf34007208d5b887185865"
	if got := hex.EncodeToString(hkdfExpand(prk, info, 42)); got != want {
		t.Fatalf("hkdfExpand = %s, want %s", got, want)
	}
}

func TestGetDecryptsEachField(t *testing.T) {
	f := newFixture(t)
	for field, want := range map[string]string{"": "p@ss-word", "value": "p@ss-word", "key": "DB_PASSWORD", "note": "rotated monthly"} {
		status, body, raw := f.call(t, false, request{Config: f.config(), Credentials: f.token, Path: secretID, Field: field})
		if status != http.StatusOK || dataValue(body) != want {
			t.Errorf("field %q: %d %s", field, status, raw)
		}
	}
}

func TestATamperedPayloadIsRefused(t *testing.T) {
	f := newFixture(t)
	f.tamper = true
	status, body, _ := f.call(t, true, request{Config: f.config(), Credentials: f.token})
	if status == http.StatusOK || body["success"] != false {
		t.Fatalf("a tampered payload was accepted: %d", status)
	}
}

func TestGetMapsFailures(t *testing.T) {
	f := newFixture(t)
	wrong := strings.Replace(f.token, "CLIENTSECRET", "LEAKY", 1)
	cases := []struct {
		name   string
		req    request
		status int
		code   string
	}{
		{"unknown secret", request{Config: f.config(), Credentials: f.token, Path: "00000000-0000-0000-0000-000000000000"}, 404, "secrets_bitwarden.not_found"},
		{"wrong client secret", request{Config: f.config(), Credentials: wrong, Path: secretID}, 403, "secrets_bitwarden.denied"},
		{"not a token", request{Config: f.config(), Credentials: "hvs.something", Path: secretID}, 400, "secrets_bitwarden.invalid_credentials"},
		{"path is not an id", request{Config: f.config(), Credentials: f.token, Path: "prod/db"}, 400, "secrets_bitwarden.invalid_path"},
		{"unknown field", request{Config: f.config(), Credentials: f.token, Path: secretID, Field: "owner"}, 400, "secrets_bitwarden.invalid_field"},
		{"unknown region", request{Config: map[string]string{"region": "mars"}, Credentials: f.token, Path: secretID}, 400, "secrets_bitwarden.invalid_config"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, body, raw := f.call(t, false, tc.req)
			if status != tc.status || body["code"] != tc.code || strings.Contains(raw, "LEAKY") {
				t.Fatalf("got %d %s, want %d %s", status, raw, tc.status, tc.code)
			}
		})
	}
}
