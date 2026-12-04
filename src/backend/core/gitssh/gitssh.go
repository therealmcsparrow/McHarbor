// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package gitssh builds SSH access to Git repositories whose host keys the operator pinned.
// It is the only place an SSH host key is accepted, so trust-on-first-use cannot creep in.
package gitssh

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // known_hosts hashing is HMAC-SHA1 by definition; it is a lookup, not a signature
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"

	"github.com/therealmcsparrow/mcharbor/core/egress"
)

// Sentinel errors a caller maps to an i18n code. None of them carries key material.
var (
	// ErrInvalidURL refuses an SSH URL that is malformed or could inject an option.
	ErrInvalidURL = errors.New("gitssh: the SSH repository URL is not valid")
	// ErrHostKeyNotPinned refuses an SSH repository with no pinned host key.
	ErrHostKeyNotPinned = errors.New("gitssh: no host key is pinned for this repository")
	// ErrInvalidHostKeys refuses pinned host keys that are not valid known_hosts lines or fingerprints.
	ErrInvalidHostKeys = errors.New("gitssh: the pinned host keys are not valid")
	// ErrHostKeyMismatch is returned when the server offers a key no pin matches.
	ErrHostKeyMismatch = errors.New("gitssh: the server's host key matches no pinned key")
	// ErrNoKey refuses an SSH repository with no private key stored.
	ErrNoKey = errors.New("gitssh: no SSH private key is stored for this repository")
	// ErrInvalidKey refuses a private key that does not parse.
	ErrInvalidKey = errors.New("gitssh: the SSH private key is not a valid unencrypted private key")
	// ErrKeyPassphrase refuses a passphrase-protected key stored without its passphrase, or with
	// one that does not open it.
	ErrKeyPassphrase = errors.New("gitssh: the SSH key is passphrase-protected and no matching passphrase is stored")
	// ErrNoHostKeyOffered is returned when the fetch saw no host key at all.
	ErrNoHostKeyOffered = errors.New("gitssh: the server offered no host key")
)

// Limits on what the operator may store; a pin list is a handful of lines, never a whole file.
const (
	maxHostKeyLines = 32
	maxHostKeyBytes = 16 << 10
	maxURLLength    = 2048
	connectTimeout  = 30 * time.Second
)

var (
	hostnamePattern    = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?)*$`)
	userPattern        = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{0,63}$`)
	pathPattern        = regexp.MustCompile(`^[A-Za-z0-9._~/@+-]+$`)
	fingerprintPattern = regexp.MustCompile(`^SHA256:[A-Za-z0-9+/]{43}$`)
)

// Endpoint is a validated SSH Git location.
type Endpoint struct {
	User string
	Host string
	Port int
	Path string
}

// KnownHostsName is the host as a known_hosts line names it: "host" on port 22, "[host]:port" otherwise.
func (e Endpoint) KnownHostsName() string {
	return knownhosts.Normalize(net.JoinHostPort(e.Host, strconv.Itoa(e.Port)))
}

// IsSSHURL reports whether raw is an ssh:// URL or the scp-like user@host:path form, which is
// how every caller decides whether the SSH rules apply.
func IsSSHURL(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	if strings.HasPrefix(lower, "ssh://") || strings.HasPrefix(lower, "git+ssh://") || strings.HasPrefix(lower, "ssh+git://") {
		return true
	}
	if strings.Contains(raw, "://") {
		return false
	}
	i := strings.IndexByte(raw, ':')
	return i > 0 && !strings.ContainsAny(raw[:i], `/\`) && (strings.Contains(raw[:i], "@") || strings.Contains(raw[:i], ".") || strings.HasPrefix(raw, "["))
}

// ValidateRemoteURL refuses a repository URL that could inject an option into a Git transport,
// and applies the strict SSH grammar to anything SSH-shaped. http(s) URLs keep their old rules.
func ValidateRemoteURL(raw string) error {
	if raw == "" || len(raw) > maxURLLength || strings.HasPrefix(raw, "-") || hasControl(raw) {
		return ErrInvalidURL
	}
	lower := strings.ToLower(raw)
	if strings.Contains(lower, "ext::") || strings.Contains(lower, "--upload-pack") || strings.Contains(lower, "--receive-pack") {
		return ErrInvalidURL
	}
	if IsSSHURL(raw) {
		_, err := ParseURL(raw)
		return err
	}
	return nil
}

// ParseURL validates an SSH Git URL strictly: a plain host name or IP, a plain user, and a path
// of ordinary characters with no segment starting with "-", so nothing reads as an option.
func ParseURL(raw string) (Endpoint, error) {
	if raw == "" || len(raw) > maxURLLength || hasControl(raw) || strings.ContainsAny(raw, " \\") {
		return Endpoint{}, ErrInvalidURL
	}
	lower := strings.ToLower(raw)
	if strings.Contains(lower, "ext::") || strings.Contains(lower, "--upload-pack") || strings.Contains(lower, "--receive-pack") {
		return Endpoint{}, ErrInvalidURL
	}
	var ep Endpoint
	switch {
	case strings.HasPrefix(lower, "ssh://"):
		u, err := url.Parse(raw)
		if err != nil || u.Opaque != "" || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery {
			return Endpoint{}, ErrInvalidURL
		}
		if u.User != nil {
			if _, hasPassword := u.User.Password(); hasPassword {
				return Endpoint{}, ErrInvalidURL
			}
			ep.User = u.User.Username()
		}
		ep.Host = u.Hostname()
		if p := u.Port(); p != "" {
			n, err := strconv.Atoi(p)
			if err != nil || n < 1 || n > 65535 {
				return Endpoint{}, ErrInvalidURL
			}
			ep.Port = n
		}
		ep.Path = strings.TrimPrefix(u.Path, "/")
	case strings.Contains(raw, "://"):
		return Endpoint{}, ErrInvalidURL
	default:
		rest := raw
		if at := strings.IndexByte(rest, '@'); at >= 0 && at < strings.IndexByte(rest, ':') {
			ep.User, rest = rest[:at], rest[at+1:]
		}
		if strings.HasPrefix(rest, "[") {
			end := strings.Index(rest, "]:")
			if end < 0 {
				return Endpoint{}, ErrInvalidURL
			}
			ep.Host, ep.Path = rest[1:end], rest[end+2:]
		} else {
			colon := strings.IndexByte(rest, ':')
			if colon <= 0 {
				return Endpoint{}, ErrInvalidURL
			}
			ep.Host, ep.Path = rest[:colon], rest[colon+1:]
		}
	}
	if ep.User == "" {
		ep.User = "git"
	}
	if ep.Port == 0 {
		ep.Port = 22
	}
	if !validHost(ep.Host) || !userPattern.MatchString(ep.User) || !validPath(ep.Path) {
		return Endpoint{}, ErrInvalidURL
	}
	return ep, nil
}

func validHost(host string) bool {
	if host == "" || strings.HasPrefix(host, "-") {
		return false
	}
	if _, err := netip.ParseAddr(host); err == nil {
		return !strings.Contains(host, "%")
	}
	return len(host) <= 253 && hostnamePattern.MatchString(host)
}

func validPath(p string) bool {
	if p == "" || !pathPattern.MatchString(p) || strings.HasPrefix(p, "-") {
		return false
	}
	for _, seg := range strings.Split(p, "/") {
		if strings.HasPrefix(seg, "-") || seg == ".." {
			return false
		}
	}
	return true
}

func hasControl(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

// pin is one accepted host key: a known_hosts line bound to its hosts, or a bare fingerprint.
type pin struct {
	plain       []string
	hashed      [][2][]byte
	key         ssh.PublicKey
	fingerprint string
}

// HostKeys is a repository's pinned host-key set, parsed and validated.
type HostKeys struct {
	pins []pin
}

// Empty reports whether nothing is pinned.
func (h HostKeys) Empty() bool { return len(h.pins) == 0 }

// ParseHostKeys validates the operator's pins: one known_hosts line ("host keytype base64") or
// one "SHA256:..." fingerprint per line. Markers, wildcards and negations are refused, because
// a per-repository pin has no use for them and each widens what is trusted.
func ParseHostKeys(text string) (HostKeys, error) {
	if len(text) > maxHostKeyBytes {
		return HostKeys{}, fmt.Errorf("%w: more than %d bytes", ErrInvalidHostKeys, maxHostKeyBytes)
	}
	var out HostKeys
	for n, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if len(out.pins) >= maxHostKeyLines {
			return HostKeys{}, fmt.Errorf("%w: more than %d lines", ErrInvalidHostKeys, maxHostKeyLines)
		}
		if strings.HasPrefix(line, "SHA256:") {
			if !fingerprintPattern.MatchString(line) {
				return HostKeys{}, fmt.Errorf("%w: line %d is not a SHA256 fingerprint", ErrInvalidHostKeys, n+1)
			}
			out.pins = append(out.pins, pin{fingerprint: line})
			continue
		}
		p, err := parseKnownHostsLine(line)
		if err != nil {
			return HostKeys{}, fmt.Errorf("%w: line %d %s", ErrInvalidHostKeys, n+1, err.Error())
		}
		out.pins = append(out.pins, p)
	}
	return out, nil
}

func parseKnownHostsLine(line string) (pin, error) {
	marker, hosts, key, _, rest, err := ssh.ParseKnownHosts([]byte(line))
	if err != nil {
		return pin{}, errors.New("is not a known_hosts line")
	}
	if len(bytes.TrimSpace(rest)) != 0 {
		return pin{}, errors.New("holds more than one entry")
	}
	if marker != "" {
		return pin{}, errors.New("carries a marker, which is not accepted")
	}
	p := pin{key: key}
	for _, h := range hosts {
		switch {
		case strings.HasPrefix(h, "|1|"):
			parts := strings.Split(h, "|")
			if len(parts) != 4 {
				return pin{}, errors.New("has a malformed hashed host")
			}
			salt, err1 := base64.StdEncoding.DecodeString(parts[2])
			sum, err2 := base64.StdEncoding.DecodeString(parts[3])
			if err1 != nil || err2 != nil || len(sum) != sha1.Size {
				return pin{}, errors.New("has a malformed hashed host")
			}
			p.hashed = append(p.hashed, [2][]byte{salt, sum})
		case strings.ContainsAny(h, "*?!"):
			return pin{}, errors.New("uses a host pattern, which is not accepted")
		default:
			name := h
			if strings.HasPrefix(name, "[") {
				hostPart, portPart, splitErr := net.SplitHostPort(name)
				if splitErr != nil || !validHost(hostPart) {
					return pin{}, errors.New("has a malformed host")
				}
				name = knownhosts.Normalize(net.JoinHostPort(hostPart, portPart))
			} else if !validHost(name) {
				return pin{}, errors.New("has a malformed host")
			}
			p.plain = append(p.plain, strings.ToLower(name))
		}
	}
	if len(p.plain) == 0 && len(p.hashed) == 0 {
		return pin{}, errors.New("names no host")
	}
	return p, nil
}

// accepts reports whether key, offered by the server for name, matches a pin.
func (h HostKeys) accepts(name string, key ssh.PublicKey) bool {
	fp := ssh.FingerprintSHA256(key)
	name = strings.ToLower(name)
	for _, p := range h.pins {
		if p.fingerprint != "" {
			if hmac.Equal([]byte(p.fingerprint), []byte(fp)) {
				return true
			}
			continue
		}
		if !bytes.Equal(p.key.Marshal(), key.Marshal()) {
			continue
		}
		for _, plain := range p.plain {
			if plain == name {
				return true
			}
		}
		for _, hashed := range p.hashed {
			mac := hmac.New(sha1.New, hashed[0])
			mac.Write([]byte(name))
			if hmac.Equal(mac.Sum(nil), hashed[1]) {
				return true
			}
		}
	}
	return false
}

// algorithms lists the host-key algorithms the pins for name allow, so the handshake asks for a
// key type that is actually pinned. A bare fingerprint names no type, so then the default stands.
func (h HostKeys) algorithms() []string {
	var out []string
	seen := map[string]bool{}
	for _, p := range h.pins {
		if p.fingerprint != "" {
			return nil
		}
		for _, alg := range algorithmsFor(p.key.Type()) {
			if !seen[alg] {
				seen[alg] = true
				out = append(out, alg)
			}
		}
	}
	return out
}

func algorithmsFor(keyType string) []string {
	if keyType == ssh.KeyAlgoRSA {
		return []string{ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256}
	}
	return []string{keyType}
}

// HostKeyCallback accepts only a key a pin matches for ep. It ignores the hostname go-git passes,
// because the guarded transport dials an IP literal; the pin is checked against ep's own name.
func (h HostKeys) HostKeyCallback(ep Endpoint) ssh.HostKeyCallback {
	name := ep.KnownHostsName()
	return func(_ string, _ net.Addr, key ssh.PublicKey) error {
		if h.Empty() {
			return ErrHostKeyNotPinned
		}
		if h.accepts(name, key) {
			return nil
		}
		return fmt.Errorf("%w (the server offered %s %s)", ErrHostKeyMismatch, key.Type(), ssh.FingerprintSHA256(key))
	}
}

// ParsePrivateKey parses an unencrypted private key, refusing a passphrase-protected one with
// its own error so the operator learns why rather than reading a parse failure.
func ParsePrivateKey(pemText string) (ssh.Signer, error) {
	return ParsePrivateKeyWithPassphrase(pemText, "")
}

// ParsePrivateKeyWithPassphrase parses a private key, opening it with passphrase when one is
// given; a missing or wrong passphrase is ErrKeyPassphrase, never a generic parse failure.
func ParsePrivateKeyWithPassphrase(pemText, passphrase string) (ssh.Signer, error) {
	if strings.TrimSpace(pemText) == "" {
		return nil, ErrNoKey
	}
	if passphrase == "" {
		signer, err := ssh.ParsePrivateKey([]byte(pemText))
		if err != nil {
			var missing *ssh.PassphraseMissingError
			if errors.As(err, &missing) {
				return nil, ErrKeyPassphrase
			}
			return nil, ErrInvalidKey
		}
		return signer, nil
	}
	signer, err := ssh.ParsePrivateKeyWithPassphrase([]byte(pemText), []byte(passphrase))
	if err != nil {
		if errors.Is(err, x509.IncorrectPasswordError) {
			return nil, ErrKeyPassphrase
		}
		if strings.Contains(err.Error(), "not password protected") {
			// A passphrase stored beside an unencrypted key is harmless; the key opens without it.
			return ParsePrivateKeyWithPassphrase(pemText, "")
		}
		return nil, ErrInvalidKey
	}
	return signer, nil
}

// Auth is the go-git SSH auth for one repository. It never keeps the PEM text, so nothing in
// it can surface in a log line or an error string.
type Auth struct {
	User       string
	signer     ssh.Signer
	callback   ssh.HostKeyCallback
	algorithms []string
}

// NewAuth builds pinned SSH auth for repoURL, refusing an unpinned host, a bad pin, or a key
// that cannot be used without a passphrase.
func NewAuth(repoURL, privateKey, hostKeys string) (*Auth, error) {
	return NewAuthWithPassphrase(repoURL, privateKey, "", hostKeys)
}

// NewAuthWithPassphrase is NewAuth for a key stored with its passphrase; an empty passphrase
// behaves exactly as NewAuth.
func NewAuthWithPassphrase(repoURL, privateKey, passphrase, hostKeys string) (*Auth, error) {
	ep, err := ParseURL(repoURL)
	if err != nil {
		return nil, err
	}
	pins, err := ParseHostKeys(hostKeys)
	if err != nil {
		return nil, err
	}
	if pins.Empty() {
		return nil, ErrHostKeyNotPinned
	}
	signer, err := ParsePrivateKeyWithPassphrase(privateKey, passphrase)
	if err != nil {
		return nil, err
	}
	return &Auth{
		User:       ep.User,
		signer:     signer,
		callback:   pins.HostKeyCallback(ep),
		algorithms: pins.algorithms(),
	}, nil
}

// Name identifies the auth method to go-git.
func (a *Auth) Name() string { return "ssh-pinned-public-key" }

// String names the user and method only; go-git prints it in some errors.
func (a *Auth) String() string { return "user: " + a.User + ", name: " + a.Name() }

// PinnedHostKeys marks this auth for the guarded transport in core/egress.
func (a *Auth) PinnedHostKeys() bool { return true }

// ClientConfig is what go-git's ssh transport dials with; the callback is the pinned one only.
func (a *Auth) ClientConfig() (*ssh.ClientConfig, error) {
	return &ssh.ClientConfig{
		User:              a.User,
		Auth:              []ssh.AuthMethod{ssh.PublicKeys(a.signer)},
		HostKeyCallback:   a.callback,
		HostKeyAlgorithms: a.algorithms,
		Timeout:           connectTimeout,
	}, nil
}

// OfferedKey is one host key a server presented, for the operator to compare and confirm.
type OfferedKey struct {
	Algorithm      string `json:"algorithm"`
	Fingerprint    string `json:"fingerprint"`
	KnownHostsLine string `json:"knownHostsLine"`
}

// fetchAlgorithms is the order host keys are asked for; one handshake yields one key.
var fetchAlgorithms = []string{
	ssh.KeyAlgoED25519, ssh.KeyAlgoECDSA256, ssh.KeyAlgoECDSA384, ssh.KeyAlgoECDSA521, ssh.KeyAlgoRSASHA512,
}

var errStopAfterKey = errors.New("gitssh: host key recorded")

// dialer is swapped by tests that must reach a loopback server without changing the policy.
var dialer = egress.DialGitSSH

// FetchHostKeys connects to repoURL's host through the egress guard and returns every host key
// it offers, without authenticating and without storing anything: the operator confirms first.
func FetchHostKeys(ctx context.Context, repoURL string) ([]OfferedKey, error) {
	ep, err := ParseURL(repoURL)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	name := ep.KnownHostsName()
	var out []OfferedKey
	seen := map[string]bool{}
	var firstErr error
	for _, alg := range fetchAlgorithms {
		key, err := offeredKey(ctx, ep, alg)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			if errors.Is(err, egress.ErrDestinationRefused) || ctx.Err() != nil {
				break
			}
			continue
		}
		fp := ssh.FingerprintSHA256(key)
		if seen[fp] {
			continue
		}
		seen[fp] = true
		out = append(out, OfferedKey{
			Algorithm:      key.Type(),
			Fingerprint:    fp,
			KnownHostsLine: knownhosts.Line([]string{name}, key),
		})
	}
	if len(out) == 0 {
		if firstErr != nil {
			return nil, firstErr
		}
		return nil, ErrNoHostKeyOffered
	}
	return out, nil
}

func offeredKey(ctx context.Context, ep Endpoint, alg string) (ssh.PublicKey, error) {
	conn, err := dialer(ctx, ep.Host, ep.Port)
	if err != nil {
		return nil, err
	}
	defer func() {
		if cerr := conn.Close(); cerr != nil && !errors.Is(cerr, net.ErrClosed) {
			slog.Debug("gitssh: closing the host-key probe connection failed", "error", cerr)
		}
	}()
	if deadline, ok := ctx.Deadline(); ok {
		if err := conn.SetDeadline(deadline); err != nil {
			return nil, fmt.Errorf("gitssh: setting the deadline: %w", err)
		}
	}
	var got ssh.PublicKey
	cfg := &ssh.ClientConfig{
		User:              ep.User,
		HostKeyAlgorithms: []string{alg},
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			got = key
			return errStopAfterKey
		},
		Timeout: connectTimeout,
	}
	_, _, _, err = ssh.NewClientConn(conn, net.JoinHostPort(ep.Host, strconv.Itoa(ep.Port)), cfg)
	if got != nil {
		return got, nil
	}
	if err == nil {
		err = ErrNoHostKeyOffered
	}
	return nil, fmt.Errorf("gitssh: handshake for %s: %w", alg, err)
}
