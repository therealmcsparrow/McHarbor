// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package container_backups

import (
	"errors"

	"github.com/therealmcsparrow/mcharbor/core/backupcrypto"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
)

// isArchiveIntegrityError reports an archive the envelope refused as altered or cut short, which
// must not be reported as a wrong key: the operator's next step is a fresh copy, not a new key.
func isArchiveIntegrityError(err error) bool {
	return errors.Is(err, backupcrypto.ErrArchiveTampered) || errors.Is(err, backupcrypto.ErrArchiveTruncated)
}

// archiveIntegrityCode picks the i18n code for an error isArchiveIntegrityError accepted.
func archiveIntegrityCode(err error) i18n.MsgCode {
	if errors.Is(err, backupcrypto.ErrArchiveTruncated) {
		return ErrBackupArchiveTruncated
	}
	return ErrBackupArchiveTampered
}
