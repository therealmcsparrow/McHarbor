// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/api/types/container"
	dockerclient "github.com/moby/moby/client"

	coreagent "github.com/therealmcsparrow/mcharbor/core/agent"
	coredocker "github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// ErrLocalUnsupported reports a local environment whose host the runner cannot reach: McHarbor
// is not on Linux, runs natively without root, ships no agent binary, or its container is not
// on the environment's daemon.
var ErrLocalUnsupported = errors.New("the local environment cannot run data-root ops")

// ErrDaemonNotLocal refuses a native local op whose socket daemon cannot be shown to be this host's:
// the root would be checked on this machine and used by a daemon somewhere else.
var ErrDaemonNotLocal = errors.New("the environment's docker daemon is not on McHarbor's host")

// CheckDockerRootUnknown is the validation warning a local helper adds when the daemon's
// DockerRootDir could not be read, so the root was not checked against it.
const CheckDockerRootUnknown = "docker_root_unknown"

// daemonInfoTimeout bounds the daemon info call, as every Docker SDK call is bounded.
const daemonInfoTimeout = 30 * time.Second

// localTimeout bounds one local op, the helper container's start and removal included.
const localTimeout = 60 * time.Second

// helperBinaryDir is where the image puts the bundled agent (docker/Dockerfile, WORKDIR /app).
const helperBinaryDir = "/app/agent-bin"

// helperHostRoot is where the helper container sees the host's / (read-only).
const helperHostRoot = "/host"

// helperBodyEnv carries the op body into the helper container; it is never interpolated into the script.
const helperBodyEnv = "MCHARBOR_DATAROOT_BODY"

// helperScript feeds the body to the bundled agent on stdin; $0 is the binary and "$@" the
// argv runnerArgs built, so nothing from a request is ever parsed by the shell.
const helperScript = `printf '%s' "$` + helperBodyEnv + `" | "$0" "$@"`

// Install kinds the agent's one-shot runner accepts.
const (
	installKindNative    = "native"
	installKindContainer = "container"
)

// helperCaps is the capability set the helper keeps after dropping everything: enough to read
// root-owned trees, probe-write and create a folder, nothing to load modules or reach the network.
var helperCaps = []string{"CHOWN", "DAC_OVERRIDE", "DAC_READ_SEARCH", "FOWNER", "FSETID"}

// LocalRunner runs one data-root op on the host McHarbor itself runs on, with the same agent
// code a remote agent runs (README 6.4): the reply is the op's body, a refusal a *coreagent.DataRootError.
type LocalRunner interface {
	Run(ctx context.Context, envID, op string, body []byte) ([]byte, error)
}

// hostRunner is the LocalRunner: an exec of the bundled agent binary when McHarbor runs natively,
// a one-shot helper container from McHarbor's own image when it runs in a container.
type hostRunner struct {
	pool        *coredocker.ClientPool
	dataDir     string
	inContainer func() bool
	binary      func() string
	euid        func() int
	info        func(ctx context.Context, envID string) (daemonInfo, error)
	engineID    func(dockerRoot string) (string, error)
	hostname    func() (string, error)
	exec        func(ctx context.Context, bin string, args []string, stdin []byte) ([]byte, error)
	// container runs one helper and returns its stdout; nil is runHelperContainer.
	container func(ctx context.Context, cli *dockerclient.Client, cfg *container.Config, hostCfg *container.HostConfig) ([]byte, error)
}

// helperRun starts one more helper on the daemon the current op already reached.
type helperRun func(cfg *container.Config, hostCfg *container.HostConfig) ([]byte, error)

// daemonInfo is what the runner needs from the environment's daemon: who it is and where it keeps its data.
type daemonInfo struct {
	ID            string
	Name          string
	DockerRootDir string
}

// NewLocalRunner returns the runner for socket environments; pool reaches the environment's daemon,
// on which a containerised McHarbor must find its own container, and dataDir (McHarbor's own data)
// is denied as a root the way an agent denies its DataDir.
func NewLocalRunner(pool *coredocker.ClientPool, dataDir string) LocalRunner {
	if abs, err := filepath.Abs(dataDir); err == nil {
		dataDir = filepath.ToSlash(abs)
	}
	h := &hostRunner{
		pool: pool, dataDir: dataDir, inContainer: runsInContainer, binary: nativeBinary,
		euid: os.Geteuid, engineID: readEngineID, hostname: os.Hostname, exec: execAgent, container: runHelperContainer,
	}
	h.info = h.daemonInfo
	return h
}

// daemonInfo reads the environment daemon's identity and DockerRootDir.
func (h *hostRunner) daemonInfo(ctx context.Context, envID string) (daemonInfo, error) {
	if h.pool == nil {
		return daemonInfo{}, fmt.Errorf("%w: no docker pool", ErrLocalUnsupported)
	}
	cli, err := h.pool.GetContext(ctx, envID)
	if err != nil {
		return daemonInfo{}, fmt.Errorf("docker client for %s: %w", envID, err)
	}
	ctx, cancel := context.WithTimeout(ctx, daemonInfoTimeout)
	defer cancel()
	res, err := cli.Info(ctx, dockerclient.InfoOptions{})
	if err != nil {
		return daemonInfo{}, fmt.Errorf("docker info for %s: %w", envID, err)
	}
	return daemonInfo{ID: res.Info.ID, Name: res.Info.Name, DockerRootDir: res.Info.DockerRootDir}, nil
}

// readEngineID reads the engine-id file the daemon keeps in its DockerRootDir (Docker 20.10+).
func readEngineID(dockerRoot string) (string, error) {
	data, err := os.ReadFile(filepath.Join(dockerRoot, "engine-id")) //nolint:gosec // G304: DockerRootDir from the daemon, read-only
	return string(data), err
}

// confirmLocalDaemon proves info's daemon runs on this host: its DockerRootDir here holds an
// engine-id equal to the daemon's ID. A daemon too old to write one is matched on hostname.
func (h *hostRunner) confirmLocalDaemon(info daemonInfo) error {
	if info.ID == "" || !path.IsAbs(info.DockerRootDir) {
		return fmt.Errorf("%w: the daemon reports no ID or DockerRootDir", ErrDaemonNotLocal)
	}
	id, err := h.engineID(info.DockerRootDir)
	switch {
	case err == nil:
		if strings.TrimSpace(id) != info.ID {
			return fmt.Errorf("%w: engine-id under %s names another daemon", ErrDaemonNotLocal, info.DockerRootDir)
		}
		return nil
	case errors.Is(err, fs.ErrNotExist):
		name, herr := h.hostname()
		if herr != nil || info.Name == "" || !strings.EqualFold(name, info.Name) {
			return fmt.Errorf("%w: no engine-id and the daemon's name %q is not this host's", ErrDaemonNotLocal, info.Name)
		}
		return nil
	}
	return fmt.Errorf("%w: reading engine-id: %w", ErrDaemonNotLocal, err)
}

// execAgent runs the bundled binary with body on stdin; stdout is the reply even when it exits non-zero.
func execAgent(ctx context.Context, bin string, args []string, body []byte) ([]byte, error) {
	cmd := exec.CommandContext(ctx, bin, args...) //nolint:gosec // G204: bin is the bundled agent, args built by runnerArgs
	cmd.Stdin = bytes.NewReader(body)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil && stdout.Len() == 0 {
		return nil, fmt.Errorf("running the agent's dataroot: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return stdout.Bytes(), nil
}

// runnerArgs is the agent's one-shot contract: mcharbor-agent dataroot <validate|mkdir>
// --host-root <dir> --install-kind <k> --deny <path>... [--root <root>]; mkdir refuses without --root.
func runnerArgs(op, hostRoot, installKind string, deny []string, root string) []string {
	args := []string{"dataroot", op, "--host-root", hostRoot, "--install-kind", installKind}
	for _, d := range deny {
		if path.IsAbs(d) {
			args = append(args, "--deny", d)
		}
	}
	if root != "" {
		args = append(args, "--root", root)
	}
	return args
}

// rootOf returns mkdir's root, the only op body the runner itself reads.
func rootOf(op string, body []byte) (string, error) {
	if op != OpMkdir {
		return "", nil
	}
	var mk MkdirBody
	if err := json.Unmarshal(body, &mk); err != nil {
		return "", fmt.Errorf("decoding the mkdir body: %w", err)
	}
	return mk.Root, nil
}

// Run executes op and decodes the subcommand's reply envelope. config is answered here: no agent
// process lives on McHarbor's host to keep it, so McHarbor writes the file the one-shot agent reads.
func (h *hostRunner) Run(ctx context.Context, envID, op string, body []byte) ([]byte, error) {
	if op == OpConfig {
		return h.writeConfig(body)
	}
	if runtime.GOOS != "linux" {
		return nil, fmt.Errorf("%w: McHarbor runs on %s", ErrLocalUnsupported, runtime.GOOS)
	}
	ctx, cancel := context.WithTimeout(ctx, localTimeoutFor(op))
	defer cancel()
	var out []byte
	var err error
	dockerRootKnown := true
	if h.inContainer() {
		out, dockerRootKnown, err = h.runHelper(ctx, envID, op, body)
	} else {
		out, err = h.runNative(ctx, envID, op, body)
	}
	if err != nil {
		return nil, err
	}
	reply, err := decodeRunnerOutput(out)
	if err != nil || dockerRootKnown || op != OpValidate {
		return reply, err
	}
	return withDockerRootUnknown(reply)
}

// withDockerRootUnknown adds the docker_root_unknown warning to a validation body, so the admin
// acknowledges that the root was not checked against Docker's own data.
func withDockerRootUnknown(body []byte) ([]byte, error) {
	var res ValidateResult
	if err := json.Unmarshal(body, &res); err != nil {
		return nil, fmt.Errorf("decoding the local validation: %w", err)
	}
	res.Warnings = append(res.Warnings, Check{Code: CheckDockerRootUnknown})
	out, err := json.Marshal(res)
	if err != nil {
		return nil, fmt.Errorf("encoding the local validation: %w", err)
	}
	return out, nil
}

// runNative execs the bundled binary directly; it needs root, as the agent does, and a socket daemon
// proven to be this host's, since the path is checked here and used by that daemon.
func (h *hostRunner) runNative(ctx context.Context, envID, op string, body []byte) ([]byte, error) {
	if h.euid() != 0 {
		return nil, fmt.Errorf("%w: McHarbor runs natively without root", ErrLocalUnsupported)
	}
	bin := h.binary()
	if bin == "" {
		return nil, fmt.Errorf("%w: no bundled agent binary for linux/%s", ErrLocalUnsupported, runtime.GOARCH)
	}
	info, err := h.info(ctx, envID)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrDaemonNotLocal, err)
	}
	if err := h.confirmLocalDaemon(info); err != nil {
		return nil, err
	}
	root, err := rootOf(op, body)
	if err != nil {
		return nil, err
	}
	args := runnerArgs(op, "/", installKindNative, []string{h.dataDir, info.DockerRootDir}, root)
	if journalOp(op) {
		args = append(args, "--data-dir", h.dataDir)
	}
	return h.exec(ctx, bin, args, body)
}

// helperArgs is the helper's argv: McHarbor's data mapped to its host folder, and the daemon's
// DockerRootDir (a host path already) when it is known. A validation sees the host read-only, so it
// skips the write probe; finishValidate probes in a second helper once every other check passed.
// mkdir creates in its root bound at its own path, which the agent first proves is /host<root>.
func helperArgs(op string, mounts []container.MountPoint, dataDir, dockerRoot, root string) []string {
	deny := []string{hostSourceOf(mounts, dataDir)}
	if dockerRoot != "" {
		deny = append(deny, dockerRoot)
	}
	if op == OpMkdir && root != "" {
		return append(runnerArgs(op, "/", installKindNative, deny, root), "--bind-origin", helperHostRoot, "--verify-bind", root)
	}
	args := runnerArgs(op, helperHostRoot, installKindNative, deny, root)
	if op == OpValidate {
		args = append(args, "--no-write-probe")
	}
	return args
}

// runHelper runs the op in a helper container on the environment's daemon, which must be the one
// McHarbor's own container runs on, or the path checked would be another host's. The bool reports
// whether the daemon's DockerRootDir was known and denied.
func (h *hostRunner) runHelper(ctx context.Context, envID, op string, body []byte) ([]byte, bool, error) {
	if h.pool == nil {
		return nil, false, fmt.Errorf("%w: no docker pool", ErrLocalUnsupported)
	}
	cli, err := h.pool.GetContext(ctx, envID)
	if err != nil {
		return nil, false, fmt.Errorf("docker client for %s: %w", envID, err)
	}
	self, err := coredocker.CurrentMcHarborContainer(ctx, cli)
	if err != nil {
		return nil, false, fmt.Errorf("%w: McHarbor's container is not on this environment's daemon: %w", ErrLocalUnsupported, err)
	}
	root, err := rootOf(op, body)
	if err != nil {
		return nil, false, err
	}
	dockerRoot := ""
	if info, err := h.info(ctx, envID); err != nil {
		closeutil.Report(err, "data-root: daemon info")
	} else if path.IsAbs(info.DockerRootDir) {
		dockerRoot = info.DockerRootDir
	}
	known := dockerRoot != ""
	var cfg *container.Config
	var hostCfg *container.HostConfig
	if op == OpPlan || journalOp(op) {
		cfg, hostCfg, err = h.moveHelper(self.Image, op, body, self.Mounts, dockerRoot)
	} else {
		// The helper reads the host through /host, so it checks the host path as a native agent would;
		// whether McHarbor's own container sees the root at the same path is checked here, from its mounts.
		args := helperArgs(op, self.Mounts, h.dataDir, dockerRoot, root)
		cfg, hostCfg, err = helperConfig(self.Image, args, body, root)
	}
	if err != nil {
		return nil, known, err
	}
	runContainer := h.container
	if runContainer == nil {
		runContainer = runHelperContainer
	}
	run := func(cfg *container.Config, hostCfg *container.HostConfig) ([]byte, error) {
		return runContainer(ctx, cli, cfg, hostCfg)
	}
	out, err := run(cfg, hostCfg)
	if err != nil {
		return nil, known, fmt.Errorf("data-root helper %s: %w", op, err)
	}
	switch op {
	case OpValidate:
		if out, err = requireSelfMount(out, self.Mounts); err != nil {
			return nil, known, err
		}
		out, err = finishValidate(out, self.Image, run)
		return out, known, err
	case OpPlan:
		_, to, err := h.moveRoots(op, body)
		if err != nil {
			return nil, known, err
		}
		out, err = planThroughput(out, to, self.Image, run)
		return out, known, err
	}
	return out, known, nil
}

// runHelperContainer creates, starts and waits for one helper, removes it on every path out, and
// returns what it wrote to stdout; a helper that wrote nothing is an error carrying its stderr.
func runHelperContainer(ctx context.Context, cli *dockerclient.Client, cfg *container.Config, hostCfg *container.HostConfig) ([]byte, error) {
	created, err := cli.ContainerCreate(ctx, dockerclient.ContainerCreateOptions{Config: cfg, HostConfig: hostCfg})
	if err != nil {
		return nil, fmt.Errorf("creating the data-root helper: %w", err)
	}
	defer removeHelper(ctx, cli, created.ID)
	if _, err := cli.ContainerStart(ctx, created.ID, dockerclient.ContainerStartOptions{}); err != nil {
		return nil, fmt.Errorf("starting the data-root helper: %w", err)
	}
	wait := cli.ContainerWait(ctx, created.ID, dockerclient.ContainerWaitOptions{Condition: container.WaitConditionNotRunning})
	select {
	case <-wait.Result:
	case err := <-wait.Error:
		if err != nil {
			return nil, fmt.Errorf("waiting for the data-root helper: %w", err)
		}
	case <-ctx.Done():
		return nil, fmt.Errorf("data-root helper: %w", ctx.Err())
	}
	logs, err := cli.ContainerLogs(ctx, created.ID, dockerclient.ContainerLogsOptions{ShowStdout: true, ShowStderr: true})
	if err != nil {
		return nil, fmt.Errorf("reading the data-root helper output: %w", err)
	}
	defer func() { closeutil.Report(logs.Close(), "logs") }()
	var stdout, stderr bytes.Buffer
	if _, err := stdcopy.StdCopy(&stdout, &stderr, io.LimitReader(logs, 4<<20)); err != nil {
		return nil, fmt.Errorf("demultiplexing the data-root helper output: %w", err)
	}
	if stdout.Len() == 0 {
		return nil, fmt.Errorf("wrote no reply: %s", strings.TrimSpace(stderr.String()))
	}
	return stdout.Bytes(), nil
}

// CheckWriteProbePending is the warning a helper's read-only validation leaves (--no-write-probe);
// finishValidate always removes it, replacing it with the probe helper's own finding.
const CheckWriteProbePending = "write_probe_pending"

// probeHelperConfig is the second phase of a local check: the host's / read-only at /host and
// exactly root read-write at its own path, which the agent proves is /host<root> (same dev and
// inode, no symlink) before it writes; throughput adds the plan's timed probe.
func probeHelperConfig(image, root string, throughput bool) (*container.Config, *container.HostConfig, error) {
	if image == "" {
		return nil, nil, fmt.Errorf("%w: McHarbor's image is unknown", ErrLocalUnsupported)
	}
	if !bindablePath(root) || root == "/" {
		return nil, nil, fmt.Errorf("%w: %q", ErrInvalidName, root)
	}
	body, err := json.Marshal(ProbeBody{Path: root, Throughput: throughput})
	if err != nil {
		return nil, nil, fmt.Errorf("encoding the probe body: %w", err)
	}
	args := append(runnerArgs(OpProbe, "/", installKindNative, nil, ""), "--bind-origin", helperHostRoot, "--verify-bind", root)
	cfg, hostCfg := helperContainer(image, args, body, []string{"/:" + helperHostRoot + ":ro", root + ":" + root + ":rw"})
	return cfg, hostCfg, nil
}

// runProbe runs the probe helper on root and decodes its answer; an agent refusal (root_mismatch
// when the root was swapped between the phases) comes back as a finding, not an error.
func runProbe(image, root string, throughput bool, run helperRun) (ProbeResult, error) {
	cfg, hostCfg, err := probeHelperConfig(image, root, throughput)
	if err != nil {
		return ProbeResult{}, err
	}
	out, err := run(cfg, hostCfg)
	if err != nil {
		return ProbeResult{}, fmt.Errorf("data-root probe helper: %w", err)
	}
	body, err := decodeRunnerOutput(out)
	var refusal *coreagent.DataRootError
	if errors.As(err, &refusal) {
		return ProbeResult{Errors: []Check{{Code: refusal.Code, Detail: root}}}, nil
	}
	if err != nil {
		return ProbeResult{}, err
	}
	var res ProbeResult
	if err := json.Unmarshal(body, &res); err != nil {
		return ProbeResult{}, fmt.Errorf("decoding the probe reply: %w", err)
	}
	return res, nil
}

// finishValidate completes a helper's read-only validation: a root that passed every other check
// is probed in a second helper that mounts only its resolved path writable; a refused one never is.
func finishValidate(phase1 []byte, image string, run helperRun) ([]byte, error) {
	var reply coreagent.DataRootPayload
	if err := json.Unmarshal(bytes.TrimSpace(phase1), &reply); err != nil || reply.ErrorCode != "" {
		return phase1, nil //nolint:nilerr // decodeRunnerOutput reports a malformed or refused reply itself
	}
	var res ValidateResult
	if err := json.Unmarshal(reply.Body, &res); err != nil {
		return phase1, nil //nolint:nilerr // decodeRunnerOutput reports a malformed body itself
	}
	pending := slices.ContainsFunc(res.Warnings, func(c Check) bool { return c.Code == CheckWriteProbePending })
	res.Warnings = slices.DeleteFunc(res.Warnings, func(c Check) bool { return c.Code == CheckWriteProbePending })
	if res.OK && pending {
		probe, err := runProbe(image, res.Resolved, false, run)
		if err != nil {
			return nil, err
		}
		if len(probe.Errors) > 0 {
			res.OK = false
			res.Errors = append(res.Errors, probe.Errors...)
		}
	}
	body, err := json.Marshal(res)
	if err != nil {
		return nil, fmt.Errorf("encoding the validation: %w", err)
	}
	reply.Body = body
	return json.Marshal(reply)
}

// planThroughput measures the new root's write speed in a probe helper after the read-only plan
// helper answered; the root was validated by both phases just before, and a failed probe leaves
// the throughput at zero ("not measured"), as the agent does itself.
func planThroughput(plan []byte, to, image string, run helperRun) ([]byte, error) {
	var reply coreagent.DataRootPayload
	if err := json.Unmarshal(bytes.TrimSpace(plan), &reply); err != nil || reply.ErrorCode != "" {
		return plan, nil //nolint:nilerr // decodeRunnerOutput reports a malformed or refused reply itself
	}
	var res PlanResult
	if err := json.Unmarshal(reply.Body, &res); err != nil {
		return plan, nil //nolint:nilerr // decodeRunnerOutput reports a malformed body itself
	}
	probe, err := runProbe(image, to, true, run)
	if err != nil {
		return nil, err
	}
	if len(probe.Errors) > 0 {
		return plan, nil
	}
	res.ThroughputBps = probe.ThroughputBps
	body, err := json.Marshal(res)
	if err != nil {
		return nil, fmt.Errorf("encoding the plan: %w", err)
	}
	reply.Body = body
	return json.Marshal(reply)
}

// hostSourceOf maps a path inside McHarbor's container to the host folder bound there, so the
// helper denies McHarbor's data on the host; a path on no bind is returned unchanged.
func hostSourceOf(mounts []container.MountPoint, inside string) string {
	best, src := "", inside
	for _, m := range mounts {
		d := strings.TrimSuffix(m.Destination, "/")
		if m.Source == "" || (inside != d && !strings.HasPrefix(inside, d+"/")) || len(d) <= len(best) {
			continue
		}
		best, src = d, path.Join(m.Source, strings.TrimPrefix(inside, d))
	}
	return src
}

// requireSelfMount adds not_mounted_in_agent to a passing validation whose resolved root McHarbor's
// own container does not see at the identical path; local stacks would write somewhere else otherwise.
func requireSelfMount(out []byte, mounts []container.MountPoint) ([]byte, error) {
	var reply coreagent.DataRootPayload
	if err := json.Unmarshal(bytes.TrimSpace(out), &reply); err != nil || reply.ErrorCode != "" {
		return out, nil //nolint:nilerr // decodeRunnerOutput reports a malformed or refused reply itself
	}
	var res ValidateResult
	if err := json.Unmarshal(reply.Body, &res); err != nil || !res.OK {
		return out, nil //nolint:nilerr // decodeRunnerOutput reports a malformed body itself
	}
	for _, m := range mounts {
		d := strings.TrimSuffix(m.Destination, "/")
		if m.Type == "bind" && m.Source == m.Destination && (res.Resolved == d || strings.HasPrefix(res.Resolved, d+"/")) {
			return out, nil
		}
	}
	res.OK = false
	res.Errors = append(res.Errors, Check{Code: "not_mounted_in_agent", Detail: res.Resolved})
	body, err := json.Marshal(res)
	if err != nil {
		return nil, fmt.Errorf("encoding the validation: %w", err)
	}
	reply.Body = body
	return json.Marshal(reply)
}

// helperConfig builds the helper container: McHarbor's own image, the bundled agent run with args,
// every capability dropped but helperCaps, no network, a read-only root filesystem, the host's /
// read-only at /host, and only writableRoot (mkdir's root) read-write at its own path. Docker follows
// a symlinked bind source, so the agent checks that bind against /host before it writes (sec B1).
func helperConfig(image string, args []string, body []byte, writableRoot string) (*container.Config, *container.HostConfig, error) {
	if image == "" {
		return nil, nil, fmt.Errorf("%w: McHarbor's image is unknown", ErrLocalUnsupported)
	}
	binds := []string{"/:" + helperHostRoot + ":ro"}
	if writableRoot != "" {
		if !path.IsAbs(writableRoot) || path.Clean(writableRoot) != writableRoot || strings.ContainsAny(writableRoot, ":,") {
			return nil, nil, fmt.Errorf("%w: %q", ErrInvalidName, writableRoot)
		}
		binds = append(binds, writableRoot+":"+writableRoot+":rw")
	}
	cfg, hostCfg := helperContainer(image, args, body, binds)
	return cfg, hostCfg, nil
}

// helperContainer is the confined helper every op runs in, with binds as its only mounts.
func helperContainer(image string, args []string, body []byte, binds []string) (*container.Config, *container.HostConfig) {
	bin := helperBinaryDir + "/mcharbor-agent-linux-" + runtime.GOARCH
	cfg := &container.Config{
		Image:      image,
		Entrypoint: append([]string{"/bin/sh", "-c", helperScript, bin}, args...),
		Cmd:        []string{},
		Env:        []string{helperBodyEnv + "=" + string(body)},
		User:       "0:0",
		Labels:     map[string]string{coredocker.HelperLabel: "data-root"},
	}
	hostCfg := &container.HostConfig{
		Binds:          binds,
		CapDrop:        []string{"ALL"},
		CapAdd:         helperCaps,
		NetworkMode:    "none",
		ReadonlyRootfs: true,
		SecurityOpt:    []string{"no-new-privileges"},
	}
	return cfg, hostCfg
}

// removeHelper removes the helper even when ctx already ended, so a dropped request never leaves it behind.
func removeHelper(parent context.Context, cli *dockerclient.Client, id string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), 30*time.Second)
	defer cancel()
	if _, err := cli.ContainerRemove(ctx, id, dockerclient.ContainerRemoveOptions{Force: true}); err != nil {
		closeutil.Report(err, "data-root helper removal")
	}
}

// decodeRunnerOutput reads the dataroot subcommand's stdout: one DataRootPayload, the same
// envelope a remote agent answers with, so a refusal carries the same closed errorCode.
func decodeRunnerOutput(out []byte) ([]byte, error) {
	var reply coreagent.DataRootPayload
	if err := json.Unmarshal(bytes.TrimSpace(out), &reply); err != nil {
		return nil, fmt.Errorf("decoding the local data-root reply: %w", err)
	}
	if reply.ErrorCode != "" {
		return nil, &coreagent.DataRootError{Code: reply.ErrorCode, Message: reply.Error}
	}
	return reply.Body, nil
}

// runsInContainer reports whether McHarbor itself runs in a container, which decides whether its
// own filesystem is the host's.
func runsInContainer() bool {
	if _, err := os.Stat("/.dockerenv"); err == nil {
		return true
	}
	data, err := os.ReadFile("/proc/1/cgroup")
	if err != nil {
		return false
	}
	body := string(data)
	return strings.Contains(body, "docker") || strings.Contains(body, "containerd") || strings.Contains(body, "kubepods")
}

// nativeBinary finds the bundled agent for this host's architecture: the locally built folder
// first, as the agent module serves it, then the release's own copy.
func nativeBinary() string {
	name := "mcharbor-agent-linux-" + runtime.GOARCH
	for _, dir := range []string{"agent-local", "agent-bin"} {
		p := filepath.Join(dir, name)
		if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
			return p
		}
	}
	return ""
}

// localTimeoutFor bounds one local op: a plan walks every folder and writes the probe, and a copy,
// verify or delete runs as long as the data takes, the agent transport's 12 h cap included.
func localTimeoutFor(op string) time.Duration {
	switch op {
	case OpPlan:
		return planTimeout
	case OpCopy, OpVerify, OpDelete:
		return moveOpTimeout
	}
	return localTimeout
}

// journalOp reports the ops that read or write the move journal and so need --data-dir.
func journalOp(op string) bool {
	switch op {
	case OpCopy, OpVerify, OpSeal, OpSwitched, OpDelete, OpRollback, OpJournal:
		return true
	}
	return false
}

// localMaxPreviousRoots bounds the roots history as the agent bounds its own.
const localMaxPreviousRoots = 16

// localConfig is <data-dir>/dataroot/config.json as the agent code reads it: the current root and
// the roots before it, oldest first; a move may copy only from one of those into Root.
type localConfig struct {
	Root       string   `json:"root"`
	GraceHours int      `json:"graceHours"`
	Previous   []string `json:"previous,omitempty"`
}

// configPath is the agent code's config under McHarbor's data dir; the move helper sees it there too.
func (h *hostRunner) configPath() string { return path.Join(h.dataDir, "dataroot", "config.json") }

// writeConfig records body's root as current, the root it replaces joining the history, and
// answers as the agent's config op does. The file is replaced atomically and synced.
func (h *hostRunner) writeConfig(body []byte) ([]byte, error) {
	var in ConfigBody
	if err := json.Unmarshal(body, &in); err != nil {
		return nil, fmt.Errorf("decoding the config body: %w", err)
	}
	if in.Root != "" && !bindablePath(in.Root) {
		return nil, fmt.Errorf("%w: %q", ErrInvalidName, in.Root)
	}
	file := filepath.FromSlash(h.configPath())
	var cur localConfig
	raw, err := os.ReadFile(file) //nolint:gosec // G304: a fixed name under McHarbor's own data dir
	switch {
	case err == nil:
		if err := json.Unmarshal(raw, &cur); err != nil {
			return nil, fmt.Errorf("decoding the local data-root config: %w", err)
		}
	case !errors.Is(err, fs.ErrNotExist):
		return nil, fmt.Errorf("reading the local data-root config: %w", err)
	}
	next := localConfig{Root: in.Root, GraceHours: in.GraceHours, Previous: nextPreviousRoots(cur.Previous, cur.Root, in.Root)}
	out, err := json.Marshal(next)
	if err != nil {
		return nil, fmt.Errorf("encoding the local data-root config: %w", err)
	}
	if err := writeFileSynced(file, out); err != nil {
		return nil, err
	}
	return json.Marshal(ConfigResult{Active: in.Root != "", Resolved: in.Root})
}

// nextPreviousRoots is prev after the root moves from cur to next, the agent's own rule: cur joins
// the end, next leaves (it is current again), and only the newest localMaxPreviousRoots stay.
func nextPreviousRoots(prev []string, cur, next string) []string {
	out := make([]string, 0, len(prev)+1)
	for _, p := range prev {
		if p != next && p != cur && p != "" {
			out = append(out, p)
		}
	}
	if cur != "" && cur != next {
		out = append(out, cur)
	}
	if len(out) > localMaxPreviousRoots {
		out = out[len(out)-localMaxPreviousRoots:]
	}
	return out
}

// writeFileSynced replaces file with data through a synced temporary file and a rename, so a crash
// leaves the old config or the new one, never half of either.
func writeFileSynced(file string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return fmt.Errorf("creating the local data-root folder: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(file), ".config-*.json")
	if err != nil {
		return fmt.Errorf("writing the local data-root config: %w", err)
	}
	defer func() { closeutil.Report(os.Remove(tmp.Name()), "data-root config temp") }()
	if _, err := tmp.Write(data); err != nil {
		closeutil.Report(tmp.Close(), "data-root config temp")
		return fmt.Errorf("writing the local data-root config: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		closeutil.Report(tmp.Close(), "data-root config temp")
		return fmt.Errorf("syncing the local data-root config: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("closing the local data-root config: %w", err)
	}
	if err := os.Rename(tmp.Name(), file); err != nil {
		return fmt.Errorf("replacing the local data-root config: %w", err)
	}
	return nil
}

// journalDir is where the agent code keeps the local journal (<data-dir>/dataroot/journal). The
// helper gets it at this same path, so McHarbor reads what the helper wrote without translating paths.
func (h *hostRunner) journalDir() string { return path.Join(h.dataDir, "dataroot", "journal") }

// moveRoots names the two roots op works on: from the body for plan and copy, otherwise from the
// item's local journal record, since verify, seal, delete and rollback carry only the item's ids.
// An item the journal does not hold needs no root: the agent code answers it from the journal alone.
func (h *hostRunner) moveRoots(op string, body []byte) (string, string, error) {
	switch op {
	case OpPlan:
		var b PlanBody
		if err := json.Unmarshal(body, &b); err != nil {
			return "", "", fmt.Errorf("decoding the plan body: %w", err)
		}
		return b.From, b.To, nil
	case OpCopy:
		var b CopyBody
		if err := json.Unmarshal(body, &b); err != nil {
			return "", "", fmt.Errorf("decoding the copy body: %w", err)
		}
		return b.From, b.To, nil
	case OpJournal:
		return "", "", nil
	}
	var ref MoveRef
	if err := json.Unmarshal(body, &ref); err != nil {
		return "", "", fmt.Errorf("decoding the %s body: %w", op, err)
	}
	if !journalID(ref.MoveID) || !journalID(ref.ItemID) {
		return "", "", fmt.Errorf("%w: bad move or item id", ErrInvalidName)
	}
	raw, err := os.ReadFile(filepath.Join(filepath.FromSlash(h.journalDir()), ref.MoveID, ref.ItemID+".json")) //nolint:gosec // G304: ids checked to [A-Za-z0-9_-], beneath the journal folder
	if errors.Is(err, fs.ErrNotExist) {
		return "", "", nil
	}
	if err != nil {
		return "", "", fmt.Errorf("reading the local journal of %s: %w", ref.ItemID, err)
	}
	var j JournalItem
	if err := json.Unmarshal(raw, &j); err != nil {
		return "", "", fmt.Errorf("decoding the local journal of %s: %w", ref.ItemID, err)
	}
	return j.From, j.To, nil
}

// journalID accepts an id as the host mints them (xid), the same rule the agent applies.
func journalID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	return strings.IndexFunc(id, func(c rune) bool {
		return (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '_' && c != '-'
	}) < 0
}

// moveHelper builds the helper for plan and the move ops (§ 6.4): both roots bound at identical
// paths and read from "/", so the paths the agent code journals are host paths; a plan binds both
// read-only and skips the probe writes, which planThroughput makes in a probe helper. The move ops
// also get the journal folder, at the path McHarbor itself reads it.
func (h *hostRunner) moveHelper(image, op string, body []byte, mounts []container.MountPoint, dockerRoot string) (*container.Config, *container.HostConfig, error) {
	if image == "" {
		return nil, nil, fmt.Errorf("%w: McHarbor's image is unknown", ErrLocalUnsupported)
	}
	from, to, err := h.moveRoots(op, body)
	if err != nil {
		return nil, nil, err
	}
	binds, err := moveBinds(op, from, to, hostSourceOf(mounts, h.journalDir()), h.journalDir())
	if err != nil {
		return nil, nil, err
	}
	deny := []string{hostSourceOf(mounts, h.dataDir)}
	if dockerRoot != "" {
		deny = append(deny, dockerRoot)
	}
	args := append(runnerArgs(op, "/", installKindNative, deny, ""), verifyBindArgs(from, to)...)
	if op == OpPlan {
		// Both roots are bound read-only for a plan; planThroughput probes the new one afterwards.
		args = append(args, "--no-write-probe")
	}
	if journalOp(op) {
		if err := os.MkdirAll(filepath.FromSlash(h.journalDir()), 0o700); err != nil {
			return nil, nil, fmt.Errorf("creating the local move journal: %w", err)
		}
		args = append(args, "--data-dir", h.dataDir)
	}
	if journalOp(op) {
		if bind, ok := h.configBind(mounts); ok {
			binds = append(binds, bind)
		}
	}
	cfg, hostCfg := helperContainer(image, args, body, binds)
	return cfg, hostCfg, nil
}

// configBind binds McHarbor's config.json read-only at the path --data-dir names inside the
// helper. Without one there is none to bind: Docker would create a folder in its place, and the
// agent code refuses a move without a config anyway.
func (h *hostRunner) configBind(mounts []container.MountPoint) (string, bool) {
	cfg := h.configPath()
	st, err := os.Stat(filepath.FromSlash(cfg))
	if err != nil || !st.Mode().IsRegular() {
		return "", false
	}
	src := hostSourceOf(mounts, cfg)
	if !bindablePath(src) || !bindablePath(cfg) {
		return "", false
	}
	return src + ":" + cfg + ":ro", true
}

// verifyBindArgs asks the agent code to prove, before the op, that each bound root is the directory
// /host<root> names when opened without following a symlink (same st_dev and st_ino). Docker
// resolves a symlinked bind source, so a root swapped for a link would otherwise be copied into
// or deleted from wherever it points (sec B1). It runs on every op, since every op re-binds.
func verifyBindArgs(from, to string) []string {
	if from == "" && to == "" {
		return nil
	}
	return []string{"--bind-origin", helperHostRoot, "--verify-bind", from, "--verify-bind", to}
}

// moveBinds lists the helper's mounts for op: the host's / read-only at /host (what the bound roots
// are checked against), the roots at identical paths (both read-only for a plan) and, for a move
// op, the journal; every path must be one a bind spec cannot misread.
func moveBinds(op, from, to, journalHost, journalDir string) ([]string, error) {
	binds := []string{"/:" + helperHostRoot + ":ro"}
	if journalOp(op) {
		for _, p := range []string{journalHost, journalDir} {
			if !bindablePath(p) {
				return nil, fmt.Errorf("%w: %q", ErrInvalidName, p)
			}
		}
		binds = append(binds, journalHost+":"+journalDir+":rw")
	}
	if from == "" && to == "" {
		return binds, nil
	}
	if !bindablePath(from) || !bindablePath(to) || from == "/" || to == "/" {
		return nil, fmt.Errorf("%w: %q, %q", ErrInvalidName, from, to)
	}
	mode := "rw"
	if op == OpPlan {
		mode = "ro"
	}
	return append(binds, from+":"+from+":"+mode, to+":"+to+":"+mode), nil
}

func bindablePath(p string) bool {
	return path.IsAbs(p) && path.Clean(p) == p && !strings.ContainsAny(p, ":,")
}
