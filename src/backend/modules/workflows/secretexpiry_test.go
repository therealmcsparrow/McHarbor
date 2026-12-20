// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package workflows

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// viewerResolver is a SecretResolver whose vault lets exactly one user view secrets.
type viewerResolver string

func (viewerResolver) ResolveValue(_ context.Context, value string, _ secrets.ResolveScope, _ string) (string, error) {
	return value, nil
}

func (v viewerResolver) MayViewSecret(_ context.Context, userID, _ string) bool {
	return userID == string(v)
}

// TestNodeSecretErrorNamesAnExpiredSecretOnlyToAViewer: a node that fails on an expired, blocked
// secret names it to someone who may view it and withholds the name from anyone else.
func TestNodeSecretErrorNamesAnExpiredSecretOnlyToAViewer(t *testing.T) {
	err := fmt.Errorf("resolving: %w", &secrets.SecretExpiredError{Name: "SMTP_PASS", ID: "s1"})
	as := func(userID string) context.Context {
		return context.WithValue(context.Background(), auth.UserContextKey, &auth.User{ID: userID})
	}
	svc := &Service{secretResolver: viewerResolver("alice")}
	if got := svc.nodeSecretError(as("alice"), err); !strings.Contains(got.Error(), "SMTP_PASS") || !strings.Contains(got.Error(), "expired") {
		t.Fatalf("viewer's error = %q, want the expiry message naming SMTP_PASS", got)
	}
	for name, c := range map[string]struct {
		svc *Service
		ctx context.Context
	}{
		"other user": {svc, as("bob")},
		"no user":    {svc, context.Background()},
		"no vault":   {&Service{}, as("alice")},
	} {
		got := c.svc.nodeSecretError(c.ctx, err)
		if strings.Contains(got.Error(), "SMTP_PASS") || !strings.Contains(got.Error(), "expired") {
			t.Fatalf("%s: error = %q, want the expiry refusal without the name", name, got)
		}
	}
	other := fmt.Errorf("other")
	if got := svc.nodeSecretError(as("alice"), other); !errors.Is(got, other) {
		t.Fatalf("a non-expiry error changed: %v", got)
	}
}
