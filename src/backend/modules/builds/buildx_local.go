// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	coreagent "github.com/therealmcsparrow/mcharbor/core/agent"
	"github.com/therealmcsparrow/mcharbor/core/procenv"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

const (
	// buildxBuilderName is the docker-container builder every run shares, the same name the
	// agent uses: the default docker driver cannot export a manifest list.
	buildxBuilderName      = "mcharbor-builder"
	buildxProbeTimeout     = 5 * time.Second
	buildxBootstrapTimeout = 5 * time.Minute
)

// dockerRunner runs one docker CLI command; tests swap in a fake so no daemon is touched.
type dockerRunner func(ctx context.Context, args, env []string, stdin io.Reader, out io.Writer) error

func execDocker(ctx context.Context, args, env []string, stdin io.Reader, out io.Writer) error {
	cmd := exec.CommandContext(ctx, "docker", args...) //nolint:gosec // G204: fixed binary; argv is built from validated fields and carries no secret
	cmd.Env = env
	cmd.Stdin = stdin
	cmd.Stdout = out
	cmd.Stderr = out
	cmd.WaitDelay = 5 * time.Second
	return cmd.Run()
}

// localBuildx runs docker buildx in the McHarbor container against a local socket builder.
type localBuildx struct {
	dockerHost   string
	buildxConfig string
	// tmpDir parents the per-run workspace; empty is the system temp directory.
	tmpDir string
	docker dockerRunner
	// builder names the buildx builder; empty is the shared buildxBuilderName, and only tests
	// that must not touch the real one set it.
	builder string
}

func (l *localBuildx) builderName() string {
	if l.builder != "" {
		return l.builder
	}
	return buildxBuilderName
}

func (l *localBuildx) remote() bool { return false }

func (l *localBuildx) baseEnv() []string {
	env := make([]string, 0, 16)
	for _, kv := range procenv.Child(os.Environ()) {
		key, _, _ := strings.Cut(kv, "=")
		switch strings.ToUpper(key) {
		case "DOCKER_HOST", "DOCKER_CONFIG", "BUILDX_CONFIG", "DOCKER_CONTEXT":
			continue
		}
		env = append(env, kv)
	}
	return append(env, "DOCKER_HOST="+l.dockerHost)
}

func (l *localBuildx) ready(ctx context.Context) error {
	probeCtx, cancel := context.WithTimeout(ctx, buildxProbeTimeout)
	defer cancel()
	if err := l.docker(probeCtx, []string{"buildx", "version"}, l.baseEnv(), nil, io.Discard); err != nil {
		return fmt.Errorf("%w: docker buildx is not available in the McHarbor container: %w", ErrMultiPlatformUnsupported, err)
	}
	return nil
}

func localFailure(code string, err error) *coreagent.BuildxPayload {
	return &coreagent.BuildxPayload{ErrorCode: code, Error: err.Error()}
}

// run builds and pushes. The workspace holding DOCKER_CONFIG is removed on every path,
// so a registry login never outlives the run or touches the host's own ~/.docker.
func (l *localBuildx) run(ctx context.Context, p coreagent.BuildxPayload, contextTar string, onOutput func(string)) (*coreagent.BuildxPayload, error) {
	work, err := os.MkdirTemp(l.tmpDir, "mcharbor-buildx-*")
	if err != nil {
		return localFailure(coreagent.BuildxErrBuilderFailed, fmt.Errorf("creating the build workspace: %w", err)), nil
	}
	defer closeutil.RemoveAll(work)

	ctxDir := filepath.Join(work, "context")
	if err := extractContext(contextTar, ctxDir); err != nil {
		return localFailure(coreagent.BuildxErrContextRejected, err), nil
	}
	configDir := filepath.Join(work, "docker-config")
	if err := writeDockerConfig(configDir, p.Auths); err != nil {
		return localFailure(coreagent.BuildxErrBuilderFailed, err), nil
	}
	if err := os.MkdirAll(l.buildxConfig, 0o700); err != nil {
		return localFailure(coreagent.BuildxErrBuilderFailed, fmt.Errorf("creating BUILDX_CONFIG: %w", err)), nil
	}
	env := buildxEnv(l.baseEnv(), configDir, l.buildxConfig, p.BuildArgs)

	available, err := l.ensureBuilder(ctx, env)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return localFailure(coreagent.BuildxErrBuilderFailed, err), nil
	}
	for _, want := range p.Platforms {
		if !slices.Contains(available, want) {
			return localFailure(coreagent.BuildxErrPlatformUnsupported,
				fmt.Errorf("the builder cannot build %s (it offers %s); install QEMU binfmt for it", want, strings.Join(available, ", "))), nil
		}
	}

	metadata := filepath.Join(work, "metadata.json")
	err = l.docker(ctx, buildxArgv(l.builderName(), p, filepath.Join(ctxDir, filepath.FromSlash(p.Dockerfile)), metadata, ctxDir), env, nil, outputWriter(onOutput))
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return localFailure(coreagent.BuildxErrBuilderFailed, fmt.Errorf("docker buildx build: %w", err)), nil
	}
	return &coreagent.BuildxPayload{Success: true, Digest: readBuildxDigest(metadata)}, nil
}

// ensureBuilder bootstraps the shared builder and returns the platforms it can build. Only a
// builder that will not bootstrap is created: a stopped one fails a plain inspect as well, and
// creating it again fails because the name is taken. Losing a create race to a concurrent run
// is fine, since the second bootstrap then finds the other run's builder.
func (l *localBuildx) ensureBuilder(ctx context.Context, env []string) ([]string, error) {
	name := l.builderName()
	bootstrap := func() (string, error) {
		bootCtx, cancel := context.WithTimeout(ctx, buildxBootstrapTimeout)
		defer cancel()
		var out bytes.Buffer
		err := l.docker(bootCtx, []string{"buildx", "inspect", "--bootstrap", name}, env, nil, &out)
		return out.String(), err
	}
	if out, err := bootstrap(); err == nil {
		return parseBuildxPlatforms(out), nil
	}
	probeCtx, cancel := context.WithTimeout(ctx, buildxProbeTimeout)
	createErr := l.docker(probeCtx, []string{"buildx", "create", "--name", name, "--driver", "docker-container"}, env, nil, io.Discard)
	cancel()
	out, err := bootstrap()
	switch {
	case err == nil:
		return parseBuildxPlatforms(out), nil
	case createErr != nil:
		return nil, fmt.Errorf("creating the %s builder: %w (bootstrapping it: %w)", name, createErr, err)
	default:
		return nil, fmt.Errorf("bootstrapping the %s builder: %w", name, err)
	}
}

// buildxEnv adds the per-run config directories and the build-arg values: argv carries
// only --build-arg NAME, and docker reads the value from here.
func buildxEnv(base []string, dockerConfig, buildxConfig string, buildArgs map[string]string) []string {
	env := make([]string, 0, len(base)+len(buildArgs)+2)
	for _, kv := range base {
		key, _, _ := strings.Cut(kv, "=")
		if _, shadowed := buildArgs[key]; !shadowed {
			env = append(env, kv)
		}
	}
	env = append(env, "DOCKER_CONFIG="+dockerConfig, "BUILDX_CONFIG="+buildxConfig)
	for _, name := range slices.Sorted(mapKeys(buildArgs)) {
		env = append(env, name+"="+buildArgs[name])
	}
	return env
}

func buildxArgv(builder string, p coreagent.BuildxPayload, dockerfile, metadata, ctxDir string) []string {
	args := []string{
		"buildx", "build", "--builder", builder, "--progress=plain",
		"--platform", strings.Join(p.Platforms, ","), "-f", dockerfile, "--push", "--metadata-file", metadata,
	}
	if p.Target != "" {
		args = append(args, "--target", p.Target)
	}
	if p.NoCache {
		args = append(args, "--no-cache")
	}
	for _, tag := range p.Tags {
		args = append(args, "-t", tag)
	}
	for _, key := range slices.Sorted(mapKeys(p.Labels)) {
		args = append(args, "--label", key+"="+p.Labels[key])
	}
	for _, name := range slices.Sorted(mapKeys(p.BuildArgs)) {
		args = append(args, "--build-arg", name)
	}
	return append(args, ctxDir)
}

func mapKeys(m map[string]string) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// writeDockerConfig writes a 0700 DOCKER_CONFIG holding only the run's logins.
func writeDockerConfig(dir string, auths map[string]coreagent.BuildxAuth) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("creating DOCKER_CONFIG: %w", err)
	}
	type entry struct {
		Auth string `json:"auth"`
	}
	cfg := struct {
		Auths map[string]entry `json:"auths"`
	}{Auths: map[string]entry{}}
	for host, login := range auths {
		key := host
		switch host {
		case "docker.io", "index.docker.io", "registry-1.docker.io":
			key = "https://index.docker.io/v1/"
		}
		cfg.Auths[key] = entry{Auth: base64.StdEncoding.EncodeToString([]byte(login.Username + ":" + login.Password))}
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("encoding DOCKER_CONFIG: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), raw, 0o600); err != nil {
		return fmt.Errorf("writing DOCKER_CONFIG: %w", err)
	}
	return nil
}

// extractContext unpacks the run's own context.tar into dir through an os.Root, so no
// name or symlink in it can write outside dir even though the tar writer already checked.
func extractContext(tarPath, dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("creating the context directory: %w", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("opening the context directory: %w", err)
	}
	defer func() { closeutil.Report(root.Close(), "context root") }()
	f, err := os.Open(tarPath) //nolint:gosec // the run's own staged context under the data directory
	if err != nil {
		return fmt.Errorf("opening the build context: %w", err)
	}
	defer func() { closeutil.Report(f.Close(), "context.tar") }()
	tr := tar.NewReader(f)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("reading the build context: %w", err)
		}
		name := path.Clean(hdr.Name)
		if !filepath.IsLocal(filepath.FromSlash(name)) {
			return fmt.Errorf("%w: %s", ErrContextEscape, hdr.Name)
		}
		if parent := path.Dir(name); parent != "." {
			if err := root.MkdirAll(parent, 0o700); err != nil {
				return fmt.Errorf("creating %s: %w", parent, err)
			}
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := root.MkdirAll(name, 0o700); err != nil {
				return fmt.Errorf("creating %s: %w", name, err)
			}
		case tar.TypeSymlink:
			if err := root.Symlink(hdr.Linkname, name); err != nil {
				return fmt.Errorf("linking %s: %w", name, err)
			}
		case tar.TypeReg:
			if err := writeRootFile(root, name, fs.FileMode(hdr.Mode).Perm()|0o600, tr); err != nil {
				return err
			}
		}
	}
}

func writeRootFile(root *os.Root, name string, mode fs.FileMode, r io.Reader) error {
	out, err := root.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_EXCL, mode)
	if err != nil {
		return fmt.Errorf("creating %s: %w", name, err)
	}
	_, copyErr := io.Copy(out, r) //nolint:gosec // G110: the tar was written by this run under contextLimits
	closeErr := out.Close()
	if copyErr != nil {
		return fmt.Errorf("writing %s: %w", name, copyErr)
	}
	if closeErr != nil {
		return fmt.Errorf("writing %s: %w", name, closeErr)
	}
	return nil
}

// outputWriter hands each write of the CLI's plain progress to onOutput.
type outputWriter func(string)

func (w outputWriter) Write(p []byte) (int, error) {
	w(string(p))
	return len(p), nil
}

// parseBuildxPlatforms reads the Platforms lines of `buildx inspect`, including wrapped
// continuation lines, and drops the "*" buildx puts on the native ones.
func parseBuildxPlatforms(out string) []string {
	var platforms []string
	inList := false
	for _, line := range strings.Split(out, "\n") {
		trimmed := strings.TrimSpace(line)
		rest, isHeader := strings.CutPrefix(trimmed, "Platforms:")
		switch {
		case isHeader:
			inList = true
		case inList && trimmed != "" && !strings.Contains(trimmed, ":"):
			rest = trimmed
		default:
			inList = false
			continue
		}
		for _, p := range strings.Split(rest, ",") {
			p = strings.TrimSuffix(strings.TrimSpace(p), "*")
			if p != "" && !slices.Contains(platforms, p) {
				platforms = append(platforms, p)
			}
		}
	}
	return platforms
}

func readBuildxDigest(metadata string) string {
	raw, err := os.ReadFile(metadata) //nolint:gosec // the run's own workspace
	if err != nil {
		return ""
	}
	var meta map[string]any
	if json.Unmarshal(raw, &meta) != nil {
		return ""
	}
	digest, _ := meta["containerimage.digest"].(string)
	return digest
}
