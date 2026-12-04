// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package ocirootfs turns a registry image into what a system container needs: a
// parsed reference, the image's layers and config pulled over the registry API, and a
// plan that maps its entrypoint onto an init the container can boot.
//
// It never touches a rootfs itself. Writing layers into a tree is the lxc package's
// job, because that is where the path-traversal and symlink guards live.
package ocirootfs

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// ErrBadRef means an image reference was not a well-formed registry reference.
var ErrBadRef = errors.New("ocirootfs: not a valid image reference")

// DefaultRegistry is where a reference with no registry host is pulled from.
const DefaultRegistry = "docker.io"

const (
	maxRefLen  = 512
	maxTagLen  = 128
	defaultTag = "latest"
)

var (
	repoComponentRE = regexp.MustCompile(`^[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*$`)
	tagRE           = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]*$`)
	digestRE        = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	hostRE          = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9.-]*[A-Za-z0-9])?(?::[0-9]{1,5})?$`)
)

// Ref is a parsed image reference. Exactly one of Tag and Digest addresses the
// manifest; a digest wins when both were written.
type Ref struct {
	Registry   string
	Repository string
	Tag        string
	Digest     string
}

// ParseRef parses name[:tag][@sha256:digest], with an optional registry host in
// front. A bare name pulls from Docker Hub, where a one-component repository lives
// under library/. Anything a registry would not accept is refused here, so a
// reference can never smuggle a path, a scheme or credentials into a request URL.
func ParseRef(raw string) (Ref, error) {
	if raw == "" || len(raw) > maxRefLen {
		return Ref{}, fmt.Errorf("%w: empty or too long", ErrBadRef)
	}
	for _, r := range raw {
		if r <= ' ' || r == 0x7f {
			return Ref{}, fmt.Errorf("%w: whitespace or control character", ErrBadRef)
		}
	}
	if strings.Contains(raw, "://") {
		return Ref{}, fmt.Errorf("%w: a reference has no scheme", ErrBadRef)
	}

	rest := raw
	var ref Ref
	if at := strings.LastIndex(rest, "@"); at >= 0 {
		ref.Digest = rest[at+1:]
		rest = rest[:at]
		if !digestRE.MatchString(ref.Digest) {
			return Ref{}, fmt.Errorf("%w: the digest must be sha256:<64 hex digits>", ErrBadRef)
		}
	}
	if strings.Contains(rest, "@") {
		return Ref{}, fmt.Errorf("%w: unexpected @", ErrBadRef)
	}

	if slash := strings.LastIndex(rest, "/"); strings.LastIndex(rest, ":") > slash {
		colon := strings.LastIndex(rest, ":")
		ref.Tag = rest[colon+1:]
		rest = rest[:colon]
		if len(ref.Tag) > maxTagLen || !tagRE.MatchString(ref.Tag) {
			return Ref{}, fmt.Errorf("%w: invalid tag", ErrBadRef)
		}
	}
	if rest == "" {
		return Ref{}, fmt.Errorf("%w: no repository", ErrBadRef)
	}

	parts := strings.Split(rest, "/")
	if len(parts) > 1 && isRegistryHost(parts[0]) {
		ref.Registry = parts[0]
		parts = parts[1:]
	} else {
		ref.Registry = DefaultRegistry
	}
	if !hostRE.MatchString(ref.Registry) {
		return Ref{}, fmt.Errorf("%w: invalid registry host", ErrBadRef)
	}
	if ref.Registry == DefaultRegistry || ref.Registry == "index.docker.io" {
		ref.Registry = DefaultRegistry
		if len(parts) == 1 {
			parts = []string{"library", parts[0]}
		}
	}
	for _, part := range parts {
		if !repoComponentRE.MatchString(part) {
			return Ref{}, fmt.Errorf("%w: invalid repository component %q", ErrBadRef, part)
		}
	}
	ref.Repository = strings.Join(parts, "/")

	if ref.Tag == "" && ref.Digest == "" {
		ref.Tag = defaultTag
	}
	return ref, nil
}

// isRegistryHost applies Docker's rule: the first component is a registry when it
// holds a dot or a port, or is localhost.
func isRegistryHost(component string) bool {
	return strings.ContainsAny(component, ".:") || component == "localhost"
}

// Reference is what goes after /manifests/ in a request.
func (r Ref) Reference() string {
	if r.Digest != "" {
		return r.Digest
	}
	return r.Tag
}

// String renders the reference in its canonical, registry-qualified form.
func (r Ref) String() string {
	out := r.Registry + "/" + r.Repository
	if r.Tag != "" && r.Digest == "" {
		out += ":" + r.Tag
	}
	if r.Digest != "" {
		out += "@" + r.Digest
	}
	return out
}

// BaseURL is the registry API root. Docker Hub is served from a different host
// than its name, and only a loopback registry may be reached over plain HTTP, so a
// credential is never offered to an unencrypted remote.
func (r Ref) BaseURL() string {
	host := r.APIHost()
	if isLoopbackHost(host) {
		return "http://" + host
	}
	return "https://" + host
}

// APIHost is the host[:port] that serves the registry API, which is where
// credentials may be sent: Docker Hub's name is docker.io but it answers on
// registry-1.docker.io.
func (r Ref) APIHost() string {
	if r.Registry == DefaultRegistry {
		return "registry-1.docker.io"
	}
	return r.Registry
}

func isLoopbackHost(hostport string) bool {
	host := hostport
	if colon := strings.LastIndex(host, ":"); colon >= 0 {
		host = host[:colon]
	}
	return host == "localhost" || host == "127.0.0.1"
}
