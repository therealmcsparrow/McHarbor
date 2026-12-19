// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/rs/xid"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
)

// Lifecycle limits.
const (
	maxTagsPerSecret   = 10
	minRotateEveryDays = 1
	maxRotateEveryDays = 3650
	// ExpiringWithinDays is how close an expiry date has to be before a secret counts as expiring.
	ExpiringWithinDays = 14
	// maxBulkIDs bounds one bulk request; the UI selects a page at most.
	maxBulkIDs = 500
)

// Due filter values for ListFilter.Due.
const (
	DueRotation = "rotation"
	DueExpiring = "expiring"
	DueExpired  = "expired"
)

// tagRe is the whole tag grammar: lowercase, short, no spaces, so a tag reads the same in a chip,
// a URL and a CLI flag.
var tagRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{0,31}$`)

// Lifecycle errors the handler maps onto i18n codes.
var (
	ErrTagInvalid      = errors.New("invalid tag")
	ErrExpiryInvalid   = errors.New("invalid expiry date")
	ErrRotationInvalid = errors.New("invalid rotation interval")
	ErrBulkInvalid     = errors.New("invalid bulk request")
)

// NormalizeTags lowercases, trims and de-duplicates tags, then checks each against the grammar and
// the per-secret cap.
func NormalizeTags(tags []string) ([]string, error) {
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		t = strings.ToLower(strings.TrimSpace(t))
		if t == "" || slices.Contains(out, t) {
			continue
		}
		if !tagRe.MatchString(t) {
			return nil, fmt.Errorf("%w: %q", ErrTagInvalid, t)
		}
		out = append(out, t)
	}
	if len(out) > maxTagsPerSecret {
		return nil, fmt.Errorf("%w: more than %d tags", ErrTagInvalid, maxTagsPerSecret)
	}
	sort.Strings(out)
	return out, nil
}

// ParseExpiry accepts a date (YYYY-MM-DD, read as the end of that day in UTC) or an RFC 3339 time
// and returns the stored form; "" clears the expiry.
func ParseExpiry(raw string) (*string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	var t time.Time
	if d, err := time.Parse("2006-01-02", raw); err == nil {
		t = d.Add(24*time.Hour - time.Second)
	} else if ts, err := time.Parse(time.RFC3339, raw); err == nil {
		t = ts
	} else {
		return nil, fmt.Errorf("%w: %q", ErrExpiryInvalid, raw)
	}
	if t.Year() < 2000 || t.Year() > 9999 {
		return nil, fmt.Errorf("%w: %q", ErrExpiryInvalid, raw)
	}
	stored := t.UTC().Format(time.RFC3339)
	return &stored, nil
}

// ValidateRotateEvery checks a rotation interval in days; 0 clears it.
func ValidateRotateEvery(days int) error {
	if days == 0 {
		return nil
	}
	if days < minRotateEveryDays || days > maxRotateEveryDays {
		return fmt.Errorf("%w: %d days", ErrRotationInvalid, days)
	}
	return nil
}

// RotationDue reports whether a secret rotated at rotatedAt on an interval of days is due at now:
// due exactly when now is at or past rotatedAt plus the interval. No interval is never due.
func RotationDue(rotatedAt time.Time, days int, now time.Time) bool {
	if days <= 0 || rotatedAt.IsZero() {
		return false
	}
	return !now.Before(rotatedAt.AddDate(0, 0, days))
}

// lifecycleRow is a secret's lifecycle columns, read apart from the base select so the many
// modules that only resolve or link secrets never depend on this module's migration.
type lifecycleRow struct {
	expiresAt, rotatedAt sql.NullString
	rotateEvery          sql.NullInt64
}

// lifecycleSelect reads expiry, interval and the rotation time. rotated_at is not stored: a
// rotation or rollback archives the previous value at the moment the new one takes over, so the
// newest version row's created_at is the last rotation, and created_at stands in before any.
const lifecycleSelect = `SELECT s.id, s.expires_at, s.rotate_every_days,
	COALESCE((SELECT MAX(v.created_at) FROM secret_versions v WHERE v.secret_id = s.id), s.created_at)
	FROM secrets s`

// enrichLifecycle fills tags and the lifecycle fields of secs in place.
func (s *Service) enrichLifecycle(ctx context.Context, secs []Secret) error {
	if len(secs) == 0 {
		return nil
	}
	ids := make([]any, len(secs))
	marks := make([]string, len(secs))
	for i := range secs {
		ids[i] = secs[i].ID
		marks[i] = "?"
		secs[i].Tags = []string{}
	}
	in := "(" + strings.Join(marks, ",") + ")"

	rows, err := s.db.QueryContext(ctx, lifecycleSelect+" WHERE s.id IN "+in, ids...) // SQL identifier: in is a list of placeholders
	if err != nil {
		return fmt.Errorf("reading secret lifecycle: %w", err)
	}
	lc := map[string]lifecycleRow{}
	for rows.Next() {
		var id string
		var row lifecycleRow
		if err := rows.Scan(&id, &row.expiresAt, &row.rotateEvery, &row.rotatedAt); err != nil {
			closeRows(rows)
			return fmt.Errorf("scanning secret lifecycle: %w", err)
		}
		lc[id] = row
	}
	err = rows.Err()
	closeRows(rows)
	if err != nil {
		return fmt.Errorf("iterating secret lifecycle: %w", err)
	}

	tagRows, err := s.db.QueryContext(ctx, "SELECT secret_id, tag FROM secret_tags WHERE secret_id IN "+in+" ORDER BY tag LIMIT 10000", ids...) // SQL identifier: in is a list of placeholders
	if err != nil {
		return fmt.Errorf("reading secret tags: %w", err)
	}
	tags := map[string][]string{}
	for tagRows.Next() {
		var id, tag string
		if err := tagRows.Scan(&id, &tag); err != nil {
			closeRows(tagRows)
			return fmt.Errorf("scanning secret tag: %w", err)
		}
		tags[id] = append(tags[id], tag)
	}
	err = tagRows.Err()
	closeRows(tagRows)
	if err != nil {
		return fmt.Errorf("iterating secret tags: %w", err)
	}

	for i := range secs {
		applyLifecycle(&secs[i], lc[secs[i].ID])
		if t := tags[secs[i].ID]; t != nil {
			secs[i].Tags = t
		}
	}
	if err := s.enrichMoveReviews(ctx, secs); err != nil {
		return err
	}
	return s.enrichPolicies(ctx, secs)
}

// applyLifecycle copies one lifecycle row onto a secret and computes its rotation due date.
func applyLifecycle(sec *Secret, row lifecycleRow) {
	if row.expiresAt.Valid && row.expiresAt.String != "" {
		v := row.expiresAt.String
		sec.ExpiresAt = &v
	}
	if row.rotateEvery.Valid && row.rotateEvery.Int64 > 0 {
		d := int(row.rotateEvery.Int64)
		sec.RotateEveryDays = &d
	}
	rotated, ok := parseStoredTime(row.rotatedAt.String)
	if !ok {
		return
	}
	r := rotated.Format(time.RFC3339)
	sec.RotatedAt = &r
	if sec.RotateEveryDays != nil {
		due := rotated.AddDate(0, 0, *sec.RotateEveryDays).Format(time.RFC3339)
		sec.RotationDueAt = &due
	}
}

// WithLifecycle returns sec with its tags and lifecycle fields filled, for a detail view.
func (s *Service) WithLifecycle(ctx context.Context, sec *Secret) (*Secret, error) {
	if sec == nil {
		return nil, nil
	}
	one := []Secret{*sec}
	if err := s.enrichLifecycle(ctx, one); err != nil {
		return nil, err
	}
	return &one[0], nil
}

// DueSecret is one secret whose rotation is due or whose expiry is near or past.
type DueSecret struct {
	ID, Name, Scope string
	EnvironmentID   string
	// Kind is DueRotation, DueExpiring or DueExpired.
	Kind string
	// At is the due or expiry time.
	At time.Time
	// Restricted marks a secret in a folder that carries grants: a channel or broadcast that
	// reaches people regardless of those grants must not name it.
	Restricted bool
}

// LifecycleDue lists the non-system secrets that are due for rotation, expire within the given
// window, or have expired, as of now. The alert conditions and the reminder read it.
func (s *Service) LifecycleDue(ctx context.Context, now time.Time, expiringWithin time.Duration) ([]DueSecret, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT s.id, s.name, s.scope, COALESCE(s.environment_id, ''), COALESCE(s.group_name, ''),
		s.expires_at, s.rotate_every_days,
		COALESCE((SELECT MAX(v.created_at) FROM secret_versions v WHERE v.secret_id = s.id), s.created_at)
		FROM secrets s
		WHERE s.system = 0 AND (s.rotate_every_days IS NOT NULL OR (s.expires_at IS NOT NULL AND s.expires_at <> '' AND s.expires_at <= ?))
		ORDER BY s.name LIMIT 1000`, now.Add(expiringWithin).UTC().Format(time.RFC3339))
	if err != nil {
		return nil, fmt.Errorf("listing due secrets: %w", err)
	}
	var out []DueSecret
	groups := map[string]string{}
	for rows.Next() {
		var d DueSecret
		var group string
		var row lifecycleRow
		if err := rows.Scan(&d.ID, &d.Name, &d.Scope, &d.EnvironmentID, &group, &row.expiresAt, &row.rotateEvery, &row.rotatedAt); err != nil {
			closeRows(rows)
			return nil, fmt.Errorf("scanning due secret: %w", err)
		}
		groups[d.ID] = group
		if exp, ok := parseStoredTime(row.expiresAt.String); ok && row.expiresAt.Valid {
			switch {
			case !now.Before(exp):
				e := d
				e.Kind, e.At = DueExpired, exp
				out = append(out, e)
			case exp.Sub(now) <= expiringWithin:
				e := d
				e.Kind, e.At = DueExpiring, exp
				out = append(out, e)
			}
		}
		rotated, ok := parseStoredTime(row.rotatedAt.String)
		if ok && row.rotateEvery.Valid && RotationDue(rotated, int(row.rotateEvery.Int64), now) {
			e := d
			e.Kind, e.At = DueRotation, rotated.AddDate(0, 0, int(row.rotateEvery.Int64))
			out = append(out, e)
		}
	}
	err = rows.Err()
	closeRows(rows)
	if err != nil {
		return nil, fmt.Errorf("iterating due secrets: %w", err)
	}
	return s.markRestricted(ctx, out, groups)
}

// markRestricted sets Restricted on the due secrets whose folder path carries grants. The grant
// table is read only when some due secret sits in a folder.
func (s *Service) markRestricted(ctx context.Context, due []DueSecret, groups map[string]string) ([]DueSecret, error) {
	foldered := false
	for _, g := range groups {
		if g != "" {
			foldered = true
			break
		}
	}
	if !foldered {
		return due, nil
	}
	gate, err := s.folderGate(ctx, "")
	if err != nil {
		return nil, err
	}
	for i := range due {
		due[i].Restricted = gate.restricts(groups[due[i].ID])
	}
	return due, nil
}

// dueClause is the SQL filter for one due value. Expiry compares stored RFC 3339 text, which sorts
// as time; rotation is computed in Go (the interval differs per row) and filters by id.
func (s *Service) dueClause(ctx context.Context, due string, now time.Time) (string, []any, error) {
	nowText := now.UTC().Format(time.RFC3339)
	switch due {
	case DueExpired:
		return "(s.expires_at IS NOT NULL AND s.expires_at <> '' AND s.expires_at <= ?)", []any{nowText}, nil
	case DueExpiring:
		return "(s.expires_at IS NOT NULL AND s.expires_at > ? AND s.expires_at <= ?)",
			[]any{nowText, now.AddDate(0, 0, ExpiringWithinDays).UTC().Format(time.RFC3339)}, nil
	case DueRotation:
		list, err := s.LifecycleDue(ctx, now, 0)
		if err != nil {
			return "", nil, err
		}
		var ids []any
		var marks []string
		for _, d := range list {
			if d.Kind == DueRotation {
				ids = append(ids, d.ID)
				marks = append(marks, "?")
			}
		}
		if len(ids) == 0 {
			return "1 = 0", nil, nil
		}
		return "s.id IN (" + strings.Join(marks, ",") + ")", ids, nil
	}
	return "", nil, fmt.Errorf("%w: due=%q", ErrBulkInvalid, due)
}

// LifecyclePatch is the lifecycle half of a create or patch; a nil field is "leave alone".
type LifecyclePatch struct {
	// ExpiresAt is a date or RFC 3339 time; "" clears it.
	ExpiresAt *string
	// RotateEveryDays is the interval; 0 clears it.
	RotateEveryDays *int
	Tags            *[]string
}

// empty reports whether the patch changes nothing.
func (p LifecyclePatch) empty() bool {
	return p.ExpiresAt == nil && p.RotateEveryDays == nil && p.Tags == nil
}

// normalized validates a patch and returns it in stored form.
func (p LifecyclePatch) normalized() (LifecyclePatch, *string, error) {
	var expiry *string
	if p.ExpiresAt != nil {
		var err error
		if expiry, err = ParseExpiry(*p.ExpiresAt); err != nil {
			return p, nil, err
		}
	}
	if p.RotateEveryDays != nil {
		if err := ValidateRotateEvery(*p.RotateEveryDays); err != nil {
			return p, nil, err
		}
	}
	if p.Tags != nil {
		tags, err := NormalizeTags(*p.Tags)
		if err != nil {
			return p, nil, err
		}
		p.Tags = &tags
	}
	return p, expiry, nil
}

// Changed lists the lifecycle fields a patch sets, for the audit row.
func (p LifecyclePatch) Changed() []string {
	var out []string
	if p.ExpiresAt != nil {
		out = append(out, "expiresAt")
	}
	if p.RotateEveryDays != nil {
		out = append(out, "rotateEveryDays")
	}
	if p.Tags != nil {
		out = append(out, "tags")
	}
	return out
}

// setLifecycle writes a validated patch on q, so a create or a bulk row writes it in its own
// transaction.
func setLifecycle(ctx context.Context, q execer, id string, p LifecyclePatch, expiry *string) error {
	if p.ExpiresAt != nil {
		if _, err := q.ExecContext(ctx, "UPDATE secrets SET expires_at = ? WHERE id = ?", expiry, id); err != nil {
			return fmt.Errorf("setting secret expiry: %w", err)
		}
	}
	if p.RotateEveryDays != nil {
		var days any
		if *p.RotateEveryDays > 0 {
			days = *p.RotateEveryDays
		}
		if _, err := q.ExecContext(ctx, "UPDATE secrets SET rotate_every_days = ? WHERE id = ?", days, id); err != nil {
			return fmt.Errorf("setting secret rotation interval: %w", err)
		}
	}
	if p.Tags != nil {
		if _, err := q.ExecContext(ctx, "DELETE FROM secret_tags WHERE secret_id = ?", id); err != nil {
			return fmt.Errorf("clearing secret tags: %w", err)
		}
		if err := addTags(ctx, q, id, *p.Tags); err != nil {
			return err
		}
	}
	return nil
}

func addTags(ctx context.Context, q execer, id string, tags []string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	for _, tag := range tags {
		if _, err := q.ExecContext(ctx,
			"INSERT INTO secret_tags (id, secret_id, tag, created_at, updated_at) VALUES (?, ?, ?, ?, ?)",
			xid.New().String(), id, tag, now, now); err != nil {
			return fmt.Errorf("adding secret tag: %w", err)
		}
	}
	return nil
}

// BulkRequest is the body of POST /api/secrets/bulk: move the selected secrets to Folder (when
// set; "" with MoveToRoot moves them out of every folder) and add or remove tags.
type BulkRequest struct {
	IDs        []string `json:"ids"`
	Folder     *string  `json:"folder,omitempty"`
	AddTags    []string `json:"addTags,omitempty"`
	RemoveTags []string `json:"removeTags,omitempty"`
}

// BulkSkip is one row a bulk request left untouched, and why.
type BulkSkip struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// BulkResult names the rows a bulk request changed and the ones it skipped.
type BulkResult struct {
	Updated []string   `json:"updated"`
	Skipped []BulkSkip `json:"skipped"`
	// Widened maps a moved row to who gained access through it, for a mover holding
	// secrets.manage_global; the handler audits each at warning.
	Widened map[string][]string `json:"widened,omitempty"`
}

// Bulk skip reasons.
const (
	SkipNotFound = "not_found"
	SkipSystem   = "system"
	SkipDenied   = "denied"
	SkipTagLimit = "tag_limit"
	// SkipWidens marks a move that would give someone access they lack, by a mover without
	// secrets.manage_global.
	SkipWidens = "widens"
)

// Bulk applies one folder move and tag change to many secrets. Each row is checked on its own,
// with the full Authorize (role grant at the row's environment, manage_global for global rows,
// and manage on the folder it leaves and the folder it enters), and written in its own
// transaction: a row is either fully updated or skipped, never partly written.
func (s *Service) Bulk(ctx context.Context, userID string, req BulkRequest) (*BulkResult, error) {
	ids := slices.Compact(slices.Sorted(slices.Values(req.IDs)))
	if len(ids) == 0 || len(ids) > maxBulkIDs {
		return nil, ErrBulkInvalid
	}
	var folder *string
	if req.Folder != nil {
		f := NormalizeFolderPath(*req.Folder)
		if err := ValidateFolderPath(f); err != nil {
			return nil, err
		}
		folder = &f
	}
	add, err := NormalizeTags(req.AddTags)
	if err != nil {
		return nil, err
	}
	remove, err := NormalizeTags(req.RemoveTags)
	if err != nil {
		return nil, err
	}
	if folder == nil && len(add) == 0 && len(remove) == 0 {
		return nil, ErrBulkInvalid
	}

	out := &BulkResult{Updated: []string{}, Skipped: []BulkSkip{}}
	// bounded by maxBulkIDs
	for _, id := range ids {
		reason, err := s.bulkRow(ctx, out, userID, id, folder, add, remove)
		if err != nil {
			return nil, err
		}
		if reason != "" {
			out.Skipped = append(out.Skipped, BulkSkip{ID: id, Reason: reason})
			continue
		}
		out.Updated = append(out.Updated, id)
	}
	return out, nil
}

// bulkRow checks and writes one bulk row; a non-empty reason means it was skipped.
func (s *Service) bulkRow(ctx context.Context, res *BulkResult, userID, id string, folder *string, add, remove []string) (string, error) {
	sec, err := s.ByID(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return SkipNotFound, nil
	}
	if err != nil {
		return "", err
	}
	if sec.System {
		return SkipSystem, nil
	}
	if err := s.Authorize(ctx, AccessRequest{UserID: userID, Secret: sec, Action: ActionView}); errors.Is(err, ErrAccessDenied) {
		return SkipNotFound, nil
	} else if err != nil {
		return "", err
	}
	if err := s.Authorize(ctx, AccessRequest{UserID: userID, Secret: sec, Action: ActionManage}); errors.Is(err, ErrAccessDenied) {
		return SkipDenied, nil
	} else if err != nil {
		return "", err
	}
	if folder != nil && *folder != groupOf(sec) {
		if reason, err := moveSkip(s.AuthorizeMove(ctx, userID, sec, *folder, secretEnv(sec))); reason != "" || err != nil {
			return reason, err
		}
	}
	current, err := s.WithLifecycle(ctx, sec)
	if err != nil {
		return "", err
	}
	tags := slices.Clone(current.Tags)
	for _, t := range add {
		if !slices.Contains(tags, t) {
			tags = append(tags, t)
		}
	}
	tags = slices.DeleteFunc(tags, func(t string) bool { return slices.Contains(remove, t) })
	if len(tags) > maxTagsPerSecret {
		return SkipTagLimit, nil
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("beginning bulk row: %w", err)
	}
	defer coredb.RollbackTx(tx)
	now := time.Now().UTC().Format(time.RFC3339)
	var widened []string
	if folder != nil && *folder != groupOf(sec) {
		// Checked again on the row's transaction, so the move is judged by the grants it commits against.
		if err := lockFolderAccess(ctx, tx); err != nil {
			return "", err
		}
		var err error
		widened, err = s.authorizeMoveOn(ctx, tx, userID, sec, *folder, secretEnv(sec))
		if reason, err := moveSkip(err); reason != "" || err != nil {
			return reason, err
		}
	}
	if folder != nil {
		if _, err := tx.ExecContext(ctx, "UPDATE secrets SET group_name = ?, updated_at = ? WHERE id = ?", nullIfEmpty(*folder), now, id); err != nil {
			return "", fmt.Errorf("moving secret: %w", err)
		}
		if err := flagMove(ctx, tx, id, groupOf(sec), *folder, userID, now); err != nil {
			return "", err
		}
	}
	if len(add) > 0 || len(remove) > 0 {
		sort.Strings(tags)
		if err := setLifecycle(ctx, tx, id, LifecyclePatch{Tags: &tags}, nil); err != nil {
			return "", err
		}
	}
	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("committing bulk row: %w", err)
	}
	if len(widened) > 0 {
		if res.Widened == nil {
			res.Widened = map[string][]string{}
		}
		res.Widened[id] = widened
	}
	return "", nil
}

// moveSkip maps a bulk row's move refusal onto its skip reason: widening someone else's access
// without secrets.manage_global, or any other folder refusal. Other errors pass through.
func moveSkip(err error) (string, error) {
	switch {
	case err == nil:
		return "", nil
	case errors.Is(err, ErrMoveWidensAccess):
		return SkipWidens, nil
	case errors.Is(err, ErrAccessDenied):
		return SkipDenied, nil
	}
	return "", err
}
