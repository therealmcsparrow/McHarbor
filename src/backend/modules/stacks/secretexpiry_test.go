// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// viewerResolver is a SecretResolver whose vault lets exactly one user view secrets.
type viewerResolver string

func (viewerResolver) ResolveMap(context.Context, map[string]string, secrets.ResolveScope) (map[string]string, error) {
	return nil, nil
}

func (v viewerResolver) MayViewSecret(_ context.Context, userID, _ string) bool {
	return userID == string(v)
}

// TestDeploySecretErrorNamesAnExpiredSecretOnlyToAViewer: a deploy refused because a secret expired
// under a blocking policy names it to someone who may view it in the vault and withholds the name
// from anyone else, a caller with no identity, or a service with no vault.
func TestDeploySecretErrorNamesAnExpiredSecretOnlyToAViewer(t *testing.T) {
	err := fmt.Errorf("resolving: %w", &secrets.SecretExpiredError{Name: "DB_ROOT", ID: "s1"})
	as := func(userID string) context.Context {
		return context.WithValue(context.Background(), auth.UserContextKey, &auth.User{ID: userID})
	}
	svc := &Service{resolver: viewerResolver("alice")}
	if msg := svc.deploySecretError(as("alice"), err); !strings.Contains(msg, "DB_ROOT") || !strings.Contains(msg, "expired") {
		t.Fatalf("viewer's message = %q, want the coded expiry message naming DB_ROOT", msg)
	}
	hidden := i18n.T(i18n.EN, ErrStackSecretExpiredHidden)
	for name, c := range map[string]struct {
		svc *Service
		ctx context.Context
	}{
		"other user": {svc, as("bob")},
		"no user":    {svc, context.Background()},
		"no vault":   {&Service{}, as("alice")},
	} {
		if msg := c.svc.deploySecretError(c.ctx, err); msg != hidden || strings.Contains(msg, "DB_ROOT") {
			t.Fatalf("%s: message = %q, want the hidden refusal %q", name, msg, hidden)
		}
	}
	if got := svc.deploySecretError(as("alice"), context.DeadlineExceeded); got != composeSecretError(context.DeadlineExceeded) {
		t.Fatalf("other errors changed: %q", got)
	}
}
