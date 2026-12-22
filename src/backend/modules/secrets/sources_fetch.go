// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

const (
	sourceMaxResponse = 1 << 20
	sourceCacheMax    = 1000
)

// ErrSourceNotCopy refuses a sync of a source that keeps no copies.
var ErrSourceNotCopy = errors.New("secrets: only a copy-mode source has copies to refresh")

// PluginRouteServer is the live plugin router, which serves only plugin routes.
type PluginRouteServer interface {
	ServeHTTP(w http.ResponseWriter, r *http.Request)
}

// credentialReader reads a source's login out of the vault by id.
type credentialReader interface {
	SystemValue(ctx context.Context, secretID string) (string, error)
}

// sealer seals copies at rest with the application key; encryption.Service satisfies it.
type sealer interface {
	Encrypt(plaintext string) (string, error)
	Decrypt(encrypted string) (string, error)
}

// auditRecorder is the slice of the audit logger the fetcher writes through.
type auditRecorder interface {
	RecordContext(ctx context.Context, userID, username string, e audit.Entry) error
}

type cacheEntry struct {
	value   string
	expires time.Time
}

// SourceFetcher is the vault's SecretSourceCaller. It approves references when they are saved,
// refuses to fetch any reference not approved for the resolving resource, applies the source's
// mode, and fetches through the declaring plugin's get route in-process.
type SourceFetcher struct {
	store   *SourceStore
	vault   credentialReader
	seal    sealer
	authz   coresecrets.Authorizer
	plugins PluginRouteServer
	decl    func(providerType string) (plugincaps.Capability, bool)
	audit   auditRecorder
	prints  copyPrinter
	logger  *slog.Logger
	now     func() time.Time
	timeout time.Duration

	mu    sync.Mutex
	cache map[string]cacheEntry
}

// FetcherDeps are the fetcher's collaborators. Plugins, Decl and Audit may be nil: a nil router or
// declaration lookup makes every fetch "unavailable", and a nil audit writes nothing.
type FetcherDeps struct {
	Store   *SourceStore
	Vault   credentialReader
	Seal    sealer
	Authz   coresecrets.Authorizer
	Plugins PluginRouteServer
	Decl    func(string) (plugincaps.Capability, bool)
	Audit   auditRecorder
	// Prints fingerprints a copy for the leak scan when it is stored or synced; nil prints nothing.
	Prints copyPrinter
	Logger *slog.Logger
}

// copyPrinter fingerprints an external copy; *coresecrets.Service implements it.
type copyPrinter interface {
	WriteCopyLeakPrints(ctx context.Context, sourceID, envID, ref, value string) error
}

// NewSourceFetcher builds the fetcher.
func NewSourceFetcher(d FetcherDeps) *SourceFetcher {
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &SourceFetcher{store: d.Store, vault: d.Vault, seal: d.Seal, authz: d.Authz, plugins: d.Plugins, decl: d.Decl,
		audit: d.Audit, prints: d.Prints, logger: d.Logger, now: time.Now, timeout: coresecrets.ExternalFetchTimeout, cache: map[string]cacheEntry{}}
}

func extErr(ref coresecrets.ExternalRef, reason string) error {
	return &coresecrets.ExternalError{Ref: ref.Raw, Reason: reason}
}

// source loads the source a reference names and holds the resource's environment to it: an
// environment source serves only that environment, and a resource with no environment reaches
// installation-wide sources only.
func (f *SourceFetcher) source(ctx context.Context, ref coresecrets.ExternalRef, envID string) (*SecretSource, error) {
	src, err := f.store.ByRef(ctx, ref.Source)
	if errors.Is(err, ErrSourceNotFound) {
		return nil, extErr(ref, coresecrets.ReasonSourceNotFound)
	}
	if err != nil {
		f.logger.Error("secrets: loading an external source", "source", ref.Source, "error", err)
		return nil, extErr(ref, coresecrets.ReasonFailed)
	}
	if src.envID() != "" && src.envID() != envID {
		return nil, extErr(ref, coresecrets.ReasonDenied)
	}
	return src, nil
}

// mayUse reports whether userID holds secrets.use where the source lives: its environment, or
// installation-wide for a global source.
func (f *SourceFetcher) mayUse(ctx context.Context, userID string, src *SecretSource) bool {
	return f.holds(ctx, userID, src, PermSecretsUse)
}

// holds reports whether userID holds perm in the source's own scope, never the scope a request
// happened to name, so a key held in one environment does not reach another's source.
func (f *SourceFetcher) holds(ctx context.Context, userID string, src *SecretSource, perm rbac.Permission) bool {
	if f.authz == nil || userID == "" {
		return false
	}
	ok, err := f.authz.HasPermission(ctx, userID, src.envID(), perm)
	if err != nil {
		f.logger.Warn("secrets: checking a key on an external source", "source", src.Name, "key", perm, "error", err)
		return false
	}
	return ok
}

// ApproveExternal approves ref for res as the person in ctx. Someone holding secrets.use on the
// source records the approval; anyone else, the system included, may only re-save a reference
// that is already approved for that resource.
func (f *SourceFetcher) ApproveExternal(ctx context.Context, ref coresecrets.ExternalRef, res coresecrets.ExternalResource) error {
	src, err := f.source(ctx, ref, res.EnvironmentID)
	if err != nil {
		return err
	}
	if res.Type == "" || res.ID == "" {
		return extErr(ref, coresecrets.ReasonNotApproved)
	}
	approved, err := f.store.Approved(ctx, src.ID, ref.Raw, res)
	if err != nil {
		f.logger.Error("secrets: reading an external approval", "source", src.Name, "error", err)
		return extErr(ref, coresecrets.ReasonFailed)
	}
	user := auth.UserFromContext(ctx)
	if user == nil || !f.mayUse(ctx, user.ID, src) {
		if approved {
			return nil
		}
		return extErr(ref, coresecrets.ReasonDenied)
	}
	if err := f.store.PutApproval(ctx, src.ID, ref.Raw, res, user.ID); err != nil {
		f.logger.Error("secrets: recording an external approval", "source", src.Name, "error", err)
		return extErr(ref, coresecrets.ReasonFailed)
	}
	f.record(ctx, src, ref, coresecrets.ResolveScope{EnvironmentID: res.EnvironmentID, ResourceType: res.Type, ResourceID: res.ID}, "approve", "")
	return nil
}

// RebindExternal moves a resource's approvals onto the id it now has (a container's Docker id).
func (f *SourceFetcher) RebindExternal(ctx context.Context, resourceType, fromID, toID string) error {
	return f.store.RebindApprovals(ctx, resourceType, fromID, toID)
}

// ForgetExternal drops a deleted resource's approvals.
func (f *SourceFetcher) ForgetExternal(ctx context.Context, resourceType, resourceID string) error {
	return f.store.ForgetApprovals(ctx, resourceType, resourceID)
}

// ExternalApproved reports whether ref is approved for res. A missing source holds no approval.
func (f *SourceFetcher) ExternalApproved(ctx context.Context, ref coresecrets.ExternalRef, res coresecrets.ExternalResource) (bool, error) {
	src, err := f.store.ByRef(ctx, ref.Source)
	if errors.Is(err, ErrSourceNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return f.store.Approved(ctx, src.ID, ref.Raw, res)
}

// RevokeExternal withdraws ref's approval for res and audits it. A missing source has nothing to revoke.
func (f *SourceFetcher) RevokeExternal(ctx context.Context, ref coresecrets.ExternalRef, res coresecrets.ExternalResource) error {
	src, err := f.store.ByRef(ctx, ref.Source)
	if errors.Is(err, ErrSourceNotFound) {
		return f.store.ClearOrphan(ctx, ref.Raw, res)
	}
	if err != nil {
		return err
	}
	if err := f.store.RevokeApproval(ctx, src.ID, ref.Raw, res); err != nil {
		return err
	}
	f.record(ctx, src, ref, coresecrets.ResolveScope{EnvironmentID: res.EnvironmentID, ResourceType: res.Type, ResourceID: res.ID}, "revoke", "")
	return nil
}

// SourceEnvironment reports a source's environment ("" when global).
func (f *SourceFetcher) SourceEnvironment(ctx context.Context, name string) (string, bool, error) {
	src, err := f.store.ByRef(ctx, name)
	if errors.Is(err, ErrSourceNotFound) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return src.envID(), true, nil
}

// FetchExternal resolves one external reference: only one approved for the resolving resource,
// whoever runs the deploy, then according to the source's mode.
func (f *SourceFetcher) FetchExternal(ctx context.Context, ref coresecrets.ExternalRef, scope coresecrets.ResolveScope) (string, error) {
	src, err := f.source(ctx, ref, scope.EnvironmentID)
	if err != nil {
		return "", err
	}
	res := scope.ApprovalResource()
	approved := false
	if res.Type != "" && res.ID != "" {
		if approved, err = f.store.Approved(ctx, src.ID, ref.Raw, res); err != nil {
			f.logger.Error("secrets: reading an external approval", "source", src.Name, "error", err)
			return "", extErr(ref, coresecrets.ReasonFailed)
		}
	}
	if !approved {
		f.record(ctx, src, ref, scope, "refused", coresecrets.ReasonNotApproved)
		return "", extErr(ref, coresecrets.ReasonNotApproved)
	}
	switch src.Mode {
	case SourceModeCopy:
		return f.fromCopy(ctx, src, ref, scope)
	case SourceModeCache:
		key := src.ID + "\x00" + ref.Raw
		f.mu.Lock()
		hit, ok := f.cache[key]
		f.mu.Unlock()
		if ok && f.now().Before(hit.expires) {
			return hit.value, nil
		}
		value, err := f.fetch(ctx, src, ref, scope, "fetch")
		if err != nil {
			return "", err
		}
		f.remember(key, value, time.Duration(src.CacheTTLSeconds)*time.Second)
		return value, nil
	default:
		return f.fetch(ctx, src, ref, scope, "fetch")
	}
}

// fromCopy serves the sealed copy when one exists and makes it on first use otherwise.
func (f *SourceFetcher) fromCopy(ctx context.Context, src *SecretSource, ref coresecrets.ExternalRef, scope coresecrets.ResolveScope) (string, error) {
	sealed, err := f.store.CopyOf(ctx, src.ID, ref.Raw)
	if err != nil {
		f.logger.Error("secrets: reading an external copy", "source", src.Name, "error", err)
		return "", extErr(ref, coresecrets.ReasonFailed)
	}
	if sealed != "" {
		value, err := f.seal.Decrypt(sealed)
		if err == nil {
			return value, nil
		}
		if errors.Is(err, encryption.ErrVaultSealed) {
			return "", err
		}
		f.logger.Error("secrets: unsealing an external copy", "source", src.Name, "error", err)
		return "", extErr(ref, coresecrets.ReasonFailed)
	}
	value, err := f.fetch(ctx, src, ref, scope, "copy")
	if err != nil {
		return "", err
	}
	if err := f.storeCopy(ctx, src, ref, value); err != nil {
		f.logger.Error("secrets: storing an external copy", "source", src.Name, "error", err)
		return "", extErr(ref, coresecrets.ReasonFailed)
	}
	return value, nil
}

func (f *SourceFetcher) storeCopy(ctx context.Context, src *SecretSource, ref coresecrets.ExternalRef, value string) error {
	sealed, err := f.seal.Encrypt(value)
	if err != nil {
		return err
	}
	if err := f.store.PutCopy(ctx, src.ID, ref.Raw, sealed); err != nil {
		return err
	}
	if f.prints != nil {
		// A missed print only hides this copy from the leak scan; the copy itself is stored.
		if err := f.prints.WriteCopyLeakPrints(ctx, src.ID, src.envID(), ref.Raw, value); err != nil {
			f.logger.Error("secrets: fingerprinting an external copy for the leak scan", "source", src.Name, "error", err)
		}
	}
	return nil
}

// Sync refreshes the sealed copy of a reference from its source, for the refresh action.
func (f *SourceFetcher) Sync(ctx context.Context, raw string) error {
	ref, ok := coresecrets.ParseExternalRef(raw)
	if !ok {
		return ErrSourceInvalid
	}
	src, err := f.store.ByRef(ctx, ref.Source)
	if err != nil {
		return err
	}
	if src.Mode != SourceModeCopy {
		return ErrSourceNotCopy
	}
	value, err := f.fetch(ctx, src, ref, coresecrets.ResolveScope{}, "sync")
	if err != nil {
		return err
	}
	return f.storeCopy(ctx, src, ref, value)
}

func (f *SourceFetcher) remember(key, value string, ttl time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.cache) >= sourceCacheMax {
		now := f.now()
		for k, e := range f.cache {
			if !now.Before(e.expires) {
				delete(f.cache, k)
			}
		}
		if len(f.cache) >= sourceCacheMax {
			f.cache = map[string]cacheEntry{}
		}
	}
	f.cache[key] = cacheEntry{value: value, expires: f.now().Add(ttl)}
}

// Forget drops every cached value of a source, after it is changed or removed.
func (f *SourceFetcher) Forget(sourceID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for k := range f.cache {
		if strings.HasPrefix(k, sourceID+"\x00") {
			delete(f.cache, k)
		}
	}
}

// sourceCallBody is what a plugin's get and test routes receive. Credentials is the plaintext
// of the source's vault secret; it travels in-process only and is never logged or audited.
type sourceCallBody struct {
	Config      map[string]string `json:"config"`
	Credentials string            `json:"credentials"`
	Path        string            `json:"path,omitempty"`
	Field       string            `json:"field,omitempty"`
}

// fetch calls the plugin's get route once and audits the attempt whatever its outcome.
func (f *SourceFetcher) fetch(ctx context.Context, src *SecretSource, ref coresecrets.ExternalRef, scope coresecrets.ResolveScope, action string) (string, error) {
	var out struct {
		Value *string `json:"value"`
	}
	reason := f.bounded(ctx, func(c context.Context) string {
		return f.call(c, src, "get", sourceCallBody{Path: ref.Path, Field: ref.Field}, &out)
	})
	if reason == "" && (out.Value == nil || *out.Value == "") {
		reason = coresecrets.ReasonNotFound
	}
	f.record(ctx, src, ref, scope, action, reason)
	if reason != "" {
		return "", extErr(ref, reason)
	}
	return *out.Value, nil
}

// Test calls the plugin's test route and returns the fixed reason it failed with, or "" on success.
func (f *SourceFetcher) Test(ctx context.Context, src *SecretSource) string {
	reason := f.bounded(ctx, func(c context.Context) string { return f.call(c, src, "test", sourceCallBody{}, nil) })
	f.record(ctx, src, coresecrets.ExternalRef{}, coresecrets.ResolveScope{}, "test", reason)
	return reason
}

// bounded runs one plugin call under the fetch timeout in its own goroutine, the same bound the
// resolver applies, so a plugin that ignores its context still cannot hold a sync or a test.
// The goroutine ends when the call returns; its buffered channel never blocks it. A call that
// outlives the bound may still be writing into its own result, so that result is never read.
func (f *SourceFetcher) bounded(ctx context.Context, fn func(context.Context) string) string {
	cctx, cancel := context.WithTimeout(ctx, f.timeout)
	defer cancel()
	done := make(chan string, 1)
	go func() { done <- fn(cctx) }()
	select {
	case <-cctx.Done():
		return coresecrets.ReasonTimeout
	case reason := <-done:
		return reason
	}
}

// call serves one declared route the way the /api mount hands it to the plugin router, as the
// person in ctx or, for a background deploy, as the system principal; by then the reference has
// passed the approval check, so the plugin's own secrets.use gate is a second line only. It
// returns "" on success or a fixed reason; the plugin's own error text is never returned.
func (f *SourceFetcher) call(ctx context.Context, src *SecretSource, route string, body sourceCallBody, into any) string {
	if f.plugins == nil || f.decl == nil {
		return coresecrets.ReasonUnavailable
	}
	decl, ok := f.decl(src.ProviderType)
	if !ok {
		return coresecrets.ReasonUnavailable
	}
	creds, err := f.vault.SystemValue(ctx, src.CredentialsSecretID)
	if err != nil {
		f.logger.Error("secrets: reading an external source's credentials", "source", src.Name, "error", err)
		return coresecrets.ReasonFailed
	}
	body.Config, body.Credentials = src.Config, creds
	payload, err := json.Marshal(body)
	if err != nil {
		return coresecrets.ReasonFailed
	}
	user := auth.UserFromContext(ctx)
	if user == nil {
		user = &auth.User{ID: "system", Username: "system"}
	}
	ctx = context.WithValue(ctx, auth.UserContextKey, user)
	path := decl.Routes[route]
	rctx := chi.NewRouteContext()
	rctx.RoutePath = strings.TrimPrefix(path, "/api")
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, path, bytes.NewReader(payload))
	if err != nil {
		return coresecrets.ReasonFailed
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	rec := &captureWriter{header: http.Header{}, status: http.StatusOK}
	f.plugins.ServeHTTP(rec, req)
	if ctx.Err() != nil {
		return coresecrets.ReasonTimeout
	}
	var env struct {
		Success bool            `json:"success"`
		Data    json.RawMessage `json:"data"`
		Code    string          `json:"code"`
	}
	if rec.body.Len() > sourceMaxResponse || json.Unmarshal(rec.body.Bytes(), &env) != nil {
		return coresecrets.ReasonFailed
	}
	if rec.status >= http.StatusBadRequest || !env.Success {
		f.logger.Warn("secrets: an external source refused a call", "source", src.Name, "route", route, "status", rec.status, "code", env.Code)
		switch rec.status {
		case http.StatusNotFound:
			return coresecrets.ReasonNotFound
		case http.StatusUnauthorized, http.StatusForbidden:
			return coresecrets.ReasonDenied
		case http.StatusGatewayTimeout:
			return coresecrets.ReasonTimeout
		}
		return coresecrets.ReasonFailed
	}
	if into != nil && len(env.Data) > 0 {
		if err := json.Unmarshal(env.Data, into); err != nil {
			return coresecrets.ReasonFailed
		}
	}
	return ""
}

// record audits one approval, fetch, sync, test or refusal. Neither the value nor the
// credentials reach the entry.
func (f *SourceFetcher) record(ctx context.Context, src *SecretSource, ref coresecrets.ExternalRef, scope coresecrets.ResolveScope, action, reason string) {
	if f.audit == nil {
		return
	}
	outcome, severity := "ok", "info"
	if reason != "" {
		outcome, severity = reason, "warning"
	}
	details, err := json.Marshal(map[string]string{
		"ref": ref.Raw, "mode": src.Mode, "outcome": outcome,
		"resourceType": scope.ResourceType, "resourceId": scope.ResourceID,
	})
	if err != nil {
		return
	}
	userID, username := "system", "system"
	if u := auth.UserFromContext(ctx); u != nil {
		userID, username = u.ID, u.Username
	}
	if err := f.audit.RecordContext(ctx, userID, username, audit.Entry{
		Action: "secret_source." + action, Severity: severity, EntityType: "secret_source",
		EntityID: src.ID, EntityName: src.Name, Details: string(details), EnvironmentID: scope.EnvironmentID,
	}); err != nil {
		f.logger.Warn("secrets: auditing an external fetch", "source", src.Name, "error", err)
	}
}

// captureWriter collects a plugin route's in-process response.
type captureWriter struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (c *captureWriter) Header() http.Header { return c.header }

func (c *captureWriter) WriteHeader(status int) { c.status = status }

func (c *captureWriter) Write(p []byte) (int, error) {
	if c.body.Len() > sourceMaxResponse {
		return len(p), nil
	}
	return c.body.Write(p)
}
