// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package metrics

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrMetricsFailed              i18n.MsgCode = "err.metrics.failed"
	ErrMetricsHostInfoFailed      i18n.MsgCode = "err.metrics.host_info_failed"
	ErrMetricsContainerRequired   i18n.MsgCode = "err.metrics.container_required"
	ErrMetricsContainerNotFound   i18n.MsgCode = "err.metrics.container_not_found"
	ErrMetricsContainerNotRunning i18n.MsgCode = "err.metrics.container_not_running"
	ErrMetricsStreamNotSupported  i18n.MsgCode = "err.metrics.stream_not_supported"
	ErrMetricsHistoryFailed       i18n.MsgCode = "err.metrics.history_failed"
	ErrMetricsRangeInvalid        i18n.MsgCode = "err.metrics.range_invalid"
)

// metricsMessages holds the six translations of every code above.
var metricsMessages = i18n.Messages{
	i18n.EN: {
		ErrMetricsFailed:              "Failed to fetch metrics",
		ErrMetricsHostInfoFailed:      "Failed to fetch host information",
		ErrMetricsContainerRequired:   "Container ID is required",
		ErrMetricsContainerNotFound:   "Container not found",
		ErrMetricsContainerNotRunning: "Container is not running",
		ErrMetricsStreamNotSupported:  "Streaming metrics not supported for this environment",
		ErrMetricsHistoryFailed:       "Failed to load the metrics history",
		ErrMetricsRangeInvalid:        "Invalid metrics time range",
	},
	i18n.NL: {
		ErrMetricsFailed:              "Kan statistieken niet ophalen",
		ErrMetricsHostInfoFailed:      "Kan hostinformatie niet ophalen",
		ErrMetricsContainerRequired:   "Container-ID is vereist",
		ErrMetricsContainerNotFound:   "Container niet gevonden",
		ErrMetricsContainerNotRunning: "Container draait niet",
		ErrMetricsStreamNotSupported:  "Streaming-metrieken niet ondersteund voor deze omgeving",
		ErrMetricsHistoryFailed:       "Laden van de metriekgeschiedenis mislukt",
		ErrMetricsRangeInvalid:        "Ongeldig tijdsbereik voor metrieken",
	},
	i18n.DE: {
		ErrMetricsFailed:              "Metriken konnten nicht abgerufen werden",
		ErrMetricsHostInfoFailed:      "Hostinformationen konnten nicht abgerufen werden",
		ErrMetricsContainerRequired:   "Container-ID ist erforderlich",
		ErrMetricsContainerNotFound:   "Container nicht gefunden",
		ErrMetricsContainerNotRunning: "Container läuft nicht",
		ErrMetricsStreamNotSupported:  "Streaming-Metriken werden für diese Umgebung nicht unterstützt",
		ErrMetricsHistoryFailed:       "Laden des Metrikverlaufs fehlgeschlagen",
		ErrMetricsRangeInvalid:        "Ungültiger Zeitraum für Metriken",
	},
	i18n.ES: {
		ErrMetricsFailed:              "No se pudieron recuperar las métricas",
		ErrMetricsHostInfoFailed:      "No se pudo recuperar la información del host",
		ErrMetricsContainerRequired:   "Se requiere identificación del contenedor",
		ErrMetricsContainerNotFound:   "Contenedor no encontrado",
		ErrMetricsContainerNotRunning: "El contenedor no está funcionando",
		ErrMetricsStreamNotSupported:  "Métricas de transmisión no compatibles con este entorno",
		ErrMetricsHistoryFailed:       "No se pudo cargar el historial de métricas",
		ErrMetricsRangeInvalid:        "Intervalo de tiempo de métricas no válido",
	},
	i18n.FR: {
		ErrMetricsFailed:              "Échec de la récupération des métriques",
		ErrMetricsHostInfoFailed:      "Échec de la récupération des informations sur l'hôte",
		ErrMetricsContainerRequired:   "L'ID du conteneur est requis",
		ErrMetricsContainerNotFound:   "Conteneur introuvable",
		ErrMetricsContainerNotRunning: "Le conteneur ne fonctionne pas",
		ErrMetricsStreamNotSupported:  "Métriques de streaming non prises en charge pour cet environnement",
		ErrMetricsHistoryFailed:       "Échec du chargement de l'historique des métriques",
		ErrMetricsRangeInvalid:        "Plage temporelle de métriques invalide",
	},
	i18n.PT: {
		ErrMetricsFailed:              "Falha ao buscar métricas",
		ErrMetricsHostInfoFailed:      "Falha ao buscar informações do host",
		ErrMetricsContainerRequired:   "O ID do contêiner é obrigatório",
		ErrMetricsContainerNotFound:   "Contêiner não encontrado",
		ErrMetricsContainerNotRunning: "O contêiner não está em execução",
		ErrMetricsStreamNotSupported:  "Métricas de streaming não suportadas neste ambiente",
		ErrMetricsHistoryFailed:       "Falha ao carregar o histórico de métricas",
		ErrMetricsRangeInvalid:        "Intervalo de tempo de métricas inválido",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("metrics", metricsMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
