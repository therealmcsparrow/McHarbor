// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package container_backups

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrContainerBackupKeyMissing               i18n.MsgCode = "err.container.backup_key_missing"
	ErrContainerBackupRestoreKeyRequired       i18n.MsgCode = "err.container.backup_restore_key_required"
	ErrContainerBackupRestoreKeyInvalid        i18n.MsgCode = "err.container.backup_restore_key_invalid"
	ErrContainerBackupRestoreConfigUnsupported i18n.MsgCode = "err.container.backup_restore_config_unsupported"
	ErrContainerBackupRestoreConfigFsConflict  i18n.MsgCode = "err.container.backup_restore_config_fs_conflict"
	ErrContainerBackupRunNotCancellable        i18n.MsgCode = "err.container.backup_run_not_cancellable"
	ErrContainerBackupDestinationRequired      i18n.MsgCode = "err.container.backup_destination_required"
	ErrContainerBackupRestoreTreeEntriesFailed i18n.MsgCode = "err.container.backup_restore_tree_entries_failed"
	ErrContainerBackupRestoreMountMissing      i18n.MsgCode = "err.container.backup_restore_mount_missing"
	ErrContainerBackupRestoreConfigMissing     i18n.MsgCode = "err.container.backup_restore_config_missing"
)

// container_backupsMessages holds the six translations of every code above.
var container_backupsMessages = i18n.Messages{
	i18n.EN: {
		ErrContainerBackupKeyMissing:               "Backup encryption key is not configured. Generate a key in Settings > Storage and mount it as the mcharbor_backup_key Docker secret.",
		ErrContainerBackupRestoreKeyRequired:       "This backup was encrypted with a different key. Enter the backup secret key to restore it.",
		ErrContainerBackupRestoreKeyInvalid:        "The backup secret key could not decrypt this backup.",
		ErrContainerBackupRestoreConfigUnsupported: "Configuration restore is not supported for this backup",
		ErrContainerBackupRestoreConfigFsConflict:  "Configuration and filesystem restores cannot run together",
		ErrContainerBackupRunNotCancellable:        "The backup run is no longer running and cannot be cancelled.",
		ErrContainerBackupDestinationRequired:      "At least one backup destination is required",
		ErrContainerBackupRestoreTreeEntriesFailed: "Failed to read the backup contents",
		ErrContainerBackupRestoreMountMissing:      "The selected mount is not present in this backup",
		ErrContainerBackupRestoreConfigMissing:     "This backup contains no container configuration",
	},
	i18n.NL: {
		ErrContainerBackupKeyMissing:               "Back-upversleutelingssleutel is niet geconfigureerd. Genereer een sleutel in Instellingen > Opslag en koppel deze als het Docker secret mcharbor_backup_key.",
		ErrContainerBackupRestoreKeyRequired:       "Deze back-up is versleuteld met een andere sleutel. Voer de geheime back-upsleutel in om deze te herstellen.",
		ErrContainerBackupRestoreKeyInvalid:        "De geheime back-upsleutel kon deze back-up niet ontsleutelen.",
		ErrContainerBackupRestoreConfigUnsupported: "Configuratieherstel wordt niet ondersteund voor deze back-up",
		ErrContainerBackupRestoreConfigFsConflict:  "Configuratie- en bestandssysteemherstel kunnen niet samen worden uitgevoerd",
		ErrContainerBackupRunNotCancellable:        "Deze back-up draait niet meer en kan niet meer worden geannuleerd.",
		ErrContainerBackupDestinationRequired:      "Minstens één back-upbestemming is verplicht",
		ErrContainerBackupRestoreTreeEntriesFailed: "Lezen van de back-upinhoud mislukt",
		ErrContainerBackupRestoreMountMissing:      "De geselecteerde mount komt niet voor in deze back-up",
		ErrContainerBackupRestoreConfigMissing:     "Deze back-up bevat geen containerconfiguratie",
	},
	i18n.DE: {
		ErrContainerBackupKeyMissing:               "Backup-Verschluesselungsschluessel ist nicht konfiguriert. Generieren Sie einen Schluessel unter Einstellungen > Speicher und mounten Sie ihn als Docker Secret mcharbor_backup_key.",
		ErrContainerBackupRestoreKeyRequired:       "Dieses Backup wurde mit einem anderen Schluessel verschluesselt. Geben Sie den Backup-Geheimschluessel ein, um es wiederherzustellen.",
		ErrContainerBackupRestoreKeyInvalid:        "Der Backup-Geheimschluessel konnte dieses Backup nicht entschluesseln.",
		ErrContainerBackupRestoreConfigUnsupported: "Konfigurationswiederherstellung wird für diese Sicherung nicht unterstützt",
		ErrContainerBackupRestoreConfigFsConflict:  "Konfigurations- und Dateisystemwiederherstellung können nicht gemeinsam laufen",
		ErrContainerBackupRunNotCancellable:        "Der Backup-Lauf laeuft nicht mehr und kann nicht mehr abgebrochen werden.",
		ErrContainerBackupDestinationRequired:      "Mindestens ein Sicherungsziel ist erforderlich",
		ErrContainerBackupRestoreTreeEntriesFailed: "Lesen des Sicherungsinhalts fehlgeschlagen",
		ErrContainerBackupRestoreMountMissing:      "Der gewählte Mount ist in dieser Sicherung nicht enthalten",
		ErrContainerBackupRestoreConfigMissing:     "Diese Sicherung enthält keine Containerkonfiguration",
	},
	i18n.ES: {
		ErrContainerBackupKeyMissing:               "La clave de cifrado de copias no esta configurada. Genere una clave en Ajustes > Almacenamiento y montela como el secreto Docker mcharbor_backup_key.",
		ErrContainerBackupRestoreKeyRequired:       "Esta copia se cifro con una clave diferente. Introduzca la clave secreta de copia para restaurarla.",
		ErrContainerBackupRestoreKeyInvalid:        "La clave secreta de copia no pudo descifrar esta copia.",
		ErrContainerBackupRestoreConfigUnsupported: "La restauración de configuración no es compatible con esta copia de seguridad",
		ErrContainerBackupRestoreConfigFsConflict:  "La restauración de configuración y de sistema de archivos no pueden ejecutarse juntas",
		ErrContainerBackupRunNotCancellable:        "La ejecución de copia ya no está en curso y no se puede cancelar.",
		ErrContainerBackupDestinationRequired:      "Se requiere al menos un destino de copia de seguridad",
		ErrContainerBackupRestoreTreeEntriesFailed: "No se pudo leer el contenido de la copia de seguridad",
		ErrContainerBackupRestoreMountMissing:      "El montaje seleccionado no está presente en esta copia de seguridad",
		ErrContainerBackupRestoreConfigMissing:     "Esta copia de seguridad no contiene configuración del contenedor",
	},
	i18n.FR: {
		ErrContainerBackupKeyMissing:               "La cle de chiffrement des sauvegardes n'est pas configuree. Generez une cle dans Parametres > Stockage et montez-la comme secret Docker mcharbor_backup_key.",
		ErrContainerBackupRestoreKeyRequired:       "Cette sauvegarde a ete chiffree avec une autre cle. Saisissez la cle secrete de sauvegarde pour la restaurer.",
		ErrContainerBackupRestoreKeyInvalid:        "La cle secrete de sauvegarde n'a pas pu dechiffrer cette sauvegarde.",
		ErrContainerBackupRestoreConfigUnsupported: "La restauration de la configuration n’est pas prise en charge pour cette sauvegarde",
		ErrContainerBackupRestoreConfigFsConflict:  "Les restaurations de configuration et de système de fichiers ne peuvent pas être combinées",
		ErrContainerBackupRunNotCancellable:        "L'exécution de la sauvegarde n'est plus en cours et ne peut pas être annulée.",
		ErrContainerBackupDestinationRequired:      "Au moins une destination de sauvegarde est obligatoire",
		ErrContainerBackupRestoreTreeEntriesFailed: "Échec de la lecture du contenu de la sauvegarde",
		ErrContainerBackupRestoreMountMissing:      "Le montage sélectionné est absent de cette sauvegarde",
		ErrContainerBackupRestoreConfigMissing:     "Cette sauvegarde ne contient aucune configuration de conteneur",
	},
	i18n.PT: {
		ErrContainerBackupKeyMissing:               "A chave de criptografia de backups nao esta configurada. Gere uma chave em Configuracoes > Armazenamento e monte-a como o segredo Docker mcharbor_backup_key.",
		ErrContainerBackupRestoreKeyRequired:       "Este backup foi criptografado com uma chave diferente. Informe a chave secreta do backup para restaura-lo.",
		ErrContainerBackupRestoreKeyInvalid:        "A chave secreta do backup nao conseguiu descriptografar este backup.",
		ErrContainerBackupRestoreConfigUnsupported: "A restauração de configuração não é suportada nesta cópia de segurança",
		ErrContainerBackupRestoreConfigFsConflict:  "A restauração de configuração e a do sistema de ficheiros não podem ser executadas em conjunto",
		ErrContainerBackupRunNotCancellable:        "A execução do backup não está mais em andamento e não pode ser cancelada.",
		ErrContainerBackupDestinationRequired:      "É obrigatório indicar pelo menos um destino de cópia de segurança",
		ErrContainerBackupRestoreTreeEntriesFailed: "Falha ao ler o conteúdo da cópia de segurança",
		ErrContainerBackupRestoreMountMissing:      "A montagem selecionada não existe nesta cópia de segurança",
		ErrContainerBackupRestoreConfigMissing:     "Esta cópia de segurança não contém configuração do contentor",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("container_backups", container_backupsMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
