// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
)

// MoveReview flags a secret that moved to another folder while resources referenced it. The links
// keep resolving (a move never breaks a deploy); the flag asks someone to check that every user of
// the secret should still reach it now that it sits under other folder grants.
type MoveReview struct {
	SecretID       string `json:"secretId"`
	FromFolder     string `json:"fromFolder"`
	ToFolder       string `json:"toFolder"`
	ReferenceCount int    `json:"referenceCount"`
	MovedBy        string `json:"movedBy"`
	MovedAt        string `json:"movedAt"`
}

// ErrNoMoveReview answers a mark-reviewed for a secret that carries no move flag.
var ErrNoMoveReview = errors.New("the secret has no move to review")

// missingReviewTable reports the error of a database the secrets module's migration 186 has not
// run on: without the table no flag exists, so it reads as none rather than as a failure.
func missingReviewTable(err error) bool {
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "no such table: secret_move_reviews") ||
		(strings.Contains(msg, "secret_move_reviews") && strings.Contains(msg, "doesn't exist"))
}

// flagMove records, on q, that secret id moved from folder from to folder to while resources
// referenced it. A second move before the review keeps the first origin; a move back to it clears
// the flag, since the links again reach the secret under the grants they were made under.
func flagMove(ctx context.Context, q querier, id, from, to, userID, now string) error {
	if folderKey(from) == folderKey(to) {
		return nil
	}
	var refs int
	if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM secret_references WHERE secret_id = ?", id).Scan(&refs); err != nil {
		return fmt.Errorf("counting references of moved secret: %w", err)
	}
	var origin string
	err := q.QueryRowContext(ctx, "SELECT from_folder FROM secret_move_reviews WHERE secret_id = ?", id).Scan(&origin)
	switch {
	case err == nil:
		if folderKey(origin) == folderKey(to) {
			_, err = q.ExecContext(ctx, "DELETE FROM secret_move_reviews WHERE secret_id = ?", id)
			if err != nil {
				return fmt.Errorf("clearing move review: %w", err)
			}
			return nil
		}
	case errors.Is(err, sql.ErrNoRows):
		if refs == 0 {
			return nil
		}
		origin = from
	case missingReviewTable(err):
		return nil
	default:
		return fmt.Errorf("reading move review: %w", err)
	}
	if _, err := q.ExecContext(ctx, `INSERT INTO secret_move_reviews
		(secret_id, from_folder, to_folder, reference_count, moved_by, moved_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (secret_id) DO UPDATE SET to_folder = excluded.to_folder,
		  reference_count = excluded.reference_count, moved_by = excluded.moved_by,
		  moved_at = excluded.moved_at, updated_at = excluded.updated_at`,
		id, origin, to, refs, userID, now, now, now); err != nil {
		return fmt.Errorf("flagging moved secret for review: %w", err)
	}
	return nil
}

// MoveReviewOf returns the open move flag of secret id, or nil when it has none.
func (s *Service) MoveReviewOf(ctx context.Context, id string) (*MoveReview, error) {
	var r MoveReview
	err := s.db.QueryRowContext(ctx, `SELECT secret_id, from_folder, to_folder, reference_count, moved_by, moved_at
		FROM secret_move_reviews WHERE secret_id = ?`, id).
		Scan(&r.SecretID, &r.FromFolder, &r.ToFolder, &r.ReferenceCount, &r.MovedBy, &r.MovedAt)
	if errors.Is(err, sql.ErrNoRows) || (err != nil && missingReviewTable(err)) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading move review: %w", err)
	}
	return &r, nil
}

// ErrMoveReviewStale refuses a mark-reviewed for a move other than the one the reviewer saw: the
// secret moved again since, and the newer move needs its own review.
var ErrMoveReviewStale = errors.New("the secret moved again since this review was shown")

// MarkMoveReviewed clears the move flag of sec for userID, who must be able to manage it, and
// returns the flag it cleared for the audit trail. A non-empty movedAt is the move the reviewer
// was shown; a newer one is left flagged (ErrMoveReviewStale).
func (s *Service) MarkMoveReviewed(ctx context.Context, userID string, sec *Secret, movedAt string) (*MoveReview, error) {
	if sec == nil {
		return nil, ErrNotFound
	}
	if err := s.Authorize(ctx, AccessRequest{UserID: userID, Secret: sec, Action: ActionManage}); err != nil {
		return nil, err
	}
	review, err := s.MoveReviewOf(ctx, sec.ID)
	if err != nil {
		return nil, err
	}
	if review == nil {
		return nil, ErrNoMoveReview
	}
	if movedAt != "" && movedAt != review.MovedAt {
		return nil, ErrMoveReviewStale
	}
	res, err := s.db.ExecContext(ctx, "DELETE FROM secret_move_reviews WHERE secret_id = ? AND moved_at = ?", sec.ID, review.MovedAt)
	if err != nil {
		return nil, fmt.Errorf("clearing move review: %w", err)
	}
	if coredb.RowsAffected(res) == 0 {
		// Moved again meanwhile: the newer move still needs its own review.
		return nil, ErrMoveReviewStale
	}
	return review, nil
}

// enrichMoveReviews marks every list row that carries an open move flag.
func (s *Service) enrichMoveReviews(ctx context.Context, secs []Secret) error {
	if len(secs) == 0 {
		return nil
	}
	ids := make([]any, len(secs))
	marks := make([]string, len(secs))
	for i := range secs {
		ids[i] = secs[i].ID
		marks[i] = "?"
	}
	rows, err := s.db.QueryContext(ctx, `SELECT secret_id FROM secret_move_reviews WHERE secret_id IN (`+strings.Join(marks, ",")+`)`, ids...) // SQL identifier: a list of placeholders; No LIMIT: bounded by the page's ids
	if err != nil {
		if missingReviewTable(err) {
			return nil
		}
		return fmt.Errorf("reading move reviews: %w", err)
	}
	flagged := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			closeRows(rows)
			return fmt.Errorf("scanning move review: %w", err)
		}
		flagged[id] = true
	}
	err = rows.Err()
	closeRows(rows)
	if err != nil {
		return fmt.Errorf("iterating move reviews: %w", err)
	}
	for i := range secs {
		secs[i].MoveReview = flagged[secs[i].ID]
	}
	return nil
}
