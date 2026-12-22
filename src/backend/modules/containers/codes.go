// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package containers

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrContainerListFailed        i18n.MsgCode = "err.container.list_failed"
	ErrContainerCreateFailed      i18n.MsgCode = "err.container.create_failed"
	ErrContainerRemoveFailed      i18n.MsgCode = "err.container.remove_failed"
	ErrContainerStartFailed       i18n.MsgCode = "err.container.start_failed"
	ErrContainerStopFailed        i18n.MsgCode = "err.container.stop_failed"
	ErrContainerRestartFailed     i18n.MsgCode = "err.container.restart_failed"
	ErrContainerPauseFailed       i18n.MsgCode = "err.container.pause_failed"
	ErrContainerUnpauseFailed     i18n.MsgCode = "err.container.unpause_failed"
	ErrContainerKillFailed        i18n.MsgCode = "err.container.kill_failed"
	ErrContainerUpdateFailed      i18n.MsgCode = "err.container.update_failed"
	ErrContainerRenameFailed      i18n.MsgCode = "err.container.rename_failed"
	ErrContainerRecreateFailed    i18n.MsgCode = "err.container.recreate_failed"
	ErrContainerPruneFailed       i18n.MsgCode = "err.container.prune_failed"
	ErrContainerLogsFailed        i18n.MsgCode = "err.container.logs_failed"
	ErrContainerStatsFailed       i18n.MsgCode = "err.container.stats_failed"
	ErrContainerTopFailed         i18n.MsgCode = "err.container.top_failed"
	ErrContainerFilesFailed       i18n.MsgCode = "err.container.files_failed"
	ErrSecretPathForbidden        i18n.MsgCode = "err.container.secret_path_forbidden"
	ErrContainerShellsFailed      i18n.MsgCode = "err.container.shells_failed"
	ErrContainerServicesFailed    i18n.MsgCode = "err.container.services_failed"
	ErrContainerDiffFailed        i18n.MsgCode = "err.container.diff_failed"
	ErrContainerExecBadRequest    i18n.MsgCode = "err.container.exec_bad_request"
	ErrContainerExecFailed        i18n.MsgCode = "err.container.exec_failed"
	ErrContainerExecHistoryFailed i18n.MsgCode = "err.container.exec_history_failed"
	ErrContainerHealthFailed      i18n.MsgCode = "err.container.health_failed"
	ErrContainerImageRequired     i18n.MsgCode = "err.container.image_required"
	ErrContainerNameRequired      i18n.MsgCode = "err.container.name_required"
	ErrContainerNameInvalid       i18n.MsgCode = "err.container.name_invalid"
	ErrContainerSelfStop          i18n.MsgCode = "err.container.self_stop"
	ErrContainerSelfRemove        i18n.MsgCode = "err.container.self_remove"
	ErrContainerSelfRestart       i18n.MsgCode = "err.container.self_restart"
	ErrContainerSelfPause         i18n.MsgCode = "err.container.self_pause"
	ErrContainerSelfKill          i18n.MsgCode = "err.container.self_kill"
	MsgContainerStarted           i18n.MsgCode = "msg.container.started"
	MsgContainerStopped           i18n.MsgCode = "msg.container.stopped"
	MsgContainerRestarted         i18n.MsgCode = "msg.container.restarted"
	MsgContainerPaused            i18n.MsgCode = "msg.container.paused"
	MsgContainerUnpaused          i18n.MsgCode = "msg.container.unpaused"
	MsgContainerKilled            i18n.MsgCode = "msg.container.killed"
	MsgContainerRenamed           i18n.MsgCode = "msg.container.renamed"
	MsgContainerActionCompleted   i18n.MsgCode = "msg.container.action_completed"
	ErrContainerFileReadFailed    i18n.MsgCode = "err.container.file_read_failed"
	ErrContainerFileWriteFailed   i18n.MsgCode = "err.container.file_write_failed"
	ErrContainerFileUploadFailed  i18n.MsgCode = "err.container.file_upload_failed"
	ErrContainerFileMkdirFailed   i18n.MsgCode = "err.container.file_mkdir_failed"
	ErrContainerFileRenameFailed  i18n.MsgCode = "err.container.file_rename_failed"
	ErrContainerFileChmodFailed   i18n.MsgCode = "err.container.file_chmod_failed"
	ErrContainerFileDeleteFailed  i18n.MsgCode = "err.container.file_delete_failed"
	ErrContainerFileTooLarge      i18n.MsgCode = "err.container.file_too_large"
	ErrContainerFileNameRequired  i18n.MsgCode = "err.container.file_name_required"
	ErrContainerFileModeInvalid   i18n.MsgCode = "err.container.file_mode_invalid"
	ErrContainerUpdateCheckFailed i18n.MsgCode = "err.container.update_check_failed"
)

// containersMessages holds the six translations of every code above.
var containersMessages = i18n.Messages{
	i18n.EN: {
		ErrContainerListFailed:        "Failed to list containers",
		ErrContainerCreateFailed:      "Failed to create container",
		ErrContainerRemoveFailed:      "Failed to remove container",
		ErrContainerStartFailed:       "Failed to start container",
		ErrContainerStopFailed:        "Failed to stop container",
		ErrContainerRestartFailed:     "Failed to restart container",
		ErrContainerPauseFailed:       "Failed to pause container",
		ErrContainerUnpauseFailed:     "Failed to unpause container",
		ErrContainerKillFailed:        "Failed to kill container",
		ErrContainerUpdateFailed:      "Failed to update container",
		ErrContainerRenameFailed:      "Failed to rename container",
		ErrContainerRecreateFailed:    "Failed to recreate container",
		ErrContainerPruneFailed:       "Failed to prune containers",
		ErrContainerLogsFailed:        "Failed to fetch container logs",
		ErrContainerStatsFailed:       "Failed to fetch container stats",
		ErrContainerTopFailed:         "Failed to fetch processes",
		ErrContainerFilesFailed:       "Failed to list files",
		ErrSecretPathForbidden:        "Reading the secret mount requires the secrets.reveal permission",
		ErrContainerShellsFailed:      "Failed to detect shells",
		ErrContainerServicesFailed:    "Failed to detect services",
		ErrContainerDiffFailed:        "Failed to read the container filesystem changes",
		ErrContainerExecBadRequest:    "Invalid exec request",
		ErrContainerExecFailed:        "Command execution failed",
		ErrContainerExecHistoryFailed: "Failed to load the command history",
		ErrContainerHealthFailed:      "Failed to read the container health status",
		ErrContainerImageRequired:     "Image is required",
		ErrContainerNameRequired:      "Container name is required",
		ErrContainerNameInvalid:       "Container name may only contain letters, numbers, dots, underscores, and hyphens",
		ErrContainerSelfStop:          "Cannot stop the McHarbor container from its own UI",
		ErrContainerSelfRemove:        "Cannot remove the McHarbor container from its own UI",
		ErrContainerSelfRestart:       "Cannot restart the McHarbor container from its own UI",
		ErrContainerSelfPause:         "Cannot pause the McHarbor container from its own UI",
		ErrContainerSelfKill:          "Cannot kill the McHarbor container from its own UI",
		MsgContainerStarted:           "Container started",
		MsgContainerStopped:           "Container stopped",
		MsgContainerRestarted:         "Container restarted",
		MsgContainerPaused:            "Container paused",
		MsgContainerUnpaused:          "Container unpaused",
		MsgContainerKilled:            "Container killed",
		MsgContainerRenamed:           "Container renamed",
		MsgContainerActionCompleted:   "Container action completed",
		ErrContainerFileReadFailed:    "Failed to read file from container",
		ErrContainerFileWriteFailed:   "Failed to write file to container",
		ErrContainerFileUploadFailed:  "Failed to upload file to container",
		ErrContainerFileMkdirFailed:   "Failed to create directory in container",
		ErrContainerFileRenameFailed:  "Failed to rename file in container",
		ErrContainerFileChmodFailed:   "Failed to change file permissions",
		ErrContainerFileDeleteFailed:  "Failed to delete file from container",
		ErrContainerFileTooLarge:      "File is too large",
		ErrContainerFileNameRequired:  "File name is required",
		ErrContainerFileModeInvalid:   "Invalid file mode",
		ErrContainerUpdateCheckFailed: "Failed to check for container image updates",
	},
	i18n.NL: { //nolint:gosec // G101: i18n message text, not a credential
		ErrContainerListFailed:        "Kan containers niet ophalen",
		ErrContainerCreateFailed:      "Kan container niet aanmaken",
		ErrContainerRemoveFailed:      "Kan container niet verwijderen",
		ErrContainerStartFailed:       "Kan container niet starten",
		ErrContainerStopFailed:        "Kan container niet stoppen",
		ErrContainerRestartFailed:     "Kan container niet herstarten",
		ErrContainerPauseFailed:       "Kan container niet pauzeren",
		ErrContainerUnpauseFailed:     "Kan container niet hervatten",
		ErrContainerKillFailed:        "Kan container niet be\u00ebindigen",
		ErrContainerUpdateFailed:      "Kan container niet bijwerken",
		ErrContainerRenameFailed:      "Kan container niet hernoemen",
		ErrContainerRecreateFailed:    "Kan container niet opnieuw aanmaken",
		ErrContainerPruneFailed:       "Kan containers niet opschonen",
		ErrContainerLogsFailed:        "Kan containerlogboeken niet ophalen",
		ErrContainerStatsFailed:       "Kan containerstatistieken niet ophalen",
		ErrContainerTopFailed:         "Kan processen niet ophalen",
		ErrContainerFilesFailed:       "Kan bestanden niet ophalen",
		ErrSecretPathForbidden:        "Het lezen van de secret-mount vereist de rechten secrets.reveal",
		ErrContainerShellsFailed:      "Kan shells niet detecteren",
		ErrContainerServicesFailed:    "Kan services niet detecteren",
		ErrContainerDiffFailed:        "Lezen van de bestandssysteemwijzigingen van de container mislukt",
		ErrContainerExecBadRequest:    "Ongeldig exec-verzoek",
		ErrContainerExecFailed:        "Uitvoeren van de opdracht mislukt",
		ErrContainerExecHistoryFailed: "Laden van de opdrachtgeschiedenis mislukt",
		ErrContainerHealthFailed:      "Lezen van de gezondheidsstatus van de container mislukt",
		ErrContainerImageRequired:     "Image is vereist",
		ErrContainerNameRequired:      "Containernaam is vereist",
		ErrContainerNameInvalid:       "Containernaam mag alleen letters, cijfers, punten, underscores en koppeltekens bevatten",
		ErrContainerSelfStop:          "Kan de McHarbor-container niet stoppen vanuit de eigen UI",
		ErrContainerSelfRemove:        "Kan de McHarbor-container niet verwijderen vanuit de eigen UI",
		ErrContainerSelfRestart:       "Kan de McHarbor-container niet herstarten vanuit de eigen UI",
		ErrContainerSelfPause:         "Kan de McHarbor-container niet pauzeren vanuit de eigen UI",
		ErrContainerSelfKill:          "Kan de McHarbor-container niet be\u00ebindigen vanuit de eigen UI",
		MsgContainerStarted:           "Container gestart",
		MsgContainerStopped:           "Container gestopt",
		MsgContainerRestarted:         "Container herstart",
		MsgContainerPaused:            "Container gepauzeerd",
		MsgContainerUnpaused:          "Container hervat",
		MsgContainerKilled:            "Container be\u00ebindigd",
		MsgContainerRenamed:           "Container hernoemd",
		MsgContainerActionCompleted:   "Containeractie voltooid",
		ErrContainerFileReadFailed:    "Kan bestand niet lezen uit container",
		ErrContainerFileWriteFailed:   "Kan bestand niet schrijven naar container",
		ErrContainerFileUploadFailed:  "Kan bestand niet uploaden naar container",
		ErrContainerFileMkdirFailed:   "Kan map niet aanmaken in container",
		ErrContainerFileRenameFailed:  "Kan bestand niet hernoemen in container",
		ErrContainerFileChmodFailed:   "Kan bestandsrechten niet wijzigen",
		ErrContainerFileDeleteFailed:  "Kan bestand niet verwijderen uit container",
		ErrContainerFileTooLarge:      "Bestand is te groot",
		ErrContainerFileNameRequired:  "Bestandsnaam is vereist",
		ErrContainerFileModeInvalid:   "Ongeldige bestandsmodus",
		ErrContainerUpdateCheckFailed: "Kan container image updates niet controleren",
	},
	i18n.DE: { //nolint:gosec // G101: i18n message text, not a credential
		ErrContainerListFailed:        "Container konnten nicht aufgelistet werden",
		ErrContainerCreateFailed:      "Container konnte nicht erstellt werden",
		ErrContainerRemoveFailed:      "Container konnte nicht entfernt werden",
		ErrContainerStartFailed:       "Container konnte nicht gestartet werden",
		ErrContainerStopFailed:        "Container konnte nicht gestoppt werden",
		ErrContainerRestartFailed:     "Container konnte nicht neu gestartet werden",
		ErrContainerPauseFailed:       "Container konnte nicht pausiert werden",
		ErrContainerUnpauseFailed:     "Container konnte nicht fortgesetzt werden",
		ErrContainerKillFailed:        "Container konnte nicht beendet werden",
		ErrContainerUpdateFailed:      "Container konnte nicht aktualisiert werden",
		ErrContainerRenameFailed:      "Container konnte nicht umbenannt werden",
		ErrContainerRecreateFailed:    "Container konnte nicht neu erstellt werden",
		ErrContainerPruneFailed:       "Container konnten nicht bereinigt werden",
		ErrContainerLogsFailed:        "Containerprotokolle konnten nicht abgerufen werden",
		ErrContainerStatsFailed:       "Containerstatistiken konnten nicht abgerufen werden",
		ErrContainerTopFailed:         "Prozesse konnten nicht abgerufen werden",
		ErrContainerFilesFailed:       "Dateien konnten nicht aufgelistet werden",
		ErrSecretPathForbidden:        "Das Lesen des Secret-Mounts erfordert die Berechtigung secrets.reveal",
		ErrContainerShellsFailed:      "Shells konnten nicht erkannt werden",
		ErrContainerServicesFailed:    "Dienste konnten nicht erkannt werden",
		ErrContainerDiffFailed:        "Lesen der Dateisystemänderungen des Containers fehlgeschlagen",
		ErrContainerExecBadRequest:    "Ungültige Exec-Anfrage",
		ErrContainerExecFailed:        "Befehlsausführung fehlgeschlagen",
		ErrContainerExecHistoryFailed: "Laden des Befehlsverlaufs fehlgeschlagen",
		ErrContainerHealthFailed:      "Lesen des Zustands des Containers fehlgeschlagen",
		ErrContainerImageRequired:     "Image ist erforderlich",
		ErrContainerNameRequired:      "Containername ist erforderlich",
		ErrContainerNameInvalid:       "Containername darf nur Buchstaben, Zahlen, Punkte, Unterstriche und Bindestriche enthalten",
		ErrContainerSelfStop:          "Der McHarbor-Container kann nicht \u00fcber die eigene Oberfl\u00e4che gestoppt werden",
		ErrContainerSelfRemove:        "Der McHarbor-Container kann nicht \u00fcber die eigene Oberfl\u00e4che entfernt werden",
		ErrContainerSelfRestart:       "Der McHarbor-Container kann nicht \u00fcber die eigene Oberfl\u00e4che neu gestartet werden",
		ErrContainerSelfPause:         "Der McHarbor-Container kann nicht \u00fcber die eigene Oberfl\u00e4che pausiert werden",
		ErrContainerSelfKill:          "Der McHarbor-Container kann nicht \u00fcber die eigene Oberfl\u00e4che beendet werden",
		MsgContainerStarted:           "Container gestartet",
		MsgContainerStopped:           "Container gestoppt",
		MsgContainerRestarted:         "Container neu gestartet",
		MsgContainerPaused:            "Container pausiert",
		MsgContainerUnpaused:          "Container fortgesetzt",
		MsgContainerKilled:            "Container beendet",
		MsgContainerRenamed:           "Container umbenannt",
		MsgContainerActionCompleted:   "Containeraktion abgeschlossen",
		ErrContainerFileReadFailed:    "Datei konnte nicht aus dem Container gelesen werden",
		ErrContainerFileWriteFailed:   "Datei konnte nicht in den Container geschrieben werden",
		ErrContainerFileUploadFailed:  "Datei konnte nicht in den Container hochgeladen werden",
		ErrContainerFileMkdirFailed:   "Verzeichnis konnte nicht im Container erstellt werden",
		ErrContainerFileRenameFailed:  "Datei konnte nicht im Container umbenannt werden",
		ErrContainerFileChmodFailed:   "Dateiberechtigungen konnten nicht geändert werden",
		ErrContainerFileDeleteFailed:  "Datei konnte nicht aus dem Container gelöscht werden",
		ErrContainerFileTooLarge:      "Datei ist zu groß",
		ErrContainerFileNameRequired:  "Dateiname ist erforderlich",
		ErrContainerFileModeInvalid:   "Ungültiger Dateimodus",
		ErrContainerUpdateCheckFailed: "Überprüfung auf Container-Image-Updates fehlgeschlagen",
	},
	i18n.ES: { //nolint:gosec // G101: i18n message text, not a credential
		ErrContainerListFailed:        "No se pudieron enumerar los contenedores",
		ErrContainerCreateFailed:      "No se pudo crear el contenedor",
		ErrContainerRemoveFailed:      "No se pudo eliminar el contenedor",
		ErrContainerStartFailed:       "No se pudo iniciar el contenedor",
		ErrContainerStopFailed:        "No se pudo detener el contenedor",
		ErrContainerRestartFailed:     "No se pudo reiniciar el contenedor",
		ErrContainerPauseFailed:       "No se pudo pausar el contenedor",
		ErrContainerUnpauseFailed:     "No se pudo reanudar la pausa del contenedor",
		ErrContainerKillFailed:        "No se pudo cerrar el contenedor",
		ErrContainerUpdateFailed:      "No se pudo actualizar el contenedor",
		ErrContainerRenameFailed:      "No se pudo cambiar el nombre del contenedor",
		ErrContainerRecreateFailed:    "No se pudo recrear el contenedor",
		ErrContainerPruneFailed:       "No se pudieron podar los contenedores",
		ErrContainerLogsFailed:        "No se pudieron recuperar los registros del contenedor",
		ErrContainerStatsFailed:       "No se pudieron recuperar las estadísticas del contenedor",
		ErrContainerTopFailed:         "No se pudieron recuperar los procesos",
		ErrContainerFilesFailed:       "No se pudieron enumerar los archivos",
		ErrSecretPathForbidden:        "Leer el montaje de secretos requiere el permiso secrets.reveal",
		ErrContainerShellsFailed:      "No se pudieron detectar proyectiles",
		ErrContainerServicesFailed:    "No se pudieron detectar los servicios",
		ErrContainerDiffFailed:        "No se pudieron leer los cambios del sistema de archivos del contenedor",
		ErrContainerExecBadRequest:    "Solicitud de ejecución no válida",
		ErrContainerExecFailed:        "La ejecución del comando falló",
		ErrContainerExecHistoryFailed: "No se pudo cargar el historial de comandos",
		ErrContainerHealthFailed:      "No se pudo leer el estado de salud del contenedor",
		ErrContainerImageRequired:     "Se requiere imagen",
		ErrContainerNameRequired:      "El nombre del contenedor es obligatorio",
		ErrContainerNameInvalid:       "El nombre del contenedor solo puede contener letras, numeros, puntos, guiones bajos y guiones",
		ErrContainerSelfStop:          "No se puede detener el contenedor McHarbor desde su propia interfaz de usuario",
		ErrContainerSelfRemove:        "No se puede eliminar el contenedor McHarbor de su propia interfaz de usuario",
		ErrContainerSelfRestart:       "No se puede reiniciar el contenedor McHarbor desde su propia interfaz de usuario",
		ErrContainerSelfPause:         "No se puede pausar el contenedor McHarbor desde su propia interfaz de usuario",
		ErrContainerSelfKill:          "No se puede eliminar el contenedor McHarbor desde su propia interfaz de usuario",
		MsgContainerStarted:           "Contenedor iniciado",
		MsgContainerStopped:           "Contenedor detenido",
		MsgContainerRestarted:         "Contenedor reiniciado",
		MsgContainerPaused:            "Contenedor en pausa",
		MsgContainerUnpaused:          "Contenedor sin pausa",
		MsgContainerKilled:            "Contenedor asesinado",
		MsgContainerRenamed:           "Contenedor renombrado",
		MsgContainerActionCompleted:   "Acción del contenedor completada",
		ErrContainerFileReadFailed:    "No se pudo leer el archivo del contenedor",
		ErrContainerFileWriteFailed:   "No se pudo escribir el archivo en el contenedor",
		ErrContainerFileUploadFailed:  "No se pudo cargar el archivo al contenedor",
		ErrContainerFileMkdirFailed:   "No se pudo crear el directorio en el contenedor",
		ErrContainerFileRenameFailed:  "No se pudo cambiar el nombre del archivo en el contenedor",
		ErrContainerFileChmodFailed:   "No se pudieron cambiar los permisos del archivo",
		ErrContainerFileDeleteFailed:  "No se pudo eliminar el archivo del contenedor",
		ErrContainerFileTooLarge:      "El archivo es demasiado grande",
		ErrContainerFileNameRequired:  "El nombre del archivo es obligatorio.",
		ErrContainerFileModeInvalid:   "Modo de archivo no válido",
		ErrContainerUpdateCheckFailed: "No se pudieron verificar las actualizaciones de la imagen del contenedor",
	},
	i18n.FR: { //nolint:gosec // G101: i18n message text, not a credential
		ErrContainerListFailed:        "Échec de la liste des conteneurs",
		ErrContainerCreateFailed:      "Échec de la création du conteneur",
		ErrContainerRemoveFailed:      "Échec de la suppression du conteneur",
		ErrContainerStartFailed:       "Échec du démarrage du conteneur",
		ErrContainerStopFailed:        "Échec de l'arrêt du conteneur",
		ErrContainerRestartFailed:     "Échec du redémarrage du conteneur",
		ErrContainerPauseFailed:       "Échec de la mise en pause du conteneur",
		ErrContainerUnpauseFailed:     "Échec de la reprise du conteneur",
		ErrContainerKillFailed:        "Échec de la suppression du conteneur",
		ErrContainerUpdateFailed:      "Échec de la mise à jour du conteneur",
		ErrContainerRenameFailed:      "Échec du renommage du conteneur",
		ErrContainerRecreateFailed:    "Échec de la recréation du conteneur",
		ErrContainerPruneFailed:       "Échec de l'élagage des conteneurs",
		ErrContainerLogsFailed:        "Échec de la récupération des journaux du conteneur",
		ErrContainerStatsFailed:       "Échec de la récupération des statistiques du conteneur",
		ErrContainerTopFailed:         "Échec de la récupération des processus",
		ErrContainerFilesFailed:       "Échec de la liste des fichiers",
		ErrSecretPathForbidden:        "La lecture du montage de secrets requiert la permission secrets.reveal",
		ErrContainerShellsFailed:      "Échec de la détection des obus",
		ErrContainerServicesFailed:    "Échec de la détection des services",
		ErrContainerDiffFailed:        "Échec de la lecture des modifications du système de fichiers du conteneur",
		ErrContainerExecBadRequest:    "Requête exec invalide",
		ErrContainerExecFailed:        "L'exécution de la commande a échoué",
		ErrContainerExecHistoryFailed: "Échec du chargement de l'historique des commandes",
		ErrContainerHealthFailed:      "Échec de la lecture de l'état de santé du conteneur",
		ErrContainerImageRequired:     "L'image est requise",
		ErrContainerNameRequired:      "Le nom du conteneur est obligatoire",
		ErrContainerNameInvalid:       "Le nom du conteneur ne peut contenir que des lettres, chiffres, points, traits de soulignement et tirets",
		ErrContainerSelfStop:          "Impossible d'arrêter le conteneur McHarbor depuis sa propre interface utilisateur",
		ErrContainerSelfRemove:        "Impossible de supprimer le conteneur McHarbor de sa propre interface utilisateur",
		ErrContainerSelfRestart:       "Impossible de redémarrer le conteneur McHarbor à partir de sa propre interface utilisateur",
		ErrContainerSelfPause:         "Impossible de suspendre le conteneur McHarbor à partir de sa propre interface utilisateur",
		ErrContainerSelfKill:          "Impossible de tuer le conteneur McHarbor à partir de sa propre interface utilisateur",
		MsgContainerStarted:           "Conteneur démarré",
		MsgContainerStopped:           "Conteneur arrêté",
		MsgContainerRestarted:         "Conteneur redémarré",
		MsgContainerPaused:            "Conteneur mis en pause",
		MsgContainerUnpaused:          "Conteneur réactivé",
		MsgContainerKilled:            "Conteneur tué",
		MsgContainerRenamed:           "Conteneur renommé",
		MsgContainerActionCompleted:   "Action sur le conteneur terminée",
		ErrContainerFileReadFailed:    "Échec de la lecture du fichier à partir du conteneur",
		ErrContainerFileWriteFailed:   "Échec de l'écriture du fichier dans le conteneur",
		ErrContainerFileUploadFailed:  "Échec du téléchargement du fichier vers le conteneur",
		ErrContainerFileMkdirFailed:   "Échec de la création du répertoire dans le conteneur",
		ErrContainerFileRenameFailed:  "Échec de la renommage du fichier dans le conteneur",
		ErrContainerFileChmodFailed:   "Échec de la modification des autorisations de fichiers",
		ErrContainerFileDeleteFailed:  "Échec de la suppression du fichier du conteneur",
		ErrContainerFileTooLarge:      "Le fichier est trop volumineux",
		ErrContainerFileNameRequired:  "Le nom du fichier est obligatoire",
		ErrContainerFileModeInvalid:   "Mode de fichier invalide",
		ErrContainerUpdateCheckFailed: "Échec de la vérification des mises à jour de l'image du conteneur",
	},
	i18n.PT: { //nolint:gosec // G101: i18n message text, not a credential
		ErrContainerListFailed:        "Falha ao listar contêineres",
		ErrContainerCreateFailed:      "Falha ao criar contêiner",
		ErrContainerRemoveFailed:      "Falha ao remover o contêiner",
		ErrContainerStartFailed:       "Falha ao iniciar o contêiner",
		ErrContainerStopFailed:        "Falha ao parar o contêiner",
		ErrContainerRestartFailed:     "Falha ao reiniciar o contêiner",
		ErrContainerPauseFailed:       "Falha ao pausar o contêiner",
		ErrContainerUnpauseFailed:     "Falha ao retomar o contêiner",
		ErrContainerKillFailed:        "Falha ao eliminar o contêiner",
		ErrContainerUpdateFailed:      "Falha ao atualizar o contêiner",
		ErrContainerRenameFailed:      "Falha ao renomear o contêiner",
		ErrContainerRecreateFailed:    "Falha ao recriar o contêiner",
		ErrContainerPruneFailed:       "Falha ao remover contêineres",
		ErrContainerLogsFailed:        "Falha ao buscar registros do contêiner",
		ErrContainerStatsFailed:       "Falha ao buscar estatísticas do contêiner",
		ErrContainerTopFailed:         "Falha ao buscar processos",
		ErrContainerFilesFailed:       "Falha ao listar arquivos",
		ErrSecretPathForbidden:        "Ler a montagem de segredos exige a permissão secrets.reveal",
		ErrContainerShellsFailed:      "Falha ao detectar shells",
		ErrContainerServicesFailed:    "Falha ao detectar serviços",
		ErrContainerDiffFailed:        "Falha ao ler as alterações do sistema de ficheiros do contentor",
		ErrContainerExecBadRequest:    "Pedido de execução inválido",
		ErrContainerExecFailed:        "A execução do comando falhou",
		ErrContainerExecHistoryFailed: "Falha ao carregar o histórico de comandos",
		ErrContainerHealthFailed:      "Falha ao ler o estado de funcionamento do contentor",
		ErrContainerImageRequired:     "A imagem é obrigatória",
		ErrContainerNameRequired:      "O nome do contêiner é obrigatório",
		ErrContainerNameInvalid:       "O nome do contêiner só pode conter letras, números, pontos, sublinhados e hifens",
		ErrContainerSelfStop:          "Não é possível parar o contêiner McHarbor em sua própria UI",
		ErrContainerSelfRemove:        "Não é possível remover o contêiner McHarbor de sua própria UI",
		ErrContainerSelfRestart:       "Não é possível reiniciar o contêiner McHarbor a partir de sua própria UI",
		ErrContainerSelfPause:         "Não é possível pausar o contêiner McHarbor em sua própria IU",
		ErrContainerSelfKill:          "Não é possível eliminar o contêiner McHarbor de sua própria UI",
		MsgContainerStarted:           "Contêiner iniciado",
		MsgContainerStopped:           "Contêiner parado",
		MsgContainerRestarted:         "Contêiner reiniciado",
		MsgContainerPaused:            "Contêiner pausado",
		MsgContainerUnpaused:          "Contêiner retomado",
		MsgContainerKilled:            "Contêiner morto",
		MsgContainerRenamed:           "Contêiner renomeado",
		MsgContainerActionCompleted:   "Ação do contêiner concluída",
		ErrContainerFileReadFailed:    "Falha ao ler o arquivo do contêiner",
		ErrContainerFileWriteFailed:   "Falha ao gravar arquivo no contêiner",
		ErrContainerFileUploadFailed:  "Falha ao fazer upload do arquivo para o contêiner",
		ErrContainerFileMkdirFailed:   "Falha ao criar diretório no contêiner",
		ErrContainerFileRenameFailed:  "Falha ao renomear arquivo no contêiner",
		ErrContainerFileChmodFailed:   "Falha ao alterar as permissões do arquivo",
		ErrContainerFileDeleteFailed:  "Falha ao excluir arquivo do contêiner",
		ErrContainerFileTooLarge:      "O arquivo é muito grande",
		ErrContainerFileNameRequired:  "O nome do arquivo é obrigatório",
		ErrContainerFileModeInvalid:   "Modo de arquivo inválido",
		ErrContainerUpdateCheckFailed: "Falha ao verificar atualizações de imagens de contêiner",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("containers", containersMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
