// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"time"

	dockerclient "github.com/moby/moby/client"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// SecretResolver resolves `${secret:NAME}` references through the vault;
// main.go wires the core secrets service in. EnvironmentSecretExists lets a
// build refuse a name that would otherwise fall through to a global secret.
type SecretResolver interface {
	ResolveValue(ctx context.Context, value string, scope secrets.ResolveScope, field string) (string, error)
	EnvironmentSecretExists(ctx context.Context, envID, name string) (bool, error)
}

// RegistryCredentials finds the stored registry login for a host; the registry
// module's service answers it directly, passed in by main.go.
type RegistryCredentials interface {
	CredentialsForHost(ctx context.Context, host string) (username, password string, found bool, err error)
}

// builderClient is the part of the Docker client a build uses. Every call is a
// plain POST, so it travels over the agent transport without postHijacked.
type builderClient interface {
	ImageBuild(ctx context.Context, buildContext io.Reader, options dockerclient.ImageBuildOptions) (dockerclient.ImageBuildResult, error)
	ImagePush(ctx context.Context, image string, options dockerclient.ImagePushOptions) (dockerclient.ImagePushResponse, error)
	BuildCachePrune(ctx context.Context, opts dockerclient.BuildCachePruneOptions) (dockerclient.BuildCachePruneResult, error)
}

// auditRecorder is the part of *audit.Logger a scheduled or webhook run uses,
// since no request carries those.
type auditRecorder interface {
	RecordContext(ctx context.Context, userID, username string, e audit.Entry) error
}

// Errors the handler maps to a status of their own.
var (
	ErrAlreadyRunning      = errors.New("a build of this definition is already running")
	ErrRunNotActive        = errors.New("the build is not running")
	ErrDemoMode            = errors.New("builds do not run in demo mode")
	ErrEncryptionMissing   = errors.New("the webhook secret cannot be stored without encryption")
	ErrWebhookNotAvailable = errors.New("the definition has no webhook secret")
	ErrWebhookReplay       = errors.New("this webhook delivery was already received")
	ErrSecretOutOfScope    = errors.New("a build reads only secrets scoped to its builder environment")
)

// Runner limits.
const (
	maxConcurrentBuilds = 2
	buildTimeout        = 60 * time.Minute
	progressEvery       = 2 * time.Second
	staleAfter          = 5 * time.Minute
	leaderName          = "image-builds"
)

// Service owns build definitions, builders and the runner that executes them.
type Service struct {
	store      *Store
	enc        *encryption.Service
	secrets    SecretResolver
	registries RegistryCredentials
	clients    func(ctx context.Context, envID string) (builderClient, error)
	buildxFor  func(ctx context.Context, envID string) (buildxTarget, error)
	transfers  *contextTransfers
	// relay fetches a context another node issued; nil on a node that cannot reach its peers.
	relay ContextRelay
	// registryUse says whether a definition's creator may use stored registry logins; nil
	// withholds every base-image login.
	registryUse func(ctx context.Context, userID string) (bool, error)
	sbom        SBOMGenerator
	spdx        SPDXGenerator
	redeployer  StackRedeployer
	dataDir     string
	logger      *slog.Logger
	audit       auditRecorder
	leader      func(ctx context.Context) bool
	now         func() time.Time
	// refSeed is the upgrade seed of stored references; a run insists on recorded ones once done.
	refSeed *secrets.SeedGate

	slots     chan struct{}
	mu        sync.Mutex
	running   map[string]string
	cancels   map[string]context.CancelFunc
	lastFired map[string]string
	wg        sync.WaitGroup
}

// NewService builds the service over a Docker pool; secrets and registries
// may be nil, which fails a secret reference and pushes anonymously.
func NewService(store *Store, pool *docker.ClientPool, enc *encryption.Service, secretsResolver SecretResolver,
	registries RegistryCredentials, dataDir string, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	s := &Service{
		store: store, enc: enc, secrets: secretsResolver, registries: registries, dataDir: dataDir, logger: logger,
		now: func() time.Time { return time.Now().UTC() }, slots: make(chan struct{}, maxConcurrentBuilds),
		running: map[string]string{}, cancels: map[string]context.CancelFunc{}, lastFired: map[string]string{},
		transfers: newContextTransfers(store.db), refSeed: secrets.NewSeedGate(store.db, secretRefSeedTable),
	}
	if pool != nil {
		s.clients = func(ctx context.Context, envID string) (builderClient, error) {
			cli, err := pool.GetContext(ctx, envID)
			if err != nil {
				return nil, fmt.Errorf("connecting to builder %s: %w", envID, err)
			}
			return cli, nil
		}
		s.buildxFor = poolBuildx(pool, dataDir)
	}
	return s
}

// Store exposes the data layer to the handler's environment pins.
func (s *Service) Store() *Store { return s.store }

// validateForSave normalises in and checks that its builder is flagged.
func (s *Service) validateForSave(ctx context.Context, in DefinitionInput) (DefinitionInput, error) {
	in, err := normalize(in)
	if err != nil {
		return in, err
	}
	ok, err := s.store.IsBuilder(ctx, in.BuilderEnvironmentID)
	if err != nil {
		return in, err
	}
	if !ok {
		return in, ErrNotBuilder
	}
	// Several platforms need docker buildx on the builder; refusing at save time names the
	// requirement now instead of failing the first scheduled run hours later.
	if len(in.Platforms) > 1 || in.Builder == BuilderRailpack {
		target, err := s.multiPlatformTarget(ctx, in.BuilderEnvironmentID)
		if err != nil {
			return in, railpackBuildxErr(in.Builder, err)
		}
		if in.Builder == BuilderRailpack {
			if err := railpackReady(target); err != nil {
				return in, err
			}
		}
	}
	return in, nil
}

// Create validates and stores a new definition. createdByID is what an
// unattended redeploy is later authorised as; createdBy is the display name.
func (s *Service) Create(ctx context.Context, in DefinitionInput, createdByID, createdBy string) (*Definition, error) {
	in, err := s.validateForSave(ctx, in)
	if err != nil {
		return nil, err
	}
	d, err := s.store.CreateDefinition(ctx, in, createdByID, createdBy)
	if err != nil {
		return nil, err
	}
	// The id exists only once the row does, so a refused approval removes the new definition again.
	if err := s.approveExternal(ctx, d.ID, in, nil); err != nil {
		if derr := s.store.DeleteDefinition(ctx, d.ID); derr != nil {
			return nil, fmt.Errorf("%w (removing the refused definition also failed: %w)", err, derr)
		}
		return nil, err
	}
	return d, nil
}

// Update validates and replaces a definition.
func (s *Service) Update(ctx context.Context, id string, in DefinitionInput) (*Definition, error) {
	in, err := s.validateForSave(ctx, in)
	if err != nil {
		return nil, err
	}
	current, err := s.store.definition(ctx, id)
	if err != nil {
		return nil, err
	}
	// A definition moved to another builder resolves at a new scope, so nothing it held counts.
	var stored map[string]string
	if current.BuilderEnvironmentID == in.BuilderEnvironmentID {
		stored = secretFields(current.GitTokenRef, current.BuildArgs)
	}
	if err := s.approveExternal(ctx, id, in, stored); err != nil {
		return nil, err
	}
	return s.store.UpdateDefinition(ctx, id, in)
}

// externalSourceScope reports which environment an external reference's source belongs to.
type externalSourceScope interface {
	ExternalSourceEnvironment(ctx context.Context, name string) (string, bool, error)
}

// externalApprover is the vault's save-time check for `${secret:ext://...}`.
type externalApprover interface {
	ApproveExternalReferences(ctx context.Context, res secrets.ExternalResource, values ...string) error
}

// referenceApprover is the vault's save-time check for every `${secret:...}`.
type referenceApprover interface {
	ApproveReferences(ctx context.Context, res secrets.ReferenceTarget, fields, stored map[string]string) error
}

// secretFields is a definition's resolvable fields under the names a run resolves them by.
func secretFields(gitTokenRef string, buildArgs map[string]string) map[string]string {
	fields := make(map[string]string, len(buildArgs)+1)
	if gitTokenRef != "" {
		fields["gitToken"] = gitTokenRef
	}
	for k, v := range buildArgs {
		fields["buildArg:"+k] = v
	}
	return fields
}

// approveExternal checks the definition's references for its builds, as the person saving, under
// the resource a run resolves with: a new vault reference needs secrets.use and is recorded, an
// ext:// one needs its source's approval. stored is the saved definition's fields (nil on create),
// so an unchanged one never fails a save. A vault without the vault check approves ext:// only.
func (s *Service) approveExternal(ctx context.Context, id string, in DefinitionInput, stored map[string]string) error {
	if a, ok := s.secrets.(referenceApprover); ok {
		return a.ApproveReferences(ctx, secrets.ReferenceTarget{Type: "module", ID: "builds:" + id,
			EnvironmentID: in.BuilderEnvironmentID, Name: in.Name}, secretFields(in.GitTokenRef, in.BuildArgs), stored)
	}
	a, ok := s.secrets.(externalApprover)
	if !ok {
		return nil
	}
	values := []string{in.GitTokenRef}
	for _, v := range in.BuildArgs {
		values = append(values, v)
	}
	return a.ApproveExternalReferences(ctx, secrets.ExternalResource{Type: "module", ID: "builds:" + id,
		EnvironmentID: in.BuilderEnvironmentID}, values...)
}

// Get returns one definition.
func (s *Service) Get(ctx context.Context, id string) (*Definition, error) {
	d, err := s.store.definition(ctx, id)
	if err != nil {
		return nil, err
	}
	return &d.Definition, nil
}

// Delete cancels any active run of id and removes it with its history.
func (s *Service) Delete(ctx context.Context, id string) (*Definition, error) {
	d, err := s.store.definition(ctx, id)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	if runID, ok := s.running[id]; ok {
		if cancel := s.cancels[runID]; cancel != nil {
			cancel()
		}
	}
	s.mu.Unlock()
	if err := s.store.DeleteDefinition(ctx, id); err != nil {
		return nil, err
	}
	if f, ok := s.secrets.(externalForgetter); ok {
		if err := f.ForgetExternalApprovals(ctx, "module", "builds:"+id); err != nil {
			slog.Warn("builds: dropping external secret approvals failed", "definition", id, "error", err)
		}
	}
	return &d.Definition, nil
}

// externalForgetter drops a deleted definition's external approvals.
type externalForgetter interface {
	ForgetExternalApprovals(ctx context.Context, resourceType, resourceID string) error
}

// GenerateWebhookSecret mints, encrypts and stores a definition's secret and
// returns the plaintext, which no later call can produce again.
func (s *Service) GenerateWebhookSecret(ctx context.Context, id string) (string, error) {
	if s.enc == nil {
		return "", ErrEncryptionMissing
	}
	plain, err := newWebhookSecret()
	if err != nil {
		return "", err
	}
	stored, err := s.enc.Encrypt(plain)
	if err != nil {
		return "", fmt.Errorf("encrypting webhook secret: %w", err)
	}
	if err := s.store.setWebhookSecret(ctx, id, stored); err != nil {
		return "", err
	}
	return plain, nil
}

// ClearWebhookSecret removes the secret, refusing every later delivery.
func (s *Service) ClearWebhookSecret(ctx context.Context, id string) error {
	return s.store.setWebhookSecret(ctx, id, "")
}

// VerifyWebhook checks a delivery against id's secret and returns the
// definition; every failure is ErrWebhookSignature or ErrNotFound.
func (s *Service) VerifyWebhook(ctx context.Context, id string, body []byte, h WebhookHeaders) (*storedDefinition, error) {
	d, err := s.store.definition(ctx, id)
	if err != nil {
		return nil, err
	}
	if d.webhookSecret == "" || s.enc == nil {
		return nil, ErrWebhookSignature
	}
	plain := d.webhookSecret
	if encryption.IsEncrypted(plain) {
		plain, err = s.enc.Decrypt(plain)
		if err != nil {
			return nil, fmt.Errorf("decrypting webhook secret: %w", err)
		}
	}
	if err := verifyWebhook(plain, body, h); err != nil {
		return nil, err
	}
	return d, nil
}

// FlagBuilder marks envID as a builder.
func (s *Service) FlagBuilder(ctx context.Context, envID, by string) (*Builder, error) {
	return s.store.FlagBuilder(ctx, envID, by)
}

// PruneCache removes the builder's unused build cache.
func (s *Service) PruneCache(ctx context.Context, envID string, all bool) (*CachePruneResult, error) {
	if s.clients == nil {
		return nil, errors.New("no Docker client pool is wired")
	}
	cli, err := s.clients(ctx, envID)
	if err != nil {
		return nil, err
	}
	// Pruning a large cache takes longer than a short call, but it is still
	// bounded so a wedged builder never holds the request forever.
	callCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	res, err := cli.BuildCachePrune(callCtx, dockerclient.BuildCachePruneOptions{All: all})
	if err != nil {
		return nil, fmt.Errorf("pruning build cache on %s: %w", envID, err)
	}
	return &CachePruneResult{EnvironmentID: envID, CachesDeleted: len(res.Report.CachesDeleted), SpaceReclaimed: res.Report.SpaceReclaimed}, nil
}

// Cancel stops an active run: at once when it runs on this node, and through
// the stored flag at its next progress write when another node holds it.
func (s *Service) Cancel(ctx context.Context, runID string) error {
	ok, err := s.store.requestCancel(ctx, runID)
	if err != nil {
		return err
	}
	if !ok {
		if _, err := s.store.Run(ctx, runID); err != nil {
			return err
		}
		return ErrRunNotActive
	}
	s.mu.Lock()
	cancel := s.cancels[runID]
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	return nil
}
