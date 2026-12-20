// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package identity

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

type viewerOnly string

func (v viewerOnly) MayViewSecret(_ context.Context, userID, _ string) bool {
	return userID == string(v)
}

// TestConnectionTestStepNamesTheExpiredSecretOnlyToAViewer: the connection test's configuration
// step names the expired secret to someone who may view it and withholds it from anyone else.
func TestConnectionTestStepNamesTheExpiredSecretOnlyToAViewer(t *testing.T) {
	err := fmt.Errorf("resolving provider config: %w", &secrets.SecretExpiredError{Name: "OIDC_SECRET", ID: "s1"})
	as := func(userID string) context.Context {
		return context.WithValue(context.Background(), auth.UserContextKey, &auth.User{ID: userID})
	}
	if d, ok := expiredStepDetail(as("alice"), viewerOnly("alice"), err); !ok || !strings.Contains(d, "OIDC_SECRET") {
		t.Fatalf("viewer's step = %q %v, want the name", d, ok)
	}
	for _, ctx := range []context.Context{as("bob"), context.Background()} {
		if d, ok := expiredStepDetail(ctx, viewerOnly("alice"), err); !ok || strings.Contains(d, "OIDC_SECRET") {
			t.Fatalf("non-viewer's step = %q %v, want the refusal without the name", d, ok)
		}
	}
	if _, ok := expiredStepDetail(as("alice"), nil, fmt.Errorf("other")); ok {
		t.Fatal("a non-expiry error was read as an expiry")
	}
}

// TestLinkErrorAnswersTheExpiredSecretCode: a provider whose linked setting expired answers the
// identity module's own expiry code, not a generic failure; with no vault to ask whether the
// caller may view the secret, the name is withheld.
func TestLinkErrorAnswersTheExpiredSecretCode(t *testing.T) {
	err := fmt.Errorf("resolving provider config: %w", &secrets.SecretExpiredError{Name: "OIDC_SECRET", ID: "s1"})
	rec := httptest.NewRecorder()
	if !(&Handler{}).respondLinkError(rec, httptest.NewRequest(http.MethodPost, "/x", nil), err) {
		t.Fatal("the expiry refusal was not answered")
	}
	body := rec.Body.String()
	if rec.Code != http.StatusConflict || !strings.Contains(body, string(ErrIdentitySecretExpiredHidden)) || strings.Contains(body, "OIDC_SECRET") {
		t.Fatalf("answer = %d %s, want 409 %s without the name", rec.Code, body, ErrIdentitySecretExpiredHidden)
	}
}
