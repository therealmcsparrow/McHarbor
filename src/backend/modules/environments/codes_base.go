// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package environments

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrEnvUpdateFailed    i18n.MsgCode = "err.env.update_failed"
	ErrEnvNameRequired    i18n.MsgCode = "err.env.name_required"
	ErrEnvConnRequired    i18n.MsgCode = "err.env.connection_required"
	ErrEnvInvalidConnType i18n.MsgCode = "err.env.invalid_connection_type"
	// Migration and merge.
	ErrEnvSameConnType           i18n.MsgCode = "err.env.same_connection_type"
	ErrEnvNoPendingMigration     i18n.MsgCode = "err.env.no_pending_migration"
	ErrEnvMergeIntoSelf          i18n.MsgCode = "err.env.merge_into_self"
	ErrEnvMergeFailed            i18n.MsgCode = "err.env.merge_failed"
	ErrEnvInvalidAgentToken      i18n.MsgCode = "err.env.invalid_agent_token"
	ErrEnvInvalidTimezone        i18n.MsgCode = "err.env.invalid_timezone"
	ErrEnvInvalidLogRetention    i18n.MsgCode = "err.env.invalid_log_retention"
	ErrEnvInvalidContainerPrune  i18n.MsgCode = "err.env.invalid_container_prune_days"
	ErrEnvInvalidMetricRetention i18n.MsgCode = "err.env.invalid_metric_retention"
	ErrEnvInvalidAutoUpdate      i18n.MsgCode = "err.env.invalid_auto_update_window"
	ErrEnvInvalidAutoUpdateDays  i18n.MsgCode = "err.env.invalid_auto_update_days"
)

// environmentsBaseMessages holds the six translations of every code above.
var environmentsBaseMessages = i18n.Messages{
	i18n.EN: {
		ErrEnvUpdateFailed:           "Failed to update environment",
		ErrEnvNameRequired:           "Environment name is required",
		ErrEnvConnRequired:           "Connection type is required",
		ErrEnvInvalidConnType:        "Invalid connection type; must be one of: socket, tcp, tls, ssh, agent",
		ErrEnvSameConnType:           "This environment already uses that connection type",
		ErrEnvNoPendingMigration:     "No connection migration is pending for this environment",
		ErrEnvMergeIntoSelf:          "An environment cannot be merged into itself",
		ErrEnvMergeFailed:            "Merging the environments failed; nothing was changed",
		ErrEnvInvalidAgentToken:      "Invalid agent token",
		ErrEnvInvalidTimezone:        "Invalid timezone",
		ErrEnvInvalidLogRetention:    "Log retention must be between 0 and 3650 days",
		ErrEnvInvalidContainerPrune:  "Container prune stopped-days must be between 1 and 3650",
		ErrEnvInvalidMetricRetention: "Metric retention must be between 0 and 8760 hours",
		ErrEnvInvalidAutoUpdate:      "Auto-update window times must use HH:MM (24-hour) format",
		ErrEnvInvalidAutoUpdateDays:  "Auto-update days must be a comma-separated list of mon,tue,wed,thu,fri,sat,sun",
	},
	i18n.NL: {
		ErrEnvUpdateFailed:           "Kan omgeving niet bijwerken",
		ErrEnvNameRequired:           "Omgevingsnaam is vereist",
		ErrEnvConnRequired:           "Verbindingstype is vereist",
		ErrEnvInvalidConnType:        "Ongeldig verbindingstype; moet een van zijn: socket, tcp, tls, ssh, agent",
		ErrEnvSameConnType:           "Deze omgeving gebruikt dat verbindingstype al",
		ErrEnvNoPendingMigration:     "Er staat geen verbindingsmigratie open voor deze omgeving",
		ErrEnvMergeIntoSelf:          "Een omgeving kan niet met zichzelf worden samengevoegd",
		ErrEnvMergeFailed:            "Samenvoegen van de omgevingen is mislukt; er is niets gewijzigd",
		ErrEnvInvalidAgentToken:      "Ongeldig agenttoken",
		ErrEnvInvalidTimezone:        "Ongeldige tijdzone",
		ErrEnvInvalidLogRetention:    "Logretentie moet tussen 0 en 3650 dagen zijn",
		ErrEnvInvalidContainerPrune:  "Container-prune gestopt-dagen moet tussen 1 en 3650 zijn",
		ErrEnvInvalidMetricRetention: "Metriekretentie moet tussen 0 en 8760 uur zijn",
		ErrEnvInvalidAutoUpdate:      "Auto-update venstertijden moeten HH:MM (24-uur) formaat gebruiken",
		ErrEnvInvalidAutoUpdateDays:  "Auto-update dagen moeten een komma-gescheiden lijst zijn van mon,tue,wed,thu,fri,sat,sun",
	},
	i18n.DE: { //nolint:gosec // G101: i18n message text, not a credential
		ErrEnvUpdateFailed:           "Umgebung konnte nicht aktualisiert werden",
		ErrEnvNameRequired:           "Umgebungsname ist erforderlich",
		ErrEnvConnRequired:           "Verbindungstyp ist erforderlich",
		ErrEnvInvalidConnType:        "Ung\u00fcltiger Verbindungstyp; muss einer der folgenden sein: socket, tcp, tls, ssh, agent",
		ErrEnvSameConnType:           "Diese Umgebung verwendet diesen Verbindungstyp bereits",
		ErrEnvNoPendingMigration:     "Für diese Umgebung steht keine Verbindungsmigration aus",
		ErrEnvMergeIntoSelf:          "Eine Umgebung kann nicht mit sich selbst zusammengeführt werden",
		ErrEnvMergeFailed:            "Das Zusammenführen der Umgebungen ist fehlgeschlagen; nichts wurde geändert",
		ErrEnvInvalidAgentToken:      "Ungültiges Agent-Token",
		ErrEnvInvalidTimezone:        "Ungultige Zeitzone",
		ErrEnvInvalidLogRetention:    "Logaufbewahrung muss zwischen 0 und 3650 Tagen liegen",
		ErrEnvInvalidContainerPrune:  "Container-Prune gestoppt-Tage muss zwischen 1 und 3650 liegen",
		ErrEnvInvalidMetricRetention: "Metrikaufbewahrung muss zwischen 0 und 8760 Stunden liegen",
		ErrEnvInvalidAutoUpdate:      "Auto-Update-Fensterzeiten mussen im HH:MM (24-Stunden) Format sein",
		ErrEnvInvalidAutoUpdateDays:  "Auto-Update-Tage mussen eine kommagetrennte Liste von mon,tue,wed,thu,fri,sat,sun sein",
	},
	i18n.ES: { //nolint:gosec // G101: i18n message text, not a credential
		ErrEnvUpdateFailed:           "No se pudo actualizar el entorno",
		ErrEnvNameRequired:           "El nombre del entorno es obligatorio.",
		ErrEnvConnRequired:           "Se requiere tipo de conexión",
		ErrEnvInvalidConnType:        "Tipo de conexión no válido; debe ser uno de: socket, tcp, tls, ssh, agente",
		ErrEnvSameConnType:           "Este entorno ya usa ese tipo de conexión",
		ErrEnvNoPendingMigration:     "No hay ninguna migración de conexión pendiente para este entorno",
		ErrEnvMergeIntoSelf:          "Un entorno no puede fusionarse consigo mismo",
		ErrEnvMergeFailed:            "No se pudo fusionar los entornos; no se cambió nada",
		ErrEnvInvalidAgentToken:      "Token de agente no válido",
		ErrEnvInvalidTimezone:        "Zona horaria no válida",
		ErrEnvInvalidLogRetention:    "La retención de registros debe estar entre 0 y 3650 días",
		ErrEnvInvalidContainerPrune:  "Los días de parada para purga de contenedores deben estar entre 1 y 3650",
		ErrEnvInvalidMetricRetention: "La retención de métricas debe estar entre 0 y 8760 horas",
		ErrEnvInvalidAutoUpdate:      "Las horas de la ventana de auto-actualización deben usar el formato HH:MM (24 horas)",
		ErrEnvInvalidAutoUpdateDays:  "Los días de auto-actualización deben ser una lista separada por comas de mon,tue,wed,thu,fri,sat,sun",
	},
	i18n.FR: { //nolint:gosec // G101: i18n message text, not a credential
		ErrEnvUpdateFailed:           "Échec de la mise à jour de l'environnement",
		ErrEnvNameRequired:           "Le nom de l'environnement est obligatoire",
		ErrEnvConnRequired:           "Le type de connexion est requis",
		ErrEnvInvalidConnType:        "Type de connexion invalide ; doit être l'un des suivants : socket, tcp, tls, ssh, agent",
		ErrEnvSameConnType:           "Cet environnement utilise déjà ce type de connexion",
		ErrEnvNoPendingMigration:     "Aucune migration de connexion n'est en attente pour cet environnement",
		ErrEnvMergeIntoSelf:          "Un environnement ne peut pas être fusionné avec lui-même",
		ErrEnvMergeFailed:            "La fusion des environnements a échoué ; rien n'a été modifié",
		ErrEnvInvalidAgentToken:      "Jeton d’agent invalide",
		ErrEnvInvalidTimezone:        "Fuseau horaire invalide",
		ErrEnvInvalidLogRetention:    "La rétention des journaux doit être comprise entre 0 et 3650 jours",
		ErrEnvInvalidContainerPrune:  "Les jours d'arrêt pour la purge des conteneurs doivent être compris entre 1 et 3650",
		ErrEnvInvalidMetricRetention: "La rétention des métriques doit être comprise entre 0 et 8760 heures",
		ErrEnvInvalidAutoUpdate:      "Les heures de la fenêtre de mise à jour automatique doivent utiliser le format HH:MM (24 heures)",
		ErrEnvInvalidAutoUpdateDays:  "Les jours de mise à jour automatique doivent être une liste séparée par des virgules de mon,tue,wed,thu,fri,sat,sun",
	},
	i18n.PT: { //nolint:gosec // G101: i18n message text, not a credential
		ErrEnvUpdateFailed:           "Falha ao atualizar ambiente",
		ErrEnvNameRequired:           "O nome do ambiente é obrigatório",
		ErrEnvConnRequired:           "O tipo de conexão é obrigatório",
		ErrEnvInvalidConnType:        "Tipo de conexão inválido; deve ser um dos seguintes: soquete, tcp, tls, ssh, agente",
		ErrEnvSameConnType:           "Este ambiente já usa esse tipo de ligação",
		ErrEnvNoPendingMigration:     "Não há nenhuma migração de ligação pendente para este ambiente",
		ErrEnvMergeIntoSelf:          "Um ambiente não pode ser fundido consigo próprio",
		ErrEnvMergeFailed:            "A fusão dos ambientes falhou; nada foi alterado",
		ErrEnvInvalidAgentToken:      "Token de agente inválido",
		ErrEnvInvalidTimezone:        "Fuso horário inválido",
		ErrEnvInvalidLogRetention:    "A retenção de logs deve estar entre 0 e 3650 dias",
		ErrEnvInvalidContainerPrune:  "Os dias parados para remoção de contêineres devem estar entre 1 e 3650",
		ErrEnvInvalidMetricRetention: "A retenção de métricas deve estar entre 0 e 8760 horas",
		ErrEnvInvalidAutoUpdate:      "Os horários da janela de atualização automática devem usar o formato HH:MM (24 horas)",
		ErrEnvInvalidAutoUpdateDays:  "Os dias de atualização automática devem ser uma lista separada por vírgulas de mon,tue,wed,thu,fri,sat,sun",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("environments", environmentsBaseMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
