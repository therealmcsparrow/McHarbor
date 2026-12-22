// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build e2e && linux

package docker

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	sdkclient "github.com/moby/moby/client"
	"github.com/rs/xid"
)

const sealedE2EImage = "alpine:3"

// e2eRun runs sh -c script in a uniquely named container that bind-mounts the daemon host's /tmp at
// /h, and returns its output. The container is removed by its exact name.
func e2eRun(ctx context.Context, t *testing.T, cli *sdkclient.Client, name, script string) string {
	t.Helper()
	created, err := cli.ContainerCreate(ctx, sdkclient.ContainerCreateOptions{
		Name:   name,
		Config: &container.Config{Image: sealedE2EImage, User: "0", Entrypoint: []string{"/bin/sh", "-c", script}},
		HostConfig: &container.HostConfig{
			Mounts: []mount.Mount{{Type: mount.TypeBind, Source: "/tmp", Target: "/h"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := cli.ContainerRemove(context.Background(), name, sdkclient.ContainerRemoveOptions{Force: true}); err != nil {
			t.Errorf("removing %s: %v", name, err)
		}
	})
	if _, err := cli.ContainerStart(ctx, created.ID, sdkclient.ContainerStartOptions{}); err != nil {
		t.Fatal(err)
	}
	wait := cli.ContainerWait(ctx, created.ID, sdkclient.ContainerWaitOptions{Condition: container.WaitConditionNotRunning})
	select {
	case err := <-wait.Error:
		t.Fatal(err)
	case res := <-wait.Result:
		if res.StatusCode != 0 {
			t.Fatalf("%s exited %d", name, res.StatusCode)
		}
	}
	logs, err := cli.ContainerLogs(ctx, created.ID, sdkclient.ContainerLogsOptions{ShowStdout: true, ShowStderr: true})
	if err != nil {
		t.Fatal(err)
	}
	defer logs.Close() //nolint:errcheck // a close failure after a full read changes nothing
	var out strings.Builder
	if _, err := stdcopy.StdCopy(&out, io.Discard, logs); err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(out.String())
}

// TestSealedTPMMaterialiseAgainstRealDaemon runs a tpm-mode MaterialiseSecretVolume against a
// temporary sealed root on a real daemon: without the marker it refuses and writes nothing, with it
// the per-volume folder is 0700 and the secret file 0400, both owned by root.
func TestSealedTPMMaterialiseAgainstRealDaemon(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	cli, err := sdkclient.New(sdkclient.FromEnv)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := cli.Close(); err != nil {
			t.Errorf("closing docker client: %v", err)
		}
	})
	pull, err := cli.ImagePull(ctx, sealedE2EImage, sdkclient.ImagePullOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err := pull.Wait(ctx); err != nil {
		t.Fatal(err)
	}

	suffix := xid.New().String()
	dir := "mcharbor-t8-sealed-" + suffix
	root := "/tmp/" + dir
	owner := "t8e2e" + suffix
	volume := SecretVolumeName(owner)
	t.Cleanup(func() {
		if _, err := cli.VolumeRemove(context.Background(), volume, sdkclient.VolumeRemoveOptions{Force: true}); err != nil {
			t.Logf("removing volume %s: %v", volume, err)
		}
	})

	e2eRun(ctx, t, cli, "mcharbor-t8-mk-"+suffix, "mkdir -p /h/"+dir+" && chmod 0700 /h/"+dir)
	t.Cleanup(func() {
		e2eRun(context.Background(), t, cli, "mcharbor-t8-del-"+suffix, "rm -r /h/"+dir)
	})

	at := AtRest{Mode: AtRestTPM, Root: root}
	_, err = MaterialiseSecretVolume(ctx, cli, owner, sealedE2EImage, map[string]string{"db": "s3cret"}, at)
	if !errors.Is(err, ErrSealedRootMissing) {
		t.Fatalf("a root without its marker must refuse, got %v", err)
	}
	if left := e2eRun(ctx, t, cli, "mcharbor-t8-ls1-"+suffix, "ls -A /h/"+dir+" | wc -l"); left != "0" {
		t.Fatalf("a refused materialise wrote %s entries under the root", left)
	}

	e2eRun(ctx, t, cli, "mcharbor-t8-mark-"+suffix, "touch /h/"+dir+"/"+sealedMarker)
	name, err := MaterialiseSecretVolume(ctx, cli, owner, sealedE2EImage, map[string]string{"db": "s3cret"}, at)
	if err != nil {
		t.Fatalf("with the marker the materialise must succeed: %v", err)
	}
	if name != volume {
		t.Fatalf("volume %q, want %q", name, volume)
	}
	got := e2eRun(ctx, t, cli, "mcharbor-t8-stat-"+suffix,
		"stat -c '%a %u' /h/"+dir+"/"+name+" /h/"+dir+"/"+name+"/db")
	if want := "700 0\n400 0"; got != want {
		t.Fatalf("folder and file modes/owners %q, want %q", got, want)
	}
}
