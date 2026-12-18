// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package rbac

import (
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
	mu     sync.RWMutex
	names  []string
	checks map[string]APIKeyAdmission
}

// NewAPIKeyAdmissionRegistry returns an empty registry.
func NewAPIKeyAdmissionRegistry() *APIKeyAdmissionRegistry {
	return &APIKeyAdmissionRegistry{checks: map[string]APIKeyAdmission{}}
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
