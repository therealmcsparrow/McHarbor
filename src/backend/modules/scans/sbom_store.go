// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package scans

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/db"
	coreSettings "github.com/therealmcsparrow/mcharbor/core/settings"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// maxSBOMRows bounds every unpaginated SBOM read.
const maxSBOMRows = 1000

// ErrSBOMNotStored is returned when no SBOM exists for a digest and format.
var ErrSBOMNotStored = errors.New("scans: no SBOM stored for that image and format")

// SBOMRecord is one stored document's metadata; the document itself is
// read only by the export path, so a listing never pulls megabytes.
type SBOMRecord struct {
	ID            string `json:"id"`
	ImageDigest   string `json:"imageDigest"`
	Format        string `json:"format"`
	ImageRef      string `json:"imageRef"`
	Scanner       string `json:"scanner"`
	EnvironmentID string `json:"environmentId"`
	SizeBytes     int64  `json:"sizeBytes"`
	PackageCount  int    `json:"packageCount"`
	CreatedAt     string `json:"createdAt"`
	UpdatedAt     string `json:"updatedAt"`
}

// PackageHit is one package row matched by fleet search, before it is
// joined to the containers that run its image.
type PackageHit struct {
	ImageDigest string
	SBOMPackage
}

// SBOMStore is the data layer for `image_sboms` and `sbom_packages`. It is
// kept apart from the scan Service because SBOMs are keyed by image digest,
// not by scan, and outlive every scan of the same image.
type SBOMStore struct {
	db *sql.DB
}

// NewSBOMStore returns a store over database.
func NewSBOMStore(database *sql.DB) *SBOMStore { return &SBOMStore{db: database} }

// Save replaces the SBOM for (rec.ImageDigest, rec.Format) and its package
// rows in one transaction, so a search never sees a document without its
// packages or packages from two generations at once.
func (s *SBOMStore) Save(ctx context.Context, rec SBOMRecord, doc []byte, pkgs []SBOMPackage) (SBOMRecord, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return rec, fmt.Errorf("beginning SBOM save: %w", err)
	}
	defer closeutil.Rollback(tx)

	now := time.Now().UTC().Format(time.RFC3339)
	var existingID, createdAt string
	err = tx.QueryRowContext(ctx,
		`SELECT id, created_at FROM image_sboms WHERE image_digest = ? AND format = ?`,
		rec.ImageDigest, rec.Format).Scan(&existingID, &createdAt)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		rec.ID = xid.New().String()
		rec.CreatedAt = now
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO image_sboms (id, image_digest, format, image_ref, scanner, environment_id, document, size_bytes, package_count, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, NULLIF(?, ''), ?, ?, ?, ?, ?)`,
			rec.ID, rec.ImageDigest, rec.Format, rec.ImageRef, rec.Scanner, rec.EnvironmentID,
			doc, len(doc), len(pkgs), now, now); err != nil {
			return rec, fmt.Errorf("inserting SBOM: %w", err)
		}
	case err != nil:
		return rec, fmt.Errorf("reading existing SBOM: %w", err)
	default:
		rec.ID = existingID
		rec.CreatedAt = createdAt
		if _, err := tx.ExecContext(ctx, `
			UPDATE image_sboms SET image_ref = ?, scanner = ?, environment_id = NULLIF(?, ''), document = ?,
				size_bytes = ?, package_count = ?, updated_at = ?
			WHERE id = ?`,
			rec.ImageRef, rec.Scanner, rec.EnvironmentID, doc, len(doc), len(pkgs), now, rec.ID); err != nil {
			return rec, fmt.Errorf("updating SBOM: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM sbom_packages WHERE sbom_id = ?`, rec.ID); err != nil {
			return rec, fmt.Errorf("clearing SBOM packages: %w", err)
		}
	}

	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO sbom_packages (id, sbom_id, image_digest, name, name_lower, version, purl, type, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return rec, fmt.Errorf("preparing SBOM package insert: %w", err)
	}
	defer func() { closeutil.Report(stmt.Close(), "stmt") }()
	for _, p := range pkgs { // bounded by maxSBOMPackages in ParseSBOM
		if _, err := stmt.ExecContext(ctx, xid.New().String(), rec.ID, rec.ImageDigest,
			p.Name, strings.ToLower(p.Name), p.Version, p.PURL, p.Type, now, now); err != nil {
			return rec, fmt.Errorf("inserting SBOM package: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return rec, fmt.Errorf("committing SBOM: %w", err)
	}
	rec.SizeBytes = int64(len(doc))
	rec.PackageCount = len(pkgs)
	rec.UpdatedAt = now
	return rec, nil
}

const sbomRecordColumns = `id, image_digest, format, image_ref, scanner, COALESCE(environment_id, ''), size_bytes, package_count, created_at, updated_at`

func scanSBOMRecord(scan func(dest ...any) error) (SBOMRecord, error) {
	var r SBOMRecord
	err := scan(&r.ID, &r.ImageDigest, &r.Format, &r.ImageRef, &r.Scanner, &r.EnvironmentID,
		&r.SizeBytes, &r.PackageCount, &r.CreatedAt, &r.UpdatedAt)
	return r, err
}

// ForDigest lists the stored SBOMs of one image, one per format.
func (s *SBOMStore) ForDigest(ctx context.Context, digest string) ([]SBOMRecord, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+sbomRecordColumns+`
		FROM image_sboms WHERE image_digest = ? ORDER BY format LIMIT 1000`, digest)
	if err != nil {
		return nil, fmt.Errorf("listing SBOMs: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	out := []SBOMRecord{}
	for rows.Next() {
		r, err := scanSBOMRecord(rows.Scan)
		if err != nil {
			return nil, fmt.Errorf("scanning SBOM row: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Document returns one stored SBOM with its raw bytes, for export.
func (s *SBOMStore) Document(ctx context.Context, digest, format string) (SBOMRecord, []byte, error) {
	var doc []byte
	row := s.db.QueryRowContext(ctx, `SELECT `+sbomRecordColumns+`, document
		FROM image_sboms WHERE image_digest = ? AND format = ?`, digest, format)
	var r SBOMRecord
	err := row.Scan(&r.ID, &r.ImageDigest, &r.Format, &r.ImageRef, &r.Scanner, &r.EnvironmentID,
		&r.SizeBytes, &r.PackageCount, &r.CreatedAt, &r.UpdatedAt, &doc)
	if errors.Is(err, sql.ErrNoRows) {
		return r, nil, ErrSBOMNotStored
	}
	if err != nil {
		return r, nil, fmt.Errorf("reading SBOM: %w", err)
	}
	return r, doc, nil
}

// Packages pages through one image's packages, from the newest SBOM of
// that digest so two formats of the same image do not list each package twice.
func (s *SBOMStore) Packages(ctx context.Context, digest, search string, page, perPage int) ([]SBOMPackage, int64, error) {
	var sbomID string
	err := s.db.QueryRowContext(ctx, `SELECT id FROM image_sboms WHERE image_digest = ?
		ORDER BY updated_at DESC, format ASC LIMIT 1`, digest).Scan(&sbomID)
	if errors.Is(err, sql.ErrNoRows) {
		return []SBOMPackage{}, 0, nil
	}
	if err != nil {
		return nil, 0, fmt.Errorf("finding SBOM for packages: %w", err)
	}
	where := `sbom_id = ?`
	args := []any{sbomID}
	if q := strings.TrimSpace(search); q != "" {
		where += ` AND name_lower LIKE ? ESCAPE '\'`
		args = append(args, "%"+escapeLikePattern(strings.ToLower(q))+"%")
	}
	var total int64
	// SQL identifier: where is built only from the two literal clauses above.
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sbom_packages WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("counting SBOM packages: %w", err)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT name, version, purl, type FROM sbom_packages WHERE `+where+ // SQL identifier: literal clauses only
		` ORDER BY name_lower, version LIMIT ? OFFSET ?`, append(args, perPage, (page-1)*perPage)...)
	if err != nil {
		return nil, 0, fmt.Errorf("listing SBOM packages: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	out := []SBOMPackage{}
	for rows.Next() {
		var p SBOMPackage
		if err := rows.Scan(&p.Name, &p.Version, &p.PURL, &p.Type); err != nil {
			return nil, 0, fmt.Errorf("scanning SBOM package: %w", err)
		}
		out = append(out, p)
	}
	return out, total, rows.Err()
}

// SearchPackages finds every stored package whose name contains query
// (case-insensitive) and, when below is set, whose version sorts before it.
// The version filter runs in Go because no SQL collation orders versions.
func (s *SBOMStore) SearchPackages(ctx context.Context, query, below string) ([]PackageHit, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT DISTINCT image_digest, name, version, purl, type
		FROM sbom_packages
		WHERE name_lower LIKE ? ESCAPE '\'
		ORDER BY name_lower, version, image_digest
		LIMIT 5000`, "%"+escapeLikePattern(strings.ToLower(strings.TrimSpace(query)))+"%")
	if err != nil {
		return nil, fmt.Errorf("searching SBOM packages: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	out := []PackageHit{}
	for rows.Next() {
		var h PackageHit
		if err := rows.Scan(&h.ImageDigest, &h.Name, &h.Version, &h.PURL, &h.Type); err != nil {
			return nil, fmt.Errorf("scanning SBOM search row: %w", err)
		}
		if !VersionBelow(h.Version, below) {
			continue
		}
		out = append(out, h)
		if len(out) >= maxSBOMRows {
			break
		}
	}
	return out, rows.Err()
}

// sbomCoverageChunk keeps each IN list well under SQLite's variable limit.
const sbomCoverageChunk = 500

// CoveredDigests returns the subset of digests that have at least one stored SBOM,
// in any format.
func (s *SBOMStore) CoveredDigests(ctx context.Context, digests []string) (map[string]bool, error) {
	covered := make(map[string]bool, len(digests))
	for start := 0; start < len(digests); start += sbomCoverageChunk {
		end := min(start+sbomCoverageChunk, len(digests))
		if err := s.coveredChunk(ctx, digests[start:end], covered); err != nil {
			return nil, err
		}
	}
	return covered, nil
}

// coveredChunk adds the digests of chunk that have an SBOM to covered.
func (s *SBOMStore) coveredChunk(ctx context.Context, chunk []string, covered map[string]bool) error {
	args := make([]any, len(chunk))
	for i, d := range chunk {
		args[i] = d
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT DISTINCT image_digest FROM image_sboms WHERE image_digest IN (`+sbomPlaceholders(len(chunk))+`) LIMIT 1000`, // SQL identifier: sbomPlaceholders emits only "?" markers
		args...)
	if err != nil {
		return fmt.Errorf("checking SBOM coverage: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return fmt.Errorf("scanning SBOM coverage row: %w", err)
		}
		covered[d] = true
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("reading SBOM coverage: %w", err)
	}
	return nil
}

// sbomPlaceholders returns n comma-separated "?" markers for an IN list.
func sbomPlaceholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

// PruneOlderThan deletes every SBOM last written before cutoff, with its package
// rows, and returns how many documents went. Generating again refreshes
// updated_at, so an image that is still rebuilt or re-generated keeps its SBOM.
func (s *SBOMStore) PruneOlderThan(ctx context.Context, cutoff time.Time) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("beginning SBOM prune: %w", err)
	}
	defer closeutil.Rollback(tx)
	at := cutoff.UTC().Format(time.RFC3339)
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM sbom_packages WHERE sbom_id IN (SELECT id FROM image_sboms WHERE updated_at < ?)`, at); err != nil {
		return 0, fmt.Errorf("pruning SBOM packages: %w", err)
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM image_sboms WHERE updated_at < ?`, at)
	if err != nil {
		return 0, fmt.Errorf("pruning SBOMs: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("committing SBOM prune: %w", err)
	}
	return db.RowsAffected(res), nil
}

// PurgeByRetention applies the scan retention setting to stored SBOMs: 0 keeps
// them forever, otherwise anything not regenerated inside that many days goes.
func (s *SBOMStore) PurgeByRetention(ctx context.Context) (int64, int, error) {
	days := coreSettings.ReadRetentionSettingsContext(ctx, s.db).ScanRetentionDays
	if days <= 0 {
		return 0, 0, nil
	}
	n, err := s.PruneOlderThan(ctx, time.Now().UTC().AddDate(0, 0, -days))
	return n, days, err
}

// sbomPruneInterval is how often the retention sweep runs.
const sbomPruneInterval = 24 * time.Hour

// StartRetention prunes expired SBOMs now and then daily until ctx ends.
func (s *SBOMStore) StartRetention(ctx context.Context, logger *slog.Logger) {
	go func() { // goroutine lifecycle: ends when ctx is cancelled at shutdown
		ticker := time.NewTicker(sbomPruneInterval)
		defer ticker.Stop()
		for {
			if n, days, err := s.PurgeByRetention(ctx); err != nil {
				logger.Error("scans: SBOM retention sweep failed", "error", err)
			} else if n > 0 {
				logger.Info("scans: expired SBOMs pruned", "retention_days", days, "deleted", n)
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}
