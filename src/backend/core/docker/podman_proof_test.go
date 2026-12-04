// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package docker

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
)

// proofHostEnv names the address of a real Podman service, for example tcp://127.0.0.1:18888.
// The proof is skipped unless it is set, so the ordinary suite never needs a Podman host.
const proofHostEnv = "MCHARBOR_PODMAN_PROOF"

// proofRootlessEnv is "true" or "false" and names the mode the CI matrix started the service in.
const proofRootlessEnv = "MCHARBOR_PODMAN_ROOTLESS"

// wantRootless reads the matrix mode; set is false when the variable is absent or not a boolean.
func wantRootless(v string) (want, set bool) {
	switch v {
	case "true":
		return true, true
	case "false":
		return false, true
	}
	return false, false
}

func proofClient(t *testing.T) (*client.Client, string) {
	t.Helper()
	host := os.Getenv(proofHostEnv)
	if host == "" {
		t.Skip(proofHostEnv + " not set")
	}
	cli, err := client.New(client.WithHost(host))
	if err != nil {
		t.Fatalf("client: %v", err)
	}
	t.Cleanup(func() {
		if err := cli.Close(); err != nil {
			t.Logf("close client: %v", err)
		}
	})
	return cli, host
}

// TestPodmanProof exercises the Moby SDK calls McHarbor depends on against a real Podman service.
func TestPodmanProof(t *testing.T) {
	cli, host := proofClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	const image = "docker.io/library/alpine:3.20"
	name := "mcharbor-proof-ctr"
	var id string

	t.Run("ping and version negotiation", func(t *testing.T) {
		p, err := cli.Ping(ctx, client.PingOptions{})
		if err != nil {
			t.Fatalf("Ping: %v", err)
		}
		t.Logf("ping api=%s os=%s", p.APIVersion, p.OSType)
	})
	t.Run("runtime detection", func(t *testing.T) {
		info, err := ProbeRuntime(ctx, cli)
		if err != nil {
			t.Fatalf("ProbeRuntime: %v", err)
		}
		t.Logf("runtime=%+v", info)
		if info.Runtime != RuntimePodman {
			t.Fatalf("runtime = %q", info.Runtime)
		}
		if want, set := wantRootless(os.Getenv(proofRootlessEnv)); set && info.Rootless != want {
			t.Fatalf("rootless = %v, the matrix started the service with %v", info.Rootless, want)
		}
	})
	t.Run("info", func(t *testing.T) {
		r, err := cli.Info(ctx, client.InfoOptions{})
		if err != nil {
			t.Fatalf("Info: %v", err)
		}
		t.Logf("info: server=%s os=%s driver=%s secopts=%v swarm=%q", r.Info.ServerVersion, r.Info.OperatingSystem, r.Info.Driver, r.Info.SecurityOptions, r.Info.Swarm.LocalNodeState)
	})
	t.Run("image pull", func(t *testing.T) {
		rc, err := cli.ImagePull(ctx, image, client.ImagePullOptions{})
		if err != nil {
			t.Fatalf("ImagePull: %v", err)
		}
		if err := rc.Wait(ctx); err != nil {
			t.Fatalf("pull wait: %v", err)
		}
		closeLog(t, rc)
	})
	t.Run("image short name pull", func(t *testing.T) {
		rc, err := cli.ImagePull(ctx, "busybox:1.36", client.ImagePullOptions{})
		if err != nil {
			t.Logf("short-name pull refused: %v", err)
			return
		}
		if err := rc.Wait(ctx); err != nil {
			t.Logf("short-name pull wait: %v", err)
		}
		closeLog(t, rc)
	})
	t.Run("image list inspect", func(t *testing.T) {
		l, err := cli.ImageList(ctx, client.ImageListOptions{})
		if err != nil || len(l.Items) == 0 {
			t.Fatalf("ImageList: %v (%d)", err, len(l.Items))
		}
		if _, err := cli.ImageInspect(ctx, image); err != nil {
			t.Fatalf("ImageInspect: %v", err)
		}
	})
	t.Run("distribution inspect", func(t *testing.T) {
		if _, err := cli.DistributionInspect(ctx, image, client.DistributionInspectOptions{}); err != nil {
			t.Logf("DistributionInspect: %v", err)
		}
	})
	t.Run("network create list", func(t *testing.T) {
		if _, err := cli.NetworkCreate(ctx, "mcharbor-proof-net", client.NetworkCreateOptions{}); err != nil {
			t.Fatalf("NetworkCreate: %v", err)
		}
		l, err := cli.NetworkList(ctx, client.NetworkListOptions{})
		if err != nil {
			t.Fatalf("NetworkList: %v", err)
		}
		names := []string{}
		for _, n := range l.Items {
			names = append(names, n.Name)
		}
		t.Logf("networks: %v", names)
	})
	t.Run("volume create list", func(t *testing.T) {
		if _, err := cli.VolumeCreate(ctx, client.VolumeCreateOptions{Name: "mcharbor-proof-vol"}); err != nil {
			t.Fatalf("VolumeCreate: %v", err)
		}
		l, err := cli.VolumeList(ctx, client.VolumeListOptions{})
		if err != nil || len(l.Items) == 0 {
			t.Fatalf("VolumeList: %v", err)
		}
	})
	t.Run("container create start inspect", func(t *testing.T) {
		res, err := cli.ContainerCreate(ctx, client.ContainerCreateOptions{
			Name:       name,
			Config:     &container.Config{Image: image, Cmd: []string{"sh", "-c", "echo hello-proof; sleep 600"}},
			HostConfig: &container.HostConfig{LogConfig: container.LogConfig{Type: "k8s-file"}},
		})
		if err != nil {
			t.Fatalf("ContainerCreate: %v", err)
		}
		id = res.ID
		if _, err := cli.ContainerStart(ctx, id, client.ContainerStartOptions{}); err != nil {
			t.Fatalf("ContainerStart: %v", err)
		}
		insp, err := cli.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
		if err != nil {
			t.Fatalf("ContainerInspect: %v", err)
		}
		t.Logf("inspect: name=%q state=%v health=%v netmode=%v", insp.Container.Name, insp.Container.State.Status, insp.Container.State.Health, insp.Container.HostConfig.NetworkMode)
	})
	t.Run("container list", func(t *testing.T) {
		l, err := cli.ContainerList(ctx, client.ContainerListOptions{All: true})
		if err != nil || len(l.Items) == 0 {
			t.Fatalf("ContainerList: %v", err)
		}
	})
	t.Run("logs", func(t *testing.T) {
		time.Sleep(time.Second)
		rc, err := cli.ContainerLogs(ctx, id, client.ContainerLogsOptions{ShowStdout: true, ShowStderr: true})
		if err != nil {
			t.Fatalf("ContainerLogs: %v", err)
		}
		defer closeLog(t, rc)
		b, err := io.ReadAll(rc)
		if err != nil {
			t.Fatalf("reading logs: %v", err)
		}
		if !strings.Contains(string(b), "hello-proof") {
			t.Fatalf("logs = %q", b)
		}
	})
	t.Run("stats one shot", func(t *testing.T) {
		r, err := cli.ContainerStats(ctx, id, client.ContainerStatsOptions{Stream: false})
		if err != nil {
			if strings.Contains(err.Error(), "cgroup") {
				t.Skipf("stats unavailable on this rig (no cgroup in a nested container): %v", err)
			}
			t.Fatalf("ContainerStats: %v", err)
		}
		defer closeLog(t, r.Body)
		var m map[string]any
		if err := json.NewDecoder(r.Body).Decode(&m); err != nil {
			t.Fatalf("stats decode: %v", err)
		}
		t.Logf("stats keys present: cpu=%v mem=%v net=%v", m["cpu_stats"] != nil, m["memory_stats"] != nil, m["networks"] != nil)
	})
	t.Run("exec create detached inspect", func(t *testing.T) {
		ex, err := cli.ExecCreate(ctx, id, client.ExecCreateOptions{Cmd: []string{"sh", "-c", "exit 3"}, AttachStdout: true})
		if err != nil {
			t.Fatalf("ExecCreate: %v", err)
		}
		if _, err := cli.ExecStart(ctx, ex.ID, client.ExecStartOptions{Detach: true}); err != nil {
			t.Fatalf("ExecStart: %v", err)
		}
		time.Sleep(time.Second)
		in, err := cli.ExecInspect(ctx, ex.ID, client.ExecInspectOptions{})
		if err != nil {
			t.Fatalf("ExecInspect: %v", err)
		}
		if in.ExitCode != 3 {
			t.Fatalf("exit code = %d", in.ExitCode)
		}
	})
	t.Run("exec attach raw status", func(t *testing.T) {
		ex, err := cli.ExecCreate(ctx, id, client.ExecCreateOptions{Cmd: []string{"sh"}, TTY: true, AttachStdin: true, AttachStdout: true, AttachStderr: true})
		if err != nil {
			t.Fatalf("ExecCreate: %v", err)
		}
		status, ctype, out := rawExecStart(t, strings.TrimPrefix(host, "tcp://"), ex.ID)
		t.Logf("exec start answered %q content-type=%q first-output=%q", status, ctype, out)
	})
	t.Run("rename stop restart remove", func(t *testing.T) {
		if _, err := cli.ContainerRename(ctx, id, client.ContainerRenameOptions{NewName: name + "-r"}); err != nil {
			t.Fatalf("rename: %v", err)
		}
		timeout := 1
		if _, err := cli.ContainerStop(ctx, id, client.ContainerStopOptions{Timeout: &timeout}); err != nil {
			t.Fatalf("stop: %v", err)
		}
		if _, err := cli.ContainerStart(ctx, id, client.ContainerStartOptions{}); err != nil {
			t.Fatalf("restart start: %v", err)
		}
		if _, err := cli.ContainerRemove(ctx, id, client.ContainerRemoveOptions{Force: true}); err != nil {
			t.Fatalf("remove: %v", err)
		}
	})
	t.Run("events", func(t *testing.T) {
		ectx, ecancel := context.WithTimeout(ctx, 20*time.Second)
		defer ecancel()
		if _, err := cli.ContainerRemove(ctx, "mcharbor-proof-ev", client.ContainerRemoveOptions{Force: true}); err != nil {
			t.Logf("no stale events container: %v", err)
		}
		stream := cli.Events(ectx, client.EventsListOptions{})
		done := make(chan struct{})
		defer func() { <-done }()
		go func() {
			defer close(done)
			time.Sleep(time.Second)
			r, err := cli.ContainerCreate(ctx, client.ContainerCreateOptions{Name: "mcharbor-proof-ev", Config: &container.Config{Image: image, Cmd: []string{"true"}}})
			if err != nil {
				return
			}
			if _, err := cli.ContainerStart(ctx, r.ID, client.ContainerStartOptions{}); err != nil {
				t.Logf("events start: %v", err)
			}
			time.Sleep(time.Second)
			if _, err := cli.ContainerRemove(ctx, r.ID, client.ContainerRemoveOptions{Force: true}); err != nil {
				t.Logf("events remove: %v", err)
			}
		}()
		actions := []string{}
		for {
			select {
			case ev := <-stream.Messages:
				actions = append(actions, string(ev.Type)+"/"+string(ev.Action))
				if string(ev.Action) == "die" || len(actions) > 12 {
					t.Logf("events: %v", actions)
					return
				}
			case err := <-stream.Err:
				t.Fatalf("events: %v (%v)", err, actions)
			case <-ectx.Done():
				t.Fatalf("no die event, got %v", actions)
			}
		}
	})
	t.Run("cleanup", func(t *testing.T) {
		if _, err := cli.NetworkRemove(ctx, "mcharbor-proof-net", client.NetworkRemoveOptions{}); err != nil {
			t.Logf("network remove: %v", err)
		}
		if _, err := cli.VolumeRemove(ctx, "mcharbor-proof-vol", client.VolumeRemoveOptions{}); err != nil {
			t.Logf("volume remove: %v", err)
		}
	})
}

func rawExecStart(t *testing.T, addr, execID string) (status, ctype, firstOut string) {
	t.Helper()
	conn, err := net.DialTimeout("tcp", addr, 10*time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer closeLog(t, conn)
	body := `{"Detach":false,"Tty":true}`
	if _, err := fmt.Fprintf(conn, "POST /exec/%s/start HTTP/1.1\r\nHost: docker\r\nContent-Type: application/json\r\nConnection: Upgrade\r\nUpgrade: tcp\r\nContent-Length: %d\r\n\r\n%s", execID, len(body), body); err != nil {
		t.Fatalf("write: %v", err)
	}
	rd := bufio.NewReader(conn)
	resp, err := http.ReadResponse(rd, nil) //nolint:bodyclose // the body is the raw hijacked stream, closed with conn
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	if _, err := fmt.Fprint(conn, "echo proof-$((1+1))\n"); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := conn.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 256)
	n, readErr := rd.Read(buf)
	if readErr != nil && n == 0 {
		t.Fatalf("read: %v", readErr)
	}
	return resp.Status, resp.Header.Get("Content-Type"), string(buf[:n])
}

func closeLog(t *testing.T, c io.Closer) {
	t.Helper()
	if err := c.Close(); err != nil {
		t.Logf("close: %v", err)
	}
}

func TestWantRootlessReadsOnlyTheTwoMatrixValues(t *testing.T) {
	for in, w := range map[string][2]bool{"true": {true, true}, "false": {false, true}, "": {false, false}, "yes": {false, false}} {
		if got, set := wantRootless(in); got != w[0] || set != w[1] {
			t.Errorf("wantRootless(%q) = (%v, %v), want (%v, %v)", in, got, set, w[0], w[1])
		}
	}
}
