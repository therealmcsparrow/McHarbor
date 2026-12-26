// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package statuspages

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	readc "github.com/therealmcsparrow/mcharbor/core/contracts/availabilityread"
	spc "github.com/therealmcsparrow/mcharbor/core/contracts/statuspage"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
)

// Validation failures, mapped to i18n codes by the handler.
var (
	ErrInvalidSlug        = errors.New("invalid slug")
	ErrInvalidTitle       = errors.New("invalid title")
	ErrInvalidDescription = errors.New("invalid description")
	ErrTooManyItems       = errors.New("too many items")
	ErrInvalidItem        = errors.New("invalid item")
	ErrUnknownEnvironment = errors.New("unknown environment")
	// ErrEnvironmentForbidden means an item sits in an environment the caller may not view.
	ErrEnvironmentForbidden = errors.New("environment not viewable by the caller")
)

// slugPattern is the only address shape a page may have; the public route refuses
// anything else before it touches the database.
var slugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

// publicCacheTTL is how long a rendered public page is reused, so a crowd hitting
// one page costs the database one read per interval rather than one per request.
const publicCacheTTL = 30 * time.Second

// publicCacheMax bounds the cache; the key space is the set of published slugs.
const publicCacheMax = 256

// publicLoadTimeout bounds the shared render, which outlives any one waiting request.
const publicLoadTimeout = 15 * time.Second

type cachedPage struct {
	page PublicPage
	at   time.Time
}

// flight is one in-progress public render that concurrent cache misses wait on.
type flight struct {
	done chan struct{}
	page PublicPage
	err  error
}

// Service holds the status page rules.
type Service struct {
	store     *Store
	health    HealthSource
	incidents IncidentSource
	access    EnvAccess
	// sources and reader are set together by UsePluginSources; without them no plugin kind is offered.
	sources   SourceDirectory
	reader    readc.Reader
	now       func() time.Time
	hostnames HostnameProvider
	warn      func(msg string, args ...any)
	hostTable map[string]HostBinding
	dns       ipResolver
	hostAt    time.Time
	// bus carries the invalidation to the other cluster nodes; nil on a host without one.
	bus *hooks.Bus

	mu      sync.Mutex
	cache   map[string]cachedPage
	flights map[string]*flight
	// generation moves on every forget so a render that began before an unpublish
	// or edit cannot write its stale result into the cache afterwards.
	generation uint64
}

// NewService returns a Service. health and incidents may be nil, in which case
// every component reports unknown and no incidents are listed. A nil access
// denies every environment, so management reads show no items and writes of
// items are refused.
func NewService(store *Store, health HealthSource, incidents IncidentSource, access EnvAccess) *Service {
	return &Service{store: store, health: health, incidents: incidents, access: access, now: time.Now,
		cache: map[string]cachedPage{}, flights: map[string]*flight{}}
}

// UsePluginSources lets pages hold items of the kinds loaded plugins declare, reading their
// history through reader. Without it a plugin kind is neither offered nor accepted on a new item.
func (s *Service) UsePluginSources(dir SourceDirectory, reader readc.Reader) {
	s.sources, s.reader = dir, reader
}

// offered reports whether kind is one this page may take on a new item: a host kind, or a
// plugin kind some loaded plugin declares while the history reader is present.
func (s *Service) offered(kind string) bool {
	if kind == KindStack || kind == KindContainer {
		return true
	}
	if s.sources == nil || s.reader == nil {
		return false
	}
	_, ok := s.sources.Source(kind)
	return ok
}

// ValidSlug reports whether s has the shape of a page address.
func ValidSlug(s string) bool { return slugPattern.MatchString(s) }

// validate checks in for userID's filter f. keep is the page's stored items, so an item of
// a plugin kind that is no longer offered (its plugin uninstalled) survives an edit unchanged.
func (s *Service) validate(ctx context.Context, in *PageInput, f *viewFilter, keep []Item) error {
	in.Slug = strings.ToLower(strings.TrimSpace(in.Slug))
	in.Title = strings.TrimSpace(in.Title)
	in.Description = strings.TrimSpace(in.Description)
	if !ValidSlug(in.Slug) {
		return ErrInvalidSlug
	}
	if in.Title == "" || utf8.RuneCountInString(in.Title) > maxTitle {
		return ErrInvalidTitle
	}
	if utf8.RuneCountInString(in.Description) > maxDescription {
		return ErrInvalidDescription
	}
	if len(in.Items) > maxItems {
		return ErrTooManyItems
	}
	known := map[string]bool{}
	for i := range in.Items {
		it := &in.Items[i]
		it.Ref = strings.TrimSpace(it.Ref)
		it.DisplayName = strings.TrimSpace(it.DisplayName)
		if !s.offered(it.Kind) && !stored(keep, *it) || it.Ref == "" || len(it.Ref) > maxRef ||
			it.DisplayName == "" || utf8.RuneCountInString(it.DisplayName) > maxDisplayName {
			return ErrInvalidItem
		}
		// Access is checked before existence so an unknown id and a foreign one answer alike.
		allowed, err := f.can(ctx, it.EnvironmentID, it.Kind)
		if err != nil {
			return err
		}
		if !allowed {
			return ErrEnvironmentForbidden
		}
		if _, ok := known[it.EnvironmentID]; !ok {
			ok, err := s.store.EnvironmentExists(ctx, it.EnvironmentID)
			if err != nil {
				return err
			}
			known[it.EnvironmentID] = ok
		}
		if !known[it.EnvironmentID] {
			return ErrUnknownEnvironment
		}
	}
	return nil
}

// stored reports whether the page already holds an item of the same kind, environment and reference.
func stored(keep []Item, in ItemInput) bool {
	for _, k := range keep {
		if k.Kind == in.Kind && k.EnvironmentID == in.EnvironmentID && k.Ref == in.Ref {
			return true
		}
	}
	return false
}

// Sources lists the plugin item kinds loaded plugins declare, each marked Allowed when
// userID holds its read key in envID. It is empty while no history reader is present.
func (s *Service) Sources(ctx context.Context, userID, envID string) ([]Source, error) {
	out := []Source{}
	if s.sources == nil || s.reader == nil {
		return out, nil
	}
	f := s.filterFor(userID)
	for _, src := range s.sources.Sources() {
		ok, err := f.can(ctx, envID, src.Kind)
		if err != nil {
			return nil, err
		}
		src.Allowed = ok
		out = append(out, src)
	}
	return out, nil
}

// maxPickerSubjects bounds the subjects one picker lists.
const maxPickerSubjects = 1000

// SourceSubjects lists the services of a plugin kind in envID for the editor's picker.
// It refuses a kind no loaded plugin declares and a caller without that kind's read key there.
func (s *Service) SourceSubjects(ctx context.Context, userID, envID, kind string) ([]SourceSubject, error) {
	if !s.offered(kind) || kind == KindStack || kind == KindContainer {
		return nil, ErrInvalidItem
	}
	ok, err := s.filterFor(userID).can(ctx, envID, kind)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrEnvironmentForbidden
	}
	subs, err := s.reader.Subjects(ctx, envID, kind, maxPickerSubjects)
	if err != nil {
		return nil, fmt.Errorf("listing %s subjects: %w", kind, err)
	}
	out := make([]SourceSubject, 0, len(subs))
	for _, sub := range subs {
		out = append(out, SourceSubject{ID: sub.ID, Name: sub.Name})
	}
	return out, nil
}

// List returns every page for userID, showing only the items that user may view.
func (s *Service) List(ctx context.Context, userID string) ([]Page, error) {
	pages, err := s.store.List(ctx)
	if err != nil {
		return nil, err
	}
	f := s.filterFor(userID)
	for i := range pages {
		if err := f.restrict(ctx, &pages[i]); err != nil {
			return nil, err
		}
	}
	return pages, nil
}

// Get returns one page for userID, showing only the items that user may view.
func (s *Service) Get(ctx context.Context, id, userID string) (*Page, error) {
	p, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := s.filterFor(userID).restrict(ctx, p); err != nil {
		return nil, err
	}
	return p, nil
}

// Create validates and stores a page; every item must be in an environment userID may view.
func (s *Service) Create(ctx context.Context, in PageInput, by, userID string) (*Page, error) {
	f := s.filterFor(userID)
	if err := s.validate(ctx, &in, f, nil); err != nil {
		return nil, err
	}
	p, err := s.store.Create(ctx, in, by)
	if err != nil {
		return nil, err
	}
	s.forget()
	if err := f.restrict(ctx, p); err != nil {
		return nil, err
	}
	return p, nil
}

// Update validates and replaces a page and reports whether it was published before.
// Items the caller cannot view are kept exactly as stored, after the visible ones,
// so an editor without access to every environment never deletes what it cannot see.
func (s *Service) Update(ctx context.Context, id string, in PageInput, userID string) (*Page, bool, error) {
	f := s.filterFor(userID)
	before, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, false, err
	}
	if err := s.validate(ctx, &in, f, before.Items); err != nil {
		return nil, false, err
	}
	_, hidden, err := f.split(ctx, before.Items)
	if err != nil {
		return nil, false, err
	}
	if len(in.Items)+len(hidden) > maxItems {
		return nil, false, ErrTooManyItems
	}
	for _, it := range hidden {
		in.Items = append(in.Items, ItemInput{Kind: it.Kind, EnvironmentID: it.EnvironmentID, Ref: it.Ref, DisplayName: it.DisplayName})
	}
	p, err := s.store.Update(ctx, id, in)
	if err != nil {
		return nil, false, err
	}
	s.forget()
	if err := f.restrict(ctx, p); err != nil {
		return nil, false, err
	}
	return p, before.Published, nil
}

// SetPublished publishes or withdraws a page; withdrawing takes effect at once.
func (s *Service) SetPublished(ctx context.Context, id string, published bool) (*Page, error) {
	p, err := s.store.SetPublished(ctx, id, published)
	if err == nil {
		s.forget()
	}
	return p, err
}

// Delete removes a page.
func (s *Service) Delete(ctx context.Context, id string) (*Page, error) {
	p, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := s.store.Delete(ctx, id); err != nil {
		return nil, err
	}
	s.releaseOnDelete(ctx, p)
	s.forget()
	return p, nil
}

// forget empties the cache and abandons in-progress renders, so nothing computed
// from the state before a write can be served or stored after it, and tells the other
// cluster nodes to do the same.
func (s *Service) forget() {
	s.forgetLocal()
	s.mu.Lock()
	bus := s.bus
	s.mu.Unlock()
	hooks.Publish(bus, spc.CacheInvalidatedEvent, spc.CacheInvalidated{})
}

// forgetLocal is forget on this node alone, which is what an invalidation from another node asks for.
func (s *Service) forgetLocal() {
	s.mu.Lock()
	s.generation++
	s.hostTable = nil
	s.cache = map[string]cachedPage{}
	s.flights = map[string]*flight{}
	s.mu.Unlock()
}

// Preview projects a page, published or not, over the items userID may view.
func (s *Service) Preview(ctx context.Context, id, userID string) (*PublicPage, error) {
	p, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := s.filterFor(userID).restrict(ctx, p); err != nil {
		return nil, err
	}
	out, err := s.render(ctx, *p)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// Public returns the projection of a published page. An unknown slug, a malformed
// slug and an unpublished page all return ErrNotFound without telling them apart.
// Concurrent cache misses share one render.
func (s *Service) Public(ctx context.Context, slug string) (*PublicPage, error) {
	if !ValidSlug(slug) {
		return nil, ErrNotFound
	}
	now := s.now()
	s.mu.Lock()
	if c, ok := s.cache[slug]; ok && now.Sub(c.at) < publicCacheTTL {
		s.mu.Unlock()
		page := c.page
		return &page, nil
	}
	f, running := s.flights[slug]
	if !running {
		f = &flight{done: make(chan struct{})}
		s.flights[slug] = f
	}
	gen := s.generation
	s.mu.Unlock()
	if running {
		select {
		case <-f.done:
		case <-ctx.Done():
			return nil, fmt.Errorf("waiting for status page render: %w", ctx.Err())
		}
		if f.err != nil {
			return nil, f.err
		}
		page := f.page
		return &page, nil
	}
	// The leader's request may be cancelled while others wait on its result.
	loadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), publicLoadTimeout)
	defer cancel()
	f.page, f.err = s.load(loadCtx, slug)
	s.mu.Lock()
	if s.flights[slug] == f {
		delete(s.flights, slug)
	}
	if f.err == nil && gen == s.generation {
		if len(s.cache) >= publicCacheMax {
			s.cache = map[string]cachedPage{}
		}
		s.cache[slug] = cachedPage{page: f.page, at: now}
	}
	s.mu.Unlock()
	close(f.done)
	if f.err != nil {
		return nil, f.err
	}
	page := f.page
	return &page, nil
}

func (s *Service) load(ctx context.Context, slug string) (PublicPage, error) {
	p, err := s.store.PublishedBySlug(ctx, slug)
	if err != nil {
		return PublicPage{}, err
	}
	return s.render(ctx, *p)
}

// splitTargets separates the targets the container samples answer for from those a loaded
// plugin declared; a plugin target whose plugin is gone is in neither, so it renders unknown.
func (s *Service) splitTargets(targets []Target) (host, plugin []Target) {
	for _, t := range targets {
		switch {
		case t.Kind == KindStack || t.Kind == KindContainer:
			host = append(host, t)
		case s.sources != nil && s.reader != nil:
			if _, ok := s.sources.Source(t.Kind); ok {
				plugin = append(plugin, t)
			}
		}
	}
	return host, plugin
}

func (s *Service) render(ctx context.Context, p Page) (PublicPage, error) {
	now := s.now()
	targets := make([]Target, len(p.Items))
	for i, it := range p.Items {
		targets[i] = Target{Index: i, Kind: it.Kind, EnvironmentID: it.EnvironmentID, Ref: it.Ref}
	}
	var health []TargetHealth
	var incidents []TargetIncident
	var history []readc.Health
	hostTargets, pluginTargets := s.splitTargets(targets)
	if len(hostTargets) > 0 && s.health != nil {
		h, err := s.health.Health(ctx, hostTargets, uptimeWindowDays, now)
		if err != nil {
			return PublicPage{}, fmt.Errorf("reading health history: %w", err)
		}
		health = h
	}
	if refs := refsOf(hostTargets); len(refs) > 0 && s.reader != nil {
		h, err := s.reader.Health(ctx, refs, uptimeWindowDays, now)
		if err != nil {
			return PublicPage{}, fmt.Errorf("reading container history: %w", err)
		}
		history = h
		health = fillGaps(health, h)
	}
	if len(pluginTargets) > 0 {
		refs := make([]readc.Ref, len(pluginTargets))
		for i, t := range pluginTargets {
			refs[i] = readc.Ref{Index: t.Index, EnvironmentID: t.EnvironmentID, SubjectType: t.Kind, SubjectID: t.Ref}
		}
		h, err := s.reader.Health(ctx, refs, uptimeWindowDays, now)
		if err != nil {
			return PublicPage{}, fmt.Errorf("reading plugin health history: %w", err)
		}
		history = append(history, h...)
		for _, one := range h {
			health = append(health, pluginHealth(one))
		}
	}
	if len(targets) > 0 && p.ShowIncidents && s.incidents != nil {
		in, err := s.incidents.Incidents(ctx, targets, now.AddDate(0, 0, -uptimeWindowDays))
		if err != nil {
			return PublicPage{}, fmt.Errorf("reading incidents: %w", err)
		}
		incidents = in
	}
	out := Project(p, health, incidents, now)
	if err := s.addHistory(ctx, p, hostTargets, pluginTargets, history, &out, now); err != nil {
		return PublicPage{}, err
	}
	return out, nil
}
