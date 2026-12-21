// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrSecretNotFound          i18n.MsgCode = "err.secret.not_found"
	ErrSecretNameInvalid       i18n.MsgCode = "err.secret.name_invalid"
	ErrSecretValueSealed       i18n.MsgCode = "err.secret.value_sealed"
	ErrSecretDuplicate         i18n.MsgCode = "err.secret.duplicate"
	ErrSecretInUse             i18n.MsgCode = "err.secret.in_use"
	ErrSecretLinkedInUse       i18n.MsgCode = "err.secret.linked_in_use"
	ErrSecretLinkedScope       i18n.MsgCode = "err.secret.linked_scope_change"
	ErrSecretSystemImmutable   i18n.MsgCode = "err.secret.system_immutable"
	ErrSecretGlobalDenied      i18n.MsgCode = "err.secret.global_denied"
	ErrSecretCreateFailed      i18n.MsgCode = "err.secret.create_failed"
	ErrSecretRotateFailed      i18n.MsgCode = "err.secret.rotate_failed"
	ErrSecretDeleteFailed      i18n.MsgCode = "err.secret.delete_failed"
	ErrSecretRevealFailed      i18n.MsgCode = "err.secret.reveal_failed"
	ErrSecretRevealReason      i18n.MsgCode = "err.secret.reveal_reason"
	ErrSecretRevealRateLimited i18n.MsgCode = "err.secret.reveal_rate_limited"
	ErrSecretListFailed        i18n.MsgCode = "err.secret.list_failed"
	ErrSecretRollbackFailed    i18n.MsgCode = "err.secret.rollback_failed"
	ErrSecretGenerateFailed    i18n.MsgCode = "err.secret.generate_failed"
	ErrSecretImpactFailed      i18n.MsgCode = "err.secret.impact_failed"
	ErrSecretApplyFailed       i18n.MsgCode = "err.secret.apply_failed"
	ErrSecretPruneFailed       i18n.MsgCode = "err.secret.prune_failed"
	MsgSecretDeleted           i18n.MsgCode = "msg.secret.deleted"
)

// vaultMessages holds the six translations of every code above.
var vaultMessages = i18n.Messages{
	i18n.EN: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		ErrSecretNotFound:          "Secret not found",
		ErrSecretNameInvalid:       "Secret names must be uppercase letters, digits and underscores, starting with a letter",
		ErrSecretValueSealed:       "This value is already encrypted McHarbor data. Enter the secret itself, not a stored ciphertext",
		ErrSecretDuplicate:         "A secret with that name already exists at this scope",
		ErrSecretInUse:             "This secret is still referenced; remove the references or force the deletion",
		ErrSecretLinkedInUse:       "This secret is linked by a credential field; unlink it there first. Forcing does not apply",
		ErrSecretLinkedScope:       "This secret is linked by a credential field, so its scope cannot change; unlink it there first",
		ErrSecretSystemImmutable:   "This secret is managed by McHarbor and cannot be changed here",
		ErrSecretGlobalDenied:      "Creating or changing a global secret requires the secrets.manage_global permission",
		ErrSecretCreateFailed:      "Failed to create secret",
		ErrSecretRotateFailed:      "Failed to rotate secret",
		ErrSecretDeleteFailed:      "Failed to delete secret",
		ErrSecretRevealFailed:      "Failed to reveal secret",
		ErrSecretRevealReason:      "A reason of at least 10 characters is required to reveal a secret",
		ErrSecretRevealRateLimited: "Too many reveals in the last hour; try again later",
		ErrSecretListFailed:        "Failed to list secrets",
		ErrSecretRollbackFailed:    "Failed to roll back secret",
		ErrSecretGenerateFailed:    "Failed to generate a secret value",
		ErrSecretImpactFailed:      "Could not work out what this secret affects",
		ErrSecretApplyFailed:       "Could not apply the rotation to every resource; some still run the old value",
		ErrSecretPruneFailed:       "Could not clean up the references of this secret",
		MsgSecretDeleted:           "Secret deleted",
	},
	i18n.NL: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		ErrSecretNotFound:          "Secret niet gevonden",
		ErrSecretNameInvalid:       "Secretnamen bestaan uit hoofdletters, cijfers en underscores en beginnen met een letter",
		ErrSecretValueSealed:       "Deze waarde is al versleutelde McHarbor-data. Voer het geheim zelf in, niet een opgeslagen versleutelde waarde",
		ErrSecretDuplicate:         "Er bestaat al een secret met die naam binnen dit bereik",
		ErrSecretInUse:             "Dit secret wordt nog gebruikt; verwijder de verwijzingen of forceer het verwijderen",
		ErrSecretLinkedInUse:       "Dit secret is gekoppeld aan een inlogveld; ontkoppel het daar eerst. Forceren is hier niet mogelijk",
		ErrSecretLinkedScope:       "Dit secret is gekoppeld aan een inlogveld, dus het bereik kan niet veranderen; ontkoppel het daar eerst",
		ErrSecretSystemImmutable:   "Dit secret wordt door McHarbor beheerd en kan hier niet worden gewijzigd",
		ErrSecretGlobalDenied:      "Een globaal secret aanmaken of wijzigen vereist de rechten secrets.manage_global",
		ErrSecretCreateFailed:      "Kan secret niet aanmaken",
		ErrSecretRotateFailed:      "Kan secret niet roteren",
		ErrSecretDeleteFailed:      "Kan secret niet verwijderen",
		ErrSecretRevealFailed:      "Kan secret niet tonen",
		ErrSecretRevealReason:      "Een reden van minimaal 10 tekens is vereist om een secret te tonen",
		ErrSecretRevealRateLimited: "Te veel onthullingen in het afgelopen uur; probeer het later opnieuw",
		ErrSecretListFailed:        "Kan secrets niet ophalen",
		ErrSecretRollbackFailed:    "Kan secret niet terugdraaien",
		ErrSecretGenerateFailed:    "Kan geen secretwaarde genereren",
		ErrSecretImpactFailed:      "Kan niet bepalen wat dit secret beïnvloedt",
		ErrSecretApplyFailed:       "Kon de rotatie niet op elke resource toepassen; sommige draaien nog de oude waarde",
		ErrSecretPruneFailed:       "Kan de verwijzingen van dit secret niet opruimen",
		MsgSecretDeleted:           "Secret verwijderd",
	},
	i18n.DE: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		ErrSecretNotFound:          "Secret nicht gefunden",
		ErrSecretNameInvalid:       "Secret-Namen bestehen aus Großbuchstaben, Ziffern und Unterstrichen und beginnen mit einem Buchstaben",
		ErrSecretValueSealed:       "Dieser Wert ist bereits verschlüsselte McHarbor-Daten. Geben Sie das Secret selbst ein, nicht einen gespeicherten Chiffretext",
		ErrSecretDuplicate:         "Ein Secret mit diesem Namen existiert in diesem Gültigkeitsbereich bereits",
		ErrSecretInUse:             "Dieses Secret wird noch referenziert; entfernen Sie die Referenzen oder erzwingen Sie das Löschen",
		ErrSecretLinkedInUse:       "Dieses Secret ist mit einem Zugangsdatenfeld verknüpft; lösen Sie die Verknüpfung dort zuerst. Erzwingen ist hier nicht möglich",
		ErrSecretLinkedScope:       "Dieses Secret ist mit einem Zugangsdatenfeld verknüpft, daher kann sich sein Geltungsbereich nicht ändern; lösen Sie die Verknüpfung dort zuerst",
		ErrSecretSystemImmutable:   "Dieses Secret wird von McHarbor verwaltet und kann hier nicht geändert werden",
		ErrSecretGlobalDenied:      "Das Anlegen oder Ändern eines globalen Secrets erfordert die Berechtigung secrets.manage_global",
		ErrSecretCreateFailed:      "Secret konnte nicht angelegt werden",
		ErrSecretRotateFailed:      "Secret konnte nicht rotiert werden",
		ErrSecretDeleteFailed:      "Secret konnte nicht gelöscht werden",
		ErrSecretRevealFailed:      "Secret konnte nicht angezeigt werden",
		ErrSecretRevealReason:      "Zum Anzeigen eines Secrets ist eine Begründung mit mindestens 10 Zeichen erforderlich",
		ErrSecretRevealRateLimited: "Zu viele Anzeigen in der letzten Stunde; bitte später erneut versuchen",
		ErrSecretListFailed:        "Secrets konnten nicht geladen werden",
		ErrSecretRollbackFailed:    "Secret konnte nicht zurückgesetzt werden",
		ErrSecretGenerateFailed:    "Es konnte kein Secret-Wert erzeugt werden",
		ErrSecretImpactFailed:      "Es konnte nicht ermittelt werden, was dieses Secret betrifft",
		ErrSecretApplyFailed:       "Die Rotation konnte nicht auf jede Ressource angewendet werden; einige laufen noch mit dem alten Wert",
		ErrSecretPruneFailed:       "Die Referenzen dieses Secrets konnten nicht bereinigt werden",
		MsgSecretDeleted:           "Secret gelöscht",
	},
	i18n.ES: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		ErrSecretNotFound:          "Secreto no encontrado",
		ErrSecretNameInvalid:       "Los nombres de secreto deben usar mayúsculas, dígitos y guiones bajos, empezando por una letra",
		ErrSecretValueSealed:       "Este valor ya son datos cifrados de McHarbor. Introduzca el secreto en sí, no un texto cifrado guardado",
		ErrSecretDuplicate:         "Ya existe un secreto con ese nombre en este ámbito",
		ErrSecretInUse:             "Este secreto todavía está referenciado; elimine las referencias o fuerce el borrado",
		ErrSecretLinkedInUse:       "Este secreto está vinculado a un campo de credenciales; desvincúlelo allí primero. Forzar no se aplica",
		ErrSecretLinkedScope:       "Este secreto está vinculado a un campo de credenciales, por lo que su ámbito no puede cambiar; desvincúlelo allí primero",
		ErrSecretSystemImmutable:   "Este secreto lo gestiona McHarbor y no se puede cambiar aquí",
		ErrSecretGlobalDenied:      "Crear o cambiar un secreto global requiere el permiso secrets.manage_global",
		ErrSecretCreateFailed:      "No se pudo crear el secreto",
		ErrSecretRotateFailed:      "No se pudo rotar el secreto",
		ErrSecretDeleteFailed:      "No se pudo eliminar el secreto",
		ErrSecretRevealFailed:      "No se pudo revelar el secreto",
		ErrSecretRevealReason:      "Se requiere un motivo de al menos 10 caracteres para revelar un secreto",
		ErrSecretRevealRateLimited: "Demasiadas revelaciones en la última hora; inténtelo más tarde",
		ErrSecretListFailed:        "No se pudieron listar los secretos",
		ErrSecretRollbackFailed:    "No se pudo revertir el secreto",
		ErrSecretGenerateFailed:    "No se pudo generar un valor de secreto",
		ErrSecretImpactFailed:      "No se pudo determinar a qué afecta este secreto",
		ErrSecretApplyFailed:       "No se pudo aplicar la rotación a todos los recursos; algunos siguen con el valor anterior",
		ErrSecretPruneFailed:       "No se pudieron limpiar las referencias de este secreto",
		MsgSecretDeleted:           "Secreto eliminado",
	},
	i18n.FR: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		ErrSecretNotFound:          "Secret introuvable",
		ErrSecretNameInvalid:       "Les noms de secret doivent être en majuscules, chiffres et tirets bas, en commençant par une lettre",
		ErrSecretValueSealed:       "Cette valeur est déjà une donnée chiffrée de McHarbor. Saisissez le secret lui-même, pas un texte chiffré enregistré",
		ErrSecretDuplicate:         "Un secret portant ce nom existe déjà dans cette portée",
		ErrSecretInUse:             "Ce secret est encore référencé ; supprimez les références ou forcez la suppression",
		ErrSecretLinkedInUse:       "Ce secret est lié à un champ d'identifiants ; déliez-le d'abord à cet endroit. Le forçage ne s'applique pas",
		ErrSecretLinkedScope:       "Ce secret est lié à un champ d'identifiants, sa portée ne peut donc pas changer ; déliez-le d'abord à cet endroit",
		ErrSecretSystemImmutable:   "Ce secret est géré par McHarbor et ne peut pas être modifié ici",
		ErrSecretGlobalDenied:      "Créer ou modifier un secret global nécessite la permission secrets.manage_global",
		ErrSecretCreateFailed:      "Échec de la création du secret",
		ErrSecretRotateFailed:      "Échec de la rotation du secret",
		ErrSecretDeleteFailed:      "Échec de la suppression du secret",
		ErrSecretRevealFailed:      "Échec de la révélation du secret",
		ErrSecretRevealReason:      "Une justification d'au moins 10 caractères est requise pour révéler un secret",
		ErrSecretRevealRateLimited: "Trop de révélations durant la dernière heure ; réessayez plus tard",
		ErrSecretListFailed:        "Échec du chargement des secrets",
		ErrSecretRollbackFailed:    "Échec du retour en arrière du secret",
		ErrSecretGenerateFailed:    "Échec de la génération d'une valeur de secret",
		ErrSecretImpactFailed:      "Impossible de déterminer ce que ce secret affecte",
		ErrSecretApplyFailed:       "Impossible d'appliquer la rotation à toutes les ressources ; certaines utilisent encore l'ancienne valeur",
		ErrSecretPruneFailed:       "Impossible de nettoyer les références de ce secret",
		MsgSecretDeleted:           "Secret supprimé",
	},
	i18n.PT: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		ErrSecretNotFound:          "Segredo não encontrado",
		ErrSecretNameInvalid:       "Os nomes de segredo devem usar maiúsculas, dígitos e sublinhados, começando por uma letra",
		ErrSecretValueSealed:       "Este valor já são dados cifrados do McHarbor. Introduza o próprio segredo, não um texto cifrado guardado",
		ErrSecretDuplicate:         "Já existe um segredo com esse nome neste âmbito",
		ErrSecretInUse:             "Este segredo ainda está referenciado; remova as referências ou force a eliminação",
		ErrSecretLinkedInUse:       "Este segredo está associado a um campo de credenciais; desassocie-o primeiro nesse local. Forçar não se aplica",
		ErrSecretLinkedScope:       "Este segredo está associado a um campo de credenciais, por isso o seu âmbito não pode mudar; desassocie-o primeiro nesse local",
		ErrSecretSystemImmutable:   "Este segredo é gerido pelo McHarbor e não pode ser alterado aqui",
		ErrSecretGlobalDenied:      "Criar ou alterar um segredo global requer a permissão secrets.manage_global",
		ErrSecretCreateFailed:      "Falha ao criar o segredo",
		ErrSecretRotateFailed:      "Falha ao rodar o segredo",
		ErrSecretDeleteFailed:      "Falha ao eliminar o segredo",
		ErrSecretRevealFailed:      "Falha ao revelar o segredo",
		ErrSecretRevealReason:      "É necessário um motivo com pelo menos 10 caracteres para revelar um segredo",
		ErrSecretRevealRateLimited: "Demasiadas revelações na última hora; tente novamente mais tarde",
		ErrSecretListFailed:        "Falha ao listar os segredos",
		ErrSecretRollbackFailed:    "Falha ao reverter o segredo",
		ErrSecretGenerateFailed:    "Falha ao gerar um valor de segredo",
		ErrSecretImpactFailed:      "Não foi possível determinar o que este segredo afeta",
		ErrSecretApplyFailed:       "Não foi possível aplicar a rotação a todos os recursos; alguns ainda usam o valor antigo",
		ErrSecretPruneFailed:       "Não foi possível limpar as referências deste segredo",
		MsgSecretDeleted:           "Segredo eliminado",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("secrets", vaultMessages, sourceMessages, vaultUXMessages, folderMessages, policyMessages, moveReviewMessages, sealedMessages, sealedRouteMessages, sealedAgentMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
