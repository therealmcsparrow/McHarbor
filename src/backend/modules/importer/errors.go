// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package importer

import "errors"

// Typed failures of a scan or an apply; the handler maps each to its i18n code.
var (
	ErrArchiveCorrupt        = errors.New("importer: the archive is damaged or truncated")
	ErrArchiveTooLarge       = errors.New("importer: the archive unpacks to more than the import allows")
	ErrArchiveTooManyEntries = errors.New("importer: the archive holds more entries than the import allows")
	ErrEntryTooLarge         = errors.New("importer: a file in the source is larger than the import allows")
	ErrUploadTooLarge        = errors.New("importer: the upload is larger than the import allows")
	ErrScanTimeout           = errors.New("importer: the scan ran past its deadline")
	ErrPasswordRequired      = errors.New("importer: the backup is encrypted and needs its password")
	ErrWrongPassword         = errors.New("importer: the backup password is wrong or the file is damaged")
	ErrEncryptedStore        = errors.New("importer: the backup holds an encrypted Portainer database and needs the Portainer secret key")
	ErrWrongSecretKey        = errors.New("importer: the Portainer secret key does not open this database")
	ErrInconsistentStore     = errors.New("importer: the backup holds both an encrypted and a plain Portainer database")
	ErrNoDatabase            = errors.New("importer: the backup holds no Portainer database")
	ErrDatabaseCorrupt       = errors.New("importer: the Portainer database could not be read")
	ErrUnsupportedVersion    = errors.New("importer: this version of the tool is not supported")
	ErrToolNotFound          = errors.New("importer: no container of the tool was found on the environment")
	ErrPathRefused           = errors.New("importer: the folder may not be read")
	ErrTooManyStacks         = errors.New("importer: the source holds more stacks than one import takes")
	ErrSourceTooLarge        = errors.New("importer: the stack files add up to more than one import takes")
	ErrPortainerUnreachable  = errors.New("importer: Portainer could not be reached")
	ErrPortainerAuth         = errors.New("importer: Portainer refused the access token")
	ErrPortainerDestination  = errors.New("importer: the Portainer address is not an allowed destination")
	ErrPortainerResponse     = errors.New("importer: Portainer answered with something the import cannot read")
	ErrBadCA                 = errors.New("importer: the CA certificate is not valid PEM")
	ErrBusy                  = errors.New("importer: too many backups are being read at once")
	ErrSessionNotFound       = errors.New("importer: import session not found")
	ErrItemNotFound          = errors.New("importer: import item not found")
	ErrSessionClosed         = errors.New("importer: the import session was already applied, discarded or expired")
	ErrInvalidChoice         = errors.New("importer: the review choice is not valid for this item")
	ErrForbidden             = errors.New("importer: the caller may not apply this item")
)
