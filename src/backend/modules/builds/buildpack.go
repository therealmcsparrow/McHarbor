// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/moby/moby/client"

	coreagent "github.com/therealmcsparrow/mcharbor/core/agent"
	"github.com/therealmcsparrow/mcharbor/core/helperctr"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// Pinned buildpack tooling. Railpack ships its CLI inside the BuildKit frontend image (same
// version for the plan and for the build, as upstream advises), pinned by index digest. Nixpacks
// publishes no CLI image, so the helper image is built on the builder from a digest-pinned Alpine
// and the release tarball, whose sha256 is checked per architecture.
const (
	railpackVersion = "v0.46.1"
	// railpackImage is shared with the agent, which accepts no other frontend.
	railpackImage = coreagent.RailpackFrontendImage

	nixpacksVersion    = "v1.41.0"
	nixpacksBaseImage  = "alpine:3.22@sha256:49340b346798875b5592e5d420241f2f9cfba5f47e62ebb1446a1b34734e898f"
	nixpacksDockerfile = `FROM ` + nixpacksBaseImage + `
RUN set -eu; arch="$(uname -m)"; case "$arch" in x86_64) target=x86_64-unknown-linux-musl; sum=0f55de7874507b9cf7502113120bd96f2ab6979f78d10eaf2eb2ade9207b3af6;; aarch64) target=aarch64-unknown-linux-musl; sum=912bd02dd2bb6f9c3a9ed965fe8a68b4aa318dc7a2546e2eca6f2806a894ba39;; *) echo "nixpacks has no build for $arch" >&2; exit 1;; esac; wget -q -O /tmp/nixpacks.tgz "https://github.com/railwayapp/nixpacks/releases/download/` + nixpacksVersion + `/nixpacks-` + nixpacksVersion + `-$target.tar.gz"; echo "$sum  /tmp/nixpacks.tgz" | sha256sum -c -; mkdir /tmp/nx; tar -xzf /tmp/nixpacks.tgz -C /tmp/nx; bin="$(find /tmp/nx -type f -name nixpacks | head -n 1)"; test -n "$bin"; install -m 0755 "$bin" /usr/local/bin/nixpacks; rm -rf /tmp/nx /tmp/nixpacks.tgz
`

	buildpackPurpose = "buildpack-plan"
	buildpackWork    = "/work"
	railpackPlanFile = "railpack-plan.json"
	// railpackTransient is the exit code `railpack prepare` documents for a retryable failure.
	railpackTransient = 75
	// Generated files are read back from the helper, so they are bounded like any untrusted input.
	maxGeneratedBytes = 8 << 20
	maxGeneratedFiles = 200
	buildkitSyntaxArg = coreagent.BuildxSyntaxArg
)

// ErrBuildpackFailed reports a buildpack tool that exited non-zero; the text after it is the
// tool's own output, so the operator reads the builder's message, not a paraphrase.
var ErrBuildpackFailed = errors.New("the buildpack could not plan the build")

// buildpackDocker is the slice of the Docker client a buildpack plan step needs. Every call is a
// plain request or a streamed body, so it travels the remote-agent transport unchanged.
type buildpackDocker interface {
	helperctr.Docker
	VolumeCreate(ctx context.Context, opts client.VolumeCreateOptions) (client.VolumeCreateResult, error)
	VolumeRemove(ctx context.Context, name string, opts client.VolumeRemoveOptions) (client.VolumeRemoveResult, error)
	VolumeList(ctx context.Context, opts client.VolumeListOptions) (client.VolumeListResult, error)
	CopyToContainer(ctx context.Context, id string, opts client.CopyToContainerOptions) (client.CopyToContainerResult, error)
	CopyFromContainer(ctx context.Context, id string, opts client.CopyFromContainerOptions) (client.CopyFromContainerResult, error)
	ImageBuild(ctx context.Context, buildContext io.Reader, options client.ImageBuildOptions) (client.ImageBuildResult, error)
}

// buildpackPlan is what the plan step hands the build: files to add to the context, the Dockerfile
// path inside it, and whether the daemon must build it with a BuildKit frontend.
type buildpackPlan struct {
	files      []treeFile
	dockerfile string
	// syntax is the BuildKit frontend image; empty means the plain Dockerfile builder.
	syntax string
	// platform is the builder's own platform (os/arch) a buildx run needs when the definition names none.
	platform string
}

// normalizePlatform joins an image's os, architecture and variant the way buildx names them: the
// default variants (arm64/v8, amd64/v1) are dropped, so `linux/arm64/v8` becomes `linux/arm64` and
// passes the builder's platform check, while arm/v7 and the like keep theirs.
func normalizePlatform(os, arch, variant string) string {
	if (arch == "arm64" && variant == "v8") || (arch == "amd64" && variant == "v1") {
		variant = ""
	}
	platform := os + "/" + arch
	if variant != "" {
		platform += "/" + variant
	}
	return platform
}

// openStaged opens the staged context tar for a helper upload.
func openStaged(p string) (*os.File, error) {
	return os.Open(p) //nolint:gosec // the path is built from the run id under the data directory
}

// planBuildpack runs the definition's buildpack tool on the builder against the context tar at
// tarPath and returns the generated build input. The detected language and plan go to logbuf.
func (s *Service) planBuildpack(ctx context.Context, cli buildpackDocker, d *storedDefinition, runID, tarPath string, logbuf *runLog) (*buildpackPlan, error) {
	busybox, err := helperctr.Resolve(ctx, cli)
	if err != nil {
		return nil, fmt.Errorf("preparing the %s helper: %w", d.Builder, err)
	}
	var tool, platform string
	switch d.Builder {
	case BuilderRailpack:
		logbuf.printf("Planning with Railpack %s", railpackVersion)
		if err := helperctr.EnsureImage(ctx, cli, railpackImage); err != nil {
			return nil, fmt.Errorf("preparing Railpack: %w", err)
		}
		tool = railpackImage
		// The frontend image was pulled for this daemon, so its platform is the builder's own.
		info, err := cli.ImageInspect(ctx, railpackImage)
		if err != nil {
			return nil, fmt.Errorf("inspecting Railpack: %w", err)
		}
		platform = normalizePlatform(info.Os, info.Architecture, info.Variant)
	case BuilderNixpacks:
		logbuf.printf("Planning with Nixpacks %s", nixpacksVersion)
		if tool, err = ensureNixpacksImage(ctx, cli, logbuf); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("%w: %q", ErrInvalidBuilder, d.Builder)
	}

	s.sweepBuildpackVolumes(ctx, cli, s.now())
	volume := buildpackVolumePrefix + runID
	if _, err := cli.VolumeCreate(ctx, client.VolumeCreateOptions{Name: volume, Labels: map[string]string{helperctr.Label: buildpackPurpose}}); err != nil {
		return nil, fmt.Errorf("creating the scratch volume: %w", err)
	}
	defer func() {
		rmCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), helperctr.CallTimeout)
		defer cancel()
		if _, err := cli.VolumeRemove(rmCtx, volume, client.VolumeRemoveOptions{Force: true}); err != nil && s.logger != nil {
			s.logger.Warn("builds: removing a buildpack scratch volume failed", "volume", volume, "error", err)
		}
	}()

	base := helperctr.Spec{Purpose: buildpackPurpose, Volume: volume, Target: buildpackWork, Image: busybox}
	if err := stageContext(ctx, cli, base, tarPath); err != nil {
		return nil, err
	}
	run := toolSpec(base, d.Builder, tool, d.PlanNetwork)
	cmd := toolCommand(d.Builder)
	code, out, err := helperctr.Run(ctx, cli, run, cmd)
	if err == nil && code == railpackTransient && d.Builder == BuilderRailpack {
		logbuf.printf("Railpack hit a transient failure; retrying once")
		code, out, err = helperctr.Run(ctx, cli, run, cmd)
	}
	if err != nil {
		return nil, fmt.Errorf("running %s: %w", d.Builder, err)
	}
	generated, readErr := readGenerated(ctx, cli, helperctr.Spec{Purpose: buildpackPurpose, Volume: volume, Target: buildpackWork, ReadOnly: true, Image: busybox})
	if code != 0 {
		return nil, builderError(d.Builder, code, out, generated)
	}
	if readErr != nil {
		return nil, readErr
	}
	switch d.Builder {
	case BuilderRailpack:
		return railpackResult(generated, platform, logbuf)
	default:
		// `build --out` leaves ARG lines without values and the values (CI, NODE_ENV, the detected
		// provider) only in the plan, so a second run reads them for the build to pass.
		_, planOut, err := helperctr.Run(ctx, cli, run, []string{"nixpacks", "plan", buildpackWork + "/src"})
		if err != nil {
			return nil, fmt.Errorf("running nixpacks plan: %w", err)
		}
		return nixpacksResult(generated, out, planOut, logbuf)
	}
}

// buildpackVolumePrefix names every scratch volume a plan step creates; with the helper label it is
// the only thing the janitor will remove.
const (
	buildpackVolumePrefix = "mcharbor-buildpack-"
	buildpackVolumeMaxAge = time.Hour
)

// sweepBuildpackVolumes removes scratch volumes a crashed run left behind: labelled as ours, named
// with the prefix, older than an hour and mounted by no container. It is best effort, so a failure
// is logged and never fails the build that triggered it.
func (s *Service) sweepBuildpackVolumes(ctx context.Context, cli buildpackDocker, now time.Time) int {
	listCtx, cancel := context.WithTimeout(ctx, helperctr.CallTimeout)
	defer cancel()
	res, err := cli.VolumeList(listCtx, client.VolumeListOptions{Filters: make(client.Filters).Add("label", helperctr.Label+"="+buildpackPurpose)})
	if err != nil {
		s.logger.Warn("builds: listing buildpack scratch volumes failed", "error", err)
		return 0
	}
	removed := 0
	for _, v := range res.Items {
		created, perr := time.Parse(time.RFC3339Nano, v.CreatedAt)
		if !strings.HasPrefix(v.Name, buildpackVolumePrefix) || v.Labels[helperctr.Label] != buildpackPurpose || perr != nil || now.Sub(created) < buildpackVolumeMaxAge {
			continue
		}
		users, err := cli.ContainerList(listCtx, client.ContainerListOptions{All: true, Filters: make(client.Filters).Add("volume", v.Name)})
		if err != nil || len(users.Items) > 0 {
			continue
		}
		if _, err := cli.VolumeRemove(listCtx, v.Name, client.VolumeRemoveOptions{}); err != nil {
			s.logger.Warn("builds: removing a stale buildpack volume failed", "volume", v.Name, "error", err)
			continue
		}
		removed++
	}
	return removed
}

// toolSpec widens the base helper to what the tool needs. Both tools run repository-controlled
// input, so the network stays off unless the definition allows it: Nixpacks plans offline (smoke
// tested), Railpack downloads Mise and cannot, which is why the definition carries the switch.
// Both keep a read-only root, every capability dropped, and HOME and TMPDIR inside the volume.
func toolSpec(base helperctr.Spec, builder, image string, network bool) helperctr.Spec {
	spec := base
	spec.Image = image
	spec.MemoryBytes = 1 << 30
	spec.OutputBytes = 64 << 10
	spec.PidsLimit = 256
	spec.WorkingDir = buildpackWork
	// Railpack writes below /tmp whatever TMPDIR says, the root is read-only, and Docker mounts a
	// tmpfs noexec unless told otherwise, while Railpack runs the Mise binary it downloads there.
	spec.Tmpfs = map[string]string{"/tmp": "rw,nosuid,exec,size=512m"}
	spec.Env = []string{"HOME=" + buildpackWork + "/home", "TMPDIR=" + buildpackWork + "/tmp", "NO_COLOR=1"}
	if network {
		spec.Network = "bridge"
	}
	if builder == BuilderRailpack {
		spec.Entrypoint = []string{"/railpack"}
	}
	return spec
}

func toolCommand(builder string) []string {
	if builder == BuilderRailpack {
		return []string{"prepare", buildpackWork + "/src", "--plan-out", buildpackWork + "/out/" + railpackPlanFile,
			"--info-out", buildpackWork + "/out/railpack-info.json"}
	}
	// --no-cache leaves the RUN --mount cache mounts out of the generated Dockerfile, which the
	// daemon's classic builder cannot run (BuildKit needs a client session the Docker API lacks).
	return []string{"nixpacks", "build", buildpackWork + "/src", "--out", buildpackWork + "/out", "--no-cache"}
}

// stageContext creates the work folders in the scratch volume and unpacks the context tar into src.
func stageContext(ctx context.Context, cli buildpackDocker, spec helperctr.Spec, tarPath string) error {
	return helperctr.With(ctx, cli, spec, func(ctx context.Context, id string) error {
		var dirs bytes.Buffer
		tw := tar.NewWriter(&dirs)
		for _, name := range []string{"src/", "out/", "home/", "tmp/"} {
			if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: name, Mode: 0o777}); err != nil {
				return fmt.Errorf("preparing the scratch volume: %w", err)
			}
		}
		if err := tw.Close(); err != nil {
			return fmt.Errorf("preparing the scratch volume: %w", err)
		}
		if _, err := cli.CopyToContainer(ctx, id, client.CopyToContainerOptions{DestinationPath: buildpackWork, Content: &dirs}); err != nil {
			return fmt.Errorf("preparing the scratch volume: %w", err)
		}
		f, err := openStaged(tarPath)
		if err != nil {
			return err
		}
		defer func() { closeutil.Report(f.Close(), "context.tar") }()
		if _, err := cli.CopyToContainer(ctx, id, client.CopyToContainerOptions{DestinationPath: buildpackWork + "/src", Content: f}); err != nil {
			return fmt.Errorf("sending the source to the builder: %w", err)
		}
		return nil
	})
}

// readGenerated copies the out folder of the scratch volume back as name -> bytes, names relative
// to out. Only regular files are kept and the total is bounded.
func readGenerated(ctx context.Context, cli buildpackDocker, spec helperctr.Spec) (map[string][]byte, error) {
	files := map[string][]byte{}
	err := helperctr.With(ctx, cli, spec, func(ctx context.Context, id string) error {
		res, err := cli.CopyFromContainer(ctx, id, client.CopyFromContainerOptions{SourcePath: buildpackWork + "/out"})
		if err != nil {
			return fmt.Errorf("reading the generated build files: %w", err)
		}
		defer func() { closeutil.Report(res.Content.Close(), "generated files") }()
		tr := tar.NewReader(res.Content)
		var total int64
		for {
			h, err := tr.Next()
			if errors.Is(err, io.EOF) {
				return nil
			}
			if err != nil {
				return fmt.Errorf("reading the generated build files: %w", err)
			}
			if h.Typeflag != tar.TypeReg {
				continue
			}
			name := path.Clean(strings.TrimPrefix(path.Clean(h.Name), "out/"))
			if name == "." || strings.HasPrefix(name, "/") || strings.HasPrefix(name, "../") || name == ".." {
				return fmt.Errorf("%w: %s", ErrContextEscape, h.Name)
			}
			total += h.Size
			if total > maxGeneratedBytes || len(files) >= maxGeneratedFiles {
				return fmt.Errorf("%w: the generated build files are over the limit", ErrContextTooLarge)
			}
			body, err := io.ReadAll(io.LimitReader(tr, h.Size))
			if err != nil {
				return fmt.Errorf("reading %s: %w", h.Name, err)
			}
			files[name] = body
		}
	})
	return files, err
}

// builderError builds the failure from the tool's own words: Railpack's info file when it has
// error logs, else the helper's output, so the operator reads what the builder said.
func builderError(builder string, code int64, output string, generated map[string][]byte) error {
	msg := strings.TrimSpace(output)
	if builder == BuilderRailpack {
		if logs := railpackErrors(generated["railpack-info.json"]); logs != "" {
			msg = logs
		}
	}
	if msg == "" {
		msg = "no output"
	}
	return fmt.Errorf("%w: %s exited with code %d: %s", ErrBuildpackFailed, builder, code, msg)
}

type railpackInfo struct {
	Success           bool                         `json:"success"`
	DetectedProviders []string                     `json:"detectedProviders"`
	Metadata          map[string]string            `json:"metadata"`
	ResolvedPackages  map[string]railpackedPackage `json:"resolvedPackages"`
	Plan              railpackPlan                 `json:"plan"`
	Logs              []struct {
		Level any    `json:"level"`
		Msg   string `json:"msg"`
	} `json:"logs"`
}

// railpackPlan is the part of a Railpack plan the run log summarises.
type railpackPlan struct {
	Steps []struct {
		Name string `json:"name"`
	} `json:"steps"`
	Deploy struct {
		StartCmd string `json:"startCommand"`
	} `json:"deploy"`
}

type railpackedPackage struct {
	ResolvedVersion *string `json:"resolvedVersion"`
}

func railpackErrors(raw []byte) string {
	var info railpackInfo
	if json.Unmarshal(raw, &info) != nil {
		return ""
	}
	var lines []string
	for _, l := range info.Logs {
		if level, _ := l.Level.(string); strings.EqualFold(level, "error") && l.Msg != "" {
			lines = append(lines, l.Msg)
		}
	}
	return strings.Join(lines, "\n")
}

func railpackResult(generated map[string][]byte, platform string, logbuf *runLog) (*buildpackPlan, error) {
	plan, ok := generated[railpackPlanFile]
	if !ok || len(plan) == 0 {
		return nil, fmt.Errorf("%w: railpack wrote no %s", ErrBuildpackFailed, railpackPlanFile)
	}
	var info railpackInfo
	if err := json.Unmarshal(generated["railpack-info.json"], &info); err == nil {
		logbuf.printf("Detected: %s", orNone(strings.Join(info.DetectedProviders, ", ")))
		if pkgs := railpackPackages(info.ResolvedPackages); pkgs != "" {
			logbuf.printf("Packages: %s", pkgs)
		}
	} else {
		logbuf.printf("Railpack wrote a plan but no readable detection info")
	}
	// The plan file is the source of truth for the steps; the info file does not carry them.
	var parsed railpackPlan
	if json.Unmarshal(plan, &parsed) == nil {
		var steps []string
		for _, s := range parsed.Steps {
			steps = append(steps, s.Name)
		}
		logbuf.printf("Plan steps: %s", orNone(strings.Join(steps, ", ")))
		if parsed.Deploy.StartCmd != "" {
			logbuf.printf("Start command: %s", parsed.Deploy.StartCmd)
		}
	}
	return &buildpackPlan{
		files:      []treeFile{generatedFile(railpackPlanFile, plan)},
		dockerfile: railpackPlanFile,
		syntax:     railpackImage,
		platform:   platform,
	}, nil
}

func railpackPackages(pkgs map[string]railpackedPackage) string {
	names := make([]string, 0, len(pkgs))
	for name := range pkgs {
		names = append(names, name)
	}
	sort.Strings(names)
	parts := make([]string, 0, len(names))
	for _, name := range names {
		if v := pkgs[name].ResolvedVersion; v != nil && *v != "" {
			name += "@" + *v
		}
		parts = append(parts, name)
	}
	return strings.Join(parts, ", ")
}

// nixpacksVariables reads the plan's variables (CI, NODE_ENV and NIXPACKS_METADATA, the detected
// provider) out of `nixpacks plan` output, which may carry recoverable errors around the JSON.
func nixpacksVariables(planOut string) map[string]string {
	start, end := strings.Index(planOut, "{"), strings.LastIndex(planOut, "}")
	if start < 0 || end < start {
		return nil
	}
	var plan struct {
		Variables map[string]any `json:"variables"`
	}
	if json.Unmarshal([]byte(planOut[start:end+1]), &plan) != nil {
		return nil
	}
	vars := make(map[string]string, len(plan.Variables))
	for k, v := range plan.Variables {
		// A value that is not a string (a number, a list) is not something to pass as a build argument.
		if s, ok := v.(string); ok {
			vars[k] = s
		} else {
			vars[k] = "\x00"
		}
	}
	return vars
}

// planVariableValue is what a plan variable's value may contain to become an ARG default: no
// quote, space, `$`, backslash or control character, so it cannot change how the line parses.
var planVariableValue = regexp.MustCompile(`^[A-Za-z0-9_.,:/@+=-]{0,256}$`)

// safePlanVariables keeps the plan variables that are valid, non-reserved build-argument names with a
// plain value, and names the rest. The plan comes from repository-controlled input, so a variable
// such as DOCKER_HOST, PATH or LD_PRELOAD is dropped, never trusted.
func safePlanVariables(vars map[string]string) (map[string]string, []string) {
	safe := make(map[string]string, len(vars))
	var dropped []string
	for name, value := range vars {
		if !argNamePattern.MatchString(name) || buildxArgReserved(name) || !planVariableValue.MatchString(value) {
			dropped = append(dropped, name)
			continue
		}
		safe[name] = value
	}
	sort.Strings(dropped)
	return safe, dropped
}

// withArgDefaults gives every `ARG NAME` of a Nixpacks Dockerfile whose name is in vars that value as
// its default. `build --out` leaves the ARGs empty, because Nixpacks passes the values with
// --build-arg when it builds itself. A default in the Dockerfile reaches no process environment and
// no argv, a definition's own build argument still overrides it, and an ARG outside vars is left alone.
func withArgDefaults(dockerfile []byte, vars map[string]string) []byte {
	lines := strings.Split(string(dockerfile), "\n")
	for i, line := range lines {
		rest, ok := strings.CutPrefix(strings.TrimRight(line, "\r"), "ARG ")
		if !ok {
			continue
		}
		fields := strings.Fields(rest)
		for j, f := range fields {
			if v, known := vars[f]; known && !strings.Contains(f, "=") {
				fields[j] = f + `="` + v + `"`
			}
		}
		lines[i] = "ARG " + strings.Join(fields, " ")
	}
	return []byte(strings.Join(lines, "\n"))
}

// nixpacksResult logs what Nixpacks detected (the provider from the plan's variables) and the plan
// table the tool printed (setup, install, build and start), and hands over the files of .nixpacks,
// with the plan's safe variables written into the Dockerfile as ARG defaults.
func nixpacksResult(generated map[string][]byte, output, planOut string, logbuf *runLog) (*buildpackPlan, error) {
	if len(generated[".nixpacks/Dockerfile"]) == 0 {
		return nil, fmt.Errorf("%w: nixpacks wrote no .nixpacks/Dockerfile", ErrBuildpackFailed)
	}
	vars, dropped := safePlanVariables(nixpacksVariables(planOut))
	if len(dropped) > 0 {
		logbuf.printf("Ignored plan variables that are not safe build arguments: %s", strings.Join(dropped, ", "))
	}
	generated[".nixpacks/Dockerfile"] = withArgDefaults(generated[".nixpacks/Dockerfile"], vars)
	logbuf.printf("Detected: %s", orNone(vars["NIXPACKS_METADATA"]))
	for _, line := range strings.Split(output, "\n") {
		if line = strings.TrimSpace(line); strings.ContainsAny(line, "║╔╚") {
			logbuf.printf("%s", line)
		}
	}
	out := &buildpackPlan{dockerfile: ".nixpacks/Dockerfile"}
	names := make([]string, 0, len(generated))
	for name := range generated {
		if strings.HasPrefix(name, ".nixpacks/") {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		out.files = append(out.files, generatedFile(name, generated[name]))
	}
	return out, nil
}

func orNone(s string) string {
	if s == "" {
		return "(nothing recognised)"
	}
	return s
}

func generatedFile(name string, body []byte) treeFile {
	return treeFile{
		name: name, mode: filemode.Regular, size: int64(len(body)),
		open: func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(body)), nil },
	}
}

// withGenerated returns files with the generated ones added; a repository file of the same name
// is replaced, because the plan the tool just wrote is the one that must build.
func withGenerated(files, generated []treeFile) []treeFile {
	replaced := make(map[string]bool, len(generated))
	for _, g := range generated {
		replaced[path.Clean(g.name)] = true
	}
	out := make([]treeFile, 0, len(files)+len(generated))
	for _, f := range files {
		if !replaced[path.Clean(f.name)] {
			out = append(out, f)
		}
	}
	return append(out, generated...)
}

// nixpacksToolTag names the helper image by the hash of its Dockerfile, so a bump of the pinned
// version or checksums builds a fresh image instead of reusing a stale one.
func nixpacksToolTag() string {
	sum := sha256.Sum256([]byte(nixpacksDockerfile))
	return "mcharbor-nixpacks:" + strings.TrimPrefix(nixpacksVersion, "v") + "-" + hex.EncodeToString(sum[:4])
}

// ensureNixpacksImage returns the Nixpacks helper image, building it on the builder from the
// pinned Dockerfile the first time; an offline builder loads the image by its tag instead.
func ensureNixpacksImage(ctx context.Context, cli buildpackDocker, logbuf *runLog) (string, error) {
	tag := nixpacksToolTag()
	if _, err := cli.ImageInspect(ctx, tag); err == nil {
		return tag, nil
	}
	logbuf.printf("Building the Nixpacks %s helper image %s on the builder", nixpacksVersion, tag)
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: "Dockerfile", Size: int64(len(nixpacksDockerfile)), Mode: 0o644, ModTime: time.Unix(0, 0)}); err != nil {
		return "", fmt.Errorf("preparing the Nixpacks helper image: %w", err)
	}
	if _, err := tw.Write([]byte(nixpacksDockerfile)); err != nil {
		return "", fmt.Errorf("preparing the Nixpacks helper image: %w", err)
	}
	if err := tw.Close(); err != nil {
		return "", fmt.Errorf("preparing the Nixpacks helper image: %w", err)
	}
	res, err := cli.ImageBuild(ctx, &buf, client.ImageBuildOptions{Tags: []string{tag}, Remove: true, ForceRemove: true, PullParent: true})
	if err != nil {
		return "", fmt.Errorf("building the Nixpacks helper image: %w", err)
	}
	if _, err := streamProgress(res.Body, logbuf); err != nil {
		return "", fmt.Errorf("building the Nixpacks helper image: %w", err)
	}
	return tag, nil
}
