// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package updates

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Webhook kinds name the registry that sends the delivery, which decides how it
// authenticates and how its payload is read.
const (
	WebhookGeneric   = "generic"
	WebhookDockerHub = "dockerhub"
	WebhookGitHub    = "github"
	WebhookHarbor    = "harbor"
)

// maxUpdateWebhookBody bounds an inbound delivery; a push payload is far smaller.
const maxUpdateWebhookBody = 1 << 20

// ErrWebhookSignature reports a delivery that does not authenticate. A missing
// secret, a missing signature and a wrong one read the same to a caller.
var ErrWebhookSignature = errors.New("update webhook authentication failed")

// ErrWebhookReplay reports a delivery id already seen within the replay window.
var ErrWebhookReplay = errors.New("update webhook delivery already seen")

// validWebhookKind reports whether kind is one of the supported registries.
func validWebhookKind(kind string) bool {
	switch kind {
	case WebhookGeneric, WebhookDockerHub, WebhookGitHub, WebhookHarbor:
		return true
	}
	return false
}

// newUpdateWebhookSecret mints 32 random bytes; the plaintext leaves the server once.
func newUpdateWebhookSecret() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generating update webhook secret: %w", err)
	}
	return "uwh_" + hex.EncodeToString(raw), nil
}

// verifyUpdateWebhook authenticates a delivery in constant time. Docker Hub
// cannot sign or set headers, so it alone may present the secret as ?token=;
// Harbor sends it as its configured Authorization header; GitHub and the
// generic kind sign the raw body with HMAC-SHA256 (the generic kind may also
// present the secret in X-Mcharbor-Token). A generic delivery that carries
// X-Mcharbor-Timestamp signs "<timestamp>.<body>", so the timestamp that
// freshness is judged on cannot be changed without the secret.
func verifyUpdateWebhook(kind, secret string, body []byte, h http.Header, q url.Values) error {
	if secret == "" {
		return ErrWebhookSignature
	}
	switch kind {
	case WebhookDockerHub:
		return tokenEqual(secret, q.Get("token"))
	case WebhookHarbor:
		auth := strings.TrimSpace(h.Get("Authorization"))
		return tokenEqual(secret, strings.TrimSpace(strings.TrimPrefix(auth, "Bearer ")))
	case WebhookGitHub, WebhookGeneric:
		sig := strings.TrimSpace(h.Get("X-Hub-Signature-256"))
		if sig == "" {
			sig = strings.TrimSpace(h.Get("X-Mcharbor-Signature"))
		}
		if sig != "" {
			sig = strings.ToLower(strings.TrimPrefix(sig, "sha256="))
			mac := hmac.New(sha256.New, []byte(secret))
			mac.Write(signedMaterial(kind, h, body))
			if hmac.Equal([]byte(hex.EncodeToString(mac.Sum(nil))), []byte(sig)) {
				return nil
			}
			return ErrWebhookSignature
		}
		if kind == WebhookGeneric {
			return tokenEqual(secret, strings.TrimSpace(h.Get("X-Mcharbor-Token")))
		}
	}
	return ErrWebhookSignature
}

// signedMaterial is what a signature covers: the body, and for the generic kind
// the timestamp header in front of it.
func signedMaterial(kind string, h http.Header, body []byte) []byte {
	if ts := strings.TrimSpace(h.Get("X-Mcharbor-Timestamp")); kind == WebhookGeneric && ts != "" {
		return append([]byte(ts+"."), body...)
	}
	return body
}

// tokenEqual compares a presented token with the secret without leaking length or position.
func tokenEqual(secret, presented string) error {
	if presented != "" && hmac.Equal([]byte(presented), []byte(secret)) {
		return nil
	}
	return ErrWebhookSignature
}

// deliveryID names a delivery for replay protection: a digest of the material the
// signature covers. The sender's own id headers are not used, because they are
// not signed and a replayer could change one to dodge the ledger.
func deliveryID(kind string, h http.Header, body []byte) string {
	sum := sha256.Sum256(signedMaterial(kind, h, body))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// ErrWebhookStale reports a delivery whose own timestamp is missing (generic
// kind) or outside the freshness window, so the replay ledger need not remember
// it forever.
var ErrWebhookStale = errors.New("update webhook delivery is not fresh")

// webhookMaxAge and webhookMaxSkew bound how far a delivery's timestamp may lag
// or lead the clock. The age is well under webhookReplayWindow: an entry pruned
// from the ledger after 24 hours belongs to a delivery that is already too old to pass.
const (
	webhookMaxAge  = 12 * time.Hour
	webhookMaxSkew = time.Hour
)

// timestampValue reads a JSON number of Unix seconds or an RFC 3339 string.
func timestampValue(raw json.RawMessage) (time.Time, bool) {
	var secs float64
	if err := json.Unmarshal(raw, &secs); err == nil && secs > 0 {
		return time.Unix(int64(secs), 0).UTC(), true
	}
	var text string
	if err := json.Unmarshal(raw, &text); err != nil || text == "" {
		return time.Time{}, false
	}
	if t, err := time.Parse(time.RFC3339, text); err == nil {
		return t.UTC(), true
	}
	if n, err := strconv.ParseInt(text, 10, 64); err == nil && n > 0 {
		return time.Unix(n, 0).UTC(), true
	}
	return time.Time{}, false
}

// deliveryTime reads the time a delivery says it was sent or pushed: the signed
// timestamp header for the generic kind, otherwise the payload's own push time.
func deliveryTime(kind string, h http.Header, body []byte) (time.Time, bool) {
	switch kind {
	case WebhookGeneric:
		return timestampValue(json.RawMessage(strconv.Quote(strings.TrimSpace(h.Get("X-Mcharbor-Timestamp")))))
	case WebhookDockerHub:
		var p struct {
			PushData struct {
				PushedAt json.RawMessage `json:"pushed_at"`
			} `json:"push_data"`
		}
		if json.Unmarshal(body, &p) != nil || len(p.PushData.PushedAt) == 0 {
			return time.Time{}, false
		}
		return timestampValue(p.PushData.PushedAt)
	case WebhookHarbor:
		var p struct {
			OccurAt json.RawMessage `json:"occur_at"`
		}
		if json.Unmarshal(body, &p) != nil || len(p.OccurAt) == 0 {
			return time.Time{}, false
		}
		return timestampValue(p.OccurAt)
	case WebhookGitHub:
		type version struct {
			CreatedAt json.RawMessage `json:"created_at"`
			UpdatedAt json.RawMessage `json:"updated_at"`
		}
		type pkg struct {
			Version version `json:"package_version"`
		}
		var p struct {
			Package         *pkg `json:"package"`
			RegistryPackage *pkg `json:"registry_package"`
		}
		if json.Unmarshal(body, &p) != nil {
			return time.Time{}, false
		}
		pk := p.Package
		if pk == nil {
			pk = p.RegistryPackage
		}
		if pk == nil {
			return time.Time{}, false
		}
		var newest time.Time
		var found bool
		for _, raw := range []json.RawMessage{pk.Version.CreatedAt, pk.Version.UpdatedAt} {
			if t, ok := timestampValue(raw); ok && (!found || t.After(newest)) {
				newest, found = t, true
			}
		}
		return newest, found
	}
	return time.Time{}, false
}

// checkDeliveryFresh refuses a delivery whose timestamp is outside the window,
// and a generic delivery that has none: the other kinds always carry a push time
// in a real push payload, and a ping or non-push event without one starts nothing.
func checkDeliveryFresh(kind string, h http.Header, body []byte, now time.Time) error {
	t, ok := deliveryTime(kind, h, body)
	if !ok {
		if kind == WebhookGeneric {
			return ErrWebhookStale
		}
		return nil
	}
	if age := now.Sub(t); age > webhookMaxAge || age < -webhookMaxSkew {
		return ErrWebhookStale
	}
	return nil
}

// ImagePush is the image a registry says it received: Repo is its repository
// and Tag the pushed tag, empty when the payload carries none.
type ImagePush struct {
	Repo string
	Tag  string
}

// errIgnoredEvent marks an authenticated delivery that is not an image push,
// such as a ping or a non-container package.
var errIgnoredEvent = errors.New("not an image push event")

// parseImagePush reads the repository and tag out of a delivery of the given
// kind. Deliveries that are authentic but not pushes return errIgnoredEvent.
func parseImagePush(kind string, h http.Header, body []byte) ([]ImagePush, error) {
	switch kind {
	case WebhookDockerHub:
		var p struct {
			PushData   struct{ Tag string } `json:"push_data"`
			Repository struct {
				RepoName string `json:"repo_name"`
			} `json:"repository"`
		}
		if err := json.Unmarshal(body, &p); err != nil || p.Repository.RepoName == "" {
			return nil, errIgnoredEvent
		}
		return []ImagePush{{Repo: p.Repository.RepoName, Tag: p.PushData.Tag}}, nil
	case WebhookGitHub:
		return parseGitHubPackage(h, body)
	case WebhookHarbor:
		var p struct {
			Type      string `json:"type"`
			EventData struct {
				Resources []struct {
					Tag         string `json:"tag"`
					ResourceURL string `json:"resource_url"`
				} `json:"resources"`
				Repository struct {
					RepoFullName string `json:"repo_full_name"`
				} `json:"repository"`
			} `json:"event_data"`
		}
		if err := json.Unmarshal(body, &p); err != nil || p.Type != "PUSH_ARTIFACT" {
			return nil, errIgnoredEvent
		}
		var out []ImagePush
		for _, res := range p.EventData.Resources { // bounded by maxUpdateWebhookBody
			repo, tag, ok := updatableRef(res.ResourceURL)
			if !ok {
				repo = p.EventData.Repository.RepoFullName
			}
			if res.Tag != "" {
				tag = res.Tag
			}
			if repo != "" {
				out = append(out, ImagePush{Repo: repo, Tag: tag})
			}
		}
		if len(out) == 0 {
			return nil, errIgnoredEvent
		}
		return out, nil
	default:
		var p struct {
			Repository json.RawMessage `json:"repository"`
			Image      string          `json:"image"`
			Tag        string          `json:"tag"`
		}
		if err := json.Unmarshal(body, &p); err != nil {
			return nil, errIgnoredEvent
		}
		repo, tag := p.Image, p.Tag
		if repo == "" {
			if json.Unmarshal(p.Repository, &repo) != nil {
				repo = "" // a string repository only; any other shape leaves repo empty
			}
		}
		if r, t, ok := updatableRef(repo); ok && strings.Contains(repo, ":") {
			repo = r
			if tag == "" {
				tag = t
			}
		}
		if repo == "" {
			return nil, errIgnoredEvent
		}
		return []ImagePush{{Repo: repo, Tag: tag}}, nil
	}
}

// parseGitHubPackage reads a package or registry_package event for a container
// image published to ghcr.io.
func parseGitHubPackage(h http.Header, body []byte) ([]ImagePush, error) {
	if h.Get("X-GitHub-Event") == "ping" {
		return nil, errIgnoredEvent
	}
	type pkg struct {
		Name        string `json:"name"`
		Namespace   string `json:"namespace"`
		PackageType string `json:"package_type"`
		Version     struct {
			Meta struct {
				Tag struct {
					Name string `json:"name"`
				} `json:"tag"`
			} `json:"container_metadata"`
		} `json:"package_version"`
	}
	var p struct {
		Action          string `json:"action"`
		Package         *pkg   `json:"package"`
		RegistryPackage *pkg   `json:"registry_package"`
	}
	if err := json.Unmarshal(body, &p); err != nil {
		return nil, errIgnoredEvent
	}
	pk := p.Package
	if pk == nil {
		pk = p.RegistryPackage
	}
	if pk == nil || pk.Name == "" || !strings.EqualFold(pk.PackageType, "container") {
		return nil, errIgnoredEvent
	}
	if p.Action != "" && p.Action != "published" && p.Action != "updated" {
		return nil, errIgnoredEvent
	}
	repo := "ghcr.io/" + strings.ToLower(pk.Name)
	if pk.Namespace != "" {
		repo = "ghcr.io/" + strings.ToLower(pk.Namespace) + "/" + strings.ToLower(pk.Name)
	}
	return []ImagePush{{Repo: repo, Tag: pk.Version.Meta.Tag.Name}}, nil
}

var dockerHubHosts = map[string]bool{"docker.io": true, "index.docker.io": true, "registry-1.docker.io": true}

// normalizeRepo reduces an image repository to a comparable form: lower case,
// no tag or digest, no registry host for Docker Hub, and no library/ prefix,
// so "nginx", "docker.io/library/nginx" and "library/nginx" are one repository.
func normalizeRepo(ref string) string {
	ref = strings.ToLower(strings.TrimSpace(ref))
	if at := strings.Index(ref, "@"); at >= 0 {
		ref = ref[:at]
	}
	if repo, _, ok := updatableRef(ref); ok {
		ref = repo
	}
	parts := strings.Split(ref, "/")
	if len(parts) > 1 && dockerHubHosts[parts[0]] {
		parts = parts[1:]
	}
	if len(parts) == 2 && parts[0] == "library" {
		parts = parts[1:]
	}
	return strings.Join(parts, "/")
}

// ImageScope narrows a run to the containers that use one pushed or pulled
// image. EnvID, when set, limits it to one environment; Tag, when set, must
// equal the container's tag unless the policy follows semver tags.
type ImageScope struct {
	EnvID string
	Repo  string
	Tag   string
	// EnvIDs and PolicyIDs, when non-empty, restrict a run to those environments
	// and policies; a webhook's scope arrives this way.
	EnvIDs    []string
	PolicyIDs []string
}

// allowsEnv reports whether the scope lets a run touch environment id.
func (s ImageScope) allowsEnv(id string) bool {
	if s.EnvID != "" && s.EnvID != id {
		return false
	}
	return len(s.EnvIDs) == 0 || slices.Contains(s.EnvIDs, id)
}

// allowsPolicy reports whether the scope lets policy id run.
func (s ImageScope) allowsPolicy(id string) bool {
	return len(s.PolicyIDs) == 0 || slices.Contains(s.PolicyIDs, id)
}

// key distinguishes scopes for the debounce, so two webhooks scoped to different
// policies do not swallow each other's events for the same image.
func (s ImageScope) key() string {
	return s.EnvID + "|" + strings.Join(s.EnvIDs, ",") + "|" + strings.Join(s.PolicyIDs, ",")
}

// matches reports whether a container's image is the one the scope names.
func (s ImageScope) matches(image, strategy string) bool {
	repo, tag, ok := updatableRef(image)
	if !ok || normalizeRepo(repo) != normalizeRepo(s.Repo) {
		return false
	}
	return s.Tag == "" || strategy == "semver" || tag == s.Tag
}
