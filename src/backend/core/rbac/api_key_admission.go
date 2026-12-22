// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package rbac

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"

	"github.com/therealmcsparrow/mcharbor/core/apikeyusage"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
)

// APIKeyDenial is an admission check's refusal: the status (401 or 403) and i18n code the
// client receives, and the outcome the usage history records.
type APIKeyDenial struct {
	Status  int
	Code    i18n.MsgCode
	Outcome apikeyusage.Outcome
}

// APIKeyAdmission inspects a key that exists, is active and has not expired, before anything
// is written for it. It returns nil to admit; an error refuses the request (fails closed).
type APIKeyAdmission func(r *http.Request, keyID string) (*APIKeyDenial, error)

// Errors Register returns.
var (
	ErrAdmissionNoName  = errors.New("rbac: api key admission check has no name")
	ErrAdmissionNoCheck = errors.New("rbac: api key admission check is nil")
)

// APIKeyAdmissionRegistry holds the checks modules add to Bearer authentication, such as the
// api_keys module's IP allow-list, so core never reads a module's columns. Empty is valid.
type APIKeyAdmissionRegistry struct {
	mu       sync.RWMutex
	names    []string
	checks   map[string]APIKeyAdmission
	workload map[string]APIKeyWorkloadCheck
	wlNames  []string
}

// APIKeyWorkloadCheck reports whether the owning module vouches for keyID as a key ownerID, a
// service principal, may use: a trust policy's workload key or a flagged on-behalf approval key.
type APIKeyWorkloadCheck func(ctx context.Context, keyID, ownerID string) (bool, error)

// Errors RegisterWorkloadCheck returns.
var (
	ErrWorkloadCheckNil   = errors.New("rbac: api key workload check is nil")
	ErrWorkloadCheckTaken = errors.New("rbac: an api key workload check is already registered")
)

// NewAPIKeyAdmissionRegistry returns an empty registry.
func NewAPIKeyAdmissionRegistry() *APIKeyAdmissionRegistry {
	return &APIKeyAdmissionRegistry{checks: map[string]APIKeyAdmission{}, workload: map[string]APIKeyWorkloadCheck{}}
}

// RegisterWorkloadCheck sets the one workload check; the same name replaces it, another name is
// refused. With none registered no key owned by a service principal authenticates.
func (r *APIKeyAdmissionRegistry) RegisterWorkloadCheck(name string, check APIKeyWorkloadCheck) error {
	if name == "" {
		return ErrAdmissionNoName
	}
	if check == nil {
		return fmt.Errorf("%w: %s", ErrWorkloadCheckNil, name)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	// One owner only: a second vouch under another name would widen which service-principal
	// keys authenticate without anyone noticing. A remount under the same name replaces it.
	if _, ok := r.workload[name]; !ok && len(r.wlNames) > 0 {
		return fmt.Errorf("%w: %s (already registered: %s)", ErrWorkloadCheckTaken, name, r.wlNames[0])
	}
	if _, ok := r.workload[name]; !ok {
		r.wlNames = append(r.wlNames, name)
	}
	r.workload[name] = check
	return nil
}

// isWorkloadKey asks each workload check in order; the first error or yes ends it. A nil
// registry answers no.
func (r *APIKeyAdmissionRegistry) isWorkloadKey(ctx context.Context, keyID, ownerID string) (bool, error) {
	if r == nil {
		return false, nil
	}
	r.mu.RLock()
	checks := make([]APIKeyWorkloadCheck, 0, len(r.wlNames))
	for _, n := range r.wlNames {
		checks = append(checks, r.workload[n])
	}
	r.mu.RUnlock()
	for _, check := range checks {
		yes, err := check(ctx, keyID, ownerID)
		if err != nil || yes {
			return yes && err == nil, err
		}
	}
	return false, nil
}

// Register adds check under name, or replaces the check already there in its original
// position, so a remount never stacks a duplicate. Checks run in registration order.
func (r *APIKeyAdmissionRegistry) Register(name string, check APIKeyAdmission) error {
	if name == "" {
		return ErrAdmissionNoName
	}
	if check == nil {
		return fmt.Errorf("%w: %s", ErrAdmissionNoCheck, name)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.checks[name]; !ok {
		r.names = append(r.names, name)
	}
	r.checks[name] = check
	return nil
}

// admit runs every check in order and returns the first denial. A nil registry admits.
func (r *APIKeyAdmissionRegistry) admit(req *http.Request, keyID string) (*APIKeyDenial, error) {
	if r == nil {
		return nil, nil
	}
	r.mu.RLock()
	checks := make([]APIKeyAdmission, 0, len(r.names))
	for _, n := range r.names {
		checks = append(checks, r.checks[n])
	}
	r.mu.RUnlock()
	for _, check := range checks {
		denial, err := check(req, keyID)
		if err != nil || denial != nil {
			return denial, err
		}
	}
	return nil, nil
}

// APIKeyAdmissions returns the service's admission registry; nil on a nil service.
func (s *Service) APIKeyAdmissions() *APIKeyAdmissionRegistry {
	if s == nil {
		return nil
	}
	return s.admissions
}
