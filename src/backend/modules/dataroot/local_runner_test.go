// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/container"

	coreagent "github.com/therealmcsparrow/mcharbor/core/agent"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
)

const envLocal = "env-local"

func TestHelperContainerIsConfined(t *testing.T) {
	args := runnerArgs(OpValidate, helperHostRoot, installKindNative, []string{"/var/lib/mcharbor"}, "")
	cfg, host, err := helperConfig("sha256:abc", args, []byte(`{"path":"/srv/$(id)"}`), "")
	if err != nil {
		t.Fatal(err)
	}
	if host.Privileged || !slices.Equal(host.CapDrop, []string{"ALL"}) || host.NetworkMode != "none" || !host.ReadonlyRootfs {
		t.Fatalf("helper is not confined: %+v", host)
	}
	if !slices.Contains(host.SecurityOpt, "no-new-privileges") || host.PidMode != "" {
		t.Fatalf("helper security options: %+v", host)
	}
	for _, c := range host.CapAdd {
		if !slices.Contains(helperCaps, c) {
			t.Fatalf("unexpected capability %s", c)
		}
	}
	if !slices.Equal(host.Binds, []string{"/:/host:ro"}) {
		t.Fatalf("validate binds = %v, want only the host read-only", host.Binds)
	}
	if strings.Contains(strings.Join(cfg.Entrypoint, " "), "$(id)") {
		t.Fatalf("the body must never reach the script: %v", cfg.Entrypoint)
	}
	wantEntry := append([]string{"/bin/sh", "-c", helperScript, helperBinaryDir + "/mcharbor-agent-linux-" + runtime.GOARCH}, args...)
	if !slices.Equal(cfg.Entrypoint, wantEntry) || !slices.Contains(cfg.Env, helperBodyEnv+`={"path":"/srv/$(id)"}`) {
		t.Fatalf("entrypoint and body: %v %v", cfg.Entrypoint, cfg.Env)
	}

	_, host, err = helperConfig("sha256:abc", nil, nil, "/srv/data")
	if err != nil || !slices.Equal(host.Binds, []string{"/:/host:ro", "/srv/data:/srv/data:rw"}) {
		t.Fatalf("mkdir binds = %v, %v; want the root writable only at its own path, beside the read-only host", host.Binds, err)
	}
	for _, bad := range []string{"srv", "/srv/../etc", "/srv/a:/x", "/srv,a"} {
		if _, _, err := helperConfig("sha256:abc", nil, nil, bad); err == nil {
			t.Fatalf("writable root %q accepted", bad)
		}
	}
	if _, _, err := helperConfig("", nil, nil, ""); !errors.Is(err, ErrLocalUnsupported) {
		t.Fatalf("no image: %v", err)
	}
}

func TestRunnerOutputCarriesTheAgentsRefusal(t *testing.T) {
	body, err := decodeRunnerOutput([]byte(`{"op":"validate","body":{"resolved":"/srv"}}` + "\n"))
	if err != nil || string(body) != `{"resolved":"/srv"}` {
		t.Fatalf("body = %s, %v", body, err)
	}
	_, err = decodeRunnerOutput([]byte(`{"errorCode":"denied_path","error":"no"}`))
	var agentErr *coreagent.DataRootError
	if !errors.As(err, &agentErr) || agentErr.Code != "denied_path" {
		t.Fatalf("err = %v", err)
	}
	if _, err := decodeRunnerOutput([]byte("panic: boom")); err == nil {
		t.Fatal("garbage output accepted")
	}
}

func TestRunnerArgsFollowTheAgentsOneShotContract(t *testing.T) {
	got := runnerArgs(OpValidate, "/host", installKindNative, []string{"/var/lib/mcharbor", "relative"}, "")
	want := []string{"dataroot", "validate", "--host-root", "/host", "--install-kind", "native", "--deny", "/var/lib/mcharbor"}
	if !slices.Equal(got, want) {
		t.Fatalf("validate argv = %v, want %v", got, want)
	}
	got = runnerArgs(OpMkdir, "/", installKindNative, nil, "/srv/data")
	want = []string{"dataroot", "mkdir", "--host-root", "/", "--install-kind", "native", "--root", "/srv/data"}
	if !slices.Equal(got, want) {
		t.Fatalf("mkdir argv = %v, want %v", got, want)
	}
	if root, err := rootOf(OpMkdir, []byte(`{"root":"/srv/data","rel":"web"}`)); err != nil || root != "/srv/data" {
		t.Fatalf("mkdir root = %q, %v", root, err)
	}
	if root, err := rootOf(OpValidate, []byte(`{"path":"/x"}`)); err != nil || root != "" {
		t.Fatalf("validate root = %q, %v", root, err)
	}
}

func TestHostSourceOfMapsTheDataDirToItsBind(t *testing.T) {
	mounts := []container.MountPoint{
		{Type: "bind", Source: "/opt/mcharbor", Destination: "/app"},
		{Type: "bind", Source: "/srv/mcharbor-data", Destination: "/app/data"},
	}
	if got := hostSourceOf(mounts, "/app/data"); got != "/srv/mcharbor-data" {
		t.Fatalf("got %q, want the most specific bind", got)
	}
	if got := hostSourceOf(mounts, "/app/data/stacks"); got != "/srv/mcharbor-data/stacks" {
		t.Fatalf("got %q", got)
	}
	if got := hostSourceOf(mounts, "/elsewhere"); got != "/elsewhere" {
		t.Fatalf("got %q", got)
	}
}

func TestLocalValidationNeedsTheRootAtTheSamePathInMcHarbor(t *testing.T) {
	pass, err := json.Marshal(coreagent.DataRootPayload{Body: json.RawMessage(`{"resolved":"/srv/data","ok":true,"errors":[],"warnings":[]}`)})
	if err != nil {
		t.Fatal(err)
	}
	identical := []container.MountPoint{{Type: "bind", Source: "/srv", Destination: "/srv"}}
	out, err := requireSelfMount(pass, identical)
	if err != nil || string(out) != string(pass) {
		t.Fatalf("an identical bind must pass unchanged: %s, %v", out, err)
	}
	for name, mounts := range map[string][]container.MountPoint{
		"no bind":        nil,
		"different path": {{Type: "bind", Source: "/srv", Destination: "/data"}},
		"volume":         {{Type: "volume", Source: "/srv", Destination: "/srv"}},
		"other source":   {{Type: "bind", Source: "/mnt/elsewhere", Destination: "/srv"}},
	} {
		out, err := requireSelfMount(pass, mounts)
		if err != nil {
			t.Fatal(err)
		}
		body, err := decodeRunnerOutput(out)
		if err != nil {
			t.Fatal(err)
		}
		var res ValidateResult
		if err := json.Unmarshal(body, &res); err != nil {
			t.Fatal(err)
		}
		if res.OK || len(res.Errors) != 1 || res.Errors[0].Code != "not_mounted_in_agent" {
			t.Fatalf("%s: %+v", name, res)
		}
	}
}

// nativeFixture is a hostRunner on a root-run native McHarbor whose exec only records its argv.
func nativeFixture(info daemonInfo, infoErr error, engineID string, engineErr error, hostname string) (*hostRunner, *[][]string) {
	var argv [][]string
	h := &hostRunner{
		dataDir:  "/var/lib/mcharbor",
		binary:   func() string { return "/app/agent-local/mcharbor-agent-linux-amd64" },
		euid:     func() int { return 0 },
		info:     func(context.Context, string) (daemonInfo, error) { return info, infoErr },
		engineID: func(string) (string, error) { return engineID, engineErr },
		hostname: func() (string, error) { return hostname, nil },
		exec: func(_ context.Context, _ string, args []string, _ []byte) ([]byte, error) {
			argv = append(argv, args)
			return []byte(`{"op":"validate","body":{}}`), nil
		},
	}
	return h, &argv
}

func TestNativeRunnerDeniesTheDockerRootDir(t *testing.T) {
	h, argv := nativeFixture(daemonInfo{ID: "ENGINE-1", Name: "nas", DockerRootDir: "/data/docker"}, nil, "ENGINE-1\n", nil, "other")
	if _, err := h.runNative(context.Background(), envLocal, OpValidate, []byte(`{"path":"/srv"}`)); err != nil {
		t.Fatal(err)
	}
	want := runnerArgs(OpValidate, "/", installKindNative, []string{"/var/lib/mcharbor", "/data/docker"}, "")
	if len(*argv) != 1 || !slices.Equal((*argv)[0], want) {
		t.Fatalf("argv = %v, want %v", *argv, want)
	}
}

func TestNativeRunnerRefusesAnotherHostsDaemon(t *testing.T) {
	cases := map[string]*hostRunner{}
	cases["engine id differs"], _ = nativeFixture(daemonInfo{ID: "ENGINE-1", Name: "nas", DockerRootDir: "/var/lib/docker"}, nil, "ENGINE-2", nil, "nas")
	cases["no daemon info"], _ = nativeFixture(daemonInfo{}, errors.New("dial unix: no such file"), "", nil, "nas")
	cases["no engine id, other hostname"], _ = nativeFixture(daemonInfo{ID: "E", Name: "docker-desktop", DockerRootDir: "/var/lib/docker"}, nil, "", fs.ErrNotExist, "nas")
	cases["unreadable engine id"], _ = nativeFixture(daemonInfo{ID: "E", Name: "nas", DockerRootDir: "/var/lib/docker"}, nil, "", fs.ErrPermission, "nas")
	cases["relative docker root"], _ = nativeFixture(daemonInfo{ID: "E", Name: "nas", DockerRootDir: "docker"}, nil, "E", nil, "nas")
	for name, h := range cases {
		ran := false
		inner := h.exec
		h.exec = func(ctx context.Context, bin string, args []string, in []byte) ([]byte, error) {
			ran = true
			return inner(ctx, bin, args, in)
		}
		_, err := h.runNative(context.Background(), envLocal, OpValidate, []byte(`{"path":"/srv"}`))
		if !errors.Is(err, ErrDaemonNotLocal) || ran {
			t.Errorf("%s: err = %v, ran = %v; want ErrDaemonNotLocal before any exec", name, err, ran)
		}
	}
	h, argv := nativeFixture(daemonInfo{ID: "E", Name: "NAS", DockerRootDir: "/var/lib/docker"}, nil, "", fs.ErrNotExist, "nas")
	if _, err := h.runNative(context.Background(), envLocal, OpValidate, []byte(`{}`)); err != nil || len(*argv) != 1 {
		t.Fatalf("an old daemon without engine-id on this hostname: %v, %v", err, *argv)
	}
}

func TestDaemonNotLocalHasItsOwnCode(t *testing.T) {
	run := func(context.Context, string, []byte) ([]byte, error) {
		return nil, fmt.Errorf("checking: %w", ErrDaemonNotLocal)
	}
	_, err := call[ValidateResult](context.Background(), run, OpValidate, ValidateBody{Path: "/srv"})
	var refusal *Refusal
	if !errors.As(err, &refusal) || refusal.Code != ErrDataRootDaemonNotLocal || refusal.Status != http.StatusConflict {
		t.Fatalf("err = %v", err)
	}
	for _, lang := range []i18n.Lang{i18n.EN, i18n.NL, i18n.DE, i18n.ES, i18n.FR, i18n.PT} {
		if dataRootMessages[lang][ErrDataRootDaemonNotLocal] == "" {
			t.Fatalf("%s has no %s text", ErrDataRootDaemonNotLocal, lang)
		}
	}
}

func TestHelperDeniesTheDockerRootOrWarnsItIsUnknown(t *testing.T) {
	mounts := []container.MountPoint{{Type: "bind", Source: "/srv/mcharbor-data", Destination: "/app/data"}}
	got := helperArgs(OpValidate, mounts, "/app/data", "/mnt/cache/docker", "")
	want := append(runnerArgs(OpValidate, helperHostRoot, installKindNative, []string{"/srv/mcharbor-data", "/mnt/cache/docker"}, ""), "--no-write-probe")
	if !slices.Equal(got, want) {
		t.Fatalf("argv = %v, want %v", got, want)
	}
	if got := helperArgs(OpValidate, mounts, "/app/data", "", ""); slices.Contains(got, "") || len(got) != len(want)-2 {
		t.Fatalf("unknown Docker root argv = %v", got)
	}
	body, err := withDockerRootUnknown([]byte(`{"resolved":"/srv","ok":true,"errors":[],"warnings":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	var res ValidateResult
	if err := json.Unmarshal(body, &res); err != nil {
		t.Fatal(err)
	}
	if !res.OK || len(res.Warnings) != 1 || res.Warnings[0].Code != CheckDockerRootUnknown {
		t.Fatalf("validation = %+v, want one docker_root_unknown warning", res)
	}
}

// TestMkdirHelperVerifiesTheBoundRootFirst is sec B1 for mkdir: Docker follows a symlinked bind
// source, so the agent must prove the writable root is the folder /host<root> names (dev/inode,
// no symlink) before it creates anything, and create at the root's own path, not through /host.
func TestMkdirHelperVerifiesTheBoundRootFirst(t *testing.T) {
	mounts := []container.MountPoint{{Type: "bind", Source: "/srv/mcharbor-data", Destination: "/app/data"}}
	got := helperArgs(OpMkdir, mounts, "/app/data", "/var/lib/docker", "/srv/data")
	want := []string{"dataroot", "mkdir", "--host-root", "/", "--install-kind", "native",
		"--deny", "/srv/mcharbor-data", "--deny", "/var/lib/docker", "--root", "/srv/data",
		"--bind-origin", "/host", "--verify-bind", "/srv/data"}
	if !slices.Equal(got, want) {
		t.Fatalf("mkdir argv = %v, want %v", got, want)
	}
	if got := helperArgs(OpValidate, mounts, "/app/data", "", ""); slices.Contains(got, "--verify-bind") || got[3] != "/host" {
		t.Fatalf("validate argv = %v: it reads the host view and binds nothing writable", got)
	}
}
