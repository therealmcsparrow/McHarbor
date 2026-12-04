// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package ocirootfs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

const (
	maxManifestBytes = 4 << 20
	// maxLayerBytes and maxImageBytes bound what a hostile or broken registry can make
	// the host write before a single byte is unpacked.
	maxLayerBytes = 16 << 30
	maxImageBytes = 32 << 30
	maxLayers     = 128
)

// Media types of manifests and layers this client understands.
const (
	mtOCIIndex       = "application/vnd.oci.image.index.v1+json"
	mtOCIManifest    = "application/vnd.oci.image.manifest.v1+json"
	mtDockerList     = "application/vnd.docker.distribution.manifest.list.v2+json"
	mtDockerManifest = "application/vnd.docker.distribution.manifest.v2+json"
)

var layerMediaTypes = map[string]bool{
	"application/vnd.oci.image.layer.v1.tar":            true,
	"application/vnd.oci.image.layer.v1.tar+gzip":       true,
	"application/vnd.oci.image.layer.v1.tar+zstd":       true,
	"application/vnd.docker.image.rootfs.diff.tar.gzip": true,
	"application/vnd.docker.image.rootfs.diff.tar":      true,
}

// ErrUnsupportedImage means the registry served an image this client cannot unpack:
// no linux build for the platform, or a layer type that is not a plain tar.
var ErrUnsupportedImage = errors.New("ocirootfs: unsupported image")

// ErrRegistry carries a failure talking to the registry that is not the operator's
// input; it never contains the credentials that were used.
var ErrRegistry = errors.New("ocirootfs: registry request failed")

// Platform selects one build out of a multi-arch image.
type Platform struct {
	OS           string
	Architecture string
}

// Image is a pulled image: its config and its layer blobs on disk, in unpack order.
type Image struct {
	Ref          Ref
	ManifestHash string
	Config       ImageConfig
	Layers       []string
}

// Client pulls images. Leave HTTP nil in production: Pull then builds a client that
// confines where the pull may connect (see netPolicy). A test may set its own.
type Client struct {
	HTTP     *http.Client
	Username string
	Password string
	Platform Platform
}

// NewClient returns a Client that pulls the given platform with optional basic
// credentials. Credentials are sent only to the registry named in the reference,
// or to the one token service it is paired with; net/http additionally drops the
// Authorization header when a redirect crosses to another host, which is how a
// blob redirect to a CDN stays free of the registry token.
func NewClient(platform Platform, username, password string) *Client {
	return &Client{Username: username, Password: password, Platform: platform}
}

type descriptor struct {
	MediaType string `json:"mediaType"`
	Digest    string `json:"digest"`
	Size      int64  `json:"size"`
	Platform  *struct {
		OS           string `json:"os"`
		Architecture string `json:"architecture"`
	} `json:"platform,omitempty"`
}

type manifestDoc struct {
	MediaType string       `json:"mediaType"`
	Config    descriptor   `json:"config"`
	Layers    []descriptor `json:"layers"`
	Manifests []descriptor `json:"manifests"`
}

type configDoc struct {
	OS           string `json:"os"`
	Architecture string `json:"architecture"`
	Config       struct {
		Entrypoint []string `json:"Entrypoint"`
		Cmd        []string `json:"Cmd"`
		Env        []string `json:"Env"`
		WorkingDir string   `json:"WorkingDir"`
		User       string   `json:"User"`
	} `json:"config"`
}

// session holds the bearer token a registry handed out for one repository.
type session struct {
	c     *Client
	ref   Ref
	http  *http.Client
	token string
	basic bool
	// withheld records that credentials were given but not offered to a token
	// service on another host, so a refusal can say why.
	withheld bool
}

// Pull resolves ref to one platform's manifest, downloads every layer into dir with
// its digest verified, and returns the config and the layer paths. dir must exist
// and belongs to the caller; nothing here removes it.
func (c *Client) Pull(ctx context.Context, ref Ref, dir string) (*Image, error) {
	s := &session{c: c, ref: ref, http: c.HTTP}
	if s.http == nil {
		s.http = newPolicyClient(ctx, ref)
	}

	body, digest, err := s.manifest(ctx, ref.Reference(), ref.Digest)
	if err != nil {
		return nil, err
	}
	var doc manifestDoc
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, fmt.Errorf("%w: manifest is not JSON: %w", ErrUnsupportedImage, err)
	}
	if len(doc.Manifests) > 0 {
		child, err := c.pickPlatform(doc.Manifests)
		if err != nil {
			return nil, err
		}
		body, digest, err = s.manifest(ctx, child.Digest, child.Digest)
		if err != nil {
			return nil, err
		}
		doc = manifestDoc{}
		if err := json.Unmarshal(body, &doc); err != nil {
			return nil, fmt.Errorf("%w: manifest is not JSON: %w", ErrUnsupportedImage, err)
		}
	}
	if len(doc.Layers) == 0 || doc.Config.Digest == "" {
		return nil, fmt.Errorf("%w: the manifest has no layers or no config", ErrUnsupportedImage)
	}
	if len(doc.Layers) > maxLayers {
		return nil, fmt.Errorf("%w: %d layers is more than the %d this accepts", ErrUnsupportedImage, len(doc.Layers), maxLayers)
	}

	cfgBytes, err := s.blobBytes(ctx, doc.Config)
	if err != nil {
		return nil, err
	}
	var cfg configDoc
	if err := json.Unmarshal(cfgBytes, &cfg); err != nil {
		return nil, fmt.Errorf("%w: image config is not JSON: %w", ErrUnsupportedImage, err)
	}
	if cfg.OS != "" && cfg.OS != c.Platform.OS {
		return nil, fmt.Errorf("%w: the image is built for %s, not %s", ErrUnsupportedImage, cfg.OS, c.Platform.OS)
	}

	var total int64
	for _, layer := range doc.Layers {
		if !layerMediaTypes[layer.MediaType] {
			return nil, fmt.Errorf("%w: layer type %q is not a plain tar layer", ErrUnsupportedImage, layer.MediaType)
		}
		if layer.Size <= 0 || layer.Size > maxLayerBytes {
			return nil, fmt.Errorf("%w: a layer declares %d bytes", ErrUnsupportedImage, layer.Size)
		}
		total += layer.Size
	}
	if total > maxImageBytes {
		return nil, fmt.Errorf("%w: the layers total %d bytes, over the %d limit", ErrUnsupportedImage, total, int64(maxImageBytes))
	}

	image := &Image{
		Ref:          ref,
		ManifestHash: digest,
		Config: ImageConfig{
			Entrypoint: cfg.Config.Entrypoint, Cmd: cfg.Config.Cmd, Env: cfg.Config.Env,
			WorkingDir: cfg.Config.WorkingDir, User: cfg.Config.User,
		},
	}
	for index, layer := range doc.Layers {
		path, err := s.blobFile(ctx, layer, dir, index)
		if err != nil {
			return nil, err
		}
		image.Layers = append(image.Layers, path)
	}
	return image, nil
}

func (c *Client) pickPlatform(entries []descriptor) (descriptor, error) {
	var seen []string
	for _, entry := range entries {
		if entry.Platform == nil {
			continue
		}
		seen = append(seen, entry.Platform.OS+"/"+entry.Platform.Architecture)
		if entry.Platform.OS == c.Platform.OS && entry.Platform.Architecture == c.Platform.Architecture {
			return entry, nil
		}
	}
	return descriptor{}, fmt.Errorf("%w: no %s/%s build; the image offers %s",
		ErrUnsupportedImage, c.Platform.OS, c.Platform.Architecture, strings.Join(seen, ", "))
}

func (s *session) manifest(ctx context.Context, reference, wantDigest string) ([]byte, string, error) {
	if wantDigest != "" && !digestRE.MatchString(wantDigest) {
		return nil, "", fmt.Errorf("%w: bad manifest digest", ErrUnsupportedImage)
	}
	target := s.ref.BaseURL() + "/v2/" + s.ref.Repository + "/manifests/" + reference
	accept := strings.Join([]string{mtOCIIndex, mtOCIManifest, mtDockerList, mtDockerManifest}, ", ")
	resp, err := s.get(ctx, target, accept)
	if err != nil {
		return nil, "", err
	}
	defer closeBody(resp)
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxManifestBytes+1))
	if err != nil {
		return nil, "", fmt.Errorf("%w: reading the manifest: %w", ErrRegistry, err)
	}
	if len(body) > maxManifestBytes {
		return nil, "", fmt.Errorf("%w: the manifest is over %d bytes", ErrUnsupportedImage, maxManifestBytes)
	}
	sum := sha256.Sum256(body)
	got := "sha256:" + hex.EncodeToString(sum[:])
	if wantDigest != "" && got != wantDigest {
		return nil, "", fmt.Errorf("%w: the manifest hashes to %s, not the requested %s", ErrRegistry, got, wantDigest)
	}
	return body, got, nil
}

func (s *session) blobBytes(ctx context.Context, d descriptor) ([]byte, error) {
	if !digestRE.MatchString(d.Digest) || d.Size <= 0 || d.Size > maxManifestBytes {
		return nil, fmt.Errorf("%w: the image config descriptor is not usable", ErrUnsupportedImage)
	}
	resp, err := s.get(ctx, s.blobURL(d.Digest), "")
	if err != nil {
		return nil, err
	}
	defer closeBody(resp)
	body, err := io.ReadAll(io.LimitReader(resp.Body, d.Size+1))
	if err != nil {
		return nil, fmt.Errorf("%w: reading the image config: %w", ErrRegistry, err)
	}
	sum := sha256.Sum256(body)
	if int64(len(body)) != d.Size || "sha256:"+hex.EncodeToString(sum[:]) != d.Digest {
		return nil, fmt.Errorf("%w: the image config does not match its digest", ErrRegistry)
	}
	return body, nil
}

func (s *session) blobFile(ctx context.Context, d descriptor, dir string, index int) (string, error) {
	if !digestRE.MatchString(d.Digest) {
		return "", fmt.Errorf("%w: layer %d has a bad digest", ErrUnsupportedImage, index)
	}
	resp, err := s.get(ctx, s.blobURL(d.Digest), "")
	if err != nil {
		return "", err
	}
	defer closeBody(resp)

	path := filepath.Join(dir, fmt.Sprintf("layer-%03d-%s", index, strings.TrimPrefix(d.Digest, "sha256:")[:16]))
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", fmt.Errorf("ocirootfs: creating layer file: %w", err)
	}
	hash := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(file, hash), io.LimitReader(resp.Body, d.Size+1))
	closeErr := file.Close()
	switch {
	case copyErr != nil:
		return "", fmt.Errorf("%w: downloading layer %d: %w", ErrRegistry, index, copyErr)
	case closeErr != nil:
		return "", fmt.Errorf("ocirootfs: writing layer %d: %w", index, closeErr)
	case written != d.Size:
		return "", fmt.Errorf("%w: layer %d is %d bytes, the manifest says %d", ErrRegistry, index, written, d.Size)
	case "sha256:"+hex.EncodeToString(hash.Sum(nil)) != d.Digest:
		return "", fmt.Errorf("%w: layer %d does not match its digest", ErrRegistry, index)
	}
	return path, nil
}

func (s *session) blobURL(digest string) string {
	return s.ref.BaseURL() + "/v2/" + s.ref.Repository + "/blobs/" + digest
}

// get issues one authenticated GET, answering a 401 challenge once.
func (s *session) get(ctx context.Context, target, accept string) (*http.Response, error) {
	resp, err := s.do(ctx, target, accept)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusUnauthorized && s.token == "" && !s.basic {
		challenge := resp.Header.Get("Www-Authenticate")
		from := resp.Request.URL.Host
		closeBody(resp)
		if err := s.authenticate(ctx, challenge, from); err != nil {
			return nil, err
		}
		if resp, err = s.do(ctx, target, accept); err != nil {
			return nil, err
		}
	}
	if resp.StatusCode != http.StatusOK {
		closeBody(resp)
		switch resp.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden:
			if s.withheld {
				return nil, fmt.Errorf("%w: the registry refused access (HTTP %d); its token service is on another host, so the credential was not sent there", ErrRegistry, resp.StatusCode)
			}
			return nil, fmt.Errorf("%w: the registry refused access (HTTP %d); check the image name and the registry credential", ErrRegistry, resp.StatusCode)
		case http.StatusNotFound:
			return nil, fmt.Errorf("%w: the registry has no such image or blob (HTTP 404)", ErrRegistry)
		default:
			return nil, fmt.Errorf("%w: HTTP %d", ErrRegistry, resp.StatusCode)
		}
	}
	return resp, nil
}

func (s *session) do(ctx context.Context, target, accept string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrRegistry, err)
	}
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	switch {
	case s.token != "":
		req.Header.Set("Authorization", "Bearer "+s.token)
	case s.basic && strings.EqualFold(req.URL.Host, s.ref.APIHost()):
		req.SetBasicAuth(s.c.Username, s.c.Password)
	}
	resp, err := s.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrRegistry, redactURLError(err))
	}
	return resp, nil
}

// authenticate answers a Bearer challenge by asking the named token service, with
// basic credentials when the operator supplied some. A Basic challenge is answered
// by sending them straight to the registry. The realm must be https unless the
// registry itself is loopback, so a challenge cannot steer the password onto an
// unencrypted or foreign cleartext channel.
func (s *session) authenticate(ctx context.Context, challenge, from string) error {
	if !strings.EqualFold(from, s.ref.APIHost()) {
		return fmt.Errorf("%w: a host other than the registry asked for authentication; nothing was sent to it", ErrRegistry)
	}
	scheme, params := parseChallenge(challenge)
	switch strings.ToLower(scheme) {
	case "basic":
		if s.c.Username == "" {
			return fmt.Errorf("%w: the registry needs credentials and none were given", ErrRegistry)
		}
		s.basic = true
		return nil
	case "bearer":
	default:
		return fmt.Errorf("%w: the registry offered an authentication scheme this does not support", ErrRegistry)
	}

	realm, err := url.Parse(params["realm"])
	if err != nil || realm.Host == "" {
		return fmt.Errorf("%w: the registry's token service address is not usable", ErrRegistry)
	}
	loopbackHTTP := realm.Scheme == "http" && isLoopbackHost(realm.Host) && isLoopbackHost(s.ref.Registry)
	if realm.Scheme != "https" && !loopbackHTTP {
		return fmt.Errorf("%w: the registry's token service is not served over https", ErrRegistry)
	}
	realm.User = nil
	query := realm.Query()
	if service := params["service"]; service != "" {
		query.Set("service", service)
	}
	scope := params["scope"]
	if scope == "" {
		scope = "repository:" + s.ref.Repository + ":pull"
	}
	query.Set("scope", scope)
	realm.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, realm.String(), nil)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrRegistry, err)
	}
	// The challenge is attacker-influenced, so the credential goes only to the
	// registry's own host or its one known token service. Anything else gets an
	// anonymous token request, which still serves a public image.
	switch {
	case s.c.Username == "":
	case realmAllowed(s.ref.APIHost(), realm.Host):
		req.SetBasicAuth(s.c.Username, s.c.Password)
	default:
		s.withheld = true
	}
	resp, err := s.http.Do(req)
	if err != nil {
		return fmt.Errorf("%w: contacting the token service: %s", ErrRegistry, redactURLError(err))
	}
	defer closeBody(resp)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: the token service refused the request (HTTP %d); check the registry credential", ErrRegistry, resp.StatusCode)
	}
	var reply struct {
		Token       string `json:"token"`
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxManifestBytes)).Decode(&reply); err != nil {
		return fmt.Errorf("%w: the token service reply was not JSON", ErrRegistry)
	}
	s.token = reply.Token
	if s.token == "" {
		s.token = reply.AccessToken
	}
	if s.token == "" {
		return fmt.Errorf("%w: the token service returned no token", ErrRegistry)
	}
	return nil
}

// parseChallenge splits `Bearer realm="..",service="..",scope=".."`.
func parseChallenge(header string) (string, map[string]string) {
	params := map[string]string{}
	header = strings.TrimSpace(header)
	scheme, rest, _ := strings.Cut(header, " ")
	for _, part := range splitParams(rest) {
		key, value, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		params[strings.ToLower(strings.TrimSpace(key))] = strings.Trim(strings.TrimSpace(value), `"`)
	}
	return scheme, params
}

// splitParams splits on commas that are not inside a quoted value, because a scope
// may itself hold commas.
func splitParams(s string) []string {
	var out []string
	var current strings.Builder
	quoted := false
	for _, r := range s {
		switch {
		case r == '"':
			quoted = !quoted
			current.WriteRune(r)
		case r == ',' && !quoted:
			out = append(out, current.String())
			current.Reset()
		default:
			current.WriteRune(r)
		}
	}
	if current.Len() > 0 {
		out = append(out, current.String())
	}
	return out
}

// redactURLError keeps the transport's reason but drops the URL, which for a token
// request can carry the scope and for some registries more than that.
func redactURLError(err error) string {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return urlErr.Err.Error()
	}
	return err.Error()
}

// closeBody closes a response body, logging a failure that cannot change the outcome.
func closeBody(resp *http.Response) {
	if err := resp.Body.Close(); err != nil {
		slog.Debug("ocirootfs: closing a response body", "error", err)
	}
}
