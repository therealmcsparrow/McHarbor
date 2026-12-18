// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/moby/moby/api/types/mount"
)

// Host keys this plugin consumes; plugin.yaml lists each under consumes_permissions.
const (
	permContainersManage = "containers.manage"
	permSecretsReveal    = "secrets.reveal"
	permLokiView         = "loki.view"
)

// Errors the handler maps onto codes.
var (
	ErrContainersPerm = errors.New("managing the store or a shipper needs containers.manage in this environment")
	ErrRevealPerm     = errors.New("using a vault secret needs secrets.reveal in this environment")
	ErrVault          = errors.New("the vault secret could not be read")
	ErrShippersExist  = errors.New("remove every shipper before removing the store")
	ErrStoreEnv       = errors.New("the store runs on another environment")
)

type sealer interface {
	EncryptString(plain string) (string, error)
	DecryptString(cipher string) (string, error)
}

type vaultView interface {
	Available() bool
	Resolve(ctx context.Context, userID, environmentID, name, resourceID, resourceName, field string) (string, error)
	Release(ctx context.Context, resourceID string) error
}

type permChecker interface {
	HasPermission(userID, envID, perm string) (bool, error)
}

type envNamer interface {
	Name(ctx context.Context, environmentID string) string
}

// lokiReader is the read side of Loki the service uses; tests substitute a fake.
type lokiReader interface {
	queryRange(ctx context.Context, t lokiTarget, logql string, start, end time.Time, limit int) ([]logLine, error)
	labelValues(ctx context.Context, t lokiTarget, name, selector string, start, end time.Time) ([]string, error)
	probe(ctx context.Context, t lokiTarget) error
}

// Service is the plugin's logic. mu serialises every change to the gateway and overrides
// files, so two shipper deploys cannot each write a config missing the other's token.
type Service struct {
	db    *db
	eng   engine
	loki  lokiReader
	seal  sealer
	vault vaultView
	perms permChecker
	envs  envNamer
	mu    sync.Mutex
}

func (s *Service) allowed(userID, envID, perm string) bool {
	if s.perms == nil {
		return false
	}
	ok, err := s.perms.HasPermission(userID, envID, perm)
	return err == nil && ok
}

func (s *Service) require(userID, envID, perm string, denied error) error {
	if !s.allowed(userID, envID, perm) {
		return denied
	}
	return nil
}

func (s *Service) sealed(plain string) (string, error) {
	if s.seal == nil {
		return "", ErrSealing
	}
	out, err := s.seal.EncryptString(plain)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrSealing, err)
	}
	return out, nil
}

func (s *Service) unsealed(cipher string) (string, error) {
	if s.seal == nil || cipher == "" {
		return "", ErrSealing
	}
	out, err := s.seal.DecryptString(cipher)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrSealing, err)
	}
	return out, nil
}

// StoreView is the store as the API shows it, never with a credential.
type StoreView struct {
	*Store
	Configured bool `json:"configured"`
	// SharedTenant is a single-tenant connected store, where environments can forge each other's labels.
	SharedTenant bool `json:"sharedTenant"`
}

// Status returns the store, or an unconfigured view.
func (s *Service) Status(ctx context.Context) (StoreView, error) {
	st, err := s.db.store(ctx)
	if errors.Is(err, ErrNoStore) {
		return StoreView{}, nil
	}
	if err != nil {
		return StoreView{}, err
	}
	return StoreView{Store: &st, Configured: true, SharedTenant: sharedTenant(st)}, nil
}

// DeployInput is a deploy-mode store on the request's environment.
type DeployInput struct {
	URL      string `json:"url"`
	HostPort int    `json:"hostPort"`
}

// ConnectInput is an existing Loki behind a McHarbor gateway on the request's environment. For
// basic auth the vault secret holds "user:password".
type ConnectInput struct {
	URL         string `json:"url"`
	HostPort    int    `json:"hostPort"`
	UpstreamURL string `json:"upstreamUrl"`
	AuthKind    string `json:"authKind"`
	AuthSecret  string `json:"authSecret"`
	TenantMode  string `json:"tenantMode"`
}

// newStore holds what deploy and connect share: the store runs on envID, which the host checked
// loki.manage against, the requester may manage containers there, the gateway address is https
// and its certificate is made here and pinned.
func (s *Service) newStore(ctx context.Context, userID, envID, rawURL string, hostPort int) (Store, error) {
	if err := s.require(userID, envID, permContainersManage, ErrContainersPerm); err != nil {
		return Store{}, err
	}
	if _, err := s.db.store(ctx); err == nil {
		return Store{}, ErrStoreExists
	} else if !errors.Is(err, ErrNoStore) {
		return Store{}, err
	}
	u, err := checkStoreURL(rawURL)
	if err != nil {
		return Store{}, err
	}
	if hostPort == 0 {
		hostPort = defaultGatewayPort
	}
	if hostPort < 1024 || hostPort > 65535 {
		return Store{}, fmt.Errorf("%w: host port", ErrInvalidInput)
	}
	cert, key, err := newGatewayCert(u)
	if err != nil {
		return Store{}, err
	}
	sealedKey, err := s.sealed(key)
	if err != nil {
		return Store{}, err
	}
	return Store{
		EnvironmentID: envID, URL: u, HostPort: hostPort, GatewayDigest: gatewayImage, Status: StatusDeploying,
		tlsCert: cert, tlsKeySealed: sealedKey, Fingerprint: certFingerprint(cert), AuthKind: AuthNone,
	}, nil
}

// DeployStore runs Loki and its gateway on envID. Only the gateway publishes a port; the read
// token is generated here, sealed, and never returned.
func (s *Service) DeployStore(ctx context.Context, userID, envID string, in DeployInput) (Store, error) {
	st, err := s.newStore(ctx, userID, envID, in.URL, in.HostPort)
	if err != nil {
		return Store{}, err
	}
	readToken, err := newToken()
	if err != nil {
		return Store{}, err
	}
	if st.readTokenSealed, err = s.sealed(readToken); err != nil {
		return Store{}, err
	}
	st.Mode, st.TenantMode, st.LokiDigest, st.AuthKind = ModeDeploy, TenantPerEnvironment, lokiImage, AuthBearer
	return s.startStore(ctx, st)
}

// ConnectStore puts a McHarbor gateway in front of an existing Loki. The credential is read from
// the vault as the connecting user, who must hold secrets.reveal, and sealed; it is written only
// into the gateway's configuration and McHarbor's own reads, never into a shipper or a manifest.
func (s *Service) ConnectStore(ctx context.Context, userID, envID string, in ConnectInput) (Store, error) {
	st, err := s.newStore(ctx, userID, envID, in.URL, in.HostPort)
	if err != nil {
		return Store{}, err
	}
	if st.UpstreamURL, err = checkUpstreamURL(in.UpstreamURL); err != nil {
		return Store{}, err
	}
	if in.TenantMode != TenantPerEnvironment && in.TenantMode != TenantSingle {
		return Store{}, fmt.Errorf("%w: tenant mode", ErrInvalidInput)
	}
	st.Mode, st.TenantMode, st.AuthKind = ModeConnect, in.TenantMode, in.AuthKind
	switch in.AuthKind {
	case AuthNone:
	case AuthBasic, AuthBearer:
		value, err := s.vaultSecret(ctx, userID, envID, in.AuthSecret)
		if err != nil {
			return Store{}, err
		}
		if in.AuthKind == AuthBasic && !strings.Contains(value, ":") {
			return Store{}, fmt.Errorf("%w: a basic-auth secret holds user:password", ErrInvalidInput)
		}
		if st.authSealed, err = s.sealed(value); err != nil {
			return Store{}, err
		}
		st.AuthSecret = in.AuthSecret
	default:
		return Store{}, fmt.Errorf("%w: auth kind", ErrInvalidInput)
	}
	if _, err := s.gatewayConf(ctx, st); err != nil {
		return Store{}, err
	}
	return s.startStore(ctx, st)
}

// startStore records the store, then starts its containers and records the outcome.
func (s *Service) startStore(ctx context.Context, st Store) (Store, error) {
	if err := s.db.putStore(ctx, st); err != nil {
		return Store{}, err
	}
	if err := s.runStore(ctx, st); err != nil {
		if serr := s.db.setStoreStatus(ctx, StatusFailed, err.Error()); serr != nil {
			return Store{}, errors.Join(err, serr)
		}
		return Store{}, err
	}
	st.Status = StatusRunning
	return st, s.db.setStoreStatus(ctx, StatusRunning, "")
}

func (s *Service) runStore(ctx context.Context, st Store) error {
	if s.eng == nil {
		return ErrDocker
	}
	if err := s.eng.EnsureNetwork(ctx, st.EnvironmentID, netEdge, false); err != nil {
		return err
	}
	if st.Mode == ModeDeploy {
		if err := s.runLoki(ctx, st); err != nil {
			return err
		}
	}
	return s.runGateway(ctx, st)
}

func (s *Service) runLoki(ctx context.Context, st Store) error {
	if err := s.eng.EnsureNetwork(ctx, st.EnvironmentID, netStore, true); err != nil {
		return err
	}
	if err := s.eng.EnsureVolume(ctx, st.EnvironmentID, volLoki); err != nil {
		return err
	}
	tenants, err := s.db.tenants(ctx)
	if err != nil {
		return err
	}
	overrides, err := renderOverrides(tenants)
	if err != nil {
		return err
	}
	_, err = s.eng.Run(ctx, st.EnvironmentID, containerSpec{
		Name: nameLoki, Image: lokiImage, Cmd: []string{"-config.file=" + lokiConfigPath}, User: strconv.Itoa(lokiUID),
		Networks: []string{netStore},
		Mounts:   []mount.Mount{{Type: mount.TypeVolume, Source: volLoki, Target: "/loki"}},
		Files: []fileSpec{
			{Path: lokiConfigPath, Body: []byte(renderLokiConfig()), UID: lokiUID, Mode: 0o640},
			{Path: lokiOverridesPath, Body: []byte(overrides), UID: lokiUID, Mode: 0o640},
		},
	})
	return err
}

// gatewayFiles are the gateway's configuration, certificate and key.
func (s *Service) gatewayFiles(ctx context.Context, st Store) ([]fileSpec, error) {
	conf, err := s.gatewayConf(ctx, st)
	if err != nil {
		return nil, err
	}
	key, err := s.unsealed(st.tlsKeySealed)
	if err != nil {
		return nil, err
	}
	return []fileSpec{
		{Path: gatewayConfPath, Body: []byte(conf), UID: nginxUID, Mode: 0o600},
		{Path: gatewayCertPath, Body: []byte(st.tlsCert), UID: nginxUID, Mode: 0o644},
		{Path: gatewayKeyPath, Body: []byte(key), UID: nginxUID, Mode: 0o600},
	}, nil
}

func (s *Service) runGateway(ctx context.Context, st Store) error {
	files, err := s.gatewayFiles(ctx, st)
	if err != nil {
		return err
	}
	networks := []string{netEdge}
	if st.Mode == ModeDeploy {
		networks = append(networks, netStore)
	}
	_, err = s.eng.Run(ctx, st.EnvironmentID, containerSpec{
		Name: nameGateway, Image: gatewayImage, Entrypoint: []string{"nginx"},
		Cmd: []string{"-c", gatewayConfPath, "-g", "daemon off;"}, User: fmt.Sprintf("%d:%d", nginxUID, nginxUID),
		Networks: networks, HostPort: st.HostPort, ExposePort: gatewayPortProto, Files: files,
	})
	return err
}

// upstreamAuth is the Authorization value the gateway sends a connected Loki.
func upstreamAuth(kind, credential string) string {
	switch kind {
	case AuthBearer:
		return "Bearer " + credential
	case AuthBasic:
		return "Basic " + base64.StdEncoding.EncodeToString([]byte(credential))
	default:
		return ""
	}
}

// gatewayConf builds the gateway file for st from every recorded push token.
func (s *Service) gatewayConf(ctx context.Context, st Store) (string, error) {
	shippers, err := s.db.shippers(ctx)
	if err != nil {
		return "", err
	}
	cfg := gatewayConfig{Push: map[string]string{}, Upstream: lokiUpstream}
	for _, sh := range shippers {
		if sh.pushTokenSealed == "" {
			continue
		}
		token, err := s.unsealed(sh.pushTokenSealed)
		if err != nil {
			return "", err
		}
		cfg.Push[token] = sh.EnvironmentID
	}
	if st.Mode == ModeDeploy {
		if cfg.ReadToken, err = s.unsealed(st.readTokenSealed); err != nil {
			return "", err
		}
		return renderGateway(cfg)
	}
	cfg.Upstream, cfg.SingleTenant = st.UpstreamURL, st.TenantMode == TenantSingle
	if st.AuthKind != AuthNone {
		credential, err := s.unsealed(st.authSealed)
		if err != nil {
			return "", err
		}
		cfg.UpstreamAuth = upstreamAuth(st.AuthKind, credential)
	}
	return renderGateway(cfg)
}

// refreshGateway rewrites the gateway's files and restarts nginx, which is how a new push token
// starts working and a removed one stops. Callers hold s.mu.
func (s *Service) refreshGateway(ctx context.Context, st Store) error {
	files, err := s.gatewayFiles(ctx, st)
	if err != nil {
		return err
	}
	for _, f := range files {
		if err := s.eng.WriteFile(ctx, st.EnvironmentID, nameGateway, f); err != nil {
			return err
		}
	}
	return s.eng.Restart(ctx, st.EnvironmentID, nameGateway)
}

func (s *Service) vaultSecret(ctx context.Context, userID, envID, name string) (string, error) {
	if s.vault == nil {
		return "", ErrVault
	}
	if err := s.require(userID, envID, permSecretsReveal, ErrRevealPerm); err != nil {
		return "", err
	}
	value, err := s.vault.Resolve(ctx, userID, envID, name, "store", "Loki log store", "")
	if err != nil || value == "" {
		return "", fmt.Errorf("%w: %v", ErrVault, err)
	}
	return value, nil
}

// readTarget is how McHarbor itself reads the store for envID: through its own gateway with the
// read token and the pinned certificate in deploy mode, or straight to the connected Loki with
// its credential. Neither leaves the backend.
func (s *Service) readTarget(st Store, envID string) (lokiTarget, error) {
	if st.Mode == ModeDeploy {
		token, err := s.unsealed(st.readTokenSealed)
		return lokiTarget{Base: st.URL, CAPEM: st.tlsCert, Auth: lokiAuth{Kind: AuthBearer, Secret: token}, Tenant: envID}, err
	}
	t := lokiTarget{Base: st.UpstreamURL, Tenant: tenantFor(st, envID)}
	if st.AuthKind == AuthNone {
		return t, nil
	}
	value, err := s.unsealed(st.authSealed)
	if err != nil {
		return lokiTarget{}, err
	}
	if st.AuthKind == AuthBasic {
		user, pass, _ := strings.Cut(value, ":")
		t.Auth = lokiAuth{Kind: AuthBasic, Username: user, Secret: pass}
	} else {
		t.Auth = lokiAuth{Kind: AuthBearer, Secret: value}
	}
	return t, nil
}

// tenantFor is the X-Scope-OrgID a read for envID carries: the environment, except in a
// single-tenant connected Loki, where the environment label alone separates environments.
func tenantFor(st Store, envID string) string {
	if st.Mode == ModeConnect && st.TenantMode == TenantSingle {
		return ""
	}
	return envID
}

// RemoveStore deletes the store from the environment it runs on: its gateway, and in deploy mode
// Loki, its network and its volume, and with them the logs. Shippers are removed first, so none
// keeps pushing to a store that is gone.
func (s *Service) RemoveStore(ctx context.Context, userID, envID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.db.store(ctx)
	if err != nil {
		return err
	}
	if st.EnvironmentID != envID {
		return ErrStoreEnv
	}
	if err := s.require(userID, envID, permContainersManage, ErrContainersPerm); err != nil {
		return err
	}
	shippers, err := s.db.shippers(ctx)
	if err != nil {
		return err
	}
	if len(shippers) > 0 {
		return ErrShippersExist
	}
	containers, networks, volumes := []string{nameGateway}, []string{netEdge}, []string(nil)
	if st.Mode == ModeDeploy {
		containers, networks, volumes = append(containers, nameLoki), append(networks, netStore), []string{volLoki}
	}
	if err := s.eng.Remove(ctx, envID, containers, networks, volumes); err != nil {
		return err
	}
	if s.vault != nil && st.Mode == ModeConnect && st.AuthKind != AuthNone {
		if err := s.vault.Release(ctx, "store"); err != nil {
			return fmt.Errorf("forgetting the vault reference: %w", err)
		}
	}
	return s.db.deleteAll(ctx)
}

// TestStore reads the store's label list as McHarbor would, for the connection test.
func (s *Service) TestStore(ctx context.Context, envID string) error {
	st, err := s.db.store(ctx)
	if err != nil {
		return err
	}
	t, err := s.readTarget(st, envID)
	if err != nil {
		return err
	}
	return s.loki.probe(ctx, t)
}
