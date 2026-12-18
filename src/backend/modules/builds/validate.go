// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"errors"
	"fmt"
	"net/url"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/cronspec"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
)

// Validation sentinels; the handler maps each onto its i18n code.
var (
	ErrInvalidName       = errors.New("invalid name")
	ErrInvalidRepoURL    = errors.New("invalid repository URL")
	ErrInvalidRef        = errors.New("invalid git ref")
	ErrInvalidPath       = errors.New("invalid path")
	ErrInvalidRepository = errors.New("invalid destination repository")
	ErrInvalidPlatform   = errors.New("invalid platform")
	ErrInvalidArg        = errors.New("invalid build argument")
	ErrInvalidSchedule   = errors.New("invalid schedule")
	ErrInvalidSecretRef  = errors.New("git token must be a secret reference")
	ErrNotBuilder        = errors.New("environment is not a builder")
	// ErrInvalidBuilder refuses a builder name that is not dockerfile, railpack or nixpacks, or
	// a build target on a buildpack, which has no stages to name.
	ErrInvalidBuilder = errors.New("invalid builder")
	// ErrBuilderSinglePlatform refuses several platforms on Railpack, whose BuildKit frontend runs
	// through the daemon API and so builds one platform.
	ErrBuilderSinglePlatform = errors.New("railpack builds one platform")
	// ErrRailpackNeedsPush refuses Railpack with push off: its BuildKit frontend runs through docker
	// buildx, which pushes and cannot keep the image on the builder.
	ErrRailpackNeedsPush = errors.New("a railpack build must push")
	// ErrPlanNetworkRequired refuses Railpack without the planning-network switch: its planner
	// downloads Mise, so it cannot run offline, and that outbound access is the operator's call.
	ErrPlanNetworkRequired = errors.New("railpack planning needs network access")
	// ErrRailpackNeedsBuildx refuses Railpack on a builder without docker buildx (an agent that
	// lacks the plugin or is too old); several platforms get the multi-platform message instead.
	ErrRailpackNeedsBuildx = errors.New("railpack builds with docker buildx, which this builder does not have")
	// ErrRailpackNeedsLocalBuilder refuses Railpack on an agent builder: buildx on an agent reserves
	// the BUILDKIT_SYNTAX build argument the Railpack frontend is selected with.
	ErrRailpackNeedsLocalBuilder = errors.New("railpack builds need a local-socket builder until agents accept the BuildKit frontend argument")
	// ErrMultiPlatformNeedsPush refuses a multi-platform definition that keeps its image on
	// the builder, where no manifest list can be stored.
	ErrMultiPlatformNeedsPush = errors.New("a multi-platform build must push")
	// ErrMultiPlatformUnsupported refuses several platforms on a builder without docker buildx:
	// an agent below BuildxMinVersion/BuildxMinBuild, one without the plugin, or a local
	// McHarbor container missing it.
	ErrMultiPlatformUnsupported = errors.New("the builder cannot run docker buildx")
	// ErrMultiPlatformConnection refuses several platforms on a tcp, tls or ssh builder,
	// where McHarbor has no buildx CLI next to the daemon in v1.
	ErrMultiPlatformConnection = errors.New("multi-platform builds need a local-socket or agent builder")
)

// railpackBuildxErr words a missing-buildx refusal for Railpack as its own error, since "several
// platforms" does not describe a one-platform Railpack build.
func railpackBuildxErr(builder string, err error) error {
	if builder == BuilderRailpack && errors.Is(err, ErrMultiPlatformUnsupported) {
		return fmt.Errorf("%w: %w", ErrRailpackNeedsBuildx, err)
	}
	return err
}

// maxPlatforms caps one manifest list; the agent enforces the same bound.
const maxPlatforms = 8

// buildxReservedEnv mirrors the agent's list: a multi-platform build arg's value goes into
// the docker process environment, and these names would change what that process loads,
// trusts or reaches.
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

var (
	gitRefPattern    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,199}$`)
	argNamePattern   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,127}$`)
	platformPattern  = regexp.MustCompile(`^[a-z0-9]+/[a-z0-9_]+(/[a-z0-9]+)?$`)
	repoPathPattern  = regexp.MustCompile(`^[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*(?:/[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*)*$`)
	repoHostPattern  = regexp.MustCompile(`^[A-Za-z0-9.-]+(:[0-9]{1,5})?$`)
	secretRefPattern = regexp.MustCompile(`^\$\{secret:[A-Z][A-Z0-9_]{0,63}\}$`)
	targetPattern    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
)

// codeFor maps a validation error onto the code the client reads.
func codeFor(err error) (i18n.MsgCode, bool) {
	switch {
	case errors.Is(err, ErrInvalidName):
		return ErrBuildInvalidName, true
	case errors.Is(err, ErrInvalidRepoURL):
		return ErrBuildInvalidRepoURL, true
	case errors.Is(err, ErrInvalidRef):
		return ErrBuildInvalidRef, true
	case errors.Is(err, ErrInvalidPath):
		return ErrBuildInvalidPath, true
	case errors.Is(err, ErrInvalidTagTemplate):
		return ErrBuildInvalidTag, true
	case errors.Is(err, ErrInvalidRepository):
		return ErrBuildInvalidRepository, true
	case errors.Is(err, ErrInvalidPlatform):
		return ErrBuildInvalidPlatform, true
	case errors.Is(err, ErrInvalidArg):
		return ErrBuildInvalidArg, true
	case errors.Is(err, ErrInvalidSchedule):
		return ErrBuildInvalidSchedule, true
	case errors.Is(err, ErrInvalidSecretRef):
		return ErrBuildInvalidSecretRef, true
	case errors.Is(err, ErrNotBuilder):
		return ErrBuildNotBuilder, true
	case errors.Is(err, ErrInvalidBuilder):
		return ErrBuildInvalidBuilder, true
	case errors.Is(err, ErrBuilderSinglePlatform):
		return ErrBuildBuilderSingleArch, true
	case errors.Is(err, ErrRailpackNeedsBuildx):
		return ErrBuildRailpackNeedsBuildx, true
	case errors.Is(err, ErrRailpackNeedsPush):
		return ErrBuildRailpackNeedsPush, true
	case errors.Is(err, ErrPlanNetworkRequired):
		return ErrBuildPlanNetworkRequired, true
	case errors.Is(err, ErrRailpackNeedsLocalBuilder):
		return ErrBuildRailpackLocalBuilder, true
	case errors.Is(err, ErrMultiPlatformNeedsPush):
		return ErrBuildMultiPlatformNeedsPush, true
	case errors.Is(err, ErrMultiPlatformUnsupported):
		return ErrBuildMultiPlatformUnsupported, true
	case errors.Is(err, ErrMultiPlatformConnection):
		return ErrBuildMultiPlatformConnection, true
	}
	return "", false
}

// normalize trims the input, fills defaults and validates every field.
func normalize(in DefinitionInput) (DefinitionInput, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 100 {
		return in, ErrInvalidName
	}
	in.RepoURL = strings.TrimSpace(in.RepoURL)
	if err := validateRepoURL(in.RepoURL); err != nil {
		return in, err
	}
	in.Ref = strings.TrimSpace(in.Ref)
	if in.Ref == "" {
		in.Ref = "main"
	}
	if !gitRefPattern.MatchString(in.Ref) || strings.Contains(in.Ref, "..") {
		return in, ErrInvalidRef
	}
	in.GitUsername = strings.TrimSpace(in.GitUsername)
	in.GitTokenRef = strings.TrimSpace(in.GitTokenRef)
	if in.GitTokenRef != "" && !secretRefPattern.MatchString(in.GitTokenRef) {
		return in, ErrInvalidSecretRef
	}
	var err error
	if in.ContextPath, err = cleanRepoPath(in.ContextPath, "."); err != nil {
		return in, err
	}
	if in.DockerfilePath, err = cleanRepoPath(in.DockerfilePath, "Dockerfile"); err != nil {
		return in, err
	}
	if in.DockerfilePath == "." {
		return in, fmt.Errorf("%w: the Dockerfile path names no file", ErrInvalidPath)
	}
	in.Builder = strings.TrimSpace(in.Builder)
	switch in.Builder {
	case "":
		in.Builder = BuilderDockerfile
	case BuilderDockerfile, BuilderRailpack, BuilderNixpacks:
	default:
		return in, fmt.Errorf("%w: %q", ErrInvalidBuilder, in.Builder)
	}
	if in.Builder == BuilderDockerfile {
		in.PlanNetwork = false
	}
	if in.Builder == BuilderRailpack {
		if !in.Push {
			return in, ErrRailpackNeedsPush
		}
		if !in.PlanNetwork {
			return in, ErrPlanNetworkRequired
		}
	}
	in.Target = strings.TrimSpace(in.Target)
	if in.Builder != BuilderDockerfile {
		// A buildpack has no Dockerfile of its own and no stages, so the stored path is the default.
		in.DockerfilePath = "Dockerfile"
		if in.Target != "" {
			return in, fmt.Errorf("%w: a %s build has no build target", ErrInvalidBuilder, in.Builder)
		}
	}
	if in.Target != "" && !targetPattern.MatchString(in.Target) {
		return in, fmt.Errorf("%w: build target %q", ErrInvalidArg, in.Target)
	}
	if len(in.BuildArgs) > 100 {
		return in, fmt.Errorf("%w: at most 100 build arguments", ErrInvalidArg)
	}
	for k, v := range in.BuildArgs {
		if !argNamePattern.MatchString(k) || len(v) > 4096 {
			return in, fmt.Errorf("%w: %q", ErrInvalidArg, k)
		}
		// A credential typed in clear would be stored and listed in clear.
		if isSecretArgName(k) && v != "" && !secretRefPattern.MatchString(strings.TrimSpace(v)) {
			return in, fmt.Errorf("%w: %q looks like a credential, so its value must be a ${secret:NAME} reference", ErrInvalidArg, k)
		}
	}
	if in.BuildArgs == nil {
		in.BuildArgs = map[string]string{}
	}
	platforms := make([]string, 0, len(in.Platforms))
	for _, p := range in.Platforms {
		if p = strings.TrimSpace(p); p != "" {
			platforms = append(platforms, p)
		}
	}
	platforms = slices.Compact(slices.Sorted(slices.Values(platforms)))
	if len(platforms) > maxPlatforms {
		return in, fmt.Errorf("%w: at most %d platforms", ErrInvalidPlatform, maxPlatforms)
	}
	for _, p := range platforms {
		if !platformPattern.MatchString(p) {
			return in, ErrInvalidPlatform
		}
	}
	if in.Builder == BuilderRailpack && len(platforms) > 1 {
		return in, ErrBuilderSinglePlatform
	}
	// A manifest list exists only in a registry: the builder's own image store holds one
	// platform per tag, so a multi-platform build that does not push has nowhere to go.
	if len(platforms) > 1 && !in.Push {
		return in, ErrMultiPlatformNeedsPush
	}
	// Both buildx routes (several platforms, and Railpack) pass argument values through the docker
	// process environment, so a name that would change what that process loads is refused.
	if len(platforms) > 1 || in.Builder == BuilderRailpack {
		for k := range in.BuildArgs {
			if buildxArgReserved(k) {
				return in, fmt.Errorf("%w: %q is reserved, because a buildx build passes argument values through the docker process environment", ErrInvalidArg, k)
			}
		}
	}
	in.Platforms = platforms
	in.Repository = strings.TrimSpace(in.Repository)
	if err := validateRepository(in.Repository); err != nil {
		return in, err
	}
	templates := make([]string, 0, len(in.TagTemplates))
	for _, t := range in.TagTemplates {
		if t = strings.TrimSpace(t); t != "" {
			templates = append(templates, t)
		}
	}
	if err := ValidateTagTemplates(templates); err != nil {
		return in, err
	}
	in.TagTemplates = templates
	in.Schedule = strings.TrimSpace(in.Schedule)
	if in.Schedule != "" && !cronspec.Valid(in.Schedule) {
		return in, ErrInvalidSchedule
	}
	if in.ScheduleEnabled && in.Schedule == "" {
		return in, ErrInvalidSchedule
	}
	in.BuilderEnvironmentID = strings.TrimSpace(in.BuilderEnvironmentID)
	if in.BuilderEnvironmentID == "" {
		return in, ErrNotBuilder
	}
	return in, nil
}

// validateRepoURL accepts http(s) remotes only: a file:// or ssh remote would
// let a definition read the McHarbor server's own disk or keys.
func validateRepoURL(raw string) error {
	if raw == "" || len(raw) > 500 {
		return ErrInvalidRepoURL
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return ErrInvalidRepoURL
	}
	if u.User != nil {
		return fmt.Errorf("%w: credentials belong in the token reference, not the URL", ErrInvalidRepoURL)
	}
	return nil
}

// cleanRepoPath normalises a path inside the repository and refuses one that
// could leave it.
func cleanRepoPath(p, fallback string) (string, error) {
	p = strings.TrimSpace(strings.ReplaceAll(p, `\`, "/"))
	if p == "" {
		return fallback, nil
	}
	if strings.HasPrefix(p, "/") || !filepath.IsLocal(filepath.FromSlash(p)) {
		return "", fmt.Errorf("%w: %q must stay inside the repository", ErrInvalidPath, p)
	}
	return path.Clean(p), nil
}

// validateRepository checks the destination as host/path without a tag.
func validateRepository(repo string) error {
	if repo == "" || len(repo) > 255 || strings.ContainsAny(repo, "@ ") {
		return ErrInvalidRepository
	}
	first, rest, found := strings.Cut(repo, "/")
	if found && (strings.ContainsAny(first, ".:") || first == "localhost") {
		if !repoHostPattern.MatchString(first) || !repoPathPattern.MatchString(rest) {
			return ErrInvalidRepository
		}
		return nil
	}
	if !repoPathPattern.MatchString(repo) {
		return ErrInvalidRepository
	}
	return nil
}
