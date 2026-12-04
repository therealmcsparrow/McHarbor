// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package terminal

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
)

// TestRawExecAttachAgainstPodman runs the terminal's raw exec attach against a real Podman service
// named by MCHARBOR_PODMAN_PROOF, and is skipped when it is not set.
func TestRawExecAttachAgainstPodman(t *testing.T) {
	host := os.Getenv("MCHARBOR_PODMAN_PROOF")
	if host == "" {
		t.Skip("MCHARBOR_PODMAN_PROOF not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cli, err := client.New(client.WithHost(host))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := cli.Close(); err != nil {
			t.Logf("close client: %v", err)
		}
	}()
	pull, err := cli.ImagePull(ctx, "docker.io/library/alpine:3.20", client.ImagePullOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err := pull.Wait(ctx); err != nil {
		t.Fatal(err)
	}
	res, err := cli.ContainerCreate(ctx, client.ContainerCreateOptions{
		Name:       "mcharbor-proof-term",
		Config:     &container.Config{Image: "docker.io/library/alpine:3.20", Cmd: []string{"sleep", "120"}},
		HostConfig: &container.HostConfig{LogConfig: container.LogConfig{Type: "k8s-file"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := cli.ContainerRemove(ctx, res.ID, client.ContainerRemoveOptions{Force: true}); err != nil {
			t.Logf("remove: %v", err)
		}
	}()
	if _, err := cli.ContainerStart(ctx, res.ID, client.ContainerStartOptions{}); err != nil {
		t.Fatal(err)
	}
	ex, err := cli.ExecCreate(ctx, res.ID, client.ExecCreateOptions{Cmd: []string{"sh"}, TTY: true, AttachStdin: true, AttachStdout: true, AttachStderr: true})
	if err != nil {
		t.Fatal(err)
	}
	conn, rd, err := rawExecAttach(ctx, host, ex.ID)
	if err != nil {
		t.Fatalf("rawExecAttach against Podman: %v", err)
	}
	defer func() {
		if err := conn.Close(); err != nil {
			t.Logf("close conn: %v", err)
		}
	}()
	if _, err := conn.Write([]byte("echo proof-$((20+22))\n")); err != nil {
		t.Fatal(err)
	}
	if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	var got strings.Builder
	buf := make([]byte, 512)
	for !strings.Contains(got.String(), "proof-42") {
		n, err := rd.Read(buf)
		got.Write(buf[:n])
		if err != nil {
			break
		}
	}
	if !strings.Contains(got.String(), "proof-42") {
		t.Fatalf("shell output = %q", got.String())
	}
}
