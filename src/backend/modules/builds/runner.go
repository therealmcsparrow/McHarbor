// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/moby/moby/api/pkg/authconfig"
	mobyregistry "github.com/moby/moby/api/types/registry"
	dockerclient "github.com/moby/moby/client"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/cronspec"
	coredemo "github.com/therealmcsparrow/mcharbor/core/demo"
	"github.com/therealmcsparrow/mcharbor/core/registrytags"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// Start runs the scheduler and the interrupted-run sweep until ctx ends.
func (s *Service) Start(ctx context.Context) {
	go func() { // goroutine lifecycle: exits when ctx (the app's background context) is cancelled
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		s.sweepStale(ctx)
		for {
			select {
			case <-ctx.Done():
				s.wg.Wait()
				return
			case t := <-ticker.C:
				s.sweepStale(ctx)
				s.tick(ctx, t.UTC())
			}
		}
	}()
}

func (s *Service) sweepStale(ctx context.Context) {
	if n, err := s.store.pruneDeliveries(ctx); err != nil {
		s.logger.Warn("builds: pruning webhook deliveries failed", "error", err)
	} else if n > 0 {
		s.logger.Debug("builds: pruned webhook deliveries", "count", n)
	}
	if n, err := s.store.failStale(ctx, staleAfter); err != nil {
		s.logger.Warn("builds: closing interrupted builds failed", "error", err)
	} else if n > 0 {
		s.logger.Info("builds: closed interrupted builds", "count", n)
	}
}

// tick starts every scheduled definition due this minute, on the HA leader
// only and never in demo mode, where a push would reach a real registry.
func (s *Service) tick(ctx context.Context, now time.Time) {
	if coredemo.Active() || (s.leader != nil && !s.leader(ctx)) {
		return
	}
	defs, err := s.store.scheduledDefinitions(ctx)
	if err != nil {
		s.logger.Warn("builds: listing scheduled builds failed", "error", err)
		return
	}
	minute := now.Format("200601021504")
	for i := range defs {
		d := defs[i]
		if !cronspec.Matches(d.Schedule, now) {
			continue
		}
		s.mu.Lock()
		fired := s.lastFired[d.ID] == minute
		s.lastFired[d.ID] = minute
		s.mu.Unlock()
		if fired {
			continue
		}
		run, err := s.startRun(ctx, &d, TriggerSchedule, "system")
		if err != nil {
			if !errors.Is(err, ErrAlreadyRunning) {
				s.logger.Warn("builds: scheduled build did not start", "definition", d.ID, "error", err)
			}
			continue
		}
		s.recordSystem(ctx, "build.run", d.ID, d.Name, d.BuilderEnvironmentID, "scheduled build "+run.ID+" started")
	}
}

func (s *Service) recordSystem(ctx context.Context, action, id, name, envID, details string) {
	if s.audit == nil {
		return
	}
	if err := s.audit.RecordContext(ctx, "system", "system", audit.Entry{
		Action: action, Severity: "info", EntityType: "build_definition", EntityID: id, EntityName: name,
		EnvironmentID: envID, Details: details,
	}); err != nil {
		s.logger.Warn("builds: auditing a build failed", "error", err)
	}
}

// Run queues a run of the definition id and starts it in the background.
func (s *Service) Run(ctx context.Context, id, trigger, startedBy string) (*Run, error) {
	d, err := s.store.definition(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.startRun(ctx, d, trigger, startedBy)
}

// startRun claims d's single run slot, records the run and executes it on a
// goroutine bounded by buildTimeout and the app context.
func (s *Service) startRun(ctx context.Context, d *storedDefinition, trigger, startedBy string) (*Run, error) {
	if coredemo.Active() {
		return nil, ErrDemoMode
	}
	ok, err := s.store.IsBuilder(ctx, d.BuilderEnvironmentID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrNotBuilder
	}
	s.mu.Lock()
	if _, busy := s.running[d.ID]; busy {
		s.mu.Unlock()
		return nil, ErrAlreadyRunning
	}
	s.running[d.ID] = ""
	s.mu.Unlock()

	run, err := s.store.CreateRun(ctx, d, trigger, startedBy)
	if err != nil {
		s.release(d.ID, "")
		return nil, err
	}
	runCtx, cancel := context.WithTimeout(ctx, buildTimeout)
	s.mu.Lock()
	s.running[d.ID] = run.ID
	s.cancels[run.ID] = cancel
	s.mu.Unlock()

	s.wg.Add(1)
	go func() { // goroutine lifecycle: bounded by buildTimeout; Cancel and Delete end it early
		defer s.wg.Done()
		defer cancel()
		defer s.release(d.ID, run.ID)
		s.execute(runCtx, d, run)
	}()
	return run, nil
}

func (s *Service) release(defID, runID string) {
	s.mu.Lock()
	delete(s.running, defID)
	if runID != "" {
		delete(s.cancels, runID)
	}
	s.mu.Unlock()
}

// Wait blocks until every started run has finished; tests use it.
func (s *Service) Wait() { s.wg.Wait() }

// maxMemoryLogBytes bounds a run's in-memory log; past it the buffer is cut
// back to the stored tail, so a chatty 60-minute build cannot grow the heap.
const maxMemoryLogBytes = maxLogBytes + maxLogBytes/4

// runLog collects a run's output and flushes it to the database periodically,
// which is also when a cancel raised on another node is noticed. Every value
// resolved from the vault is redacted before it is buffered or persisted.
type runLog struct {
	mu      sync.Mutex
	b       strings.Builder
	commit  string
	secrets []string
}

// addSecret registers a resolved value for redaction, longest first so a
// secret containing another is replaced whole.
func (l *runLog) addSecret(v string) {
	if v == "" {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, s := range l.secrets {
		if s == v {
			return
		}
	}
	l.secrets = append(l.secrets, v)
	sort.SliceStable(l.secrets, func(i, j int) bool { return len(l.secrets[i]) > len(l.secrets[j]) })
}

// redact returns text with every registered secret replaced.
func (l *runLog) redact(text string) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return redactValues(text, l.secrets)
}

func (l *runLog) printf(format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	if !strings.HasSuffix(line, "\n") {
		line += "\n"
	}
	l.write(line)
}

func (l *runLog) write(text string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.b.WriteString(redactValues(text, l.secrets))
	if l.b.Len() > maxMemoryLogBytes {
		kept := capLog(l.b.String())
		l.b.Reset()
		l.b.WriteString(kept)
	}
}

// snapshot redacts the whole buffer again, which also catches a secret the
// daemon split across two stream messages.
func (l *runLog) snapshot() (string, string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return redactValues(l.b.String(), l.secrets), l.commit
}

func (l *runLog) setCommit(c string) {
	l.mu.Lock()
	l.commit = c
	l.mu.Unlock()
}

// execute runs one build end to end and always records an outcome.
func (s *Service) execute(ctx context.Context, d *storedDefinition, run *Run) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	logbuf := &runLog{}
	if err := s.store.markRunning(ctx, run.ID); err != nil {
		s.logger.Warn("builds: marking a run running failed", "run", run.ID, "error", err)
	}

	flushDone := make(chan struct{})
	var flusher sync.WaitGroup
	flusher.Add(1)
	go func() { // goroutine lifecycle: ends when flushDone is closed below
		defer flusher.Done()
		t := time.NewTicker(progressEvery)
		defer t.Stop()
		for {
			select {
			case <-flushDone:
				return
			case <-t.C:
				text, commit := logbuf.snapshot()
				cancelled, err := s.store.saveProgress(context.WithoutCancel(ctx), run.ID, text, commit)
				if err != nil {
					s.logger.Warn("builds: saving progress failed", "run", run.ID, "error", err)
				}
				if cancelled {
					cancel()
				}
			}
		}
	}()

	err := s.build(ctx, d, run, logbuf)
	close(flushDone)
	flusher.Wait()

	status, msg := StatusSucceeded, ""
	switch {
	case err == nil:
		logbuf.printf("Build finished.")
	case ctx.Err() != nil && errors.Is(context.Cause(ctx), context.Canceled):
		status, msg = StatusCancelled, "the build was cancelled"
		logbuf.printf("Build cancelled.")
	case ctx.Err() != nil:
		status, msg = StatusFailed, fmt.Sprintf("the build did not finish within %s", buildTimeout)
		logbuf.printf("ERROR: %s", msg)
	default:
		status, msg = StatusFailed, logbuf.redact(err.Error())
		logbuf.printf("ERROR: %s", msg)
	}
	text, commit := logbuf.snapshot()
	run.CommitSHA = commit
	if err := s.store.finishRun(context.WithoutCancel(ctx), run, status, text, msg); err != nil {
		s.logger.Error("builds: recording a build outcome failed", "run", run.ID, "error", err)
	}
}

// build fetches the source, sends the context, tags and pushes.
func (s *Service) build(ctx context.Context, d *storedDefinition, run *Run, logbuf *runLog) error {
	if s.clients == nil {
		return errors.New("no Docker client pool is wired")
	}
	// A builder that lost buildx since the definition was saved is refused before the
	// repository is fetched or a secret resolved.
	if len(d.Platforms) > 1 || d.Builder == BuilderRailpack {
		target, err := s.multiPlatformTarget(ctx, d.BuilderEnvironmentID)
		if err != nil {
			return railpackBuildxErr(d.Builder, err)
		}
		if d.Builder == BuilderRailpack {
			if err := railpackReady(target); err != nil {
				return err
			}
		}
	}
	scope := s.runScope(ctx, &d.Definition)
	token, err := s.resolve(ctx, d.GitTokenRef, scope, "gitToken", logbuf)
	if err != nil {
		return err
	}
	args := make(map[string]*string, len(d.BuildArgs))
	for k, v := range d.BuildArgs {
		resolved, err := s.resolve(ctx, v, scope, "buildArg:"+k, logbuf)
		if err != nil {
			return err
		}
		args[k] = &resolved
	}

	workDir, err := s.workDir(run.ID)
	if err != nil {
		return err
	}
	defer closeutil.RemoveAll(workDir)

	fetchRef := fetchRefFor(d)
	logbuf.printf("Fetching %s at %s", scrubCredentials(d.RepoURL, d.RepoURL, token), fetchRef)
	commit, err := fetchCommit(ctx, filepath.Join(workDir, "repo"), d.RepoURL, gitAuth(d.GitUsername, token), fetchRef, defaultFetchLimits())
	if err != nil {
		return errors.New(scrubCredentials(err.Error(), d.RepoURL, token))
	}
	sha := commit.Hash.String()
	logbuf.setCommit(sha)
	run.CommitSHA = sha
	logbuf.printf("Commit %s: %s", sha, firstLine(commit.Message))

	refs, err := RenderTags(d.Repository, d.TagTemplates, TagVars{Commit: sha, Ref: d.Ref, Date: s.now()})
	if err != nil {
		return err
	}
	run.ImageRefs = refs

	pack := d.Builder == BuilderRailpack || d.Builder == BuilderNixpacks
	wantDockerfile := d.DockerfilePath
	if pack {
		wantDockerfile = ""
	}
	files, err := contextFiles(commit, d.ContextPath, wantDockerfile)
	if err != nil {
		return err
	}
	tarPath := filepath.Join(workDir, "context.tar")
	if err := writeTarFile(tarPath, files, commit.Committer.When); err != nil {
		return err
	}
	var plan *buildpackPlan
	if pack {
		cli, err := s.clients(ctx, d.BuilderEnvironmentID)
		if err != nil {
			return err
		}
		helperDocker, ok := cli.(buildpackDocker)
		if !ok {
			return fmt.Errorf("the builder's Docker client cannot run a %s helper", d.Builder)
		}
		if plan, err = s.planBuildpack(ctx, helperDocker, d, run.ID, tarPath, logbuf); err != nil {
			return err
		}
		files = withGenerated(files, plan.files)
		if err := writeTarFile(tarPath, files, commit.Committer.When); err != nil {
			return err
		}
		planned := *d
		planned.DockerfilePath = plan.dockerfile
		if plan.syntax != "" && len(planned.Platforms) == 0 {
			planned.Platforms = []string{plan.platform}
		}
		d = &planned
	}
	// A Railpack plan is built by its BuildKit frontend, which needs a client session the daemon API
	// only offers over a hijacked connection, so it goes through docker buildx like several platforms.
	if len(d.Platforms) > 1 || (plan != nil && plan.syntax != "") {
		plain := make(map[string]string, len(args))
		for k, v := range args {
			plain[k] = *v
		}
		job := buildxJob{tarPath: tarPath, dockerfile: readDockerfile(files, d.DockerfilePath), refs: refs, revision: sha, args: plain}
		if plan != nil {
			job.syntax = plan.syntax
		}
		return s.buildMulti(ctx, d, run, logbuf, job)
	}
	ctxFile, err := os.Open(tarPath) //nolint:gosec // the path is built from the run id under the data directory
	if err != nil {
		return fmt.Errorf("opening the build context: %w", err)
	}
	defer func() { closeutil.Report(ctxFile.Close(), "context.tar") }()

	cli, err := s.clients(ctx, d.BuilderEnvironmentID)
	if err != nil {
		return err
	}
	auth, authConfigs, err := s.registryAuth(ctx, d.Repository)
	if err != nil {
		return err
	}
	opts := dockerclient.ImageBuildOptions{
		Tags: refs, Dockerfile: d.DockerfilePath, Target: d.Target, BuildArgs: args, NoCache: d.NoCache,
		Remove: true, ForceRemove: true, PullParent: true, AuthConfigs: authConfigs,
		Labels: map[string]string{"org.opencontainers.image.source": d.RepoURL, "org.opencontainers.image.revision": sha},
	}
	if len(d.Platforms) == 1 {
		p := strings.Split(d.Platforms[0], "/")
		plat := ocispec.Platform{OS: p[0], Architecture: p[1]}
		if len(p) == 3 {
			plat.Variant = p[2]
		}
		opts.Platforms = []ocispec.Platform{plat}
	}
	logbuf.printf("Building on %s as %s", d.BuilderEnvironmentID, strings.Join(refs, ", "))
	res, err := cli.ImageBuild(ctx, ctxFile, opts)
	if err != nil {
		return fmt.Errorf("starting the image build: %w", err)
	}
	if _, err := streamProgress(res.Body, logbuf); err != nil {
		return err
	}
	if !d.Push {
		logbuf.printf("Push is off; the image stays on the builder.")
		return nil
	}
	for _, ref := range refs {
		logbuf.printf("Pushing %s", ref)
		push, err := cli.ImagePush(ctx, ref, dockerclient.ImagePushOptions{RegistryAuth: auth})
		if err != nil {
			return fmt.Errorf("pushing %s: %w", ref, err)
		}
		digest, err := streamProgress(push, logbuf)
		if err != nil {
			return fmt.Errorf("pushing %s: %w", ref, err)
		}
		if digest != "" {
			run.ImageDigest = digest
		}
	}
	s.afterPush(ctx, d, run, logbuf)
	return nil
}

// runScope is what a run resolves under: only references a save recorded for the definition
// resolve, once the upgrade seed has finished or at once for a definition saved after the upgrade.
// Until the seed is done, no run turns a reference into a link.
func (s *Service) runScope(ctx context.Context, d *Definition) secrets.ResolveScope {
	return secrets.ResolveScope{EnvironmentID: d.BuilderEnvironmentID, ResourceType: "module", ResourceID: "builds:" + d.ID,
		ResourceName: d.Name, LinkedOnly: s.refSeed.EnforceFor(ctx, "module", "builds:"+d.ID, d.CreatedAt),
		RecordExistingOnly: !s.refSeed.Complete(ctx)}
}

// resolve substitutes value's references from the builder environment's own
// secrets only: a name with no environment-scoped secret is refused rather
// than falling through to a global one. Each plaintext is registered with
// logbuf before it is used, so no later log line can carry it.
func (s *Service) resolve(ctx context.Context, value string, scope secrets.ResolveScope, field string, logbuf *runLog) (string, error) {
	if !secrets.ContainsReference(value) {
		return value, nil
	}
	if s.secrets == nil {
		return "", errors.New("the secrets vault is not wired, so a ${secret:...} reference cannot be resolved")
	}
	for _, name := range secretNames(value) {
		ok, err := s.secrets.EnvironmentSecretExists(ctx, scope.EnvironmentID, name)
		if err != nil {
			return "", fmt.Errorf("resolving %s: %w", field, err)
		}
		if !ok {
			return "", fmt.Errorf("resolving %s: %w: no secret %s is scoped to %s", field, ErrSecretOutOfScope, name, scope.EnvironmentID)
		}
		plain, err := s.secrets.ResolveValue(ctx, "${secret:"+name+"}", scope, field)
		if err != nil {
			return "", fmt.Errorf("resolving %s: %w", field, err)
		}
		logbuf.addSecret(plain)
	}
	// External references get the same two rules: the source must belong to the builder
	// environment itself (an installation-wide source does not count, as a global secret does
	// not), and each value is registered on its own, so it is masked inside a longer string too.
	// Each is fetched once: its reference is swapped for a placeholder before the vault pass and
	// the fetched value is put back after it, so the vault never parses a fetched value either.
	var fetched []string
	for i, name := range secrets.ExternalReferences(value) {
		src, ok := s.secrets.(externalSourceScope)
		if !ok {
			return "", fmt.Errorf("resolving %s: %w: %s cannot be scoped", field, ErrSecretOutOfScope, name)
		}
		envID, found, err := src.ExternalSourceEnvironment(ctx, name)
		if err != nil {
			return "", fmt.Errorf("resolving %s: %w", field, err)
		}
		if !found || envID == "" || envID != scope.EnvironmentID {
			return "", fmt.Errorf("resolving %s: %w: the source of %s is not scoped to %s", field, ErrSecretOutOfScope, name, scope.EnvironmentID)
		}
		plain, err := s.secrets.ResolveValue(ctx, "${secret:"+name+"}", scope, field)
		if err != nil {
			return "", fmt.Errorf("resolving %s: %w", field, err)
		}
		logbuf.addSecret(plain)
		marker := externalPlaceholder(i)
		value = strings.ReplaceAll(value, "${secret:"+name+"}", marker)
		fetched = append(fetched, marker, plain)
	}
	out, err := s.secrets.ResolveValue(ctx, value, scope, field)
	if err != nil {
		return "", fmt.Errorf("resolving %s: %w", field, err)
	}
	if len(fetched) > 0 {
		out = strings.NewReplacer(fetched...).Replace(out)
	}
	logbuf.addSecret(out)
	return out, nil
}

// externalPlaceholder stands in for the i-th external reference during the vault pass. NUL bytes
// cannot appear in a stored reference, so the marker cannot collide with real text.
func externalPlaceholder(i int) string {
	return "\x00mcharbor-ext-" + strconv.Itoa(i) + "\x00"
}

func (s *Service) workDir(runID string) (string, error) {
	if strings.TrimSpace(s.dataDir) == "" {
		return "", errors.New("no data directory is configured, so the repository cannot be fetched")
	}
	dir := filepath.Join(s.dataDir, "builds", "work", runID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("creating the build work directory: %w", err)
	}
	return dir, nil
}

// registryAuth returns the encoded push auth for repository's host and the
// same login for the build, so a private base image on that registry pulls.
func (s *Service) registryAuth(ctx context.Context, repository string) (string, map[string]mobyregistry.AuthConfig, error) {
	if s.registries == nil {
		return "", nil, nil
	}
	repo, err := registrytags.ParseRepository(repository)
	if err != nil {
		return "", nil, fmt.Errorf("%w: %w", ErrInvalidRepository, err)
	}
	user, pass, found, err := s.registries.CredentialsForHost(ctx, repo.Host)
	if err != nil {
		return "", nil, fmt.Errorf("reading registry credentials: %w", err)
	}
	if !found {
		return "", nil, nil
	}
	cfg := mobyregistry.AuthConfig{Username: user, Password: pass, ServerAddress: repo.Host}
	encoded, err := authconfig.Encode(cfg)
	if err != nil {
		return "", nil, fmt.Errorf("encoding registry auth: %w", err)
	}
	return encoded, map[string]mobyregistry.AuthConfig{repo.Host: cfg}, nil
}

func writeTarFile(path string, files []treeFile, mtime time.Time) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600) //nolint:gosec // the path is built from the run id under the data directory
	if err != nil {
		return fmt.Errorf("creating the build context: %w", err)
	}
	werr := writeContextTar(f, files, defaultContextLimits(), mtime)
	cerr := f.Close()
	if werr != nil {
		return werr
	}
	if cerr != nil {
		return fmt.Errorf("writing the build context: %w", cerr)
	}
	return nil
}

// progressMessage is one line of the daemon's JSON progress stream.
type progressMessage struct {
	Stream      string `json:"stream"`
	Status      string `json:"status"`
	ID          string `json:"id"`
	Progress    string `json:"progress"`
	Error       string `json:"error"`
	ErrorDetail *struct {
		Message string `json:"message"`
	} `json:"errorDetail"`
	Aux json.RawMessage `json:"aux"`
}

// streamProgress copies a build or push stream into the log and returns the
// pushed digest; an error message in the stream fails the step, because the
// daemon reports a failed build with a 200 and an error line.
func streamProgress(body io.ReadCloser, logbuf *runLog) (string, error) {
	defer func() { closeutil.Report(body.Close(), "progress stream") }()
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 64<<10), 4<<20)
	digest := ""
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var m progressMessage
		if err := json.Unmarshal(line, &m); err != nil {
			logbuf.write(string(line) + "\n")
			continue
		}
		if m.ErrorDetail != nil && m.ErrorDetail.Message != "" {
			return digest, errors.New(m.ErrorDetail.Message)
		}
		if m.Error != "" {
			return digest, errors.New(m.Error)
		}
		switch {
		case m.Stream != "":
			logbuf.write(m.Stream)
		case m.Status != "" && m.Progress == "":
			if m.ID != "" {
				logbuf.printf("%s: %s", m.ID, m.Status)
			} else {
				logbuf.printf("%s", m.Status)
			}
		}
		if len(m.Aux) > 0 {
			var aux struct {
				Digest string `json:"Digest"`
			}
			if json.Unmarshal(m.Aux, &aux) == nil && aux.Digest != "" {
				digest = aux.Digest
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return digest, fmt.Errorf("reading the daemon's progress: %w", err)
	}
	return digest, nil
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	if len(s) > 120 {
		s = s[:120]
	}
	return s
}

// fetchRefFor returns what a build fetches: the commit a webhook pinned, else
// the definition's own ref.
func fetchRefFor(d *storedDefinition) string {
	if d.pinSHA != "" {
		return d.pinSHA
	}
	return d.Ref
}
