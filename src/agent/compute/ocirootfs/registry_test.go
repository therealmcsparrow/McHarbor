// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package ocirootfs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
)

func digestOf(b []byte) string {
	sum := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// mustJSON marshals a fixture value that cannot fail to encode.
func mustJSON(v any) []byte {
	out, err := json.Marshal(v)
	if err != nil {
		panic(err) // panic-ok: a static test fixture that cannot be marshalled is a test bug
	}
	return out
}

func writeBody(w http.ResponseWriter, body []byte) {
	if _, err := w.Write(body); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
	}
}

type fakeRegistry struct {
	blobs     map[string][]byte
	manifests map[string][]byte
	gotAuth   []string
	tokenHits int
}

func (f *fakeRegistry) handler(srvURL func() string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		f.tokenHits++
		user, pass, _ := r.BasicAuth()
		if user != "bot" || pass != "s3cret" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		writeBody(w, mustJSON(map[string]string{"token": "tok"}))
	})
	mux.HandleFunc("/v2/", func(w http.ResponseWriter, r *http.Request) {
		f.gotAuth = append(f.gotAuth, r.Header.Get("Authorization"))
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.Header().Set("Www-Authenticate", fmt.Sprintf(`Bearer realm="%s/token",service="reg",scope="repository:team/app:pull"`, srvURL()))
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		parts := strings.Split(r.URL.Path, "/")
		key := parts[len(parts)-1]
		if strings.Contains(r.URL.Path, "/manifests/") {
			if body, ok := f.manifests[key]; ok {
				writeBody(w, body)
				return
			}
		} else if body, ok := f.blobs[key]; ok {
			writeBody(w, body)
			return
		}
		http.NotFound(w, r)
	})
	return mux
}

func newFixture(t *testing.T, layer []byte) (*fakeRegistry, string, Ref) {
	t.Helper()
	return newFixtureRealm(t, layer, func(self string) string { return self })
}

// newFixtureRealm is newFixture with the token realm's base URL chosen by realm.
func newFixtureRealm(t *testing.T, layer []byte, realm func(self string) string) (*fakeRegistry, string, Ref) {
	t.Helper()
	cfg := mustJSON(map[string]any{
		"os": "linux", "architecture": "amd64",
		"config": map[string]any{"Entrypoint": []string{"/run"}, "Env": []string{"A=b"}, "User": "7"},
	})
	manifest := mustJSON(map[string]any{
		"config": map[string]any{"mediaType": "application/vnd.oci.image.config.v1+json", "digest": digestOf(cfg), "size": len(cfg)},
		"layers": []map[string]any{{"mediaType": "application/vnd.oci.image.layer.v1.tar", "digest": digestOf(layer), "size": len(layer)}},
	})
	index := mustJSON(map[string]any{"manifests": []map[string]any{
		{"digest": "sha256:" + strings.Repeat("1", 64), "platform": map[string]string{"os": "linux", "architecture": "arm64"}},
		{"digest": digestOf(manifest), "platform": map[string]string{"os": "linux", "architecture": "amd64"}},
	}})
	reg := &fakeRegistry{
		blobs:     map[string][]byte{digestOf(cfg): cfg, digestOf(layer): layer},
		manifests: map[string][]byte{"latest": index, digestOf(manifest): manifest},
	}
	var srvURL string
	srv := httptest.NewServer(reg.handler(func() string { return realm(srvURL) }))
	t.Cleanup(srv.Close)
	srvURL = srv.URL
	ref, err := ParseRef(strings.TrimPrefix(srv.URL, "http://") + "/team/app")
	if err != nil {
		t.Fatal(err)
	}
	return reg, srv.URL, ref
}

func TestPullResolvesPlatformAuthenticatesAndVerifies(t *testing.T) {
	layer := []byte("layer bytes")
	reg, _, ref := newFixture(t, layer)
	dir := t.TempDir()

	client := NewClient(Platform{OS: "linux", Architecture: "amd64"}, "bot", "s3cret")
	image, err := client.Pull(context.Background(), ref, dir)
	if err != nil {
		t.Fatal(err)
	}
	if reg.tokenHits != 1 {
		t.Errorf("one token exchange expected, got %d", reg.tokenHits)
	}
	if len(image.Layers) != 1 || image.Config.User != "7" || image.Config.Entrypoint[0] != "/run" {
		t.Fatalf("image: %+v", image)
	}
	got, err := os.ReadFile(image.Layers[0])
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(layer) {
		t.Errorf("layer bytes differ")
	}

	if _, err := NewClient(Platform{OS: "linux", Architecture: "riscv64"}, "bot", "s3cret").Pull(context.Background(), ref, t.TempDir()); !errors.Is(err, ErrUnsupportedImage) {
		t.Errorf("a missing platform must be refused: %v", err)
	}
	_, err = NewClient(Platform{OS: "linux", Architecture: "amd64"}, "bot", "wrong").Pull(context.Background(), ref, t.TempDir())
	if !errors.Is(err, ErrRegistry) || strings.Contains(err.Error(), "wrong") {
		t.Errorf("a bad credential is refused without echoing it: %v", err)
	}
}

func TestPullRejectsATamperedLayer(t *testing.T) {
	layer := []byte("layer bytes")
	reg, _, ref := newFixture(t, layer)
	reg.blobs[digestOf(layer)] = []byte("layer bytez")

	client := NewClient(Platform{OS: "linux", Architecture: "amd64"}, "bot", "s3cret")
	if _, err := client.Pull(context.Background(), ref, t.TempDir()); err == nil || !strings.Contains(err.Error(), "digest") {
		t.Fatalf("a blob that does not hash to its digest must be refused: %v", err)
	}
}

func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestParseChallenge(t *testing.T) {
	scheme, params := parseChallenge(`Bearer realm="https://auth.example/token",service="reg",scope="repository:a:pull,push"`)
	if scheme != "Bearer" || params["realm"] != "https://auth.example/token" || params["scope"] != "repository:a:pull,push" {
		t.Errorf("%s %v", scheme, params)
	}
}
