// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"archive/tar"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/gorilla/websocket"

	"github.com/therealmcsparrow/mcharbor-agent/internal/errlog"
)

// dockerCommand builds every docker CLI invocation buildx and the capability probes make;
// tests swap it for a fake so no real daemon is touched.
var dockerCommand = func(ctx context.Context, args ...string) *exec.Cmd {
	return exec.CommandContext(ctx, "docker", args...)
}

const (
	// buildxBuilderName is the docker-container builder every run shares: the default
	// docker driver cannot export a manifest list.
	buildxBuilderName      = "mcharbor-builder"
	buildxMaxPlatforms     = 8
	buildxFrameBytes       = 32 * 1024
	buildxFrameInterval    = 250 * time.Millisecond
	buildxOutputBacklog    = 1 << 20
	buildxDefaultDeadline  = 60 * time.Minute
	buildxMaxDeadline      = 6 * time.Hour
	buildxMaxContextBytes  = 4 << 30
	buildxProbeTimeout     = 5 * time.Second
	buildxBootstrapTimeout = 5 * time.Minute
	buildxErrorTailBytes   = 2000
	buildxTruncatedNote    = "[output truncated]\n"
)

var (
	buildxPlatformRe  = regexp.MustCompile(`^[a-z0-9]+/[a-z0-9_]+(/[a-z0-9]+)?$`)
	buildxTagRe       = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/@-]{0,254}$`)
	buildxTargetRe    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
	buildxLabelKeyRe  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,254}$`)
	buildxArgNameRe   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,127}$`)
	buildxRegistryRe  = regexp.MustCompile(`^[A-Za-z0-9.-]+(:[0-9]{1,5})?$`)
	buildxSHA256Re    = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)
	errBuildxRejected = errors.New("buildx request rejected")
)

// buildxReservedEnv are names a build arg may not take: its value goes into the docker
// process environment, and these would change what that process loads, trusts or reaches.
var buildxReservedEnv = []string{
	"PATH", "HOME", "USER", "SHELL", "IFS", "PWD", "TMPDIR", "TMP", "TEMP",
	"SSL_CERT_FILE", "SSL_CERT_DIR", "GODEBUG", "GOGC", "GOMAXPROCS", "GOMEMLIMIT", "GOTRACEBACK",
	"HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY", "ALL_PROXY", "EXPERIMENTAL_BUILDKIT_SOURCE_POLICY",
}

var buildxReservedEnvPrefixes = []string{"LD_", "DYLD_", "DOCKER_", "BUILDX_", "BUILDKIT_", "XDG_", "OTEL_"}

func buildxArgReserved(name string) bool {
	upper := strings.ToUpper(name)
	if slices.Contains(buildxReservedEnv, upper) {
		return true
	}
	for _, prefix := range buildxReservedEnvPrefixes {
		if strings.HasPrefix(upper, prefix) {
			return true
		}
	}
	return false
}

// buildxSyntaxAllowed is the single exception to the BUILDKIT_ reservation: BUILDKIT_SYNTAX,
// spelled exactly so, whose value is exactly the pinned Railpack frontend. Any other frontend
// would run an image of the caller's choosing inside the builder, so nothing else passes.
func buildxSyntaxAllowed(name, value string) bool {
	return name == BuildxSyntaxArg && value == RailpackFrontendImage
}

// runBuildx runs one build and reports it on conn: output frames as they come, then exactly
// one result. Every write goes through writeMu so a build cannot starve stats or exec.
func (a *Agent) runBuildx(ctx context.Context, conn *websocket.Conn, id string, payload BuildxPayload) {
	send := func(msg WSMessage) {
		writeMu.Lock()
		err := conn.WriteJSON(msg)
		writeMu.Unlock()
		if err != nil {
			a.logger.Warn("buildx frame write failed", "id", id, "type", msg.Type, "error", err)
		}
	}
	result := a.executeBuildx(ctx, payload, func(chunk string) {
		send(WSMessage{Type: MsgBuildxOutput, ID: id, Buildx: &BuildxPayload{Output: chunk}})
	})
	send(WSMessage{Type: MsgBuildxResult, ID: id, Buildx: result})
}

func buildxFailure(code string, err error) *BuildxPayload {
	return &BuildxPayload{ErrorCode: code, Error: err.Error()}
}

// executeBuildx does the whole run and never returns nil. emit receives paced output.
func (a *Agent) executeBuildx(ctx context.Context, p BuildxPayload, emit func(string)) *BuildxPayload {
	dockerfile, err := validateBuildx(p)
	if err != nil {
		return buildxFailure(BuildxErrContextRejected, err)
	}
	deadline := buildxDefaultDeadline
	if p.DeadlineSeconds > 0 {
		deadline = min(time.Duration(p.DeadlineSeconds)*time.Second, buildxMaxDeadline)
	}
	runCtx, cancel := context.WithTimeout(ctx, deadline)
	defer cancel()

	baseEnv := buildxBaseEnv(scrubAgentSecrets(os.Environ()), a.cfg.DockerHost)
	if err := probeDocker(runCtx, baseEnv, "buildx", "version"); err != nil {
		return buildxFailure(BuildxErrMissing, fmt.Errorf("docker buildx is not available on this host: %w", err))
	}

	work, err := os.MkdirTemp("", "mcharbor-buildx-*")
	if err != nil {
		return buildxFailure(BuildxErrBuilderFailed, fmt.Errorf("creating the build workspace: %w", err))
	}
	// The workspace holds DOCKER_CONFIG with the registry logins, so it goes on every path:
	// success, failure and cancel alike.
	defer func() {
		if err := os.RemoveAll(work); err != nil {
			a.logger.Warn("removing the buildx workspace failed", "path", work, "error", err)
		}
	}()

	ctxDir := filepath.Join(work, "context")
	if err := a.fetchBuildContext(runCtx, p, work, ctxDir); err != nil {
		if runCtx.Err() != nil && ctx.Err() != nil {
			return buildxFailure(BuildxErrCancelled, ctx.Err())
		}
		return buildxFailure(BuildxErrContextRejected, err)
	}

	configDir := filepath.Join(work, "docker-config")
	if err := writeBuildxDockerConfig(configDir, p.Auths, buildxUserPluginDirs(scrubAgentSecrets(os.Environ()))); err != nil {
		return buildxFailure(BuildxErrBuilderFailed, err)
	}
	buildxConfig := filepath.Join(a.cfg.DataDir, "buildx")
	if err := os.MkdirAll(buildxConfig, 0o700); err != nil {
		return buildxFailure(BuildxErrBuilderFailed, fmt.Errorf("creating BUILDX_CONFIG: %w", err))
	}
	env := buildxEnv(baseEnv, configDir, buildxConfig, p.BuildArgs)

	available, err := ensureBuildxBuilder(runCtx, env)
	if err != nil {
		if ctx.Err() != nil {
			return buildxFailure(BuildxErrCancelled, ctx.Err())
		}
		return buildxFailure(BuildxErrBuilderFailed, err)
	}
	for _, want := range p.Platforms {
		if !slices.Contains(available, want) {
			return buildxFailure(BuildxErrPlatformUnsupported,
				fmt.Errorf("the builder on this host cannot build %s (it offers %s); install QEMU binfmt for it", want, strings.Join(available, ", ")))
		}
	}

	metadata := filepath.Join(work, "metadata.json")
	out := newBuildxOutput(emit, buildxFrameBytes, buildxFrameInterval, buildxOutputBacklog)
	cmd := dockerCommand(runCtx, buildxArgs(p, ctxDir, filepath.Join(ctxDir, dockerfile), metadata)...)
	cmd.Env = env
	cmd.Dir = work
	cmd.Stdout = out
	cmd.Stderr = out
	cmd.WaitDelay = 5 * time.Second
	runErr := cmd.Run()
	out.Close()

	if runErr != nil {
		switch {
		case ctx.Err() != nil:
			return buildxFailure(BuildxErrCancelled, ctx.Err())
		case runCtx.Err() != nil:
			return buildxFailure(BuildxErrBuilderFailed, fmt.Errorf("the build exceeded its %s deadline", deadline))
		}
		tail := out.Tail()
		code := BuildxErrBuilderFailed
		if buildxPushFailed(tail) {
			code = BuildxErrPushFailed
		}
		if tail == "" {
			tail = runErr.Error()
		}
		return &BuildxPayload{ErrorCode: code, Error: tail}
	}
	return &BuildxPayload{Success: true, Digest: readBuildxDigest(metadata)}
}

// validateBuildx refuses anything that could reach argv as an option or point a path
// outside the context, and returns the cleaned Dockerfile path.
func validateBuildx(p BuildxPayload) (string, error) {
	reject := func(format string, args ...any) (string, error) {
		return "", fmt.Errorf("%w: "+format, append([]any{errBuildxRejected}, args...)...)
	}
	if !p.Push {
		return reject("a multi-platform build must push")
	}
	if len(p.Platforms) == 0 || len(p.Platforms) > buildxMaxPlatforms {
		return reject("between 1 and %d platforms are allowed, got %d", buildxMaxPlatforms, len(p.Platforms))
	}
	for _, platform := range p.Platforms {
		if !buildxPlatformRe.MatchString(platform) {
			return reject("invalid platform %q", platform)
		}
	}
	if len(p.Tags) == 0 {
		return reject("at least one tag is required")
	}
	for _, tag := range p.Tags {
		if !buildxTagRe.MatchString(tag) {
			return reject("invalid tag %q", tag)
		}
	}
	if p.Target != "" && !buildxTargetRe.MatchString(p.Target) {
		return reject("invalid target %q", p.Target)
	}
	for key, value := range p.Labels {
		if !buildxLabelKeyRe.MatchString(key) || strings.ContainsAny(value, "\x00\n") {
			return reject("invalid label %q", key)
		}
	}
	for name, value := range p.BuildArgs {
		if !buildxArgNameRe.MatchString(name) {
			return reject("invalid build arg name %q", name)
		}
		if buildxSyntaxAllowed(name, value) {
			continue
		}
		if buildxArgReserved(name) {
			return reject("build arg %s is reserved on the agent host", name)
		}
	}
	for host := range p.Auths {
		if !buildxRegistryRe.MatchString(host) {
			return reject("invalid registry host %q", host)
		}
	}
	dockerfile := p.Dockerfile
	if dockerfile == "" {
		dockerfile = "Dockerfile"
	}
	dockerfile = filepath.FromSlash(path.Clean(strings.ReplaceAll(dockerfile, "\\", "/")))
	if !filepath.IsLocal(dockerfile) || strings.HasPrefix(dockerfile, "-") {
		return reject("the Dockerfile path must stay inside the context")
	}
	ref, err := url.Parse(strings.TrimSpace(p.ContextURL))
	if err != nil || ref.Scheme != "" || ref.Host != "" || !strings.HasPrefix(ref.Path, "/") || strings.HasPrefix(ref.Path, "//") {
		return reject("the context URL must be a path on McHarbor")
	}
	if !buildxSHA256Re.MatchString(p.ContextSHA256) || strings.TrimSpace(p.ContextToken) == "" {
		return reject("the context checksum and token are required")
	}
	return dockerfile, nil
}

// fetchBuildContext downloads the staged context with its one-shot token, refuses a
// checksum mismatch, and unpacks it into ctxDir.
func (a *Agent) fetchBuildContext(ctx context.Context, p BuildxPayload, work, ctxDir string) error {
	rawURL, err := a.resolveServerURL(p.ContextURL)
	if err != nil {
		return err
	}
	if !a.isMcHarborURL(rawURL) {
		return fmt.Errorf("refusing a build context that is not on McHarbor")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return fmt.Errorf("building the context request: %w", err)
	}
	req.Header.Set("User-Agent", "mcharbor-agent/"+agentVersion)
	req.Header.Set("Authorization", "Bearer "+p.ContextToken)
	resp, err := a.downloadClient().Do(req)
	if err != nil {
		return fmt.Errorf("downloading the build context: %w", err)
	}
	defer func() { errlog.Log(resp.Body.Close()) }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("the build context download returned status %d", resp.StatusCode)
	}
	tarPath := filepath.Join(work, "context.tar")
	f, err := os.OpenFile(tarPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("creating the context file: %w", err)
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, buildxMaxContextBytes+1))
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("writing the build context: %w", err)
	}
	if n > buildxMaxContextBytes {
		return fmt.Errorf("the build context is larger than %d bytes", int64(buildxMaxContextBytes))
	}
	if !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), p.ContextSHA256) {
		return fmt.Errorf("the build context does not match the checksum McHarbor sent")
	}
	tarFile, err := os.Open(tarPath)
	if err != nil {
		return fmt.Errorf("opening the build context: %w", err)
	}
	defer errlog.Close(tarFile)
	return extractBuildContext(tarFile, ctxDir)
}

// extractBuildContext unpacks a plain tar into dest through an os.Root, so no name or link
// chain can write outside it. Links leaving dest, entries below a link, duplicate names,
// hard links and device nodes are refused: a/b -> .. then a/b/c -> .. passes a per-link
// check yet climbs out once both are on disk.
func extractBuildContext(r io.Reader, dest string) error {
	if err := os.MkdirAll(dest, 0o700); err != nil {
		return fmt.Errorf("creating the context directory: %w", err)
	}
	root, err := os.OpenRoot(dest)
	if err != nil {
		return fmt.Errorf("opening the context directory: %w", err)
	}
	defer errlog.Close(root)
	seen := map[string]bool{}
	links := map[string]bool{}
	tr := tar.NewReader(r)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("reading the build context: %w", err)
		}
		name := path.Clean(strings.TrimSuffix(hdr.Name, "/"))
		if !filepath.IsLocal(filepath.FromSlash(name)) {
			return fmt.Errorf("context entry %q leaves the context", hdr.Name)
		}
		if seen[name] {
			return fmt.Errorf("context entry %q appears twice", hdr.Name)
		}
		seen[name] = true
		for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
			if links[dir] {
				return fmt.Errorf("context entry %q lies below the link %s", hdr.Name, dir)
			}
		}
		if err := extractContextEntry(root, hdr, name, tr); err != nil {
			return err
		}
		if hdr.Typeflag == tar.TypeSymlink {
			links[name] = true
		}
	}
}

func extractContextEntry(root *os.Root, hdr *tar.Header, name string, r io.Reader) error {
	parent := path.Dir(name)
	mkParent := func() error {
		if parent == "." {
			return nil
		}
		if err := root.MkdirAll(parent, 0o755); err != nil {
			return fmt.Errorf("creating the parent of %s: %w", hdr.Name, err)
		}
		return nil
	}
	switch hdr.Typeflag {
	case tar.TypeDir:
		if err := root.MkdirAll(name, 0o755); err != nil {
			return fmt.Errorf("creating %s: %w", hdr.Name, err)
		}
	case tar.TypeReg:
		if err := mkParent(); err != nil {
			return err
		}
		if err := writeContextFile(root, name, r, os.FileMode(0o644|hdr.Mode&0o111)); err != nil {
			return fmt.Errorf("writing %s: %w", hdr.Name, err)
		}
	case tar.TypeSymlink:
		if strings.HasPrefix(hdr.Linkname, "/") || strings.Contains(hdr.Linkname, `\`) ||
			!filepath.IsLocal(filepath.FromSlash(path.Join(parent, hdr.Linkname))) {
			return fmt.Errorf("context link %q points outside the context", hdr.Name)
		}
		if err := mkParent(); err != nil {
			return err
		}
		if err := root.Symlink(hdr.Linkname, name); err != nil {
			return fmt.Errorf("creating link %s: %w", hdr.Name, err)
		}
	default:
		return fmt.Errorf("context entry %q has an unsupported type", hdr.Name)
	}
	return nil
}

func writeContextFile(root *os.Root, name string, r io.Reader, mode os.FileMode) error {
	f, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, r)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return err
}

// buildxUserPluginDirs lists the existing cli-plugins directory the capability probe could
// see: $DOCKER_CONFIG/cli-plugins when the agent's own environment sets it, else
// ~/.docker/cli-plugins. System-wide plugin directories are found by the CLI regardless.
func buildxUserPluginDirs(env []string) []string {
	get := func(name string) string {
		for _, kv := range env {
			if k, v, ok := strings.Cut(kv, "="); ok && strings.EqualFold(k, name) {
				return v
			}
		}
		return ""
	}
	dir := ""
	if cfg := get("DOCKER_CONFIG"); cfg != "" {
		dir = filepath.Join(cfg, "cli-plugins")
	} else if home := cmp.Or(get("HOME"), get("USERPROFILE")); home != "" {
		dir = filepath.Join(home, ".docker", "cli-plugins")
	}
	if dir == "" {
		return nil
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return nil
	}
	return []string{dir}
}

// writeBuildxDockerConfig writes a 0700 DOCKER_CONFIG holding the run's logins and, as
// cliPluginsExtraDirs, the user plugin dirs the probe saw; the per-run config would otherwise
// hide a buildx that only lives there. No other key of the user's config is copied.
func writeBuildxDockerConfig(dir string, auths map[string]BuildxAuth, pluginDirs []string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("creating DOCKER_CONFIG: %w", err)
	}
	type entry struct {
		Auth string `json:"auth"`
	}
	cfg := struct {
		Auths               map[string]entry `json:"auths"`
		CLIPluginsExtraDirs []string         `json:"cliPluginsExtraDirs,omitempty"`
	}{Auths: map[string]entry{}, CLIPluginsExtraDirs: pluginDirs}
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

// buildxBaseEnv is the agent's environment with its own DOCKER_HOST and without any docker
// config the operator's shell may carry.
func buildxBaseEnv(base []string, dockerHost string) []string {
	env := make([]string, 0, len(base)+1)
	for _, kv := range base {
		key, _, _ := strings.Cut(kv, "=")
		switch strings.ToUpper(key) {
		case "DOCKER_HOST", "DOCKER_CONFIG", "BUILDX_CONFIG":
			continue
		}
		env = append(env, kv)
	}
	if strings.TrimSpace(dockerHost) != "" {
		env = append(env, "DOCKER_HOST="+dockerHost)
	}
	return env
}

// buildxEnv adds the per-run config directories and the build-arg values. argv carries only
// --build-arg NAME, and docker reads the value from here.
func buildxEnv(base []string, dockerConfig, buildxConfig string, buildArgs map[string]string) []string {
	env := make([]string, 0, len(base)+len(buildArgs)+2)
	for _, kv := range base {
		key, _, _ := strings.Cut(kv, "=")
		if _, shadowed := buildArgs[key]; shadowed {
			continue
		}
		env = append(env, kv)
	}
	env = append(env, "DOCKER_CONFIG="+dockerConfig, "BUILDX_CONFIG="+buildxConfig)
	for _, name := range sortedKeys(buildArgs) {
		env = append(env, name+"="+buildArgs[name])
	}
	return env
}

func buildxArgs(p BuildxPayload, ctxDir, dockerfile, metadata string) []string {
	args := []string{
		"buildx", "build",
		"--builder", buildxBuilderName,
		"--progress=plain",
		"--platform", strings.Join(p.Platforms, ","),
		"-f", dockerfile,
		"--push",
		"--metadata-file", metadata,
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
	for _, key := range sortedKeys(p.Labels) {
		args = append(args, "--label", key+"="+p.Labels[key])
	}
	for _, name := range sortedKeys(p.BuildArgs) {
		args = append(args, "--build-arg", name)
	}
	return append(args, ctxDir)
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func probeDocker(ctx context.Context, env []string, args ...string) error {
	probeCtx, cancel := context.WithTimeout(ctx, buildxProbeTimeout)
	defer cancel()
	cmd := dockerCommand(probeCtx, args...)
	cmd.Env = env
	cmd.WaitDelay = time.Second
	return cmd.Run()
}

// ensureBuildxBuilder bootstraps the shared builder and returns the platforms it can build.
// Only a builder that will not bootstrap is created: a stopped one fails a plain inspect as
// well, and creating it again fails because the name is taken. A create that loses a race to
// a concurrent run is fine, since the second bootstrap then finds the other run's builder.
func ensureBuildxBuilder(ctx context.Context, env []string) ([]string, error) {
	bootstrap := func() (string, error) {
		bootCtx, cancel := context.WithTimeout(ctx, buildxBootstrapTimeout)
		defer cancel()
		cmd := dockerCommand(bootCtx, "buildx", "inspect", "--bootstrap", buildxBuilderName)
		cmd.Env = env
		cmd.WaitDelay = time.Second
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	if out, err := bootstrap(); err == nil {
		return parseBuildxPlatforms(out), nil
	}
	createErr := probeDocker(ctx, env, "buildx", "create", "--name", buildxBuilderName, "--driver", "docker-container")
	out, err := bootstrap()
	switch {
	case err == nil:
		return parseBuildxPlatforms(out), nil
	case createErr != nil:
		return nil, fmt.Errorf("creating the %s builder: %w (bootstrapping it: %w: %s)", buildxBuilderName, createErr, err, lastBytes(out, buildxErrorTailBytes))
	default:
		return nil, fmt.Errorf("bootstrapping the %s builder: %w: %s", buildxBuilderName, err, lastBytes(out, buildxErrorTailBytes))
	}
}

// parseBuildxPlatforms reads the Platforms lines of `buildx inspect`, including their
// wrapped continuation lines, and drops the "*" buildx puts on the native ones.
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

func buildxPushFailed(tail string) bool {
	lower := strings.ToLower(tail)
	for _, marker := range []string{"failed to push", "push access denied", "unauthorized", "denied: requested access"} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func readBuildxDigest(metadata string) string {
	raw, err := os.ReadFile(metadata)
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

func lastBytes(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	s = s[len(s)-n:]
	for len(s) > 0 && !utf8.RuneStart(s[0]) {
		s = s[1:]
	}
	return s
}

// buildxOutput batches process output into frames of at most frameBytes, one per interval,
// so a chatty build cannot flood the single agent socket. Backlog beyond maxBacklog is
// dropped from the front and the tail kept for the error text.
type buildxOutput struct {
	mu         sync.Mutex
	buf        []byte
	tail       []byte
	dropped    bool
	frameBytes int
	maxBacklog int
	send       func(string)
	stop       chan struct{}
	done       chan struct{}
	closeOnce  sync.Once
}

func newBuildxOutput(send func(string), frameBytes int, interval time.Duration, maxBacklog int) *buildxOutput {
	o := &buildxOutput{
		frameBytes: frameBytes,
		maxBacklog: maxBacklog,
		send:       send,
		stop:       make(chan struct{}),
		done:       make(chan struct{}),
	}
	// goroutine lifecycle: ends once Close has been called and the backlog is sent.
	go o.pump(interval)
	return o
}

// Write never blocks on the socket: it only appends to the backlog.
func (o *buildxOutput) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.buf = append(o.buf, p...)
	if over := len(o.buf) - o.maxBacklog; over > 0 {
		o.buf = o.buf[over:]
		o.dropped = true
	}
	o.tail = append(o.tail, p...)
	if over := len(o.tail) - buildxErrorTailBytes; over > 0 {
		o.tail = o.tail[over:]
	}
	return len(p), nil
}

// Tail is the last output the process wrote, for the result's Error text.
func (o *buildxOutput) Tail() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return lastBytes(string(o.tail), buildxErrorTailBytes)
}

// Close waits until every buffered byte has been sent, still at the paced rate.
func (o *buildxOutput) Close() {
	o.closeOnce.Do(func() { close(o.stop) })
	<-o.done
}

func (o *buildxOutput) next() (string, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if len(o.buf) == 0 {
		return "", false
	}
	prefix := ""
	if o.dropped {
		prefix = buildxTruncatedNote
	}
	limit := max(o.frameBytes-len(prefix), 1)
	n := min(len(o.buf), limit)
	// A frame is a JSON string, so a rune split across two frames would arrive as U+FFFD.
	for n < len(o.buf) && n > 1 && !utf8.RuneStart(o.buf[n]) {
		n--
	}
	chunk := prefix + string(o.buf[:n])
	o.buf = o.buf[n:]
	o.dropped = false
	return chunk, true
}

func (o *buildxOutput) pump(interval time.Duration) {
	defer close(o.done)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	stop := o.stop
	stopping := false
	for {
		select {
		case <-stop:
			stopping = true
			stop = nil
			continue
		case <-ticker.C:
		}
		chunk, ok := o.next()
		if ok {
			o.send(chunk)
		} else if stopping {
			return
		}
	}
}
