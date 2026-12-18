// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"time"
)

// Store modes: deploy runs Loki and its gateway as managed containers, connect uses a Loki
// someone else runs.
const (
	ModeDeploy  = "deploy"
	ModeConnect = "connect"
)

// Tenant modes in connect mode. Per environment sends the environment id as X-Scope-OrgID;
// single keeps one tenant and tells environments apart by the mcharbor_environment label.
const (
	TenantPerEnvironment = "per_environment"
	TenantSingle         = "single"
)

// Auth kinds for connect mode.
const (
	AuthNone   = "none"
	AuthBasic  = "basic"
	AuthBearer = "bearer"
)

// Shipper kinds.
const (
	ShipperDocker     = "docker"
	ShipperKubernetes = "kubernetes"
)

// Statuses a store or shipper reports. manifest_issued is a Kubernetes shipper whose manifest
// was generated; McHarbor cannot see whether it was applied by hand.
const (
	StatusDeploying      = "deploying"
	StatusRunning        = "running"
	StatusConnected      = "connected"
	StatusFailed         = "failed"
	StatusManifestIssued = "manifest_issued"
)

// Retention and ingest bounds per tenant.
const (
	MinRetentionDays     = 1
	MaxRetentionDays     = 400
	DefaultRetentionDays = 30
	MinIngestRateMB      = 1
	MaxIngestRateMB      = 100
	DefaultIngestRateMB  = 4
	defaultGatewayPort   = 3100
)

// envLabel is the stream label every shipper adds, and every query matches, whatever the mode.
const envLabel = "mcharbor_environment"

// Store is the one log store. The sealed credentials never leave the plugin's backend.
type Store struct {
	Mode          string `json:"mode"`
	EnvironmentID string `json:"environmentId"`
	URL           string `json:"url"`
	HostPort      int    `json:"hostPort,omitempty"`
	AuthKind      string `json:"authKind"`
	AuthSecret    string `json:"authSecret,omitempty"`
	TenantMode    string `json:"tenantMode"`
	LokiDigest    string `json:"lokiImage,omitempty"`
	GatewayDigest string `json:"gatewayImage,omitempty"`
	Status        string `json:"status"`
	LastError     string `json:"lastError,omitempty"`
	UpdatedAt     string `json:"updatedAt"`
	// UpstreamURL is the connected Loki (connect mode); URL is always McHarbor's own gateway.
	UpstreamURL string `json:"upstreamUrl,omitempty"`
	// Fingerprint is the SHA-256 of the gateway's pinned certificate, for an operator to compare.
	Fingerprint string `json:"tlsFingerprint,omitempty"`

	authSealed      string
	readTokenSealed string
	tlsCert         string
	tlsKeySealed    string
}

// Shipper is one environment's log shipper. Target is the cluster of a Kubernetes shipper.
type Shipper struct {
	EnvironmentID string `json:"environmentId"`
	Kind          string `json:"kind"`
	Target        string `json:"target,omitempty"`
	ContainerID   string `json:"containerId,omitempty"`
	Status        string `json:"status"`
	LastError     string `json:"lastError,omitempty"`
	UpdatedAt     string `json:"updatedAt"`
	// SharedAckBy and SharedAckAt record who accepted, and when, that in a single-tenant
	// connected Loki this environment and the others can forge each other's labels.
	SharedAckBy string `json:"sharedAckBy,omitempty"`
	SharedAckAt string `json:"sharedAckAt,omitempty"`

	pushTokenHash   string
	pushTokenSealed string
}

// Tenant is one environment's retention and ingest limit in the store.
type Tenant struct {
	EnvironmentID string `json:"environmentId"`
	RetentionDays int    `json:"retentionDays"`
	IngestRateMB  int    `json:"ingestRateMb"`
	UpdatedAt     string `json:"updatedAt,omitempty"`
}

// Sentinel errors the handler maps onto codes.
var (
	ErrNoStore         = errors.New("no log store is configured")
	ErrStoreExists     = errors.New("a log store is already configured")
	ErrInvalidInput    = errors.New("invalid input")
	ErrRetentionBounds = errors.New("retention must be 1 to 400 days and ingest 1 to 100 MB/s")
	ErrRetentionRO     = errors.New("retention is set on the connected Loki, not in McHarbor")
	ErrNoShipper       = errors.New("no shipper for this environment")
	ErrNotKubernetes   = errors.New("this environment's shipper is not a Kubernetes shipper")
	ErrEnvMismatch     = errors.New("the path environment differs from the one the request is scoped to")
	ErrDestination     = errors.New("the Loki address is not allowed")
	ErrUpstream        = errors.New("loki refused or failed the request")
	ErrDocker          = errors.New("docker refused or failed the request")
	ErrSealing         = errors.New("sealing or unsealing a credential failed")
	ErrSharedAck       = errors.New("a shared single-tenant store needs an acknowledgement before a second environment ships to it")
)

// sharedTenant reports a store whose environments share one Loki tenant: a connected Loki in
// single-tenant mode. There the environment label is the only separation, and any push token
// can set it, so environments can forge each other's entries.
func sharedTenant(st Store) bool { return st.Mode == ModeConnect && st.TenantMode == TenantSingle }

var (
	reEnvID  = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
	reToken  = regexp.MustCompile(`^[A-Za-z0-9_-]{32,128}$`)
	reTarget = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)
)

// validEnvID holds an environment id to the shape a Loki tenant and a label value can carry
// without escaping: an xid or a slug.
func validEnvID(id string) bool { return reEnvID.MatchString(id) }

// newToken returns 32 random bytes as URL-safe base64: nothing in it needs quoting in nginx,
// Alloy or YAML.
func newToken() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generating a token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}

// tokenHash identifies a token without keeping it, so a status page can say which token a
// shipper has without anyone reading it.
func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func now() string { return time.Now().UTC().Format(time.RFC3339) }

// validRetention holds a tenant to the design's bounds.
func validRetention(days, ingestMB int) error {
	if days < MinRetentionDays || days > MaxRetentionDays || ingestMB < MinIngestRateMB || ingestMB > MaxIngestRateMB {
		return fmt.Errorf("%w: %d days, %d MB/s", ErrRetentionBounds, days, ingestMB)
	}
	return nil
}
