// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"archive/tar"
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestVolumeFilesLsListsOneFolder: the volume and the path after the colon reach the route,
// the entries are printed, and a truncated listing says so.
func TestVolumeFilesLsListsOneFolder(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"GET /api/volumes/data/files": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{"path": "conf", "truncated": true, "runningContainers": []string{"web"},
				"entries": []map[string]any{{"name": "app.yml", "type": "file", "size": 120, "mode": "0644"}}})
		},
	})
	code, stdout, stderr := run(t, f, goodKey, "volume", "files", "ls", "data:conf", "--env", "e1")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if !strings.Contains(stdout, "app.yml") || !strings.Contains(stderr, "1,000") {
		t.Fatalf("stdout %q stderr %q", stdout, stderr)
	}
	q := f.seen()[len(f.seen())-1].URL.Query()
	if q.Get("path") != "conf" || q.Get("env") != "e1" {
		t.Fatalf("query = %v", q)
	}
}

// TestVolumeFilesGetWritesTheFile: get streams the body into the named file and refuses to
// overwrite one without --force.
func TestVolumeFilesGetWritesTheFile(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"GET /api/volumes/data/files/download": func(w http.ResponseWriter, _ string) {
			w.Header().Set("Content-Type", "application/octet-stream")
			if _, err := w.Write([]byte("payload")); err != nil {
				t.Error(err)
			}
		},
	})
	out := filepath.Join(t.TempDir(), "app.yml")
	code, _, stderr := run(t, f, goodKey, "volume", "files", "get", "data:conf/app.yml", "--output-file", out, "--env", "e1")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if b, err := os.ReadFile(out); err != nil || string(b) != "payload" {
		t.Fatalf("file = %q, %v", b, err)
	}
	if q := f.seen()[len(f.seen())-1].URL.Query(); q.Get("path") != "conf/app.yml" {
		t.Fatalf("query = %v", q)
	}
	if code, _, _ := run(t, f, goodKey, "volume", "files", "get", "data:conf/app.yml", "--output-file", out, "--env", "e1"); code == ExitOK {
		t.Fatal("get overwrote an existing file without --force")
	}
}

func folderTar(t *testing.T, complete bool) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	if err := tw.WriteHeader(&tar.Header{Name: "conf/a", Typeflag: tar.TypeReg, Mode: 0o644, Size: 3}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte("abc")); err != nil {
		t.Fatal(err)
	}
	if err := tw.Flush(); err != nil {
		t.Fatal(err)
	}
	if complete {
		if err := tw.Close(); err != nil {
			t.Fatal(err)
		}
	}
	return buf.Bytes()
}

// TestVolumeFilesGetRefusesATruncatedTar: a folder download whose tar lacks its end-of-archive
// blocks is reported as a failure, and the partial file is not left behind.
func TestVolumeFilesGetRefusesATruncatedTar(t *testing.T) {
	complete := true
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"GET /api/volumes/data/files/download": func(w http.ResponseWriter, _ string) {
			w.Header().Set("Content-Type", "application/x-tar")
			if _, err := w.Write(folderTar(t, complete)); err != nil {
				t.Error(err)
			}
		},
	})
	dir := t.TempDir()
	good := filepath.Join(dir, "good.tar")
	if code, _, stderr := run(t, f, goodKey, "volume", "files", "get", "data:conf", "--output-file", good, "--env", "e1"); code != ExitOK {
		t.Fatalf("a complete tar: exit %d: %s", code, stderr)
	}
	complete = false
	bad := filepath.Join(dir, "bad.tar")
	code, _, stderr := run(t, f, goodKey, "volume", "files", "get", "data:conf", "--output-file", bad, "--env", "e1")
	if code == ExitOK || !strings.Contains(stderr, "incomplete") {
		t.Fatalf("a tar without its trailer: exit %d, stderr %q; want a failure", code, stderr)
	}
	if _, err := os.Stat(bad); !os.IsNotExist(err) {
		t.Fatalf("the partial download was left at %s: %v", bad, err)
	}
}

// TestVolumeFilesPutUploadsIntoTheFolder: put sends the local file as a multipart "files" part
// to the folder after the colon.
func TestVolumeFilesPutUploadsIntoTheFolder(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"POST /api/volumes/data/files/upload": func(w http.ResponseWriter, _ string) { w.WriteHeader(http.StatusNoContent) },
	})
	local := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(local, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, _, stderr := run(t, f, goodKey, "volume", "files", "put", local, "data:docs", "--env", "e1", "--overwrite")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	last := f.seen()[len(f.seen())-1]
	if q := last.URL.Query(); q.Get("path") != "docs" || q.Get("overwrite") != "true" {
		t.Fatalf("query = %v", q)
	}
	body := f.bodies["POST /api/volumes/data/files/upload"]
	if !strings.Contains(body, `name="files"; filename="notes.txt"`) || !strings.Contains(body, "hello") {
		t.Fatalf("multipart body = %q", body)
	}
}

// TestVolumeFilesRmIsIrreversible: rm needs --confirm naming the exact target, never --yes
// alone, and the volume root cannot be named at all.
func TestVolumeFilesRmIsIrreversible(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"DELETE /api/volumes/data/files": func(w http.ResponseWriter, _ string) { w.WriteHeader(http.StatusNoContent) },
	})
	if code, _, _ := run(t, f, goodKey, "--yes", "volume", "files", "rm", "data:old", "--env", "e1"); code == ExitOK {
		t.Fatal("rm ran on --yes alone")
	}
	if code, _, _ := run(t, f, goodKey, "--confirm", "data:old", "volume", "files", "rm", "data", "--env", "e1"); code == ExitOK {
		t.Fatal("rm accepted the volume root")
	}
	if len(f.seen()) != 0 {
		t.Fatalf("a refused rm made %d requests", len(f.seen()))
	}
	code, _, stderr := run(t, f, goodKey, "--confirm", "data:old", "volume", "files", "rm", "data:old", "--env", "e1")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if q := f.seen()[len(f.seen())-1].URL.Query(); q.Get("path") != "old" {
		t.Fatalf("query = %v", q)
	}
}
