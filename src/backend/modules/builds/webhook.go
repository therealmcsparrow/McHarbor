// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// ErrWebhookSignature reports a delivery that does not verify. A missing
// secret, a missing signature and a wrong one all read the same to a caller,
// so a prober learns nothing from the difference.
var ErrWebhookSignature = errors.New("webhook signature verification failed")

// newWebhookSecret mints 32 random bytes; the plaintext leaves the server once.
func newWebhookSecret() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generating webhook secret: %w", err)
	}
	return "whsec_" + hex.EncodeToString(raw), nil
}

// WebhookHeaders are the signature headers forges send: GitHub and Gitea an
// HMAC-SHA256 of the body, GitLab the secret itself as a token.
type WebhookHeaders struct {
	HubSignature   string
	GiteaSignature string
	GitLabToken    string
}

// verifyWebhook checks body against secret in constant time.
func verifyWebhook(secret string, body []byte, h WebhookHeaders) error {
	if secret == "" {
		return ErrWebhookSignature
	}
	sig := strings.TrimSpace(h.HubSignature)
	if sig == "" {
		sig = strings.TrimSpace(h.GiteaSignature)
	}
	if sig != "" {
		sig = strings.ToLower(strings.TrimPrefix(sig, "sha256="))
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write(body)
		expected := hex.EncodeToString(mac.Sum(nil))
		if hmac.Equal([]byte(expected), []byte(sig)) {
			return nil
		}
		return ErrWebhookSignature
	}
	if token := strings.TrimSpace(h.GitLabToken); token != "" && hmac.Equal([]byte(token), []byte(secret)) {
		return nil
	}
	return ErrWebhookSignature
}

// pushRef reads the pushed ref from a GitHub, Gitea or GitLab push payload.
// A payload without one (a ping, a manual curl) is a request to build the
// definition's own ref.
func pushRef(body []byte) string {
	var p struct {
		Ref string `json:"ref"`
	}
	if len(body) == 0 || json.Unmarshal(body, &p) != nil {
		return ""
	}
	return p.Ref
}

// refMatches reports whether a pushed ref (refs/heads/x, refs/tags/x) is the
// definition's ref; a definition pinned to a SHA ignores every push.
func refMatches(pushed, ref string) bool {
	if pushed == "" {
		return true
	}
	if fullSHA.MatchString(ref) {
		return false
	}
	return pushed == "refs/heads/"+ref || pushed == "refs/tags/"+ref || pushed == ref
}

// pushSHA reads the pushed commit from a push payload: GitHub and Gitea send
// it as "after", GitLab as "checkout_sha". Anything that is not a full SHA, and
// the all-zero SHA a branch deletion carries, reads as none, so the build falls
// back to the ref's head.
func pushSHA(body []byte) string {
	var p struct {
		After       string `json:"after"`
		CheckoutSHA string `json:"checkout_sha"`
	}
	if len(body) == 0 || json.Unmarshal(body, &p) != nil {
		return ""
	}
	for _, c := range []string{p.After, p.CheckoutSHA} {
		if fullSHA.MatchString(c) && strings.Trim(c, "0") != "" {
			return strings.ToLower(c)
		}
	}
	return ""
}
