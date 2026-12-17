// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package updates

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Container update policy codes: the runner, its safety gates and the override.
const (
	ErrUpdateInvalidScanGate      i18n.MsgCode = "err.update.invalid_scan_gate"
	ErrUpdateInvalidImageAge      i18n.MsgCode = "err.update.invalid_image_age"
	ErrUpdateInvalidSchedule      i18n.MsgCode = "err.update.invalid_schedule"
	ErrUpdateRunnerUnavailable    i18n.MsgCode = "err.update.runner_unavailable"
	ErrUpdateRunnerSaveFailed     i18n.MsgCode = "err.update.runner_save_failed"
	ErrUpdateHistoryNotFound      i18n.MsgCode = "err.update.history_not_found"
	ErrUpdateNotOverridable       i18n.MsgCode = "err.update.not_overridable"
	ErrUpdateNothingToApply       i18n.MsgCode = "err.update.nothing_to_apply"
	ErrUpdateOverrideFailed       i18n.MsgCode = "err.update.override_failed"
	ErrUpdateRunStartFailed       i18n.MsgCode = "err.update.run_start_failed"
	ErrRegistryTagsUnavailable    i18n.MsgCode = "err.update.registry_tags_unavailable"
	ErrUpdateStrategyUnsupported  i18n.MsgCode = "err.update.invalid_strategy"
	ErrUpdateInvalidHealthTimeout i18n.MsgCode = "err.update.invalid_health_timeout"
	ErrUpdateInvalidSettle        i18n.MsgCode = "err.update.invalid_settle"
	ErrUpdateRolledBack           i18n.MsgCode = "err.update.rolled_back"

	ErrUpdateWebhookRefused     i18n.MsgCode = "err.update.webhook_refused"
	ErrUpdateWebhookReplay      i18n.MsgCode = "err.update.webhook_replay"
	ErrUpdateWebhookNotFound    i18n.MsgCode = "err.update.webhook_not_found"
	ErrUpdateWebhookInvalidKind i18n.MsgCode = "err.update.webhook_invalid_kind"
	ErrUpdateWebhookInvalidName i18n.MsgCode = "err.update.webhook_invalid_name"
	ErrUpdateWebhookFailed      i18n.MsgCode = "err.update.webhook_failed"
	ErrUpdateWebhookScope       i18n.MsgCode = "err.update.webhook_scope_invalid"
	ErrUpdateWebhookStale       i18n.MsgCode = "err.update.webhook_stale"
)

// containerUpdateMessages holds the six translations of the codes above.
var containerUpdateMessages = i18n.Messages{
	i18n.EN: {
		ErrUpdateInvalidScanGate:      "The vulnerability gate must be off, no new critical, or no new critical or high",
		ErrUpdateInvalidImageAge:      "The hold time must be between 0 and 720 hours",
		ErrUpdateInvalidSchedule:      "The schedule is not a valid five-field cron expression",
		ErrUpdateRunnerUnavailable:    "The container update runner is not active on this server",
		ErrUpdateRunnerSaveFailed:     "Could not save the container update runner setting",
		ErrUpdateHistoryNotFound:      "That update history entry was not found",
		ErrUpdateNotOverridable:       "Only an update a check held back can be applied anyway",
		ErrUpdateNothingToApply:       "The container is already on the newest image or no longer exists",
		ErrUpdateOverrideFailed:       "Applying the held update failed",
		ErrUpdateRunStartFailed:       "Could not start the policy run",
		ErrRegistryTagsUnavailable:    "The registry did not list the image's tags",
		ErrUpdateStrategyUnsupported:  "The strategy must be latest, digest or semver",
		ErrUpdateInvalidHealthTimeout: "The health wait must be between 10 and 900 seconds",
		ErrUpdateInvalidSettle:        "The settle time must be between 1 and 600 seconds and no longer than the health wait",
		ErrUpdateRolledBack:           "The new container failed its health check, so the old container was restored",
		ErrUpdateWebhookRefused:       "The webhook delivery was refused",
		ErrUpdateWebhookReplay:        "That delivery was already received",
		ErrUpdateWebhookNotFound:      "That webhook was not found",
		ErrUpdateWebhookInvalidKind:   "The webhook kind must be generic, dockerhub, github or harbor",
		ErrUpdateWebhookInvalidName:   "The webhook name must be 1 to 100 characters",
		ErrUpdateWebhookFailed:        "The webhook could not be saved or read",
		ErrUpdateWebhookScope:         "The scope names a policy or an environment that is not there",
		ErrUpdateWebhookStale:         "The delivery has no recent timestamp or is older than 12 hours",
	},
	i18n.NL: {
		ErrUpdateInvalidScanGate:      "De kwetsbaarheidscontrole moet uit staan, geen nieuwe kritieke, of geen nieuwe kritieke of hoge zijn",
		ErrUpdateInvalidImageAge:      "De vasthoudtijd moet tussen 0 en 720 uur liggen",
		ErrUpdateInvalidSchedule:      "De planning is geen geldige cron-expressie met vijf velden",
		ErrUpdateRunnerUnavailable:    "De container-update-uitvoerder is op deze server niet actief",
		ErrUpdateRunnerSaveFailed:     "De instelling van de container-update-uitvoerder kon niet worden opgeslagen",
		ErrUpdateHistoryNotFound:      "Die regel uit de updategeschiedenis is niet gevonden",
		ErrUpdateNotOverridable:       "Alleen een update die door een controle is tegengehouden kan toch worden toegepast",
		ErrUpdateNothingToApply:       "De container draait al op het nieuwste image of bestaat niet meer",
		ErrUpdateOverrideFailed:       "Het toepassen van de tegengehouden update is mislukt",
		ErrUpdateRunStartFailed:       "Het beleid kon niet worden gestart",
		ErrRegistryTagsUnavailable:    "Het register gaf de tags van het image niet",
		ErrUpdateStrategyUnsupported:  "De strategie moet latest, digest of semver zijn",
		ErrUpdateInvalidHealthTimeout: "De wachttijd voor de gezondheidscontrole moet tussen 10 en 900 seconden liggen",
		ErrUpdateInvalidSettle:        "De stabilisatietijd moet tussen 1 en 600 seconden liggen en mag niet langer zijn dan de wachttijd voor de gezondheidscontrole",
		ErrUpdateRolledBack:           "De nieuwe container slaagde niet voor de gezondheidscontrole, dus de oude container is teruggezet",
		ErrUpdateWebhookRefused:       "De webhooklevering is geweigerd",
		ErrUpdateWebhookReplay:        "Die levering is al ontvangen",
		ErrUpdateWebhookNotFound:      "Die webhook is niet gevonden",
		ErrUpdateWebhookInvalidKind:   "Het webhooktype moet generic, dockerhub, github of harbor zijn",
		ErrUpdateWebhookInvalidName:   "De webhooknaam moet 1 tot 100 tekens lang zijn",
		ErrUpdateWebhookFailed:        "De webhook kon niet worden opgeslagen of gelezen",
		ErrUpdateWebhookScope:         "Het bereik noemt een beleid of een omgeving die er niet is",
		ErrUpdateWebhookStale:         "De levering heeft geen recente tijdstempel of is ouder dan 12 uur",
	},
	i18n.DE: {
		ErrUpdateInvalidScanGate:      "Die Schwachstellenprüfung muss aus sein, keine neuen kritischen oder keine neuen kritischen oder hohen erlauben",
		ErrUpdateInvalidImageAge:      "Die Haltezeit muss zwischen 0 und 720 Stunden liegen",
		ErrUpdateInvalidSchedule:      "Der Zeitplan ist kein gültiger Cron-Ausdruck mit fünf Feldern",
		ErrUpdateRunnerUnavailable:    "Der Container-Update-Runner ist auf diesem Server nicht aktiv",
		ErrUpdateRunnerSaveFailed:     "Die Einstellung des Container-Update-Runners konnte nicht gespeichert werden",
		ErrUpdateHistoryNotFound:      "Dieser Eintrag im Update-Verlauf wurde nicht gefunden",
		ErrUpdateNotOverridable:       "Nur ein Update, das eine Prüfung zurückgehalten hat, kann trotzdem angewendet werden",
		ErrUpdateNothingToApply:       "Der Container läuft bereits mit dem neuesten Image oder existiert nicht mehr",
		ErrUpdateOverrideFailed:       "Das Anwenden des zurückgehaltenen Updates ist fehlgeschlagen",
		ErrUpdateRunStartFailed:       "Der Richtlinienlauf konnte nicht gestartet werden",
		ErrRegistryTagsUnavailable:    "Die Registry hat die Tags des Images nicht aufgelistet",
		ErrUpdateStrategyUnsupported:  "Die Strategie muss latest, digest oder semver sein",
		ErrUpdateInvalidHealthTimeout: "Die Wartezeit für die Zustandsprüfung muss zwischen 10 und 900 Sekunden liegen",
		ErrUpdateInvalidSettle:        "Die Beruhigungszeit muss zwischen 1 und 600 Sekunden liegen und darf nicht länger als die Wartezeit für die Zustandsprüfung sein",
		ErrUpdateRolledBack:           "Der neue Container hat die Zustandsprüfung nicht bestanden, daher wurde der alte Container wiederhergestellt",
		ErrUpdateWebhookRefused:       "Die Webhook-Zustellung wurde abgelehnt",
		ErrUpdateWebhookReplay:        "Diese Zustellung wurde bereits empfangen",
		ErrUpdateWebhookNotFound:      "Dieser Webhook wurde nicht gefunden",
		ErrUpdateWebhookInvalidKind:   "Der Webhook-Typ muss generic, dockerhub, github oder harbor sein",
		ErrUpdateWebhookInvalidName:   "Der Webhook-Name muss 1 bis 100 Zeichen lang sein",
		ErrUpdateWebhookFailed:        "Der Webhook konnte nicht gespeichert oder gelesen werden",
		ErrUpdateWebhookScope:         "Der Geltungsbereich nennt eine Richtlinie oder Umgebung, die nicht existiert",
		ErrUpdateWebhookStale:         "Die Zustellung hat keinen aktuellen Zeitstempel oder ist älter als 12 Stunden",
	},
	i18n.ES: {
		ErrUpdateInvalidScanGate:      "El control de vulnerabilidades debe ser desactivado, sin nuevas críticas, o sin nuevas críticas o altas",
		ErrUpdateInvalidImageAge:      "El tiempo de retención debe estar entre 0 y 720 horas",
		ErrUpdateInvalidSchedule:      "La programación no es una expresión cron válida de cinco campos",
		ErrUpdateRunnerUnavailable:    "El ejecutor de actualizaciones de contenedores no está activo en este servidor",
		ErrUpdateRunnerSaveFailed:     "No se pudo guardar el ajuste del ejecutor de actualizaciones de contenedores",
		ErrUpdateHistoryNotFound:      "No se encontró esa entrada del historial de actualizaciones",
		ErrUpdateNotOverridable:       "Solo se puede aplicar de todos modos una actualización que una comprobación retuvo",
		ErrUpdateNothingToApply:       "El contenedor ya usa la imagen más reciente o ya no existe",
		ErrUpdateOverrideFailed:       "Falló la aplicación de la actualización retenida",
		ErrUpdateRunStartFailed:       "No se pudo iniciar la ejecución de la política",
		ErrRegistryTagsUnavailable:    "El registro no devolvió las etiquetas de la imagen",
		ErrUpdateStrategyUnsupported:  "La estrategia debe ser latest, digest o semver",
		ErrUpdateInvalidHealthTimeout: "La espera de la comprobación de salud debe estar entre 10 y 900 segundos",
		ErrUpdateInvalidSettle:        "El tiempo de estabilización debe estar entre 1 y 600 segundos y no superar la espera de la comprobación de salud",
		ErrUpdateRolledBack:           "El nuevo contenedor no superó la comprobación de salud, así que se restauró el contenedor anterior",
		ErrUpdateWebhookRefused:       "Se rechazó la entrega del webhook",
		ErrUpdateWebhookReplay:        "Esa entrega ya se recibió",
		ErrUpdateWebhookNotFound:      "No se encontró ese webhook",
		ErrUpdateWebhookInvalidKind:   "El tipo de webhook debe ser generic, dockerhub, github o harbor",
		ErrUpdateWebhookInvalidName:   "El nombre del webhook debe tener de 1 a 100 caracteres",
		ErrUpdateWebhookFailed:        "No se pudo guardar o leer el webhook",
		ErrUpdateWebhookScope:         "El alcance nombra una política o un entorno que no existe",
		ErrUpdateWebhookStale:         "La entrega no tiene una marca de tiempo reciente o tiene más de 12 horas",
	},
	i18n.FR: {
		ErrUpdateInvalidScanGate:      "Le contrôle des vulnérabilités doit être désactivé, sans nouvelles critiques, ou sans nouvelles critiques ou élevées",
		ErrUpdateInvalidImageAge:      "La durée de rétention doit être comprise entre 0 et 720 heures",
		ErrUpdateInvalidSchedule:      "La planification n’est pas une expression cron valide à cinq champs",
		ErrUpdateRunnerUnavailable:    "L’exécuteur de mises à jour des conteneurs n’est pas actif sur ce serveur",
		ErrUpdateRunnerSaveFailed:     "Impossible d’enregistrer le réglage de l’exécuteur de mises à jour des conteneurs",
		ErrUpdateHistoryNotFound:      "Cette entrée de l’historique des mises à jour est introuvable",
		ErrUpdateNotOverridable:       "Seule une mise à jour retenue par un contrôle peut être appliquée quand même",
		ErrUpdateNothingToApply:       "Le conteneur utilise déjà l’image la plus récente ou n’existe plus",
		ErrUpdateOverrideFailed:       "L’application de la mise à jour retenue a échoué",
		ErrUpdateRunStartFailed:       "Impossible de lancer l’exécution de la politique",
		ErrRegistryTagsUnavailable:    "Le registre n’a pas renvoyé les tags de l’image",
		ErrUpdateStrategyUnsupported:  "La stratégie doit être latest, digest ou semver",
		ErrUpdateInvalidHealthTimeout: "L’attente du contrôle de santé doit être comprise entre 10 et 900 secondes",
		ErrUpdateInvalidSettle:        "Le temps de stabilisation doit être compris entre 1 et 600 secondes et ne pas dépasser l’attente du contrôle de santé",
		ErrUpdateRolledBack:           "Le nouveau conteneur a échoué au contrôle de santé, l’ancien conteneur a donc été restauré",
		ErrUpdateWebhookRefused:       "La livraison du webhook a été refusée",
		ErrUpdateWebhookReplay:        "Cette livraison a déjà été reçue",
		ErrUpdateWebhookNotFound:      "Ce webhook est introuvable",
		ErrUpdateWebhookInvalidKind:   "Le type de webhook doit être generic, dockerhub, github ou harbor",
		ErrUpdateWebhookInvalidName:   "Le nom du webhook doit comporter de 1 à 100 caractères",
		ErrUpdateWebhookFailed:        "Impossible d’enregistrer ou de lire le webhook",
		ErrUpdateWebhookScope:         "La portée désigne une politique ou un environnement inexistant",
		ErrUpdateWebhookStale:         "La livraison n’a pas d’horodatage récent ou date de plus de 12 heures",
	},
	i18n.PT: {
		ErrUpdateInvalidScanGate:      "A verificação de vulnerabilidades deve estar desativada, sem novas críticas, ou sem novas críticas ou altas",
		ErrUpdateInvalidImageAge:      "O tempo de retenção deve estar entre 0 e 720 horas",
		ErrUpdateInvalidSchedule:      "O agendamento não é uma expressão cron válida de cinco campos",
		ErrUpdateRunnerUnavailable:    "O executor de atualizações de contêineres não está ativo neste servidor",
		ErrUpdateRunnerSaveFailed:     "Não foi possível salvar a configuração do executor de atualizações de contêineres",
		ErrUpdateHistoryNotFound:      "Essa entrada do histórico de atualizações não foi encontrada",
		ErrUpdateNotOverridable:       "Só uma atualização retida por uma verificação pode ser aplicada mesmo assim",
		ErrUpdateNothingToApply:       "O contêiner já usa a imagem mais recente ou não existe mais",
		ErrUpdateOverrideFailed:       "Falha ao aplicar a atualização retida",
		ErrUpdateRunStartFailed:       "Não foi possível iniciar a execução da política",
		ErrRegistryTagsUnavailable:    "O registro não listou as tags da imagem",
		ErrUpdateStrategyUnsupported:  "A estratégia deve ser latest, digest ou semver",
		ErrUpdateInvalidHealthTimeout: "A espera da verificação de saúde deve estar entre 10 e 900 segundos",
		ErrUpdateInvalidSettle:        "O tempo de estabilização deve estar entre 1 e 600 segundos e não pode exceder a espera da verificação de saúde",
		ErrUpdateRolledBack:           "O novo contêiner falhou na verificação de saúde, por isso o contêiner anterior foi restaurado",
		ErrUpdateWebhookRefused:       "A entrega do webhook foi recusada",
		ErrUpdateWebhookReplay:        "Essa entrega já foi recebida",
		ErrUpdateWebhookNotFound:      "Esse webhook não foi encontrado",
		ErrUpdateWebhookInvalidKind:   "O tipo de webhook deve ser generic, dockerhub, github ou harbor",
		ErrUpdateWebhookInvalidName:   "O nome do webhook deve ter de 1 a 100 caracteres",
		ErrUpdateWebhookFailed:        "Não foi possível salvar ou ler o webhook",
		ErrUpdateWebhookScope:         "O escopo cita uma política ou um ambiente que não existe",
		ErrUpdateWebhookStale:         "A entrega não tem um carimbo de data recente ou tem mais de 12 horas",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("updates", containerUpdateMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
