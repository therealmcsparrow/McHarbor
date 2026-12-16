// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import (
	"context"
	"database/sql"

	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// readRepoCredential reads one credential column of a git_repos row for sending out. It follows
// the column's vault link, so a rotated secret is used at once and a linked secret that is gone
// is an error naming it; a service built without the vault decrypts the column itself.
func (s *Service) readRepoCredential(
	ctx context.Context, repoID, repoName, field string, pointer sql.NullString, legacy string,
) (string, error) {
	if s.vault == nil {
		return s.decryptOptional(legacy)
	}
	return s.vault.ReadCredential(ctx, secrets.LinkTarget{
		Table: "git_repos", RowID: repoID, Field: field, RowName: repoName,
	}, pointer, legacy)
}
