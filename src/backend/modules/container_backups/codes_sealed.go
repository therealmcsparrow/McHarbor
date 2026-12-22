// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package container_backups

import (
	"errors"

	"github.com/therealmcsparrow/mcharbor/core/i18n"
)

// Codes a sealed-volume restore answers with; the unlock one is the single message for a wrong
// passphrase, an altered archive and a truncated one, which the format cannot tell apart.
const (
	ErrContainerBackupSealedUnlockFailed   i18n.MsgCode = "err.container.backup_sealed_unlock_failed"
	ErrContainerBackupSealedUnlockRequired i18n.MsgCode = "err.container.backup_sealed_unlock_required"
	ErrContainerBackupSealedPartial        i18n.MsgCode = "err.container.backup_sealed_partial"
	ErrContainerBackupSealedVolumeMissing  i18n.MsgCode = "err.container.backup_sealed_volume_missing"
	ErrContainerBackupSealedTooLarge       i18n.MsgCode = "err.container.backup_sealed_too_large"
)

var containerBackupsSealedMessages = i18n.Messages{
	i18n.EN: {
		ErrContainerBackupSealedUnlockFailed:   "Wrong passphrase or damaged archive",
		ErrContainerBackupSealedUnlockRequired: "This backup holds a sealed secret volume. Enter its backup passphrase, or skip sealed volumes.",
		ErrContainerBackupSealedPartial:        "A sealed secret volume is restored whole, not file by file",
		ErrContainerBackupSealedVolumeMissing:  "The container has no sealed secret volume at this mount. Redeploy it, then restore again.",
		ErrContainerBackupSealedTooLarge:       "The sealed secret volume is too large to back up or restore",
	},
	i18n.NL: {
		ErrContainerBackupSealedUnlockFailed:   "Verkeerde wachtwoordzin of beschadigd archief",
		ErrContainerBackupSealedUnlockRequired: "Deze back-up bevat een verzegeld geheimenvolume. Voer de back-upwachtwoordzin in, of sla verzegelde volumes over.",
		ErrContainerBackupSealedPartial:        "Een verzegeld geheimenvolume wordt in zijn geheel hersteld, niet per bestand",
		ErrContainerBackupSealedVolumeMissing:  "De container heeft geen verzegeld geheimenvolume op deze mount. Deploy hem opnieuw en herstel daarna nogmaals.",
		ErrContainerBackupSealedTooLarge:       "Het verzegelde geheimenvolume is te groot om te back-uppen of te herstellen",
	},
	i18n.DE: {
		ErrContainerBackupSealedUnlockFailed:   "Falsche Passphrase oder beschädigtes Archiv",
		ErrContainerBackupSealedUnlockRequired: "Diese Sicherung enthält ein versiegeltes Secret-Volume. Gib die Backup-Passphrase ein oder überspringe versiegelte Volumes.",
		ErrContainerBackupSealedPartial:        "Ein versiegeltes Secret-Volume wird vollständig wiederhergestellt, nicht dateiweise",
		ErrContainerBackupSealedVolumeMissing:  "Der Container hat an diesem Mount kein versiegeltes Secret-Volume. Stelle ihn neu bereit und starte die Wiederherstellung erneut.",
		ErrContainerBackupSealedTooLarge:       "Das versiegelte Secret-Volume ist zu groß zum Sichern oder Wiederherstellen",
	},
	i18n.ES: {
		ErrContainerBackupSealedUnlockFailed:   "Frase de contraseña incorrecta o archivo dañado",
		ErrContainerBackupSealedUnlockRequired: "Esta copia contiene un volumen de secretos sellado. Introduce su frase de contraseña de copia u omite los volúmenes sellados.",
		ErrContainerBackupSealedPartial:        "Un volumen de secretos sellado se restaura completo, no archivo por archivo",
		ErrContainerBackupSealedVolumeMissing:  "El contenedor no tiene un volumen de secretos sellado en este montaje. Vuelve a desplegarlo y restaura de nuevo.",
		ErrContainerBackupSealedTooLarge:       "El volumen de secretos sellado es demasiado grande para copiarlo o restaurarlo",
	},
	i18n.FR: {
		ErrContainerBackupSealedUnlockFailed:   "Phrase secrète incorrecte ou archive endommagée",
		ErrContainerBackupSealedUnlockRequired: "Cette sauvegarde contient un volume de secrets scellé. Saisissez sa phrase secrète de sauvegarde, ou ignorez les volumes scellés.",
		ErrContainerBackupSealedPartial:        "Un volume de secrets scellé se restaure en entier, pas fichier par fichier",
		ErrContainerBackupSealedVolumeMissing:  "Le conteneur n'a pas de volume de secrets scellé sur ce montage. Redéployez-le, puis relancez la restauration.",
		ErrContainerBackupSealedTooLarge:       "Le volume de secrets scellé est trop volumineux pour être sauvegardé ou restauré",
	},
	i18n.PT: {
		ErrContainerBackupSealedUnlockFailed:   "Frase secreta incorreta ou arquivo danificado",
		ErrContainerBackupSealedUnlockRequired: "Este backup contém um volume de segredos selado. Informe a frase secreta do backup ou ignore os volumes selados.",
		ErrContainerBackupSealedPartial:        "Um volume de segredos selado é restaurado inteiro, não arquivo por arquivo",
		ErrContainerBackupSealedVolumeMissing:  "O contêiner não tem um volume de segredos selado nesta montagem. Implante-o novamente e restaure outra vez.",
		ErrContainerBackupSealedTooLarge:       "O volume de segredos selado é grande demais para backup ou restauração",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("container_backups", containerBackupsSealedMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}

// sealedRestoreCode maps a sealed-restore failure to the code a handler answers with.
func sealedRestoreCode(err error) (i18n.MsgCode, bool) {
	switch {
	case errors.Is(err, ErrSealedPassphraseInvalid):
		return ErrContainerBackupSealedUnlockFailed, true
	case errors.Is(err, ErrSealedPassphraseRequired):
		return ErrContainerBackupSealedUnlockRequired, true
	case errors.Is(err, ErrSealedPartialRestore):
		return ErrContainerBackupSealedPartial, true
	case errors.Is(err, ErrSealedVolumeMissing):
		return ErrContainerBackupSealedVolumeMissing, true
	case errors.Is(err, ErrSealedTooLarge):
		return ErrContainerBackupSealedTooLarge, true
	}
	return "", false
}
