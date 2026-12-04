// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
)

func sign(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func TestVerifyWebhook(t *testing.T) {
	secret := "whsec_test"
	body := []byte(`{"ref":"refs/heads/main"}`)
	if err := verifyWebhook(secret, body, WebhookHeaders{HubSignature: sign(secret, body)}); err != nil {
		t.Fatalf("GitHub signature refused: %v", err)
	}
	if err := verifyWebhook(secret, body, WebhookHeaders{GiteaSignature: strings.TrimPrefix(sign(secret, body), "sha256=")}); err != nil {
		t.Fatalf("Gitea signature refused: %v", err)
	}
	if err := verifyWebhook(secret, body, WebhookHeaders{GitLabToken: secret}); err != nil {
		t.Fatalf("GitLab token refused: %v", err)
	}
	refused := map[string]struct {
		secret string
		body   []byte
		h      WebhookHeaders
	}{
		"wrong secret":   {secret, body, WebhookHeaders{HubSignature: sign("other", body)}},
		"tampered body":  {secret, []byte(`{"ref":"refs/heads/evil"}`), WebhookHeaders{HubSignature: sign(secret, body)}},
		"no signature":   {secret, body, WebhookHeaders{}},
		"wrong token":    {secret, body, WebhookHeaders{GitLabToken: "nope"}},
		"no secret set":  {"", body, WebhookHeaders{HubSignature: sign("", body)}},
		"bad sig format": {secret, body, WebhookHeaders{HubSignature: "sha256=zz"}},
	}
	for name, c := range refused {
		if err := verifyWebhook(c.secret, c.body, c.h); !errors.Is(err, ErrWebhookSignature) {
			t.Errorf("%s: got %v, want ErrWebhookSignature", name, err)
		}
	}
}

func TestNewWebhookSecretIsRandom(t *testing.T) {
	a, err := newWebhookSecret()
	if err != nil {
		t.Fatal(err)
	}
	b, err := newWebhookSecret()
	if err != nil {
		t.Fatal(err)
	}
	if a == b || len(a) != len("whsec_")+64 {
		t.Fatalf("secrets %q and %q are not two fresh 32-byte values", a, b)
	}
}

func TestRefMatches(t *testing.T) {
	if !refMatches("refs/heads/main", "main") || !refMatches("refs/tags/v1", "v1") || !refMatches("", "main") {
		t.Fatal("a matching push was ignored")
	}
	if refMatches("refs/heads/dev", "main") {
		t.Fatal("a push to another branch triggered the build")
	}
	if refMatches("refs/heads/main", strings.Repeat("a", 40)) {
		t.Fatal("a SHA-pinned definition must ignore pushes")
	}
	if pushRef([]byte(`{"ref":"refs/heads/x"}`)) != "refs/heads/x" || pushRef([]byte("not json")) != "" {
		t.Fatal("pushRef misread the payload")
	}
}
