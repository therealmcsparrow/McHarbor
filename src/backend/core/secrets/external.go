// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
)

// ExternalFetchTimeout bounds one fetch from an external secret manager. A deploy that waits longer
// fails naming the reference, because a hung provider must not hang every deploy behind it.
const ExternalFetchTimeout = 10 * time.Second

// externalScheme marks a reference served by an external secret manager rather than the vault.
const externalScheme = "ext://"

// externalRe is the whole external reference grammar: a lowercase source name, a path of
// slash-separated segments and an optional field. Anything else is not a reference at all.
var externalRe = regexp.MustCompile(`^ext://([a-z0-9][a-z0-9_-]{0,62})/([A-Za-z0-9_.@:+-]+(?:/[A-Za-z0-9_.@:+-]+)*)(?:#([A-Za-z0-9_.-]{1,128}))?$`)

// ExternalRef is one parsed `${secret:ext://<source>/<path>[#field]}`; Raw is the text between
// `${secret:` and `}`, which is what every error names.
type ExternalRef struct {
	Raw    string `json:"ref"`
	Source string `json:"source"`
	Path   string `json:"path"`
	Field  string `json:"field,omitempty"`
}

// ParseExternalRef reads an external reference name. A path segment of "." or ".." is refused, so
// a reference can never walk a provider's path tree upwards.
func ParseExternalRef(name string) (ExternalRef, bool) {
	if !strings.HasPrefix(name, externalScheme) || len(name) > 512 {
		return ExternalRef{}, false
	}
	m := externalRe.FindStringSubmatch(name)
	if m == nil {
		return ExternalRef{}, false
	}
	for _, seg := range strings.Split(m[2], "/") {
		if seg == "." || seg == ".." {
			return ExternalRef{}, false
		}
	}
	return ExternalRef{Raw: name, Source: m[1], Path: m[2], Field: m[3]}, true
}

// isReferenceName reports whether the text inside `${secret:...}` names something resolvable.
func isReferenceName(name string) bool {
	if nameRe.MatchString(name) {
		return true
	}
	_, ok := ParseExternalRef(name)
	return ok
}

// The fixed reasons an external fetch fails with. They are the only failure text that leaves
// the resolver, so nothing a provider or a plugin wrote can reach a deploy error or a log.
const (
	ReasonUnavailable    = "unavailable"
	ReasonSourceNotFound = "source_not_found"
	ReasonNotFound       = "not_found"
	ReasonDenied         = "denied"
	ReasonTimeout        = "timeout"
	ReasonFailed         = "failed"
	// ReasonNotApproved is a reference nobody holding secrets.use on its source approved for the
	// resource resolving it, which is what stops a stored reference being fetched as the system.
	ReasonNotApproved = "not_approved"
)

// ExternalResource is the stored thing an external reference is approved for: the type and id a
// deploy passes in its ResolveScope, and its environment. All three must match at resolve time.
type ExternalResource struct {
	Type          string
	ID            string
	EnvironmentID string
}

// ApprovalResource is the resource a resolve must find an approval for: ApprovalID when the caller
// set one, otherwise ResourceID, in the scope's own environment.
func (s ResolveScope) ApprovalResource() ExternalResource {
	id := s.ApprovalID
	if id == "" {
		id = s.ResourceID
	}
	return ExternalResource{Type: s.ResourceType, ID: id, EnvironmentID: s.EnvironmentID}
}

// ExternalReferences returns the distinct external reference names in value (`ext://...`), so a
// caller that registers resolved values for redaction can treat each one as its own secret.
func ExternalReferences(value string) []string {
	names, _ := parseReferences(value)
	out := make([]string, 0, len(names))
	for _, n := range names {
		if strings.HasPrefix(n, externalScheme) {
			out = append(out, n)
		}
	}
	return out
}

// ExternalError is a failed external fetch. Its message names the reference and a fixed reason,
// never the underlying cause, so a provider's error text (which may echo a token) never leaks.
type ExternalError struct {
	Ref    string
	Reason string
}

// Error names the reference and the reason in words an operator can act on.
func (e *ExternalError) Error() string {
	switch e.Reason {
	case ReasonTimeout:
		return fmt.Sprintf("external secret %s was not fetched within %s", e.Ref, ExternalFetchTimeout)
	case ReasonUnavailable:
		return "external secret " + e.Ref + " has no installed provider to fetch it"
	case ReasonSourceNotFound:
		return "external secret " + e.Ref + " names a source that does not exist"
	case ReasonNotFound:
		return "external secret " + e.Ref + " does not exist at its source"
	case ReasonDenied:
		return "external secret " + e.Ref + " was refused by its source"
	case ReasonNotApproved:
		return "external secret " + e.Ref + " is not approved for this resource; save it again as someone holding secrets.use on its source"
	default:
		return "external secret " + e.Ref + " could not be fetched"
	}
}

// Is lets a missing source or path match ErrNotFound, so the handlers' existing mapping onto
// i18n.ErrSecretNotFound covers external references too.
func (e *ExternalError) Is(target error) bool {
	return target == ErrNotFound && (e.Reason == ReasonNotFound || e.Reason == ReasonSourceNotFound)
}

// SecretSourceCaller fetches the value an external reference names, approves a reference for a
// resource when it is saved, and says which environment a source belongs to. The secrets module
// provides it; core knows only this interface, so the vault works with no external source at all.
type SecretSourceCaller interface {
	FetchExternal(ctx context.Context, ref ExternalRef, scope ResolveScope) (string, error)
	ApproveExternal(ctx context.Context, ref ExternalRef, res ExternalResource) error
	SourceEnvironment(ctx context.Context, source string) (envID string, found bool, err error)
	RebindExternal(ctx context.Context, resourceType, fromID, toID string) error
	ForgetExternal(ctx context.Context, resourceType, resourceID string) error
	ExternalApproved(ctx context.Context, ref ExternalRef, res ExternalResource) (bool, error)
	RevokeExternal(ctx context.Context, ref ExternalRef, res ExternalResource) error
}

// ExternalApproved reports whether the `ext://` reference name is approved for res. A caller that
// approves several references as one change reads it first, so it can undo only what it added.
func (s *Service) ExternalApproved(ctx context.Context, res ExternalResource, name string) (bool, error) {
	ref, ok := ParseExternalRef(name)
	caller := s.external.Caller()
	if !ok || caller == nil {
		return false, nil
	}
	return caller.ExternalApproved(ctx, ref, res)
}

// RevokeExternalApproval withdraws one reference's approval for res, for an allow-list that drops
// it or a change that is being undone. A reference or source that does not exist is already revoked.
func (s *Service) RevokeExternalApproval(ctx context.Context, res ExternalResource, name string) error {
	ref, ok := ParseExternalRef(name)
	caller := s.external.Caller()
	if !ok || caller == nil {
		return nil
	}
	return caller.RevokeExternal(ctx, ref, res)
}

// RebindExternalApprovals moves a resource's approvals from one id to another, the way a container's
// approvals follow it from a pending id onto the id Docker assigns. With no caller there is nothing to move.
func (s *Service) RebindExternalApprovals(ctx context.Context, resourceType, fromID, toID string) error {
	caller := s.external.Caller()
	if caller == nil || resourceType == "" || fromID == "" || toID == "" || fromID == toID {
		return nil
	}
	return caller.RebindExternal(ctx, resourceType, fromID, toID)
}

// ForgetExternalApprovals drops every approval a deleted resource held, so a later resource that
// reuses its id or name starts with none.
func (s *Service) ForgetExternalApprovals(ctx context.Context, resourceType, resourceID string) error {
	caller := s.external.Caller()
	if caller == nil || resourceType == "" || resourceID == "" {
		return nil
	}
	return caller.ForgetExternal(ctx, resourceType, resourceID)
}

// ApproveExternalReferences is the save-time half of external references: every `ext://` reference
// in values must be approved for res by the person in ctx, who needs secrets.use on its source.
// A value with no external reference passes untouched, so save paths can call this on everything.
func (s *Service) ApproveExternalReferences(ctx context.Context, res ExternalResource, values ...string) error {
	for _, v := range values {
		for _, name := range ExternalReferences(v) {
			ref, ok := ParseExternalRef(name)
			if !ok {
				continue
			}
			caller := s.external.Caller()
			if caller == nil {
				return &ExternalError{Ref: name, Reason: ReasonUnavailable}
			}
			if err := caller.ApproveExternal(ctx, ref, res); err != nil {
				var typed *ExternalError
				if errors.As(err, &typed) {
					return &ExternalError{Ref: name, Reason: typed.Reason}
				}
				return fmt.Errorf("approving external secret %s: %w", name, err)
			}
		}
	}
	return nil
}

// ExternalSourceEnvironment reports the environment the source of an external reference belongs to
// ("" for a global source), so a caller with its own scope rule can apply it to external references.
func (s *Service) ExternalSourceEnvironment(ctx context.Context, name string) (string, bool, error) {
	ref, ok := ParseExternalRef(name)
	if !ok {
		return "", false, nil
	}
	caller := s.external.Caller()
	if caller == nil {
		return "", false, nil
	}
	return caller.SourceEnvironment(ctx, ref.Source)
}

// ErrCallerRegistered refuses a second caller: exactly one owner decides how a source is reached.
var ErrCallerRegistered = errors.New("secrets: an external source caller is already registered")

// CallerRegistry holds the one SecretSourceCaller the resolver hands external references to.
type CallerRegistry struct {
	mu     sync.RWMutex
	caller SecretSourceCaller
}

// NewCallerRegistry returns an empty registry; tests use their own, production uses ExternalSources.
func NewCallerRegistry() *CallerRegistry { return &CallerRegistry{} }

// ExternalSources is the registry every Service resolves external references through.
var ExternalSources = NewCallerRegistry()

// Register installs c. A nil caller or a second one is refused with an error, never replaced.
func (r *CallerRegistry) Register(c SecretSourceCaller) error {
	if c == nil {
		return errors.New("secrets: a nil external source caller")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.caller != nil {
		return ErrCallerRegistered
	}
	r.caller = c
	return nil
}

// Caller returns the registered caller, or nil when no module registered one.
func (r *CallerRegistry) Caller() SecretSourceCaller {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.caller
}

// resolveExternal fetches one external reference under the fetch timeout. The fetch runs in its
// own goroutine so a caller that ignores its context still cannot hold a deploy past the deadline;
// the goroutine ends when the caller returns, and its buffered channel never blocks it.
func (s *Service) resolveExternal(ctx context.Context, name string, scope ResolveScope) (string, error) {
	ref, ok := ParseExternalRef(name)
	if !ok {
		return "", &ExternalError{Ref: name, Reason: ReasonFailed}
	}
	caller := s.external.Caller()
	if caller == nil {
		return "", &ExternalError{Ref: name, Reason: ReasonUnavailable}
	}
	timeout := s.externalTimeout
	if timeout <= 0 {
		timeout = ExternalFetchTimeout
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	type result struct {
		value string
		err   error
	}
	done := make(chan result, 1)
	go func() {
		v, err := caller.FetchExternal(cctx, ref, scope)
		done <- result{v, err}
	}()
	select {
	case <-cctx.Done():
		return "", &ExternalError{Ref: name, Reason: ReasonTimeout}
	case res := <-done:
		if res.err == nil {
			return res.value, nil
		}
		var typed *ExternalError
		if errors.As(res.err, &typed) {
			return "", &ExternalError{Ref: name, Reason: typed.Reason}
		}
		if errors.Is(res.err, context.DeadlineExceeded) {
			return "", &ExternalError{Ref: name, Reason: ReasonTimeout}
		}
		return "", &ExternalError{Ref: name, Reason: ReasonFailed}
	}
}
