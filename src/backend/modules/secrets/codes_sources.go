// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes of the external-source half of the vault.
const (
	ErrSecretSourceInvalid            i18n.MsgCode = "err.secret_source.invalid"
	ErrSecretSourceCredentialsInline  i18n.MsgCode = "err.secret_source.credentials_inline"
	ErrSecretSourceCredentialsMissing i18n.MsgCode = "err.secret_source.credentials_missing"
	ErrSecretSourceNotFound           i18n.MsgCode = "err.secret_source.not_found"
	ErrSecretSourceDuplicate          i18n.MsgCode = "err.secret_source.duplicate"
	ErrSecretSourceSaveFailed         i18n.MsgCode = "err.secret_source.save_failed"
	ErrSecretSourceListFailed         i18n.MsgCode = "err.secret_source.list_failed"
	ErrSecretSourceDeleteFailed       i18n.MsgCode = "err.secret_source.delete_failed"
	ErrSecretSourceNotCopy            i18n.MsgCode = "err.secret_source.not_copy"
	ErrSecretSourceUnavailable        i18n.MsgCode = "err.secret_source.unavailable"
	ErrSecretSourceTimeout            i18n.MsgCode = "err.secret_source.timeout"
	ErrSecretSourceDenied             i18n.MsgCode = "err.secret_source.denied"
	ErrSecretSourceRefNotFound        i18n.MsgCode = "err.secret_source.ref_not_found"
	ErrSecretSourceFetchFailed        i18n.MsgCode = "err.secret_source.fetch_failed"
	MsgSecretSourceDeleted            i18n.MsgCode = "msg.secret_source.deleted"
)

// sourceMessages holds the six translations of every code above.
var sourceMessages = i18n.Messages{
	i18n.EN: { //nolint:gosec // G101: message text keyed by secret-source codes, not a credential
		ErrSecretSourceInvalid:            "The external source is not valid: check its name, provider, mode and cache time",
		ErrSecretSourceCredentialsInline:  "A source's login must be a vault secret. Remove tokens and passwords from its settings",
		ErrSecretSourceCredentialsMissing: "Choose the vault secret that holds this source's login",
		ErrSecretSourceNotFound:           "External source not found",
		ErrSecretSourceDuplicate:          "An external source with that name already exists",
		ErrSecretSourceSaveFailed:         "Failed to save the external source",
		ErrSecretSourceListFailed:         "Failed to list external sources",
		ErrSecretSourceDeleteFailed:       "Failed to delete the external source",
		ErrSecretSourceNotCopy:            "Only a source that copies into the vault has copies to refresh",
		ErrSecretSourceUnavailable:        "No installed plugin serves this source's provider",
		ErrSecretSourceTimeout:            "The external source did not answer within 10 seconds",
		ErrSecretSourceDenied:             "The external source refused the request; check its login and permissions",
		ErrSecretSourceRefNotFound:        "The external source has no secret at that path or field",
		ErrSecretSourceFetchFailed:        "Failed to fetch the secret from the external source",
		MsgSecretSourceDeleted:            "External source deleted",
	},
	i18n.NL: { //nolint:gosec // G101: message text keyed by secret-source codes, not a credential
		ErrSecretSourceInvalid:            "De externe bron is ongeldig: controleer naam, provider, modus en cachetijd",
		ErrSecretSourceCredentialsInline:  "De aanmelding van een bron moet een kluisgeheim zijn. Verwijder tokens en wachtwoorden uit de instellingen",
		ErrSecretSourceCredentialsMissing: "Kies het kluisgeheim met de aanmelding van deze bron",
		ErrSecretSourceNotFound:           "Externe bron niet gevonden",
		ErrSecretSourceDuplicate:          "Er bestaat al een externe bron met die naam",
		ErrSecretSourceSaveFailed:         "Opslaan van de externe bron mislukt",
		ErrSecretSourceListFailed:         "Ophalen van de externe bronnen mislukt",
		ErrSecretSourceDeleteFailed:       "Verwijderen van de externe bron mislukt",
		ErrSecretSourceNotCopy:            "Alleen een bron die naar de kluis kopieert heeft kopieën om te vernieuwen",
		ErrSecretSourceUnavailable:        "Geen geïnstalleerde plugin bedient de provider van deze bron",
		ErrSecretSourceTimeout:            "De externe bron antwoordde niet binnen 10 seconden",
		ErrSecretSourceDenied:             "De externe bron weigerde het verzoek; controleer aanmelding en rechten",
		ErrSecretSourceRefNotFound:        "De externe bron heeft geen geheim op dat pad of veld",
		ErrSecretSourceFetchFailed:        "Ophalen van het geheim uit de externe bron mislukt",
		MsgSecretSourceDeleted:            "Externe bron verwijderd",
	},
	i18n.DE: { //nolint:gosec // G101: message text keyed by secret-source codes, not a credential
		ErrSecretSourceInvalid:            "Die externe Quelle ist ungültig: Name, Anbieter, Modus und Cache-Dauer prüfen",
		ErrSecretSourceCredentialsInline:  "Die Anmeldung einer Quelle muss ein Tresor-Geheimnis sein. Entfernen Sie Tokens und Passwörter aus den Einstellungen",
		ErrSecretSourceCredentialsMissing: "Wählen Sie das Tresor-Geheimnis mit der Anmeldung dieser Quelle",
		ErrSecretSourceNotFound:           "Externe Quelle nicht gefunden",
		ErrSecretSourceDuplicate:          "Eine externe Quelle mit diesem Namen existiert bereits",
		ErrSecretSourceSaveFailed:         "Speichern der externen Quelle fehlgeschlagen",
		ErrSecretSourceListFailed:         "Auflisten der externen Quellen fehlgeschlagen",
		ErrSecretSourceDeleteFailed:       "Löschen der externen Quelle fehlgeschlagen",
		ErrSecretSourceNotCopy:            "Nur eine Quelle, die in den Tresor kopiert, hat Kopien zum Aktualisieren",
		ErrSecretSourceUnavailable:        "Kein installiertes Plugin bedient den Anbieter dieser Quelle",
		ErrSecretSourceTimeout:            "Die externe Quelle hat nicht innerhalb von 10 Sekunden geantwortet",
		ErrSecretSourceDenied:             "Die externe Quelle hat die Anfrage abgelehnt; Anmeldung und Berechtigungen prüfen",
		ErrSecretSourceRefNotFound:        "Die externe Quelle hat unter diesem Pfad oder Feld kein Geheimnis",
		ErrSecretSourceFetchFailed:        "Abrufen des Geheimnisses aus der externen Quelle fehlgeschlagen",
		MsgSecretSourceDeleted:            "Externe Quelle gelöscht",
	},
	i18n.ES: { //nolint:gosec // G101: message text keyed by secret-source codes, not a credential
		ErrSecretSourceInvalid:            "La fuente externa no es válida: revise su nombre, proveedor, modo y tiempo de caché",
		ErrSecretSourceCredentialsInline:  "El inicio de sesión de una fuente debe ser un secreto del almacén. Quite tokens y contraseñas de su configuración",
		ErrSecretSourceCredentialsMissing: "Elija el secreto del almacén que contiene el inicio de sesión de esta fuente",
		ErrSecretSourceNotFound:           "Fuente externa no encontrada",
		ErrSecretSourceDuplicate:          "Ya existe una fuente externa con ese nombre",
		ErrSecretSourceSaveFailed:         "No se pudo guardar la fuente externa",
		ErrSecretSourceListFailed:         "No se pudieron listar las fuentes externas",
		ErrSecretSourceDeleteFailed:       "No se pudo eliminar la fuente externa",
		ErrSecretSourceNotCopy:            "Solo una fuente que copia en el almacén tiene copias que actualizar",
		ErrSecretSourceUnavailable:        "Ningún plugin instalado atiende al proveedor de esta fuente",
		ErrSecretSourceTimeout:            "La fuente externa no respondió en 10 segundos",
		ErrSecretSourceDenied:             "La fuente externa rechazó la solicitud; revise su inicio de sesión y permisos",
		ErrSecretSourceRefNotFound:        "La fuente externa no tiene ningún secreto en esa ruta o campo",
		ErrSecretSourceFetchFailed:        "No se pudo obtener el secreto de la fuente externa",
		MsgSecretSourceDeleted:            "Fuente externa eliminada",
	},
	i18n.FR: { //nolint:gosec // G101: message text keyed by secret-source codes, not a credential
		ErrSecretSourceInvalid:            "La source externe n'est pas valide : vérifiez son nom, son fournisseur, son mode et sa durée de cache",
		ErrSecretSourceCredentialsInline:  "L'identifiant d'une source doit être un secret du coffre. Retirez jetons et mots de passe de ses réglages",
		ErrSecretSourceCredentialsMissing: "Choisissez le secret du coffre qui contient l'identifiant de cette source",
		ErrSecretSourceNotFound:           "Source externe introuvable",
		ErrSecretSourceDuplicate:          "Une source externe portant ce nom existe déjà",
		ErrSecretSourceSaveFailed:         "Échec de l'enregistrement de la source externe",
		ErrSecretSourceListFailed:         "Échec de la liste des sources externes",
		ErrSecretSourceDeleteFailed:       "Échec de la suppression de la source externe",
		ErrSecretSourceNotCopy:            "Seule une source qui copie dans le coffre a des copies à actualiser",
		ErrSecretSourceUnavailable:        "Aucun plugin installé ne sert le fournisseur de cette source",
		ErrSecretSourceTimeout:            "La source externe n'a pas répondu dans les 10 secondes",
		ErrSecretSourceDenied:             "La source externe a refusé la requête ; vérifiez son identifiant et ses droits",
		ErrSecretSourceRefNotFound:        "La source externe n'a aucun secret à ce chemin ou ce champ",
		ErrSecretSourceFetchFailed:        "Échec de la récupération du secret depuis la source externe",
		MsgSecretSourceDeleted:            "Source externe supprimée",
	},
	i18n.PT: { //nolint:gosec // G101: message text keyed by secret-source codes, not a credential
		ErrSecretSourceInvalid:            "A origem externa não é válida: verifique o nome, o fornecedor, o modo e o tempo de cache",
		ErrSecretSourceCredentialsInline:  "O início de sessão de uma origem tem de ser um segredo do cofre. Remova tokens e palavras-passe das definições",
		ErrSecretSourceCredentialsMissing: "Escolha o segredo do cofre com o início de sessão desta origem",
		ErrSecretSourceNotFound:           "Origem externa não encontrada",
		ErrSecretSourceDuplicate:          "Já existe uma origem externa com esse nome",
		ErrSecretSourceSaveFailed:         "Falha ao guardar a origem externa",
		ErrSecretSourceListFailed:         "Falha ao listar as origens externas",
		ErrSecretSourceDeleteFailed:       "Falha ao eliminar a origem externa",
		ErrSecretSourceNotCopy:            "Só uma origem que copia para o cofre tem cópias para atualizar",
		ErrSecretSourceUnavailable:        "Nenhum plugin instalado serve o fornecedor desta origem",
		ErrSecretSourceTimeout:            "A origem externa não respondeu em 10 segundos",
		ErrSecretSourceDenied:             "A origem externa recusou o pedido; verifique o início de sessão e as permissões",
		ErrSecretSourceRefNotFound:        "A origem externa não tem nenhum segredo nesse caminho ou campo",
		ErrSecretSourceFetchFailed:        "Falha ao obter o segredo da origem externa",
		MsgSecretSourceDeleted:            "Origem externa eliminada",
	},
}
