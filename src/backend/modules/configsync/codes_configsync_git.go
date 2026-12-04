// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package configsync

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Configuration-as-code codes for the Git source and the widening refusal.
const (
	ErrConfigSyncWideningNotAccepted i18n.MsgCode = "err.config_sync.widening_not_accepted"
	ErrConfigSyncGitSourceMissing    i18n.MsgCode = "err.config_sync.git_source_missing"
	ErrConfigSyncGitSourceInvalid    i18n.MsgCode = "err.config_sync.git_source_invalid"
	ErrConfigSyncGitReadFailed       i18n.MsgCode = "err.config_sync.git_read_failed"
	ErrConfigSyncGitSaveFailed       i18n.MsgCode = "err.config_sync.git_save_failed"
	ErrConfigSyncGitCommitMissing    i18n.MsgCode = "err.config_sync.git_commit_missing"
)

var configSyncGitMessages = i18n.Messages{
	i18n.EN: {
		ErrConfigSyncWideningNotAccepted: "This plan widens access; review the widening steps and confirm them before applying",
		ErrConfigSyncGitSourceMissing:    "No Git source is configured for configuration as code",
		ErrConfigSyncGitSourceInvalid:    "The Git source settings are not valid",
		ErrConfigSyncGitReadFailed:       "Reading the configuration from the Git repository failed",
		ErrConfigSyncGitSaveFailed:       "Saving the Git source failed",
		ErrConfigSyncGitCommitMissing:    "That commit was not found on the configured branch",
	},
	i18n.NL: {
		ErrConfigSyncWideningNotAccepted: "Dit plan verruimt toegang; bekijk de verruimende stappen en bevestig ze voordat je toepast",
		ErrConfigSyncGitSourceMissing:    "Er is geen Git-bron ingesteld voor configuratie als code",
		ErrConfigSyncGitSourceInvalid:    "De instellingen van de Git-bron zijn ongeldig",
		ErrConfigSyncGitReadFailed:       "Het lezen van de configuratie uit de Git-repository is mislukt",
		ErrConfigSyncGitSaveFailed:       "Het opslaan van de Git-bron is mislukt",
		ErrConfigSyncGitCommitMissing:    "Die commit is niet gevonden op de ingestelde branch",
	},
	i18n.DE: {
		ErrConfigSyncWideningNotAccepted: "Dieser Plan erweitert Zugriffsrechte; prüfe die erweiternden Schritte und bestätige sie vor dem Anwenden",
		ErrConfigSyncGitSourceMissing:    "Für Konfiguration als Code ist keine Git-Quelle eingerichtet",
		ErrConfigSyncGitSourceInvalid:    "Die Einstellungen der Git-Quelle sind ungültig",
		ErrConfigSyncGitReadFailed:       "Das Lesen der Konfiguration aus dem Git-Repository ist fehlgeschlagen",
		ErrConfigSyncGitSaveFailed:       "Das Speichern der Git-Quelle ist fehlgeschlagen",
		ErrConfigSyncGitCommitMissing:    "Dieser Commit wurde im eingestellten Branch nicht gefunden",
	},
	i18n.ES: {
		ErrConfigSyncWideningNotAccepted: "Este plan amplía el acceso; revisa los pasos que lo amplían y confírmalos antes de aplicar",
		ErrConfigSyncGitSourceMissing:    "No hay ninguna fuente Git configurada para la configuración como código",
		ErrConfigSyncGitSourceInvalid:    "La configuración de la fuente Git no es válida",
		ErrConfigSyncGitReadFailed:       "Falló la lectura de la configuración desde el repositorio Git",
		ErrConfigSyncGitSaveFailed:       "Falló el guardado de la fuente Git",
		ErrConfigSyncGitCommitMissing:    "Ese commit no se encontró en la rama configurada",
	},
	i18n.FR: {
		ErrConfigSyncWideningNotAccepted: "Ce plan élargit les accès ; examinez les étapes qui les élargissent et confirmez-les avant d'appliquer",
		ErrConfigSyncGitSourceMissing:    "Aucune source Git n'est configurée pour la configuration en tant que code",
		ErrConfigSyncGitSourceInvalid:    "Les paramètres de la source Git ne sont pas valides",
		ErrConfigSyncGitReadFailed:       "La lecture de la configuration depuis le dépôt Git a échoué",
		ErrConfigSyncGitSaveFailed:       "L'enregistrement de la source Git a échoué",
		ErrConfigSyncGitCommitMissing:    "Ce commit est introuvable sur la branche configurée",
	},
	i18n.PT: {
		ErrConfigSyncWideningNotAccepted: "Este plano amplia o acesso; revise as etapas que o ampliam e confirme-as antes de aplicar",
		ErrConfigSyncGitSourceMissing:    "Nenhuma fonte Git está configurada para a configuração como código",
		ErrConfigSyncGitSourceInvalid:    "As configurações da fonte Git não são válidas",
		ErrConfigSyncGitReadFailed:       "Falha ao ler a configuração do repositório Git",
		ErrConfigSyncGitSaveFailed:       "Falha ao salvar a fonte Git",
		ErrConfigSyncGitCommitMissing:    "Esse commit não foi encontrado no branch configurado",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("configsync", configSyncGitMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
