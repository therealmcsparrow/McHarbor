// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package workflows

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	dockerclient "github.com/moby/moby/client"

	"github.com/therealmcsparrow/mcharbor/core/docker"
)

// TestVolumeBackupNodeRefusesSealedVolume: the volume-backup helper never mounts a sealed volume,
// because its archive would hold the plaintext secrets.
func TestVolumeBackupNodeRefusesSealedVolume(t *testing.T) {
	var creates atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/containers/create"):
			creates.Add(1)
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, `{"Id":"h1"}`)
		case strings.Contains(r.URL.Path, "/volumes/mcharbor-secrets-stk_A"):
			_, _ = io.WriteString(w, `{"Name":"mcharbor-secrets-stk_A","Labels":{"com.mcharbor.secret-volume":"true","com.mcharbor.secret-volume.owner":"stk_A"}}`)
		case strings.Contains(r.URL.Path, "/volumes/pgdata"):
			_, _ = io.WriteString(w, `{"Name":"pgdata","Labels":{}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"message":"not found"}`)
		}
	}))
	t.Cleanup(srv.Close)
	cli, err := dockerclient.New(dockerclient.WithHost("tcp://"+strings.TrimPrefix(srv.URL, "http://")), dockerclient.WithAPIVersion("1.47"))
	if err != nil {
		t.Fatal(err)
	}
	s := &Service{}
	err = s.runVolumeArchiveHelper(context.Background(), cli, "alpine", docker.SecretVolumeName("stk_A"), t.TempDir()+"/b.tgz", false)
	if !errors.Is(err, docker.ErrSealedNotOwner) {
		t.Fatalf("want ErrSealedNotOwner, got %v", err)
	}
	if creates.Load() != 0 {
		t.Fatal("a helper was created over a sealed volume")
	}
}
