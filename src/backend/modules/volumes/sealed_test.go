// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package volumes

import (
	"archive/tar"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/volume"
	"github.com/moby/moby/client"

	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
)

// TestVolumeBrowserStillRefusesSealed: all eight /files routes answer a sealed volume with the
// protected-resource refusal, and none of them reaches a helper container.
func TestVolumeBrowserStillRefusesSealed(t *testing.T) {
	f := newFilesFixture(t)
	f.mem.volumes["data"] = volume.Volume{Name: "data", Driver: "local", Labels: map[string]string{
		docker.SecretVolumeLabel: "true", docker.SecretVolumeOwnerLabel: "stk_A",
	}}
	f.mem.put("a.txt", &memNode{typ: tar.TypeReg, body: []byte("secret-content")})

	body, ct := multipartBody(t, map[string]string{"n.txt": "n"})
	routes := []struct {
		name, method, path string
		body               io.Reader
		contentType        string
	}{
		{"list", http.MethodGet, "?env=e1", nil, ""},
		{"download", http.MethodGet, "/download?env=e1&path=a.txt", nil, ""},
		{"read", http.MethodGet, "/content?env=e1&path=a.txt", nil, ""},
		{"save", http.MethodPut, "/content?env=e1", jsonReader(t, FileWriteRequest{Path: "a.txt", Content: "x"}), "application/json"},
		{"upload", http.MethodPost, "/upload?env=e1", body, ct},
		{"mkdir", http.MethodPost, "/folders?env=e1", jsonReader(t, FilePathRequest{Path: "new"}), "application/json"},
		{"rename", http.MethodPost, "/rename?env=e1", jsonReader(t, FileRenameRequest{Path: "a.txt", NewName: "b.txt"}), "application/json"},
		{"delete", http.MethodDelete, "?env=e1&path=a.txt", nil, ""},
	}
	for _, rt := range routes {
		rec := f.do(t, uWriter, rt.method, rt.path, rt.body, rt.contentType)
		wantCode(t, rec, http.StatusForbidden, rt.name)
		if !strings.Contains(rec.Body.String(), string(i18n.ErrProtectedTarget)) {
			t.Fatalf("%s: want the protected-resource code, got %s", rt.name, rec.Body.String())
		}
	}
	if len(f.mem.created) != 0 {
		t.Fatalf("a sealed volume got %d helper containers", len(f.mem.created))
	}
}

// listDaemon serves one plain and one sealed volume.
type listDaemon struct{}

func (listDaemon) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	switch {
	case strings.HasSuffix(r.URL.Path, "/volumes"):
		if _, err := io.WriteString(w, `{"Volumes":[{"Name":"data","Driver":"local","Labels":{}},`+
			`{"Name":"mcharbor-secrets-stk_A","Driver":"local","Labels":{"com.mcharbor.secret-volume":"true","com.mcharbor.secret-volume.owner":"stk_A"}},`+
			`{"Name":"seed","Driver":"local","Labels":{"com.mcharbor.secret-volume":"seeder"}}]}`); err != nil {
			return
		}
	case strings.HasSuffix(r.URL.Path, "/containers/json"):
		if _, err := io.WriteString(w, `[]`); err != nil {
			return
		}
	default:
		w.WriteHeader(http.StatusNotFound)
		if _, err := io.WriteString(w, `{"message":"not found"}`); err != nil {
			return
		}
	}
}

func TestVolumeListMarksSealed(t *testing.T) {
	srv := httptest.NewServer(listDaemon{})
	t.Cleanup(srv.Close)
	cli, err := client.New(client.WithHost("tcp://"+strings.TrimPrefix(srv.URL, "http://")), client.WithAPIVersion("1.47"))
	if err != nil {
		t.Fatal(err)
	}
	pool := docker.NewClientPool(nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	pool.SetClient("e1", cli)
	list, err := NewService(pool).List(context.Background(), "e1")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, v := range list {
		got[v.Name] = v.Sealed
	}
	if got["data"] || !got["mcharbor-secrets-stk_A"] || got["seed"] {
		t.Fatalf("sealed flags %v: only the labelled volume is sealed", got)
	}
	raw, err := json.Marshal(list)
	if err != nil || !strings.Contains(string(raw), `"sealed":true`) {
		t.Fatalf("the list JSON must carry sealed: %s %v", raw, err)
	}
}
