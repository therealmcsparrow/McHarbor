// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build e2e && linux

package terminal

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	dockerclient "github.com/moby/moby/client"
	"github.com/rs/xid"

	coredocker "github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// TestNobodyWithoutPasswdEntry is Review Focus 3 against a real daemon: a Debian (coreutils, no
// busybox) container running its app as root, with the nobody and nogroup entries deleted and a
// sealed volume holding a 0400 root file. The shell the terminal picks opens as 65534:65534 and
// cannot read the secret.
func TestNobodyWithoutPasswdEntry(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cli, err := dockerclient.New(dockerclient.FromEnv)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := cli.Close(); err != nil {
			t.Errorf("closing docker client: %v", err)
		}
	})
	const image = "debian:bookworm-slim"
	pull, err := cli.ImagePull(ctx, image, dockerclient.ImagePullOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err := pull.Wait(ctx); err != nil {
		t.Fatal(err)
	}

	suffix := xid.New().String()
	volume := "mcharbor-secrets-t7e2e-" + suffix
	name := "mcharbor-t7-nobody-" + suffix
	if _, err := cli.VolumeCreate(ctx, dockerclient.VolumeCreateOptions{Name: volume}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := cli.VolumeRemove(context.Background(), volume, dockerclient.VolumeRemoveOptions{Force: true}); err != nil {
			t.Errorf("removing %s: %v", volume, err)
		}
	})
	created, err := cli.ContainerCreate(ctx, dockerclient.ContainerCreateOptions{
		Name: name,
		Config: &container.Config{Image: image, User: "0:0", Cmd: []string{"sh", "-c",
			"sed -i '/^nobody:/d' /etc/passwd && sed -i '/^nogroup:/d' /etc/group && " +
				"printf s3cret-value > /run/secrets/db && chmod 0400 /run/secrets/db && chmod 0700 /run/secrets && " +
				"touch /tmp/ready && sleep 600"}},
		HostConfig: &container.HostConfig{Mounts: []mount.Mount{{Type: mount.TypeVolume, Source: volume, Target: "/run/secrets"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := cli.ContainerRemove(context.Background(), name, dockerclient.ContainerRemoveOptions{Force: true}); err != nil {
			t.Errorf("removing %s: %v", name, err)
		}
	})
	if _, err := cli.ContainerStart(ctx, created.ID, dockerclient.ContainerStartOptions{}); err != nil {
		t.Fatal(err)
	}
	waitReady(ctx, t, cli, created.ID)

	inspected, err := cli.ContainerInspect(ctx, created.ID, dockerclient.ContainerInspectOptions{})
	if err != nil {
		t.Fatal(err)
	}
	h := &Handler{app: &router.AppDeps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}}
	rec := httptest.NewRecorder()
	user, ok := h.shellUser(rec, httptest.NewRequest("GET", "/terminal/ws", nil), inspected.Container, "envA", "", false)
	if !ok || user != coredocker.UnprivilegedExecUser {
		t.Fatalf("terminal picked %q (ok=%v), want %q", user, ok, coredocker.UnprivilegedExecUser)
	}

	shell := detectShell(ctx, cli, created.ID, "/bin/bash", user, false)
	if shell != "/bin/bash" {
		t.Fatalf("shell detection as %s found %q, want /bin/bash", user, shell)
	}
	if out, code := runAs(ctx, t, cli, created.ID, user, shell, "id -u; id -g"); code != 0 || strings.Fields(out)[0] != "65534" {
		t.Fatalf("the unprivileged shell did not open as 65534: exit %d, %q", code, out)
	}
	out, code := runAs(ctx, t, cli, created.ID, user, shell, "cat /run/secrets/db")
	if code == 0 || strings.Contains(out, "s3cret-value") {
		t.Fatalf("the unprivileged shell read the sealed file: exit %d, %q", code, out)
	}
	if out, code := runAs(ctx, t, cli, created.ID, "0:0", shell, "cat /run/secrets/db"); code != 0 || out != "s3cret-value" {
		t.Fatalf("control: root could not read the file it wrote: exit %d, %q", code, out)
	}
}

func waitReady(ctx context.Context, t *testing.T, cli *dockerclient.Client, id string) {
	t.Helper()
	for i := 0; i < 100; i++ {
		if _, code := runAs(ctx, t, cli, id, "0:0", "sh", "test -f /tmp/ready"); code == 0 {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("the test container never became ready")
}

// runAs runs script under shell as user and returns its combined output and exit code.
func runAs(ctx context.Context, t *testing.T, cli *dockerclient.Client, id, user, shell, script string) (string, int) {
	t.Helper()
	ex, err := cli.ExecCreate(ctx, id, dockerclient.ExecCreateOptions{Cmd: []string{shell, "-c", script}, User: user, AttachStdout: true, AttachStderr: true})
	if err != nil {
		t.Fatal(err)
	}
	att, err := cli.ExecAttach(ctx, ex.ID, dockerclient.ExecAttachOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer att.Close()
	var stdout, stderr bytes.Buffer
	if _, err := stdcopy.StdCopy(&stdout, &stderr, att.Reader); err != nil {
		t.Fatal(err)
	}
	insp, err := cli.ExecInspect(ctx, ex.ID, dockerclient.ExecInspectOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return stdout.String() + stderr.String(), insp.ExitCode
}
