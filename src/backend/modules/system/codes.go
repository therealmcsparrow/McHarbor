// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package system

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	// ErrLogsAgentOutdated names the one log failure the operator can act on:
	// the source exists, their agent is too old to read it.
	ErrLogsAgentOutdated i18n.MsgCode = "err.logs.agent_outdated"
	// Host OS inventory and package updates on an environment's host.
	ErrHostOSInfoFailed           i18n.MsgCode = "err.host.os_info_failed"
	ErrHostDevicesFailed          i18n.MsgCode = "err.host.devices_failed"
	ErrHostUpdateStateFailed      i18n.MsgCode = "err.host.update_state_failed"
	ErrHostUpdateApplyFailed      i18n.MsgCode = "err.host.update_apply_failed"
	ErrHostUpdateJobNotFound      i18n.MsgCode = "err.host.update_job_not_found"
	MsgHostUpdateScheduleSaved    i18n.MsgCode = "msg.host.update_schedule_saved"
	ErrSystemRestartNotScheduled  i18n.MsgCode = "err.system.restart_not_scheduled"
	ErrSystemRestartInspectFailed i18n.MsgCode = "err.system.restart_inspect_failed"
	ErrSystemResetFailed          i18n.MsgCode = "err.system.reset_failed"
	ErrSystemResetNotLocal        i18n.MsgCode = "err.system.reset_not_local"
	ErrSystemResetConfirmMismatch i18n.MsgCode = "err.system.reset_confirm_mismatch"
	MsgSystemRestartScheduled     i18n.MsgCode = "msg.system.restart_scheduled"
	MsgSystemResetScheduled       i18n.MsgCode = "msg.system.reset_scheduled"
)

// systemMessages holds the six translations of every code above.
var systemMessages = i18n.Messages{
	i18n.EN: {
		ErrLogsAgentOutdated:          "This host's agent is too old to read this log. Rebuild the agent and install it on the host.",
		ErrHostOSInfoFailed:           "Failed to read host operating system information",
		ErrHostDevicesFailed:          "Failed to list the host's devices",
		ErrHostUpdateStateFailed:      "Failed to read the host update status",
		ErrHostUpdateApplyFailed:      "Failed to start the host update",
		ErrHostUpdateJobNotFound:      "That host update run no longer exists",
		MsgHostUpdateScheduleSaved:    "Schedule saved",
		ErrSystemRestartNotScheduled:  "Restart was not scheduled",
		ErrSystemRestartInspectFailed: "Failed to inspect the McHarbor container before scheduling restart",
		ErrSystemResetFailed:          "System reset failed",
		ErrSystemResetNotLocal:        "System reset is only available on the local environment",
		ErrSystemResetConfirmMismatch: "The confirmation text does not match",
		MsgSystemRestartScheduled:     "McHarbor restart scheduled",
		MsgSystemResetScheduled:       "System reset scheduled",
	},
	i18n.NL: {
		ErrLogsAgentOutdated:          "De agent van deze host is te oud om dit logboek te lezen. Bouw de agent opnieuw en installeer hem op de host.",
		ErrHostOSInfoFailed:           "Kan informatie over het besturingssysteem van de host niet lezen",
		ErrHostDevicesFailed:          "Kan de apparaten van de host niet weergeven",
		ErrHostUpdateStateFailed:      "Kan de updatestatus van de host niet lezen",
		ErrHostUpdateApplyFailed:      "Kan de host-update niet starten",
		ErrHostUpdateJobNotFound:      "Die host-update bestaat niet meer",
		MsgHostUpdateScheduleSaved:    "Planning opgeslagen",
		ErrSystemRestartNotScheduled:  "Herstart is niet ingepland",
		ErrSystemRestartInspectFailed: "Kan de McHarbor-container niet inspecteren voordat de herstart wordt ingepland",
		ErrSystemResetFailed:          "Systeemherstel mislukt",
		ErrSystemResetNotLocal:        "Systeemherstel is alleen beschikbaar in de lokale omgeving",
		ErrSystemResetConfirmMismatch: "De bevestigingstekst komt niet overeen",
		MsgSystemRestartScheduled:     "McHarbor-herstart ingepland",
		MsgSystemResetScheduled:       "Systeemherstel ingepland",
	},
	i18n.DE: {
		ErrLogsAgentOutdated:          "Der Agent dieses Hosts ist zu alt, um dieses Protokoll zu lesen. Erstellen Sie den Agenten neu und installieren Sie ihn auf dem Host.",
		ErrHostOSInfoFailed:           "Informationen zum Host-Betriebssystem konnten nicht gelesen werden",
		ErrHostDevicesFailed:          "Die Geräte des Hosts konnten nicht aufgelistet werden",
		ErrHostUpdateStateFailed:      "Update-Status des Hosts konnte nicht gelesen werden",
		ErrHostUpdateApplyFailed:      "Host-Update konnte nicht gestartet werden",
		ErrHostUpdateJobNotFound:      "Dieser Host-Update-Lauf existiert nicht mehr",
		MsgHostUpdateScheduleSaved:    "Zeitplan gespeichert",
		ErrSystemRestartNotScheduled:  "Neustart wurde nicht geplant",
		ErrSystemRestartInspectFailed: "Der McHarbor-Container konnte vor dem Neustart nicht inspiziert werden",
		ErrSystemResetFailed:          "Systemzurücksetzung fehlgeschlagen",
		ErrSystemResetNotLocal:        "Die Systemzurücksetzung ist nur in der lokalen Umgebung verfügbar",
		ErrSystemResetConfirmMismatch: "Der Bestätigungstext stimmt nicht überein",
		MsgSystemRestartScheduled:     "McHarbor-Neustart geplant",
		MsgSystemResetScheduled:       "Systemzurücksetzung geplant",
	},
	i18n.ES: {
		ErrLogsAgentOutdated:          "El agente de este host es demasiado antiguo para leer este registro. Vuelva a compilar el agente e instálelo en el host.",
		ErrHostOSInfoFailed:           "No se pudo leer la informacion del sistema operativo del host",
		ErrHostDevicesFailed:          "No se pudieron listar los dispositivos del host",
		ErrHostUpdateStateFailed:      "No se pudo leer el estado de actualizacion del host",
		ErrHostUpdateApplyFailed:      "No se pudo iniciar la actualizacion del host",
		ErrHostUpdateJobNotFound:      "Esa ejecucion de actualizacion ya no existe",
		MsgHostUpdateScheduleSaved:    "Programacion guardada",
		ErrSystemRestartNotScheduled:  "El reinicio no fue programado",
		ErrSystemRestartInspectFailed: "No se pudo inspeccionar el contenedor de McHarbor antes de programar el reinicio",
		ErrSystemResetFailed:          "El restablecimiento del sistema falló",
		ErrSystemResetNotLocal:        "El restablecimiento del sistema solo está disponible en el entorno local",
		ErrSystemResetConfirmMismatch: "El texto de confirmación no coincide",
		MsgSystemRestartScheduled:     "Reinicio de McHarbor programado",
		MsgSystemResetScheduled:       "Restablecimiento del sistema programado",
	},
	i18n.FR: {
		ErrLogsAgentOutdated:          "L'agent de cet hôte est trop ancien pour lire ce journal. Recompilez l'agent et installez-le sur l'hôte.",
		ErrHostOSInfoFailed:           "Impossible de lire les informations du systeme d'exploitation de l'hote",
		ErrHostDevicesFailed:          "Impossible de lister les périphériques de l'hôte",
		ErrHostUpdateStateFailed:      "Impossible de lire l'etat des mises a jour de l'hote",
		ErrHostUpdateApplyFailed:      "Impossible de demarrer la mise a jour de l'hote",
		ErrHostUpdateJobNotFound:      "Cette mise a jour n'existe plus",
		MsgHostUpdateScheduleSaved:    "Planification enregistree",
		ErrSystemRestartNotScheduled:  "Le redémarrage n'a pas été planifié",
		ErrSystemRestartInspectFailed: "Impossible d'inspecter le conteneur McHarbor avant de planifier le redémarrage",
		ErrSystemResetFailed:          "La réinitialisation du système a échoué",
		ErrSystemResetNotLocal:        "La réinitialisation du système n’est disponible que sur l’environnement local",
		ErrSystemResetConfirmMismatch: "Le texte de confirmation ne correspond pas",
		MsgSystemRestartScheduled:     "Redémarrage de McHarbor planifié",
		MsgSystemResetScheduled:       "Réinitialisation du système planifiée",
	},
	i18n.PT: {
		ErrLogsAgentOutdated:          "O agente deste host é antigo demais para ler este registro. Recompile o agente e instale-o no host.",
		ErrHostOSInfoFailed:           "Nao foi possivel ler as informacoes do sistema operativo do anfitriao",
		ErrHostDevicesFailed:          "Não foi possível listar os dispositivos do anfitrião",
		ErrHostUpdateStateFailed:      "Nao foi possivel ler o estado de atualizacao do anfitriao",
		ErrHostUpdateApplyFailed:      "Nao foi possivel iniciar a atualizacao do anfitriao",
		ErrHostUpdateJobNotFound:      "Essa atualizacao ja nao existe",
		MsgHostUpdateScheduleSaved:    "Agendamento guardado",
		ErrSystemRestartNotScheduled:  "O reinício não foi agendado",
		ErrSystemRestartInspectFailed: "Falha ao inspecionar o contêiner do McHarbor antes de agendar o reinício",
		ErrSystemResetFailed:          "A reposição do sistema falhou",
		ErrSystemResetNotLocal:        "A reposição do sistema só está disponível no ambiente local",
		ErrSystemResetConfirmMismatch: "O texto de confirmação não coincide",
		MsgSystemRestartScheduled:     "Reinício do McHarbor agendado",
		MsgSystemResetScheduled:       "Reposição do sistema agendada",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("system", systemMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
