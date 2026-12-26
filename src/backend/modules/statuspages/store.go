// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package statuspages

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/rs/xid"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// ErrNotFound reports a page that does not exist, or is not published when that matters.
var ErrNotFound = errors.New("status page not found")

// ErrSlugTaken reports an address already used by another page.
var ErrSlugTaken = errors.New("a status page with that address already exists")

// Store is the data layer of the statuspages module.
type Store struct {
	db *sql.DB
}

// NewStore returns a Store over db.
func NewStore(db *sql.DB) *Store { return &Store{db: db} }

func stamp() string { return time.Now().UTC().Format(time.RFC3339) }

const pageColumns = `id, slug, title, description, published, show_incidents, show_targets, created_by, created_at, updated_at,
	custom_hostname, hostname_plugin, hostname_environment, hostname_status, hostname_detail`

func scanPage(row interface{ Scan(...any) error }) (Page, error) {
	var p Page
	var published, show, targets int
	if err := row.Scan(&p.ID, &p.Slug, &p.Title, &p.Description, &published, &show, &targets, &p.CreatedBy, &p.CreatedAt, &p.UpdatedAt,
		&p.CustomHostname, &p.HostnamePlugin, &p.HostnameEnvironment, &p.HostnameStatus, &p.HostnameDetail); err != nil {
		return p, err
	}
	p.Published, p.ShowIncidents, p.ShowTargets = published == 1, show == 1, targets == 1
	p.Items = []Item{}
	return p, nil
}

func (s *Store) loadItems(ctx context.Context, pageID string) ([]Item, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, kind, environment_id, ref, display_name FROM status_page_items WHERE page_id = ? ORDER BY position, id LIMIT 1000`, pageID)
	if err != nil {
		return nil, fmt.Errorf("listing status page items: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	items := []Item{}
	for rows.Next() {
		var it Item
		if err := rows.Scan(&it.ID, &it.Kind, &it.EnvironmentID, &it.Ref, &it.DisplayName); err != nil {
			return nil, fmt.Errorf("scanning status page item: %w", err)
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// List returns every page with its items, newest first.
func (s *Store) List(ctx context.Context) ([]Page, error) {
	pages, err := s.listPages(ctx)
	if err != nil {
		return nil, err
	}
	for i := range pages {
		if pages[i].Items, err = s.loadItems(ctx, pages[i].ID); err != nil {
			return nil, err
		}
	}
	return pages, nil
}

func (s *Store) listPages(ctx context.Context) ([]Page, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+pageColumns+` FROM status_pages ORDER BY created_at DESC, id DESC LIMIT 1000`) // SQL identifier: pageColumns is a constant
	if err != nil {
		return nil, fmt.Errorf("listing status pages: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	pages := []Page{}
	for rows.Next() {
		p, err := scanPage(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning status page: %w", err)
		}
		pages = append(pages, p)
	}
	return pages, rows.Err()
}

func (s *Store) one(ctx context.Context, where string, arg any) (*Page, error) {
	p, err := scanPage(s.db.QueryRowContext(ctx, `SELECT `+pageColumns+` FROM status_pages WHERE `+where, arg)) // SQL identifier: where is a fixed clause chosen by Get and PublishedBySlug
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("reading status page: %w", err)
	}
	if p.Items, err = s.loadItems(ctx, p.ID); err != nil {
		return nil, err
	}
	return &p, nil
}

// Get returns one page by id regardless of its published state.
func (s *Store) Get(ctx context.Context, id string) (*Page, error) {
	return s.one(ctx, "id = ?", id)
}

// PublishedBySlug returns a page only when it is published; an unpublished page and
// an unknown slug are the same ErrNotFound, so the two cannot be told apart.
func (s *Store) PublishedBySlug(ctx context.Context, slug string) (*Page, error) {
	return s.one(ctx, "published = 1 AND slug = ?", slug)
}

// EnvironmentExists reports whether an environment id is known.
func (s *Store) EnvironmentExists(ctx context.Context, id string) (bool, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM environments WHERE id = ?`, id).Scan(&n); err != nil {
		return false, fmt.Errorf("checking environment: %w", err)
	}
	return n > 0, nil
}

func slugTaken(ctx context.Context, tx *sql.Tx, slug, exceptID string) (bool, error) {
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM status_pages WHERE slug = ? AND id <> ?`, slug, exceptID).Scan(&n); err != nil {
		return false, fmt.Errorf("checking slug: %w", err)
	}
	return n > 0, nil
}

func writeItems(ctx context.Context, tx *sql.Tx, pageID string, items []ItemInput) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM status_page_items WHERE page_id = ?`, pageID); err != nil {
		return fmt.Errorf("clearing status page items: %w", err)
	}
	for i, it := range items {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO status_page_items (id, page_id, kind, environment_id, ref, display_name, position) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			xid.New().String(), pageID, it.Kind, it.EnvironmentID, it.Ref, it.DisplayName, i); err != nil {
			return fmt.Errorf("inserting status page item: %w", err)
		}
	}
	return nil
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Create inserts a page and its items in one transaction.
func (s *Store) Create(ctx context.Context, in PageInput, by string) (*Page, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("starting status page create: %w", err)
	}
	defer func() { closeutil.Report(ignoreDone(tx.Rollback()), "transaction") }()
	taken, err := slugTaken(ctx, tx, in.Slug, "")
	if err != nil {
		return nil, err
	}
	if taken {
		return nil, ErrSlugTaken
	}
	id, now := xid.New().String(), stamp()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO status_pages (id, slug, title, description, published, show_incidents, show_targets, created_by, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, in.Slug, in.Title, in.Description, b2i(in.Published), b2i(in.ShowIncidents), b2i(in.ShowTargets), by, now, now); err != nil {
		return nil, fmt.Errorf("inserting status page: %w", err)
	}
	if err := writeItems(ctx, tx, id, in.Items); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("committing status page: %w", err)
	}
	return s.Get(ctx, id)
}

// Update replaces a page's fields and items in one transaction.
func (s *Store) Update(ctx context.Context, id string, in PageInput) (*Page, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("starting status page update: %w", err)
	}
	defer func() { closeutil.Report(ignoreDone(tx.Rollback()), "transaction") }()
	taken, err := slugTaken(ctx, tx, in.Slug, id)
	if err != nil {
		return nil, err
	}
	if taken {
		return nil, ErrSlugTaken
	}
	res, err := tx.ExecContext(ctx,
		`UPDATE status_pages SET slug = ?, title = ?, description = ?, published = ?, show_incidents = ?, show_targets = ?, updated_at = ? WHERE id = ?`,
		in.Slug, in.Title, in.Description, b2i(in.Published), b2i(in.ShowIncidents), b2i(in.ShowTargets), stamp(), id)
	if err != nil {
		return nil, fmt.Errorf("updating status page: %w", err)
	}
	if coredb.RowsAffected(res) == 0 {
		return nil, ErrNotFound
	}
	if err := writeItems(ctx, tx, id, in.Items); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("committing status page: %w", err)
	}
	return s.Get(ctx, id)
}

// ignoreDone drops the ErrTxDone a deferred rollback reports after a commit.
func ignoreDone(err error) error {
	if errors.Is(err, sql.ErrTxDone) {
		return nil
	}
	return err
}

// SetPublished flips only the published flag.
func (s *Store) SetPublished(ctx context.Context, id string, published bool) (*Page, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE status_pages SET published = ?, updated_at = ? WHERE id = ?`, b2i(published), stamp(), id)
	if err != nil {
		return nil, fmt.Errorf("publishing status page: %w", err)
	}
	if coredb.RowsAffected(res) == 0 {
		return nil, ErrNotFound
	}
	return s.Get(ctx, id)
}

// Delete removes a page and its items.
func (s *Store) Delete(ctx context.Context, id string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM status_page_items WHERE page_id = ?`, id); err != nil {
		return fmt.Errorf("deleting status page items: %w", err)
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM status_pages WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("deleting status page: %w", err)
	}
	if coredb.RowsAffected(res) == 0 {
		return ErrNotFound
	}
	return nil
}

// ErrHostnameTaken reports a hostname already bound to another page.
var ErrHostnameTaken = errors.New("that hostname is already used by another status page")

// HostBinding is one page that has a custom hostname, as the host-header match reads it.
type HostBinding struct {
	Hostname  string
	Slug      string
	Published bool
}

// HostnameTaken reports whether another page already holds hostname.
func (s *Store) HostnameTaken(ctx context.Context, hostname, exceptID string) (bool, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM status_pages WHERE custom_hostname = ? AND id <> ?`, hostname, exceptID).Scan(&n); err != nil {
		return false, fmt.Errorf("checking hostname: %w", err)
	}
	return n > 0, nil
}

// SetHostname records the hostname and its provider binding on a page; an empty hostname clears all of it.
func (s *Store) SetHostname(ctx context.Context, id, hostname, plugin, envID, status, detail string) (*Page, error) {
	res, err := s.db.ExecContext(ctx,
		`UPDATE status_pages SET custom_hostname = ?, hostname_plugin = ?, hostname_environment = ?, hostname_status = ?, hostname_detail = ?, updated_at = ? WHERE id = ?`,
		hostname, plugin, envID, status, detail, stamp(), id)
	if err != nil {
		return nil, fmt.Errorf("saving status page hostname: %w", err)
	}
	if coredb.RowsAffected(res) == 0 {
		return nil, ErrNotFound
	}
	return s.Get(ctx, id)
}

// HostBindings lists every page that has a custom hostname, published or not.
func (s *Store) HostBindings(ctx context.Context) ([]HostBinding, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT custom_hostname, slug, published FROM status_pages WHERE custom_hostname <> '' LIMIT 1000`)
	if err != nil {
		return nil, fmt.Errorf("listing status page hostnames: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	out := []HostBinding{}
	for rows.Next() {
		var b HostBinding
		var published int
		if err := rows.Scan(&b.Hostname, &b.Slug, &published); err != nil {
			return nil, fmt.Errorf("scanning status page hostname: %w", err)
		}
		b.Published = published == 1
		out = append(out, b)
	}
	return out, rows.Err()
}
