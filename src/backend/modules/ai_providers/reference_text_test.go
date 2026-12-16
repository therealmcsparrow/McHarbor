// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package ai_providers

import (
	"errors"
	"net/http"
	"testing"

	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

func TestAIProvidersRefuseReferenceTextAsCredential(t *testing.T) {
	f := newLinkFixture(t)
	text := "${secret:OPENAI_KEY}"

	_, err := f.svc.Create(f.ctx, "user1", CreateAIProviderInput{
		Name: "openai", ProviderType: "openai", APIKey: text, AuthMethod: AuthMethodAPIKey,
	})
	if !errors.Is(err, coresecrets.ErrReferenceText) {
		t.Fatalf("Create error = %v; want ErrReferenceText", err)
	}
	if code, status, ok := linkErrorStatus(err); !ok || code != ErrAIProviderReferenceText || status != http.StatusBadRequest {
		t.Fatalf("linkErrorStatus = %q %d %v; want the reference_text code with a 400", code, status, ok)
	}

	conn := f.linkedConnection(t)
	for name, in := range map[string]UpdateAIProviderInput{
		"api key":       {APIKey: &text},
		"client secret": {OAuth: &AIProviderOAuthInput{ClientSecret: text}},
	} {
		if _, _, err := f.svc.Update(f.ctx, "user1", conn.ID, in); !errors.Is(err, coresecrets.ErrReferenceText) {
			t.Fatalf("%s update error = %v; want ErrReferenceText", name, err)
		}
	}
}
