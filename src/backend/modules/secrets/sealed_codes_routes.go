// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes of the sealed view, backup-key and sealed-storage routes.
const (
	ErrSealedPathInvalid        i18n.MsgCode = "err.sealed.path_invalid"
	ErrSealedViewRateLimited    i18n.MsgCode = "err.sealed.view_rate_limited"
	ErrSealedViewFailed         i18n.MsgCode = "err.sealed.view_failed"
	ErrSealedBackupKeyInvalid   i18n.MsgCode = "err.sealed.backup_key_invalid"
	ErrSealedBackupKeyDuplicate i18n.MsgCode = "err.sealed.backup_key_duplicate"
	ErrSealedBackupKeyFailed    i18n.MsgCode = "err.sealed.backup_key_failed"
	ErrSealedStorageModeInvalid i18n.MsgCode = "err.sealed.storage_mode_invalid"
	ErrSealedStorageFailed      i18n.MsgCode = "err.sealed.storage_failed"
)

// sealedRouteMessages holds the six translations of every code above.
var sealedRouteMessages = i18n.Messages{
	i18n.EN: {
		ErrSealedPathInvalid:        "The file path must name a file inside the sealed volume",
		ErrSealedViewRateLimited:    "Too many sealed file views in the last hour; try again later",
		ErrSealedViewFailed:         "The sealed files could not be read",
		ErrSealedBackupKeyInvalid:   "The backup passphrase needs at least 12 characters, and a key id only letters, digits, dots, dashes and underscores",
		ErrSealedBackupKeyDuplicate: "A backup key with this id already exists; choose another id",
		ErrSealedBackupKeyFailed:    "The backup key could not be saved or read",
		ErrSealedStorageModeInvalid: "The storage mode must be plain, or tpm with the root /var/lib/mcharbor-sealed or one folder directly below it",
		ErrSealedStorageFailed:      "The sealed storage setting could not be saved or read",
	},
	i18n.NL: {
		ErrSealedPathInvalid:        "Het bestandspad moet een bestand in het verzegelde volume aanwijzen",
		ErrSealedViewRateLimited:    "Te veel weergaven van verzegelde bestanden in het afgelopen uur; probeer het later opnieuw",
		ErrSealedViewFailed:         "De verzegelde bestanden konden niet worden gelezen",
		ErrSealedBackupKeyInvalid:   "De back-upwachtwoordzin heeft minstens 12 tekens nodig, en een sleutel-id alleen letters, cijfers, punten, streepjes en underscores",
		ErrSealedBackupKeyDuplicate: "Er bestaat al een back-upsleutel met deze id; kies een andere id",
		ErrSealedBackupKeyFailed:    "De back-upsleutel kon niet worden opgeslagen of gelezen",
		ErrSealedStorageModeInvalid: "De opslagmodus moet plain zijn, of tpm met de hoofdmap /var/lib/mcharbor-sealed of één map direct daaronder",
		ErrSealedStorageFailed:      "De instelling voor verzegelde opslag kon niet worden opgeslagen of gelezen",
	},
	i18n.DE: {
		ErrSealedPathInvalid:        "Der Dateipfad muss eine Datei im versiegelten Volume bezeichnen",
		ErrSealedViewRateLimited:    "Zu viele Ansichten versiegelter Dateien in der letzten Stunde; versuche es später erneut",
		ErrSealedViewFailed:         "Die versiegelten Dateien konnten nicht gelesen werden",
		ErrSealedBackupKeyInvalid:   "Die Backup-Passphrase braucht mindestens 12 Zeichen, eine Schlüssel-ID nur Buchstaben, Ziffern, Punkte, Bindestriche und Unterstriche",
		ErrSealedBackupKeyDuplicate: "Ein Backup-Schlüssel mit dieser ID existiert bereits; wähle eine andere ID",
		ErrSealedBackupKeyFailed:    "Der Backup-Schlüssel konnte nicht gespeichert oder gelesen werden",
		ErrSealedStorageModeInvalid: "Der Speichermodus muss plain sein, oder tpm mit dem Stammordner /var/lib/mcharbor-sealed oder einem Ordner direkt darunter",
		ErrSealedStorageFailed:      "Die Einstellung für versiegelten Speicher konnte nicht gespeichert oder gelesen werden",
	},
	i18n.ES: {
		ErrSealedPathInvalid:        "La ruta debe indicar un archivo dentro del volumen sellado",
		ErrSealedViewRateLimited:    "Demasiadas vistas de archivos sellados en la última hora; inténtalo más tarde",
		ErrSealedViewFailed:         "No se pudieron leer los archivos sellados",
		ErrSealedBackupKeyInvalid:   "La frase de contraseña de copia necesita al menos 12 caracteres, y un id de clave solo letras, dígitos, puntos, guiones y guiones bajos",
		ErrSealedBackupKeyDuplicate: "Ya existe una clave de copia con este id; elige otro id",
		ErrSealedBackupKeyFailed:    "No se pudo guardar ni leer la clave de copia",
		ErrSealedStorageModeInvalid: "El modo de almacenamiento debe ser plain, o tpm con la raíz /var/lib/mcharbor-sealed o una carpeta justo debajo",
		ErrSealedStorageFailed:      "No se pudo guardar ni leer la configuración del almacenamiento sellado",
	},
	i18n.FR: {
		ErrSealedPathInvalid:        "Le chemin doit désigner un fichier du volume scellé",
		ErrSealedViewRateLimited:    "Trop de consultations de fichiers scellés au cours de la dernière heure ; réessayez plus tard",
		ErrSealedViewFailed:         "Les fichiers scellés n'ont pas pu être lus",
		ErrSealedBackupKeyInvalid:   "La phrase secrète de sauvegarde doit compter au moins 12 caractères, et un identifiant de clé uniquement des lettres, chiffres, points, tirets et tirets bas",
		ErrSealedBackupKeyDuplicate: "Une clé de sauvegarde avec cet identifiant existe déjà ; choisissez-en un autre",
		ErrSealedBackupKeyFailed:    "La clé de sauvegarde n'a pas pu être enregistrée ou lue",
		ErrSealedStorageModeInvalid: "Le mode de stockage doit être plain, ou tpm avec la racine /var/lib/mcharbor-sealed ou un dossier juste en dessous",
		ErrSealedStorageFailed:      "Le réglage du stockage scellé n'a pas pu être enregistré ou lu",
	},
	i18n.PT: {
		ErrSealedPathInvalid:        "O caminho deve indicar um arquivo dentro do volume selado",
		ErrSealedViewRateLimited:    "Muitas visualizações de arquivos selados na última hora; tente novamente mais tarde",
		ErrSealedViewFailed:         "Não foi possível ler os arquivos selados",
		ErrSealedBackupKeyInvalid:   "A frase secreta de backup precisa de pelo menos 12 caracteres, e um id de chave apenas letras, dígitos, pontos, hífens e sublinhados",
		ErrSealedBackupKeyDuplicate: "Já existe uma chave de backup com este id; escolha outro id",
		ErrSealedBackupKeyFailed:    "Não foi possível salvar ou ler a chave de backup",
		ErrSealedStorageModeInvalid: "O modo de armazenamento deve ser plain, ou tpm com a raiz /var/lib/mcharbor-sealed ou uma pasta logo abaixo",
		ErrSealedStorageFailed:      "Não foi possível salvar ou ler a configuração do armazenamento selado",
	},
}
