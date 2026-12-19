// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes of folders and their grants, tags, expiry, rotation reminders and bulk edits.
const (
	ErrSecretFolderDenied    i18n.MsgCode = "err.secret.folder_denied"
	ErrSecretFolderInvalid   i18n.MsgCode = "err.secret.folder_invalid"
	ErrSecretFolderNotEmpty  i18n.MsgCode = "err.secret.folder_not_empty"
	ErrSecretFolderExists    i18n.MsgCode = "err.secret.folder_exists"
	ErrSecretFolderNotFound  i18n.MsgCode = "err.secret.folder_not_found"
	ErrSecretFolderFailed    i18n.MsgCode = "err.secret.folder_failed"
	ErrSecretGrantInvalid    i18n.MsgCode = "err.secret.grant_invalid"
	ErrSecretTagInvalid      i18n.MsgCode = "err.secret.tag_invalid"
	ErrSecretExpiryInvalid   i18n.MsgCode = "err.secret.expiry_invalid"
	ErrSecretRotationInvalid i18n.MsgCode = "err.secret.rotation_invalid"
	ErrSecretBulkInvalid     i18n.MsgCode = "err.secret.bulk_invalid"
	ErrSecretBulkFailed      i18n.MsgCode = "err.secret.bulk_failed"
	MsgSecretFolderCreated   i18n.MsgCode = "msg.secret.folder_created"
	MsgSecretFolderDeleted   i18n.MsgCode = "msg.secret.folder_deleted"
	MsgSecretGrantsSaved     i18n.MsgCode = "msg.secret.grants_saved"
)

// folderMessages holds the six translations of every code above.
var folderMessages = i18n.Messages{
	i18n.EN: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		ErrSecretFolderDenied:    "This secret's folder does not grant you that action; ask an administrator to change the folder's access",
		ErrSecretFolderInvalid:   "A folder path has at most four levels of letters, digits, spaces, dots, dashes and underscores, 64 characters in all",
		ErrSecretFolderNotEmpty:  "Only an empty folder can be deleted; move its secrets and subfolders out first",
		ErrSecretFolderExists:    "A folder with that path already exists",
		ErrSecretFolderNotFound:  "Folder not found",
		ErrSecretFolderFailed:    "Failed to change the folder",
		ErrSecretGrantInvalid:    "Each folder grant names an existing role or user and one of view, use, manage or reveal",
		ErrSecretTagInvalid:      "A tag is lowercase letters, digits, dots, dashes and underscores, at most 32 characters, and a secret has at most 10",
		ErrSecretExpiryInvalid:   "The expiry date is not a valid date",
		ErrSecretRotationInvalid: "The rotation interval is between 1 and 3650 days",
		ErrSecretBulkInvalid:     "Select between 1 and 500 secrets and a folder or tag change",
		ErrSecretBulkFailed:      "Failed to update the selected secrets",
		MsgSecretFolderCreated:   "Folder created",
		MsgSecretFolderDeleted:   "Folder deleted",
		MsgSecretGrantsSaved:     "Folder access saved",
	},
	i18n.NL: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		ErrSecretFolderDenied:    "De map van dit secret geeft je die actie niet; vraag een beheerder de toegang van de map aan te passen",
		ErrSecretFolderInvalid:   "Een mappad heeft hoogstens vier niveaus van letters, cijfers, spaties, punten, streepjes en underscores, samen 64 tekens",
		ErrSecretFolderNotEmpty:  "Alleen een lege map kan worden verwijderd; verplaats eerst de secrets en submappen",
		ErrSecretFolderExists:    "Er bestaat al een map met dat pad",
		ErrSecretFolderNotFound:  "Map niet gevonden",
		ErrSecretFolderFailed:    "Kon de map niet wijzigen",
		ErrSecretGrantInvalid:    "Elke maptoegang noemt een bestaande rol of gebruiker en een van bekijken, gebruiken, beheren of tonen",
		ErrSecretTagInvalid:      "Een tag bestaat uit kleine letters, cijfers, punten, streepjes en underscores, hoogstens 32 tekens, en een secret heeft er hoogstens 10",
		ErrSecretExpiryInvalid:   "De vervaldatum is geen geldige datum",
		ErrSecretRotationInvalid: "Het rotatie-interval ligt tussen 1 en 3650 dagen",
		ErrSecretBulkInvalid:     "Selecteer 1 tot 500 secrets en een map- of tagwijziging",
		ErrSecretBulkFailed:      "Kon de geselecteerde secrets niet bijwerken",
		MsgSecretFolderCreated:   "Map aangemaakt",
		MsgSecretFolderDeleted:   "Map verwijderd",
		MsgSecretGrantsSaved:     "Maptoegang opgeslagen",
	},
	i18n.DE: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		ErrSecretFolderDenied:    "Der Ordner dieses Secrets erlaubt Ihnen diese Aktion nicht; bitten Sie einen Administrator, den Ordnerzugriff zu ändern",
		ErrSecretFolderInvalid:   "Ein Ordnerpfad hat höchstens vier Ebenen aus Buchstaben, Ziffern, Leerzeichen, Punkten, Bindestrichen und Unterstrichen, insgesamt 64 Zeichen",
		ErrSecretFolderNotEmpty:  "Nur ein leerer Ordner kann gelöscht werden; verschieben Sie zuerst seine Secrets und Unterordner",
		ErrSecretFolderExists:    "Ein Ordner mit diesem Pfad existiert bereits",
		ErrSecretFolderNotFound:  "Ordner nicht gefunden",
		ErrSecretFolderFailed:    "Der Ordner konnte nicht geändert werden",
		ErrSecretGrantInvalid:    "Jede Ordnerfreigabe nennt eine vorhandene Rolle oder einen Benutzer und eine der Aktionen Anzeigen, Verwenden, Verwalten oder Offenlegen",
		ErrSecretTagInvalid:      "Ein Tag besteht aus Kleinbuchstaben, Ziffern, Punkten, Bindestrichen und Unterstrichen, höchstens 32 Zeichen, und ein Secret hat höchstens 10",
		ErrSecretExpiryInvalid:   "Das Ablaufdatum ist kein gültiges Datum",
		ErrSecretRotationInvalid: "Das Rotationsintervall liegt zwischen 1 und 3650 Tagen",
		ErrSecretBulkInvalid:     "Wählen Sie 1 bis 500 Secrets und eine Ordner- oder Tag-Änderung",
		ErrSecretBulkFailed:      "Die ausgewählten Secrets konnten nicht aktualisiert werden",
		MsgSecretFolderCreated:   "Ordner erstellt",
		MsgSecretFolderDeleted:   "Ordner gelöscht",
		MsgSecretGrantsSaved:     "Ordnerzugriff gespeichert",
	},
	i18n.ES: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		ErrSecretFolderDenied:    "La carpeta de este secreto no le concede esa acción; pida a un administrador que cambie el acceso de la carpeta",
		ErrSecretFolderInvalid:   "Una ruta de carpeta tiene como máximo cuatro niveles de letras, dígitos, espacios, puntos, guiones y guiones bajos, 64 caracteres en total",
		ErrSecretFolderNotEmpty:  "Solo se puede borrar una carpeta vacía; mueva antes sus secretos y subcarpetas",
		ErrSecretFolderExists:    "Ya existe una carpeta con esa ruta",
		ErrSecretFolderNotFound:  "Carpeta no encontrada",
		ErrSecretFolderFailed:    "No se pudo cambiar la carpeta",
		ErrSecretGrantInvalid:    "Cada concesión de carpeta nombra un rol o usuario existente y una de ver, usar, gestionar o revelar",
		ErrSecretTagInvalid:      "Una etiqueta son minúsculas, dígitos, puntos, guiones y guiones bajos, como máximo 32 caracteres, y un secreto tiene como máximo 10",
		ErrSecretExpiryInvalid:   "La fecha de caducidad no es una fecha válida",
		ErrSecretRotationInvalid: "El intervalo de rotación está entre 1 y 3650 días",
		ErrSecretBulkInvalid:     "Seleccione entre 1 y 500 secretos y un cambio de carpeta o de etiquetas",
		ErrSecretBulkFailed:      "No se pudieron actualizar los secretos seleccionados",
		MsgSecretFolderCreated:   "Carpeta creada",
		MsgSecretFolderDeleted:   "Carpeta borrada",
		MsgSecretGrantsSaved:     "Acceso a la carpeta guardado",
	},
	i18n.FR: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		ErrSecretFolderDenied:    "Le dossier de ce secret ne vous accorde pas cette action ; demandez à un administrateur de modifier l'accès du dossier",
		ErrSecretFolderInvalid:   "Un chemin de dossier compte au plus quatre niveaux de lettres, chiffres, espaces, points, tirets et soulignés, 64 caractères en tout",
		ErrSecretFolderNotEmpty:  "Seul un dossier vide peut être supprimé ; déplacez d'abord ses secrets et sous-dossiers",
		ErrSecretFolderExists:    "Un dossier avec ce chemin existe déjà",
		ErrSecretFolderNotFound:  "Dossier introuvable",
		ErrSecretFolderFailed:    "Impossible de modifier le dossier",
		ErrSecretGrantInvalid:    "Chaque accès de dossier nomme un rôle ou un utilisateur existant et l'une des actions voir, utiliser, gérer ou révéler",
		ErrSecretTagInvalid:      "Une étiquette se compose de minuscules, chiffres, points, tirets et soulignés, 32 caractères au plus, et un secret en a 10 au plus",
		ErrSecretExpiryInvalid:   "La date d'expiration n'est pas une date valide",
		ErrSecretRotationInvalid: "L'intervalle de rotation est compris entre 1 et 3650 jours",
		ErrSecretBulkInvalid:     "Sélectionnez de 1 à 500 secrets et un changement de dossier ou d'étiquettes",
		ErrSecretBulkFailed:      "Impossible de mettre à jour les secrets sélectionnés",
		MsgSecretFolderCreated:   "Dossier créé",
		MsgSecretFolderDeleted:   "Dossier supprimé",
		MsgSecretGrantsSaved:     "Accès au dossier enregistré",
	},
	i18n.PT: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		ErrSecretFolderDenied:    "A pasta deste segredo não lhe concede essa ação; peça a um administrador que altere o acesso da pasta",
		ErrSecretFolderInvalid:   "Um caminho de pasta tem no máximo quatro níveis de letras, dígitos, espaços, pontos, hífenes e sublinhados, 64 caracteres no total",
		ErrSecretFolderNotEmpty:  "Só uma pasta vazia pode ser eliminada; mova primeiro os seus segredos e subpastas",
		ErrSecretFolderExists:    "Já existe uma pasta com esse caminho",
		ErrSecretFolderNotFound:  "Pasta não encontrada",
		ErrSecretFolderFailed:    "Não foi possível alterar a pasta",
		ErrSecretGrantInvalid:    "Cada concessão de pasta indica uma função ou utilizador existente e uma de ver, usar, gerir ou revelar",
		ErrSecretTagInvalid:      "Uma etiqueta tem minúsculas, dígitos, pontos, hífenes e sublinhados, no máximo 32 caracteres, e um segredo tem no máximo 10",
		ErrSecretExpiryInvalid:   "A data de expiração não é uma data válida",
		ErrSecretRotationInvalid: "O intervalo de rotação está entre 1 e 3650 dias",
		ErrSecretBulkInvalid:     "Selecione entre 1 e 500 segredos e uma alteração de pasta ou de etiquetas",
		ErrSecretBulkFailed:      "Não foi possível atualizar os segredos selecionados",
		MsgSecretFolderCreated:   "Pasta criada",
		MsgSecretFolderDeleted:   "Pasta eliminada",
		MsgSecretGrantsSaved:     "Acesso à pasta guardado",
	},
}
