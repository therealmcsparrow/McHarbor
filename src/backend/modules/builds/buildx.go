// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	coreagent "github.com/therealmcsparrow/mcharbor/core/agent"
	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/registrytags"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// Multi-platform run failures, one per agent ErrorCode. The host maps the code and never
// reads the agent's free text for meaning; that text only follows as detail.
var (
	ErrBuildxMissing             = errors.New("docker buildx is not installed on the builder")
	ErrBuildxBuilderFailed       = errors.New("the multi-platform build failed")
	ErrBuildxPlatformUnsupported = errors.New("the builder cannot build a requested platform; install QEMU binfmt for it on the builder host")
	ErrBuildxContextRejected     = errors.New("the builder refused the build context")
	ErrBuildxPushFailed          = errors.New("pushing the multi-platform image failed")
	ErrBuildxCancelled           = errors.New("the builder cancelled the build")
)

// Builder.MultiPlatform values, so the editor can say before saving whether several
// platforms will be accepted on that builder.
const (
	MultiPlatformReady       = "ready"
	MultiPlatformUnsupported = "unsupported"
	MultiPlatformConnection  = "connection"
)

// buildxTarget is where a multi-platform build runs: the builder's agent, or the McHarbor
// container's own docker CLI against a local socket.
type buildxTarget interface {
	// ready refuses before anything is staged, wrapping ErrMultiPlatformUnsupported.
	ready(ctx context.Context) error
	// remote says the context reaches the builder through a one-shot transfer token.
	remote() bool
	run(ctx context.Context, p coreagent.BuildxPayload, contextTar string, onOutput func(string)) (*coreagent.BuildxPayload, error)
}

// agentBuildx runs the build on the agent host, against its own daemon; nothing hijacked
// crosses the transport.
type agentBuildx struct{ transport *coreagent.AgentTransport }

func (a agentBuildx) ready(context.Context) error {
	if err := a.transport.BuildxReady(); err != nil {
		return fmt.Errorf("%w: %w", ErrMultiPlatformUnsupported, err)
	}
	return nil
}

func (agentBuildx) remote() bool { return true }

// syntaxReady refuses an agent that predates the BUILDKIT_SYNTAX exception: it would refuse the
// Railpack frontend argument as reserved, after the context was staged.
func (a agentBuildx) syntaxReady() error {
	if err := a.transport.BuildxSyntaxReady(); err != nil {
		return fmt.Errorf("%w: %w", ErrRailpackNeedsNewerAgent, err)
	}
	return nil
}

// railpackReady reports whether target accepts the Railpack frontend argument. A local builder
// always does; an agent does from coreagent.BuildxSyntaxMinBuild.
func railpackReady(target buildxTarget) error {
	if t, ok := target.(interface{ syntaxReady() error }); ok {
		return t.syntaxReady()
	}
	return nil
}

func (a agentBuildx) run(ctx context.Context, p coreagent.BuildxPayload, _ string, onOutput func(string)) (*coreagent.BuildxPayload, error) {
	return a.transport.RunBuildx(ctx, p, onOutput)
}

// poolBuildx picks the executor from the builder's connection: an agent runs buildx itself,
// a local socket runs it in this container, and a remote daemon is refused in v1.
func poolBuildx(pool *docker.ClientPool, dataDir string) func(ctx context.Context, envID string) (buildxTarget, error) {
	return func(ctx context.Context, envID string) (buildxTarget, error) {
		if pool.IsAgentEnvContext(ctx, envID) {
			conn, ok := pool.AgentConnectionContext(ctx, envID)
			if !ok || conn == nil || conn.Transport == nil {
				return nil, fmt.Errorf("%w: the builder's agent is not connected", ErrMultiPlatformUnsupported)
			}
			return agentBuildx{transport: conn.Transport}, nil
		}
		host, err := pool.DockerHostContext(ctx, envID)
		if err != nil {
			return nil, fmt.Errorf("resolving builder %s: %w", envID, err)
		}
		if !strings.HasPrefix(host, "unix://") {
			return nil, ErrMultiPlatformConnection
		}
		return &localBuildx{dockerHost: host, buildxConfig: filepath.Join(dataDir, "builds", "buildx"), docker: execDocker}, nil
	}
}

// multiPlatformTarget resolves and readies the builder's executor.
func (s *Service) multiPlatformTarget(ctx context.Context, envID string) (buildxTarget, error) {
	if s.buildxFor == nil {
		return nil, fmt.Errorf("%w: no Docker client pool is wired", ErrMultiPlatformUnsupported)
	}
	target, err := s.buildxFor(ctx, envID)
	if err != nil {
		return nil, err
	}
	if err := target.ready(ctx); err != nil {
		return nil, err
	}
	return target, nil
}

// MultiPlatformStatus says whether envID would accept a multi-platform definition now.
func (s *Service) MultiPlatformStatus(ctx context.Context, envID string) string {
	_, err := s.multiPlatformTarget(ctx, envID)
	switch {
	case err == nil:
		return MultiPlatformReady
	case errors.Is(err, ErrMultiPlatformConnection):
		return MultiPlatformConnection
	default:
		return MultiPlatformUnsupported
	}
}

// buildxJob is what the classic path has already prepared when it hands over.
type buildxJob struct {
	tarPath    string
	dockerfile string
	refs       []string
	revision   string
	args       map[string]string
	// syntax is a BuildKit frontend image (Railpack) selected with the BUILDKIT_SYNTAX build
	// argument; it is public text, so it is sent but never registered as a secret.
	syntax string
}

// buildMulti runs a multi-platform build and pushes its manifest list. Cancellation is the
// run context: the agent transport sends buildx_cancel, the local CLI is killed.
func (s *Service) buildMulti(ctx context.Context, d *storedDefinition, run *Run, logbuf *runLog, job buildxJob) error {
	target, err := s.multiPlatformTarget(ctx, d.BuilderEnvironmentID)
	if err != nil {
		return err
	}
	auths, err := s.buildxAuths(ctx, d, baseImageHosts(job.dockerfile), logbuf)
	if err != nil {
		return err
	}
	// Argument values reach the docker process through its environment (buildxEnv), which keeps a
	// secret out of argv and `ps`; so a stored definition is checked again here, and a reserved name
	// (DOCKER_HOST, PATH, LD_PRELOAD ...) never gets there.
	for k, v := range job.args {
		if buildxArgReserved(k) {
			return fmt.Errorf("%w: %q is reserved, because a buildx build passes argument values through the docker process environment", ErrInvalidArg, k)
		}
		logbuf.addSecret(v)
	}
	payload := coreagent.BuildxPayload{
		Dockerfile: d.DockerfilePath, Target: d.Target, Platforms: d.Platforms, Tags: job.refs,
		Labels:    map[string]string{"org.opencontainers.image.source": d.RepoURL, "org.opencontainers.image.revision": job.revision},
		BuildArgs: job.args, Auths: auths, NoCache: d.NoCache, Push: true,
	}
	if job.syntax != "" {
		payload.BuildArgs = make(map[string]string, len(job.args)+1)
		for k, v := range job.args {
			payload.BuildArgs[k] = v
		}
		payload.BuildArgs[buildkitSyntaxArg] = job.syntax
	}
	if deadline, ok := ctx.Deadline(); ok {
		payload.DeadlineSeconds = max(int(time.Until(deadline).Seconds()), 1)
	}
	if target.remote() {
		sum, err := fileSHA256(job.tarPath)
		if err != nil {
			return err
		}
		tr, err := s.transfers.create(ctx, run.ID, job.tarPath)
		if err != nil {
			return err
		}
		defer func() {
			// The run's ctx may already be cancelled; the row must still go.
			cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
			defer cancel()
			if err := s.transfers.cancel(cctx, tr.id); err != nil {
				s.logger.Warn("builds: dropping a context transfer failed", "run", run.ID, "error", err)
			}
		}()
		payload.ContextURL, payload.ContextSHA256, payload.ContextToken = contextTransferPath+tr.id, sum, tr.token
	}
	logbuf.printf("Building %s for %s on %s with docker buildx", strings.Join(job.refs, ", "), strings.Join(d.Platforms, ", "), d.BuilderEnvironmentID)
	res, err := target.run(ctx, payload, job.tarPath, logbuf.write)
	if err != nil {
		return err
	}
	if res == nil {
		return fmt.Errorf("%w: the builder returned no result", ErrBuildxBuilderFailed)
	}
	if !res.Success {
		return buildxResultError(res)
	}
	run.ImageDigest = res.Digest
	logbuf.printf("Pushed manifest list %s", res.Digest)
	s.afterPush(ctx, d, run, logbuf)
	return nil
}

func buildxResultError(res *coreagent.BuildxPayload) error {
	sentinel := ErrBuildxBuilderFailed
	switch res.ErrorCode {
	case coreagent.BuildxErrMissing:
		sentinel = ErrBuildxMissing
	case coreagent.BuildxErrPlatformUnsupported:
		sentinel = ErrBuildxPlatformUnsupported
	case coreagent.BuildxErrContextRejected:
		sentinel = ErrBuildxContextRejected
	case coreagent.BuildxErrPushFailed:
		sentinel = ErrBuildxPushFailed
	case coreagent.BuildxErrCancelled:
		sentinel = ErrBuildxCancelled
	}
	if detail := strings.TrimSpace(res.Error); detail != "" {
		return fmt.Errorf("%w: %s", sentinel, detail)
	}
	return sentinel
}

// buildxAuths collects the stored login of the push registry and of each base-image host,
// registering every password for redaction. A base-image login goes only when the
// definition's creator may use stored registries: the push login was chosen by saving the
// repository, a FROM line can name any registry McHarbor holds a login for.
func (s *Service) buildxAuths(ctx context.Context, d *storedDefinition, baseHosts []string, logbuf *runLog) (map[string]coreagent.BuildxAuth, error) {
	auths := map[string]coreagent.BuildxAuth{}
	if s.registries == nil {
		return auths, nil
	}
	repo, err := registrytags.ParseRepository(d.Repository)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidRepository, err)
	}
	add := func(host string) (bool, error) {
		user, pass, found, err := s.registries.CredentialsForHost(ctx, host)
		if err != nil {
			return false, fmt.Errorf("reading registry credentials: %w", err)
		}
		if found {
			logbuf.addSecret(pass)
			auths[host] = coreagent.BuildxAuth{Username: user, Password: pass}
		}
		return found, nil
	}
	if _, err := add(repo.Host); err != nil {
		return nil, err
	}
	allowed, decided := false, false
	for _, host := range baseHosts {
		if _, seen := auths[host]; seen || host == repo.Host {
			continue
		}
		if !decided {
			allowed, decided = s.creatorMayUseRegistries(ctx, d), true
		}
		if allowed {
			if _, err := add(host); err != nil {
				return nil, err
			}
			continue
		}
		if _, _, found, err := s.registries.CredentialsForHost(ctx, host); err == nil && found {
			logbuf.printf("Not sending the stored login for %s: the definition's creator lacks registry.view", host)
		}
	}
	return auths, nil
}

// creatorMayUseRegistries asks the wired check for the definition's creator by user id; no
// creator, no check or a failed check reads as no, so a stored login never leaks by default.
func (s *Service) creatorMayUseRegistries(ctx context.Context, d *storedDefinition) bool {
	if s.registryUse == nil || d.creatorID == "" {
		return false
	}
	ok, err := s.registryUse(ctx, d.creatorID)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("builds: checking the creator's registry access failed", "definition", d.ID, "error", err)
		}
		return false
	}
	return ok
}

// registryViewPermission is the registry module's view key, named here because a module
// cannot import a sibling; it gates every stored registry login.
const registryViewPermission rbac.Permission = "registry.view"

// registryUseFor answers whether userID, acting unattended, may use stored registry logins:
// an active user whose global grants hold registry.view and whom no ABAC policy or per-user deny refuses.
// A nil RBAC service yields a nil check, which buildxAuths reads as no.
func registryUseFor(rb *rbac.Service, store *Store) func(ctx context.Context, userID string) (bool, error) {
	if rb == nil || store == nil {
		return nil
	}
	return func(ctx context.Context, userID string) (bool, error) {
		active, err := store.userActive(ctx, userID)
		if err != nil || !active {
			return false, err
		}
		if matched, allow := rb.PolicyDecision(ctx, rbac.AuthzRequest{UserID: userID, Permission: registryViewPermission,
			ResourceType: "registry", Unattended: true}); matched && !allow {
			return false, nil
		}
		return rb.HasPermissionUnattended(ctx, userID, "", registryViewPermission)
	}
}

// baseImageHosts returns the registry host of every external image a Dockerfile's FROM
// lines pull, in order; stage names, scratch and ARG-built references are skipped.
func baseImageHosts(dockerfile string) []string {
	stages := map[string]bool{}
	seen := map[string]bool{}
	var hosts []string
	for _, line := range strings.Split(dockerfile, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || !strings.EqualFold(fields[0], "FROM") {
			continue
		}
		i := 1
		for i < len(fields) && strings.HasPrefix(fields[i], "--") {
			i++
		}
		if i >= len(fields) {
			continue
		}
		// The alias is registered after the lookup: `FROM app AS app` pulls an image named app.
		host := imageHost(fields[i], stages)
		if alias := i + 2; alias < len(fields) && strings.EqualFold(fields[i+1], "AS") {
			stages[strings.ToLower(fields[alias])] = true
		}
		if host != "" && !seen[host] {
			seen[host] = true
			hosts = append(hosts, host)
		}
	}
	return hosts
}

func imageHost(image string, stages map[string]bool) string {
	lower := strings.ToLower(image)
	if lower == "scratch" || stages[lower] || strings.Contains(image, "$") {
		return ""
	}
	repo, _, _ := strings.Cut(image, "@")
	if slash := strings.LastIndex(repo, "/"); strings.LastIndex(repo, ":") > slash {
		repo = repo[:strings.LastIndex(repo, ":")]
	}
	parsed, err := registrytags.ParseRepository(repo)
	if err != nil {
		return ""
	}
	return parsed.Host
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path) //nolint:gosec // the path is the run's own staged context under the data directory
	if err != nil {
		return "", fmt.Errorf("opening the build context: %w", err)
	}
	defer func() { closeutil.Report(f.Close(), "context.tar") }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", fmt.Errorf("hashing the build context: %w", err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// readDockerfile returns the Dockerfile's text from the context files, bounded, so its
// FROM lines can name the base-image registries; a missing or huge file reads as empty.
func readDockerfile(files []treeFile, name string) string {
	for _, f := range files {
		if f.name != name || f.open == nil {
			continue
		}
		rc, err := f.open()
		if err != nil {
			return ""
		}
		defer func() { closeutil.Report(rc.Close(), "Dockerfile") }()
		raw, err := io.ReadAll(io.LimitReader(rc, 1<<20))
		if err != nil {
			return ""
		}
		return string(raw)
	}
	return ""
}
