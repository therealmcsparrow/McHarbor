// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package statuspages

import (
	"context"
	"errors"
	"net"
	"net/http"
	"path"
	"regexp"
	"strings"
	"time"
)

// Hostname failures, mapped to i18n codes by the handler.
var (
	ErrInvalidHostname     = errors.New("invalid hostname")
	ErrHostnameUnavailable = errors.New("no hostname provider is installed")
)

// ProviderError carries a hostname provider's own refusal, which the operator reads verbatim.
type ProviderError struct{ Message string }

// Error returns the provider's message.
func (e *ProviderError) Error() string { return e.Message }

// Provisioning states a provider reports for a hostname.
const (
	HostnamePending = "pending"
	HostnameActive  = "active"
	HostnameFailed  = "failed"
)

// hostnamePattern is a lower-case dotted DNS name whose last label is alphabetic, so an IP,
// a port, a wildcard or a single label never becomes a hostname the page answers to.
var hostnamePattern = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)

// hostBindingTTL is how long the host-to-page table is reused between requests.
const hostBindingTTL = 15 * time.Second

// ValidHostname reports whether h can be a custom hostname.
func ValidHostname(h string) bool { return len(h) <= 253 && hostnamePattern.MatchString(h) }

// HostnameState is a provider's answer for one hostname, with the plugin and environment that hold it.
type HostnameState struct {
	Plugin        string
	EnvironmentID string
	Status        string
	Detail        string
}

// HostnameProvider is the consumer-side view of whatever plugin declares a hostname-provider
// capability; this module never learns which plugin that is.
type HostnameProvider interface {
	// Available reports whether any loaded plugin can publish a hostname.
	Available() bool
	// Request asks for hostname to proxy to McHarbor and returns who holds it.
	Request(ctx context.Context, hostname string) (HostnameState, error)
	// Status re-reads the provisioning state of a held hostname.
	Status(ctx context.Context, held HostnameState, hostname string) (HostnameState, error)
	// Release gives a held hostname back.
	Release(ctx context.Context, held HostnameState, hostname string) error
}

// SetHostnameProvider wires the provider; warn receives failures the operator cannot act on.
func (s *Service) SetHostnameProvider(p HostnameProvider, warn func(msg string, args ...any)) {
	s.hostnames, s.warn = p, warn
}

// HostnameSupported reports whether a provider is installed, for the UI to enable the field.
func (s *Service) HostnameSupported() bool { return s.hostnames != nil && s.hostnames.Available() }

func normalizeHostname(h string) string {
	return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(h), "."))
}

// SetHostname binds hostname to a page through the provider. The old hostname is released
// first, so a page never holds two.
func (s *Service) SetHostname(ctx context.Context, id, hostname string) (*Page, error) {
	hostname = normalizeHostname(hostname)
	if !ValidHostname(hostname) {
		return nil, ErrInvalidHostname
	}
	if !s.HostnameSupported() {
		return nil, ErrHostnameUnavailable
	}
	p, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	taken, err := s.store.HostnameTaken(ctx, hostname, id)
	if err != nil {
		return nil, err
	}
	if taken {
		return nil, ErrHostnameTaken
	}
	if p.CustomHostname != "" && p.CustomHostname != hostname {
		if err := s.hostnames.Release(ctx, held(p), p.CustomHostname); err != nil {
			return nil, err
		}
	}
	st, err := s.hostnames.Request(ctx, hostname)
	if err != nil {
		return nil, err
	}
	out, err := s.store.SetHostname(ctx, id, hostname, st.Plugin, st.EnvironmentID, st.Status, st.Detail)
	if err != nil {
		return nil, err
	}
	s.forget()
	return out, nil
}

// ClearHostname releases the page's hostname and forgets it. With no provider left to call
// the binding is dropped locally, so an uninstalled plugin never strands the field.
func (s *Service) ClearHostname(ctx context.Context, id string) (*Page, error) {
	p, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if p.CustomHostname != "" && s.HostnameSupported() {
		if err := s.hostnames.Release(ctx, held(p), p.CustomHostname); err != nil {
			return nil, err
		}
	}
	out, err := s.store.SetHostname(ctx, id, "", "", "", "", "")
	if err != nil {
		return nil, err
	}
	s.forget()
	return out, nil
}

// RefreshHostname re-reads the provisioning state and stores it. A provider that cannot
// answer leaves the stored state in place.
func (s *Service) RefreshHostname(ctx context.Context, id string) (*Page, error) {
	p, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if p.CustomHostname == "" || !s.HostnameSupported() {
		return p, nil
	}
	st, err := s.hostnames.Status(ctx, held(p), p.CustomHostname)
	if err != nil {
		if s.warn != nil {
			s.warn("status pages: reading hostname status", "hostname", p.CustomHostname, "error", err)
		}
		return p, nil
	}
	return s.store.SetHostname(ctx, id, p.CustomHostname, p.HostnamePlugin, p.HostnameEnvironment, st.Status, st.Detail)
}

func held(p *Page) HostnameState {
	return HostnameState{Plugin: p.HostnamePlugin, EnvironmentID: p.HostnameEnvironment, Status: p.HostnameStatus, Detail: p.HostnameDetail}
}

// releaseOnDelete gives a deleted page's hostname back; a failure is logged and never blocks the delete.
func (s *Service) releaseOnDelete(ctx context.Context, p *Page) {
	if p.CustomHostname == "" || !s.HostnameSupported() {
		return
	}
	if err := s.hostnames.Release(ctx, held(p), p.CustomHostname); err != nil && s.warn != nil {
		s.warn("status pages: releasing hostname of a deleted page", "hostname", p.CustomHostname, "error", err)
	}
}

// bindingFor finds the page bound to host, reading the table at most once per hostBindingTTL.
func (s *Service) bindingFor(ctx context.Context, host string) (HostBinding, bool) {
	now := s.now()
	s.mu.Lock()
	if s.hostTable == nil || now.Sub(s.hostAt) >= hostBindingTTL {
		s.mu.Unlock()
		list, err := s.store.HostBindings(ctx)
		if err != nil {
			return HostBinding{}, false
		}
		table := make(map[string]HostBinding, len(list))
		for _, b := range list {
			table[b.Hostname] = b
		}
		s.mu.Lock()
		s.hostTable, s.hostAt = table, now
	}
	b, ok := s.hostTable[host]
	s.mu.Unlock()
	return b, ok
}

// requestHost is the Host header without its port, lower-cased; X-Forwarded-Host is never
// read, because only the proxy in front of this host may decide which page is asked for.
func requestHost(r *http.Request) string {
	h := r.Host
	if hh, _, err := net.SplitHostPort(h); err == nil {
		h = hh
	}
	return normalizeHostname(h)
}

// HostGate answers a request whose Host is a page's custom hostname with that page and
// nothing else. An unpublished page's hostname gets the public 404; any other host passes
// through untouched.
func (s *Service) HostGate(notFound http.HandlerFunc) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			b, ok := s.bindingFor(r.Context(), requestHost(r))
			if !ok {
				next.ServeHTTP(w, r)
				return
			}
			if !b.Published || !hostPathAllowed(r, b.Slug) {
				w.Header().Set("Cache-Control", "no-store")
				notFound(w, r)
				return
			}
			if path.Clean("/"+r.URL.Path) == "/" {
				w.Header().Set("Cache-Control", "no-store")
				http.Redirect(w, r, "/status/"+b.Slug, http.StatusFound)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// hostPathAllowed is the whole surface a custom hostname exposes: the page, its one data
// route, and static files. Every other path, including the rest of the API and the app's
// own routes, answers as an unknown page would.
func hostPathAllowed(r *http.Request, slug string) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	p := path.Clean("/" + r.URL.Path)
	switch p {
	case "/", "/status/" + slug, "/api/public/status/" + slug:
		return true
	}
	if p == "/api" || strings.HasPrefix(p, "/api/") || strings.HasPrefix(p, "/status/") {
		return false
	}
	return path.Ext(p) != ""
}
