// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var tlsStatusBody = map[string]any{
	"enabled": true, "forceHttps": false, "hasCert": true, "certSource": "user-uploaded", "chainStatus": "incomplete",
	"certInfo": map[string]any{"subject": "CN=mch.example", "issuer": "CN=R3", "notAfter": "2027-01-01T00:00:00Z", "fingerprint": "AB:CD"},
}

func writeTLSFiles(t *testing.T) (cert, chain, key string) {
	t.Helper()
	dir := t.TempDir()
	cert, chain, key = filepath.Join(dir, "c.pem"), filepath.Join(dir, "i.pem"), filepath.Join(dir, "k.pem")
	for path, body := range map[string]string{cert: "CERT-PEM", chain: "CHAIN-PEM", key: "KEY-PEM"} {
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return cert, chain, key
}

func TestTLSStatusShowsTheServedCertificate(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"GET /api/settings/tls": func(w http.ResponseWriter, _ string) { ok(w, tlsStatusBody) },
	})
	code, out, errOut := run(t, f, goodKey, "settings", "tls", "status")
	if code != 0 || !strings.Contains(out, "CN=mch.example") || !strings.Contains(out, "incomplete") {
		t.Fatalf("exit %d out %q err %q", code, out, errOut)
	}
}

func TestTLSUploadSendsTheThreePEMFields(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"PUT /api/settings/tls": func(w http.ResponseWriter, _ string) { ok(w, tlsStatusBody) },
	})
	cert, chain, key := writeTLSFiles(t)
	code, _, errOut := run(t, f, goodKey, "settings", "tls", "upload", "--cert", cert, "--chain", chain, "--key", key, "--yes")
	if code != 0 {
		t.Fatalf("exit %d err %q", code, errOut)
	}
	var body map[string]string
	if err := json.Unmarshal([]byte(f.bodies["PUT /api/settings/tls"]), &body); err != nil {
		t.Fatal(err)
	}
	if body["cert"] != "CERT-PEM" || body["chain"] != "CHAIN-PEM" || body["key"] != "KEY-PEM" {
		t.Fatalf("body %v", body)
	}
}

func TestTLSUploadAsksBeforeReplacingAndNeedsAKey(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"PUT /api/settings/tls": func(w http.ResponseWriter, _ string) { ok(w, tlsStatusBody) },
	})
	cert, _, key := writeTLSFiles(t)
	if code, _, errOut := run(t, f, goodKey, "settings", "tls", "upload", "--cert", cert, "--key", key); code == 0 || !strings.Contains(errOut, "--yes") {
		t.Fatalf("exit %d err %q; want a refusal naming --yes", code, errOut)
	}
	if _, ok := f.bodies["PUT /api/settings/tls"]; ok {
		t.Fatal("a refused upload reached the server")
	}
	if code, _, errOut := run(t, f, goodKey, "settings", "tls", "upload", "--cert", cert, "--yes"); code == 0 || !strings.Contains(errOut, "--key") {
		t.Fatalf("exit %d err %q; want --key required", code, errOut)
	}
}

func TestTLSImportConvertsThenInstalls(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"POST /api/settings/tls/convert": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{"cert": "C", "chain": "I", "key": "K"})
		},
		"PUT /api/settings/tls": func(w http.ResponseWriter, _ string) { ok(w, tlsStatusBody) },
	})
	file := filepath.Join(t.TempDir(), "site.pfx")
	if err := os.WriteFile(file, []byte("PFXBYTES"), 0o600); err != nil {
		t.Fatal(err)
	}
	restore := stdin
	t.Cleanup(func() { stdin = restore })
	stdin = strings.NewReader("pfx-pass\n")
	code, _, errOut := run(t, f, goodKey, "settings", "tls", "import", file, "--password-stdin", "--yes")
	if code != 0 {
		t.Fatalf("exit %d err %q", code, errOut)
	}
	var conv map[string]string
	if err := json.Unmarshal([]byte(f.bodies["POST /api/settings/tls/convert"]), &conv); err != nil {
		t.Fatal(err)
	}
	if conv["password"] != "pfx-pass" || conv["file"] != base64.StdEncoding.EncodeToString([]byte("PFXBYTES")) {
		t.Fatalf("convert body %v", conv)
	}
	var put map[string]string
	if err := json.Unmarshal([]byte(f.bodies["PUT /api/settings/tls"]), &put); err != nil {
		t.Fatal(err)
	}
	if put["cert"] != "C" || put["chain"] != "I" || put["key"] != "K" {
		t.Fatalf("put body %v", put)
	}
}

func TestTLSImportWithoutAKeyInstallsNothing(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"POST /api/settings/tls/convert": func(w http.ResponseWriter, _ string) { ok(w, map[string]any{"cert": "C", "chain": "", "key": ""}) },
	})
	file := filepath.Join(t.TempDir(), "site.der")
	if err := os.WriteFile(file, []byte("DER"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, _, errOut := run(t, f, goodKey, "settings", "tls", "import", file, "--yes")
	if code == 0 || !strings.Contains(errOut, "no private key") {
		t.Fatalf("exit %d err %q", code, errOut)
	}
	if _, ok := f.bodies["PUT /api/settings/tls"]; ok {
		t.Fatal("a key-less file was installed")
	}
}

func TestTLSChainFixAndCADownload(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"POST /api/settings/tls/chain/complete": func(w http.ResponseWriter, _ string) { ok(w, tlsStatusBody) },
		"GET /api/settings/tls/ca": func(w http.ResponseWriter, _ string) {
			w.Header().Set("Content-Type", "application/x-pem-file")
			if _, err := w.Write([]byte("ROOT-PEM")); err != nil {
				t.Error(err)
			}
		},
	})
	if code, _, errOut := run(t, f, goodKey, "settings", "tls", "chain", "fix"); code != 0 {
		t.Fatalf("chain fix: exit %d err %q", code, errOut)
	}
	code, out, errOut := run(t, f, goodKey, "settings", "tls", "ca", "download")
	if code != 0 || out != "ROOT-PEM" {
		t.Fatalf("ca download: exit %d out %q err %q", code, out, errOut)
	}
	target := filepath.Join(t.TempDir(), "root.pem")
	if code, _, errOut := run(t, f, goodKey, "settings", "tls", "ca", "download", "--out", target); code != 0 {
		t.Fatalf("ca download --out: exit %d err %q", code, errOut)
	}
	if got, err := os.ReadFile(target); err != nil || string(got) != "ROOT-PEM" {
		t.Fatalf("file %q err %v", got, err)
	}
}

func TestTLSUploadForbiddenNamesTheKey(t *testing.T) {
	f := groupServer(t, nil)
	cert, _, key := writeTLSFiles(t)
	code, _, errOut := run(t, f, goodKey, "settings", "tls", "upload", "--cert", cert, "--key", key, "--yes")
	if code != ExitForbidden || !strings.Contains(errOut, "settings.manage") {
		t.Fatalf("exit %d err %q; want forbidden naming settings.manage", code, errOut)
	}
}

// TestTopLevelTLSIsTheSameTreeAsSettingsTLS: `mcharbor tls ...` reaches the same routes and the same
// subcommands as `mcharbor settings tls ...`, so a renewal hook can use either.
func TestTopLevelTLSIsTheSameTreeAsSettingsTLS(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"GET /api/settings/tls": func(w http.ResponseWriter, _ string) { ok(w, tlsStatusBody) },
	})
	code, out, errOut := run(t, f, goodKey, "tls", "status")
	if code != 0 || !strings.Contains(out, "CN=mch.example") {
		t.Fatalf("exit %d out %q err %q", code, out, errOut)
	}
	root, _ := NewRoot(&strings.Builder{}, &strings.Builder{})
	var top, nested []string
	for _, c := range root.Commands() {
		if c.Name() == "tls" {
			for _, s := range c.Commands() {
				top = append(top, s.Name())
			}
		}
		if c.Name() == "settings" {
			for _, s := range c.Commands() {
				if s.Name() == "tls" {
					for _, leaf := range s.Commands() {
						nested = append(nested, leaf.Name())
					}
				}
			}
		}
	}
	if len(top) == 0 || strings.Join(top, ",") != strings.Join(nested, ",") {
		t.Fatalf("top-level tls %v, settings tls %v", top, nested)
	}
}
