// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes of the live-reference delete rule, the usage view and the solo-reveal setting.
const (
	ErrSecretLiveInUse      i18n.MsgCode = "err.secret.live_in_use"
	ErrSecretForceDenied    i18n.MsgCode = "err.secret.force_denied"
	ErrSecretSoloRevealOff  i18n.MsgCode = "err.secret.solo_reveal_off"
	ErrSecretSettingsFailed i18n.MsgCode = "err.secret.settings_failed"
	ErrSecretUsageInvalid   i18n.MsgCode = "err.secret.usage_invalid"
	ErrSecretUsageFailed    i18n.MsgCode = "err.secret.usage_failed"
	MsgSecretSettingsSaved  i18n.MsgCode = "msg.secret.settings_saved"
)

// vaultUXMessages holds the six translations of every code above.
var vaultUXMessages = i18n.Messages{
	i18n.EN: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		ErrSecretLiveInUse:      "Running resources still use this secret; unlink or edit them first. An administrator can force the deletion",
		ErrSecretForceDenied:    "Forcing the deletion of a secret that is still in use requires the secrets.manage_global permission",
		ErrSecretSoloRevealOff:  "Revealing without an approved elevation needs the solo-reveal setting, which is off",
		ErrSecretSettingsFailed: "Failed to read or save the vault settings",
		ErrSecretUsageInvalid:   "Name a supported resource type and id to list the secrets it uses",
		ErrSecretUsageFailed:    "Failed to list the secrets this resource uses",
		MsgSecretSettingsSaved:  "Vault settings saved",
	},
	i18n.NL: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		ErrSecretLiveInUse:      "Draaiende resources gebruiken dit secret nog; ontkoppel of bewerk ze eerst. Een beheerder kan het verwijderen forceren",
		ErrSecretForceDenied:    "Het geforceerd verwijderen van een secret dat nog in gebruik is vereist de permissie secrets.manage_global",
		ErrSecretSoloRevealOff:  "Tonen zonder goedgekeurde verhoging vereist de instelling voor tonen zonder tweede persoon, en die staat uit",
		ErrSecretSettingsFailed: "Kon de kluisinstellingen niet lezen of opslaan",
		ErrSecretUsageInvalid:   "Geef een ondersteund resourcetype en id op om de gebruikte secrets te tonen",
		ErrSecretUsageFailed:    "Kon de secrets die deze resource gebruikt niet tonen",
		MsgSecretSettingsSaved:  "Kluisinstellingen opgeslagen",
	},
	i18n.DE: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		ErrSecretLiveInUse:      "Laufende Ressourcen verwenden dieses Secret noch; lösen oder bearbeiten Sie sie zuerst. Ein Administrator kann das Löschen erzwingen",
		ErrSecretForceDenied:    "Das erzwungene Löschen eines noch verwendeten Secrets erfordert die Berechtigung secrets.manage_global",
		ErrSecretSoloRevealOff:  "Das Anzeigen ohne genehmigte Erhöhung erfordert die Einstellung zum Anzeigen ohne zweite Person, die ausgeschaltet ist",
		ErrSecretSettingsFailed: "Die Tresoreinstellungen konnten nicht gelesen oder gespeichert werden",
		ErrSecretUsageInvalid:   "Geben Sie einen unterstützten Ressourcentyp und eine ID an, um die verwendeten Secrets aufzulisten",
		ErrSecretUsageFailed:    "Die von dieser Ressource verwendeten Secrets konnten nicht aufgelistet werden",
		MsgSecretSettingsSaved:  "Tresoreinstellungen gespeichert",
	},
	i18n.ES: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		ErrSecretLiveInUse:      "Hay recursos en ejecución que todavía usan este secreto; desvincúlelos o edítelos primero. Un administrador puede forzar el borrado",
		ErrSecretForceDenied:    "Forzar el borrado de un secreto que sigue en uso requiere el permiso secrets.manage_global",
		ErrSecretSoloRevealOff:  "Mostrar sin una elevación aprobada requiere el ajuste de revelado sin segunda persona, que está desactivado",
		ErrSecretSettingsFailed: "No se pudieron leer ni guardar los ajustes del almacén",
		ErrSecretUsageInvalid:   "Indique un tipo de recurso admitido y un id para listar los secretos que usa",
		ErrSecretUsageFailed:    "No se pudieron listar los secretos que usa este recurso",
		MsgSecretSettingsSaved:  "Ajustes del almacén guardados",
	},
	i18n.FR: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		ErrSecretLiveInUse:      "Des ressources en cours d'exécution utilisent encore ce secret ; déliez-les ou modifiez-les d'abord. Un administrateur peut forcer la suppression",
		ErrSecretForceDenied:    "Forcer la suppression d'un secret encore utilisé nécessite la permission secrets.manage_global",
		ErrSecretSoloRevealOff:  "Afficher sans élévation approuvée nécessite le réglage d'affichage sans seconde personne, qui est désactivé",
		ErrSecretSettingsFailed: "Impossible de lire ou d'enregistrer les réglages du coffre",
		ErrSecretUsageInvalid:   "Indiquez un type de ressource pris en charge et un identifiant pour lister les secrets utilisés",
		ErrSecretUsageFailed:    "Impossible de lister les secrets utilisés par cette ressource",
		MsgSecretSettingsSaved:  "Réglages du coffre enregistrés",
	},
	i18n.PT: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		ErrSecretLiveInUse:      "Recursos em execução ainda usam este segredo; desassocie-os ou edite-os primeiro. Um administrador pode forçar a eliminação",
		ErrSecretForceDenied:    "Forçar a eliminação de um segredo ainda em uso requer a permissão secrets.manage_global",
		ErrSecretSoloRevealOff:  "Revelar sem uma elevação aprovada requer a definição de revelação sem segunda pessoa, que está desligada",
		ErrSecretSettingsFailed: "Não foi possível ler ou guardar as definições do cofre",
		ErrSecretUsageInvalid:   "Indique um tipo de recurso suportado e um id para listar os segredos que usa",
		ErrSecretUsageFailed:    "Não foi possível listar os segredos que este recurso usa",
		MsgSecretSettingsSaved:  "Definições do cofre guardadas",
	},
}
