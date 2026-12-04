// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package configsync

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Configuration-as-code codes: export, import plan and apply.
const (
	ErrConfigSyncInvalidBundle  i18n.MsgCode = "err.config_sync.invalid_bundle"
	ErrConfigSyncBundleTooLarge i18n.MsgCode = "err.config_sync.bundle_too_large"
	ErrConfigSyncUnknownKind    i18n.MsgCode = "err.config_sync.unknown_kind"
	ErrConfigSyncExportFailed   i18n.MsgCode = "err.config_sync.export_failed"
	ErrConfigSyncPlanFailed     i18n.MsgCode = "err.config_sync.plan_failed"
	ErrConfigSyncStalePlan      i18n.MsgCode = "err.config_sync.stale_plan"
	ErrConfigSyncPlanInvalid    i18n.MsgCode = "err.config_sync.plan_invalid"
	ErrConfigSyncApplyFailed    i18n.MsgCode = "err.config_sync.apply_failed"
	ErrConfigSyncRunsFailed     i18n.MsgCode = "err.config_sync.runs_failed"
)

// configSyncMessages holds the six translations of the codes above.
var configSyncMessages = i18n.Messages{
	i18n.EN: {
		ErrConfigSyncInvalidBundle:  "The configuration files could not be read as McHarbor YAML",
		ErrConfigSyncBundleTooLarge: "The configuration bundle is too large",
		ErrConfigSyncUnknownKind:    "That resource kind cannot be exported",
		ErrConfigSyncExportFailed:   "Exporting the configuration failed",
		ErrConfigSyncPlanFailed:     "Planning the import failed",
		ErrConfigSyncStalePlan:      "The configuration changed since this plan was made; plan again before applying",
		ErrConfigSyncPlanInvalid:    "The plan contains invalid documents; fix them before applying",
		ErrConfigSyncApplyFailed:    "Applying the configuration failed",
		ErrConfigSyncRunsFailed:     "Listing the configuration runs failed",
	},
	i18n.NL: {
		ErrConfigSyncInvalidBundle:  "De configuratiebestanden konden niet als McHarbor-YAML worden gelezen",
		ErrConfigSyncBundleTooLarge: "De configuratiebundel is te groot",
		ErrConfigSyncUnknownKind:    "Dat type resource kan niet worden geëxporteerd",
		ErrConfigSyncExportFailed:   "Het exporteren van de configuratie is mislukt",
		ErrConfigSyncPlanFailed:     "Het plannen van de import is mislukt",
		ErrConfigSyncStalePlan:      "De configuratie is gewijzigd sinds dit plan is gemaakt; plan opnieuw voordat je toepast",
		ErrConfigSyncPlanInvalid:    "Het plan bevat ongeldige documenten; herstel die voordat je toepast",
		ErrConfigSyncApplyFailed:    "Het toepassen van de configuratie is mislukt",
		ErrConfigSyncRunsFailed:     "Het ophalen van de configuratie-uitvoeringen is mislukt",
	},
	i18n.DE: {
		ErrConfigSyncInvalidBundle:  "Die Konfigurationsdateien konnten nicht als McHarbor-YAML gelesen werden",
		ErrConfigSyncBundleTooLarge: "Das Konfigurationspaket ist zu groß",
		ErrConfigSyncUnknownKind:    "Diese Ressourcenart kann nicht exportiert werden",
		ErrConfigSyncExportFailed:   "Der Export der Konfiguration ist fehlgeschlagen",
		ErrConfigSyncPlanFailed:     "Die Planung des Imports ist fehlgeschlagen",
		ErrConfigSyncStalePlan:      "Die Konfiguration hat sich seit diesem Plan geändert; vor dem Anwenden neu planen",
		ErrConfigSyncPlanInvalid:    "Der Plan enthält ungültige Dokumente; vor dem Anwenden korrigieren",
		ErrConfigSyncApplyFailed:    "Das Anwenden der Konfiguration ist fehlgeschlagen",
		ErrConfigSyncRunsFailed:     "Das Laden der Konfigurationsläufe ist fehlgeschlagen",
	},
	i18n.ES: {
		ErrConfigSyncInvalidBundle:  "No se pudieron leer los archivos de configuración como YAML de McHarbor",
		ErrConfigSyncBundleTooLarge: "El paquete de configuración es demasiado grande",
		ErrConfigSyncUnknownKind:    "Ese tipo de recurso no se puede exportar",
		ErrConfigSyncExportFailed:   "Falló la exportación de la configuración",
		ErrConfigSyncPlanFailed:     "Falló la planificación de la importación",
		ErrConfigSyncStalePlan:      "La configuración cambió desde que se creó este plan; vuelve a planificar antes de aplicar",
		ErrConfigSyncPlanInvalid:    "El plan contiene documentos no válidos; corrígelos antes de aplicar",
		ErrConfigSyncApplyFailed:    "Falló la aplicación de la configuración",
		ErrConfigSyncRunsFailed:     "Falló la lectura de las ejecuciones de configuración",
	},
	i18n.FR: {
		ErrConfigSyncInvalidBundle:  "Les fichiers de configuration n'ont pas pu être lus comme du YAML McHarbor",
		ErrConfigSyncBundleTooLarge: "Le lot de configuration est trop volumineux",
		ErrConfigSyncUnknownKind:    "Ce type de ressource ne peut pas être exporté",
		ErrConfigSyncExportFailed:   "L'export de la configuration a échoué",
		ErrConfigSyncPlanFailed:     "La planification de l'import a échoué",
		ErrConfigSyncStalePlan:      "La configuration a changé depuis ce plan ; planifiez à nouveau avant d'appliquer",
		ErrConfigSyncPlanInvalid:    "Le plan contient des documents invalides ; corrigez-les avant d'appliquer",
		ErrConfigSyncApplyFailed:    "L'application de la configuration a échoué",
		ErrConfigSyncRunsFailed:     "La lecture des exécutions de configuration a échoué",
	},
	i18n.PT: {
		ErrConfigSyncInvalidBundle:  "Não foi possível ler os arquivos de configuração como YAML do McHarbor",
		ErrConfigSyncBundleTooLarge: "O pacote de configuração é grande demais",
		ErrConfigSyncUnknownKind:    "Esse tipo de recurso não pode ser exportado",
		ErrConfigSyncExportFailed:   "Falha ao exportar a configuração",
		ErrConfigSyncPlanFailed:     "Falha ao planejar a importação",
		ErrConfigSyncStalePlan:      "A configuração mudou desde que este plano foi feito; planeje de novo antes de aplicar",
		ErrConfigSyncPlanInvalid:    "O plano contém documentos inválidos; corrija-os antes de aplicar",
		ErrConfigSyncApplyFailed:    "Falha ao aplicar a configuração",
		ErrConfigSyncRunsFailed:     "Falha ao listar as execuções de configuração",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("configsync", configSyncMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
