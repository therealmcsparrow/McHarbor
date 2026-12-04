// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package container_backups

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Codes for an encrypted backup archive that fails its integrity checks.
const (
	// ErrBackupArchiveTampered refuses an archive whose chunks or header fail authentication, so
	// the operator knows the file changed rather than that the key is wrong.
	ErrBackupArchiveTampered i18n.MsgCode = "err.backup_archive.tampered"
	// ErrBackupArchiveTruncated refuses an archive that ends before its final chunk, which points
	// at an interrupted copy or upload rather than at the key.
	ErrBackupArchiveTruncated i18n.MsgCode = "err.backup_archive.truncated"
)

// backupArchiveMessages holds the six translations of the archive integrity codes.
var backupArchiveMessages = i18n.Messages{
	i18n.EN: {
		ErrBackupArchiveTampered:  "This backup archive was altered or damaged after it was written and cannot be restored",
		ErrBackupArchiveTruncated: "This backup archive is incomplete: it ends before its last part. Copy or upload the whole file again",
	},
	i18n.NL: {
		ErrBackupArchiveTampered:  "Dit back-uparchief is na het schrijven gewijzigd of beschadigd en kan niet worden teruggezet",
		ErrBackupArchiveTruncated: "Dit back-uparchief is onvolledig: het eindigt vóór het laatste deel. Kopieer of upload het hele bestand opnieuw",
	},
	i18n.DE: {
		ErrBackupArchiveTampered:  "Dieses Backup-Archiv wurde nach dem Schreiben verändert oder beschädigt und kann nicht wiederhergestellt werden",
		ErrBackupArchiveTruncated: "Dieses Backup-Archiv ist unvollständig: Es endet vor seinem letzten Teil. Kopieren oder laden Sie die gesamte Datei erneut hoch",
	},
	i18n.ES: {
		ErrBackupArchiveTampered:  "Este archivo de copia de seguridad se modificó o dañó después de escribirse y no se puede restaurar",
		ErrBackupArchiveTruncated: "Este archivo de copia de seguridad está incompleto: termina antes de su última parte. Vuelva a copiar o subir el archivo completo",
	},
	i18n.FR: {
		ErrBackupArchiveTampered:  "Cette archive de sauvegarde a été modifiée ou endommagée après son écriture et ne peut pas être restaurée",
		ErrBackupArchiveTruncated: "Cette archive de sauvegarde est incomplète : elle s'arrête avant sa dernière partie. Copiez ou téléversez à nouveau le fichier entier",
	},
	i18n.PT: {
		ErrBackupArchiveTampered:  "Este arquivo de backup foi alterado ou danificado depois de gravado e não pode ser restaurado",
		ErrBackupArchiveTruncated: "Este arquivo de backup está incompleto: termina antes da última parte. Copie ou envie o arquivo inteiro novamente",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("container_backups", backupArchiveMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
