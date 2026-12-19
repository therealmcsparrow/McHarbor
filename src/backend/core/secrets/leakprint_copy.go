// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/rs/xid"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

func isAccessDenied(err error) bool { return errors.Is(err, ErrAccessDenied) }

// copyPrintsReady reports whether the copy-prints table exists (secrets module migration 185).
func (s *Service) copyPrintsReady(ctx context.Context) bool {
	rows, err := s.db.QueryContext(ctx, "SELECT 1 FROM secret_copy_leak_prints LIMIT 0")
	if err != nil {
		return false
	}
	closeRows(rows)
	return true
}

// WriteCopyLeakPrints fingerprints the sealed copy of an external reference when it is stored or
// synced, replacing the prints it had. The value is in memory already; nothing new is opened. A weak
// value gets no print. envID is the source's environment, which decides who may see a finding.
func (s *Service) WriteCopyLeakPrints(ctx context.Context, sourceID, envID, ref, value string) error {
	h := newLeakHasher(s.enc)
	if h == nil || !s.copyPrintsReady(ctx) {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("beginning copy prints: %w", err)
	}
	defer coredb.RollbackTx(tx)
	if _, err := tx.ExecContext(ctx, "DELETE FROM secret_copy_leak_prints WHERE source_id = ? AND ref = ?", sourceID, ref); err != nil {
		return fmt.Errorf("clearing copy prints: %w", err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	for _, p := range h.fingerprint("", 0, value) {
		if p.Variant == LeakVariantWeak {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO secret_copy_leak_prints
			(id, source_id, ref, environment_id, variant, length, anchor, digest, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			xid.New().String(), sourceID, ref, envID, p.Variant, p.Length, int64(p.Anchor), p.Digest, now, now); err != nil {
			return fmt.Errorf("storing a copy print: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing copy prints: %w", err)
	}
	return nil
}

// ForgetCopyLeakPrints drops the prints of every copy of a source, when its copies are dropped.
func (s *Service) ForgetCopyLeakPrints(ctx context.Context, sourceID string) error {
	if !s.copyPrintsReady(ctx) {
		return nil
	}
	if _, err := s.db.ExecContext(ctx, "DELETE FROM secret_copy_leak_prints WHERE source_id = ?", sourceID); err != nil {
		return fmt.Errorf("dropping copy prints: %w", err)
	}
	return nil
}

// externalCopyPrints loads every copy print for the index.
func (s *Service) externalCopyPrints(ctx context.Context) ([]LeakPrint, error) {
	if !s.copyPrintsReady(ctx) {
		return nil, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT source_id, ref, variant, length, anchor, digest FROM secret_copy_leak_prints`) // No LIMIT: a print left out is a leak never found
	if err != nil {
		return nil, fmt.Errorf("loading copy prints: %w", err)
	}
	defer closeRows(rows)
	var out []LeakPrint
	for rows.Next() {
		var p LeakPrint
		var anchor int64
		if err := rows.Scan(&p.SourceID, &p.Ref, &p.Variant, &p.Length, &anchor, &p.Digest); err != nil {
			return nil, fmt.Errorf("scanning a copy print: %w", err)
		}
		p.Anchor = uint32(anchor) //nolint:gosec // G115: an anchor is stored from a uint32
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating copy prints: %w", err)
	}
	return out, nil
}

// reprintSystemValue replaces a system secret's prints after SetSystemValue: such a write keeps no
// archived version, so every earlier print goes and the new value is printed at its new version.
func (s *Service) reprintSystemValue(ctx context.Context, secretID, value string) error {
	if !s.leakPrintsReady(ctx, s.db) {
		return nil
	}
	if _, err := s.db.ExecContext(ctx, "DELETE FROM secret_leak_prints WHERE secret_id = ?", secretID); err != nil {
		return fmt.Errorf("dropping system secret prints: %w", err)
	}
	var version int
	if err := s.db.QueryRowContext(ctx, "SELECT version FROM secrets WHERE id = ?", secretID).Scan(&version); err != nil {
		return fmt.Errorf("reading system secret version: %w", err)
	}
	return s.writeLeakPrints(ctx, s.db, secretID, version, value)
}

// CopyKey names one external reference's copy.
type CopyKey struct {
	SourceID string
	Ref      string
}

// ViewableCopies keeps the copies userID may see: secrets.view at the source's environment (read
// from the source itself, so a copy dropped by a reconfiguration stays visible and acknowledgeable
// until its finding resolves). A finding whose source is deleted names nothing anyone may see.
func (s *Service) ViewableCopies(ctx context.Context, userID string, keys []CopyKey) (map[CopyKey]bool, error) {
	out := map[CopyKey]bool{}
	if len(keys) == 0 {
		return out, nil
	}
	roleAt := map[string]bool{}
	// bounded by the findings of one list request, at most 1000.
	for _, k := range keys {
		var env string
		err := s.db.QueryRowContext(ctx, "SELECT COALESCE(environment_id, '') FROM secret_sources WHERE id = ?", k.SourceID).Scan(&env)
		if err != nil {
			continue // the source is gone (or the sources table is absent): nothing to show
		}
		allowed, seen := roleAt[env]
		if !seen {
			perr := s.requirePermission(ctx, userID, env, rbac.PermSecretsView)
			if perr != nil && !isAccessDenied(perr) {
				return nil, perr
			}
			allowed = perr == nil
			roleAt[env] = allowed
		}
		if allowed {
			out[k] = true
		}
	}
	return out, nil
}

// LiveCopies reports which copies still have prints: a copy whose source was deleted or
// reconfigured has none, and its findings resolve, so an alert on it can never stick.
func (s *Service) LiveCopies(ctx context.Context, keys []CopyKey) (map[CopyKey]bool, error) {
	out := map[CopyKey]bool{}
	if len(keys) == 0 || !s.copyPrintsReady(ctx) {
		return out, nil
	}
	// bounded by the 1000 unresolved copy findings the scanner reads.
	for _, k := range keys {
		var n int
		if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM secret_copy_leak_prints WHERE source_id = ? AND ref = ?", k.SourceID, k.Ref).Scan(&n); err != nil {
			return nil, fmt.Errorf("checking a copy's prints: %w", err)
		}
		if n > 0 {
			out[k] = true
		}
	}
	return out, nil
}

// NotScannableRef is an external reference whose source never stores a copy, so its value has no
// print and the leak scan cannot see it.
type NotScannableRef struct {
	Source        string `json:"source"`
	Ref           string `json:"ref"`
	Mode          string `json:"mode"`
	EnvironmentID string `json:"environmentId,omitempty"`
}

// NotScannableRefs lists the approved external references of fetch-never-store (cache or live)
// sources that userID may see (secrets.view at the source's environment).
func (s *Service) NotScannableRefs(ctx context.Context, userID string) ([]NotScannableRef, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT src.name, a.ref, src.mode, COALESCE(src.environment_id, '')
		FROM secret_source_approvals a JOIN secret_sources src ON src.id = a.source_id
		WHERE src.mode <> 'copy' ORDER BY src.name, a.ref LIMIT 1000`)
	if err != nil {
		// No external sources in this installation (the secrets module's tables are absent).
		return []NotScannableRef{}, nil //nolint:nilerr // an absent sources table means there is nothing unscannable
	}
	var all []NotScannableRef
	for rows.Next() {
		var r NotScannableRef
		if err := rows.Scan(&r.Source, &r.Ref, &r.Mode, &r.EnvironmentID); err != nil {
			closeRows(rows)
			return nil, fmt.Errorf("scanning an unscannable reference: %w", err)
		}
		all = append(all, r)
	}
	err = rows.Err()
	closeRows(rows)
	if err != nil {
		return nil, fmt.Errorf("listing unscannable references: %w", err)
	}
	out := []NotScannableRef{}
	roleAt := map[string]bool{}
	for _, r := range all {
		allowed, seen := roleAt[r.EnvironmentID]
		if !seen {
			perr := s.requirePermission(ctx, userID, r.EnvironmentID, rbac.PermSecretsView)
			if perr != nil && !isAccessDenied(perr) {
				return nil, perr
			}
			allowed = perr == nil
			roleAt[r.EnvironmentID] = allowed
		}
		if allowed {
			out = append(out, r)
		}
	}
	return out, nil
}
