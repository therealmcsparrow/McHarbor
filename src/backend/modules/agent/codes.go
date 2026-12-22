// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agent

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrAgentNotFound               i18n.MsgCode = "err.agent.not_found"
	ErrAgentDeployFailed           i18n.MsgCode = "err.agent.deploy_failed"
	ErrAgentDeploySSHRequired      i18n.MsgCode = "err.agent.deploy_ssh_required"
	ErrAgentDeployHostKeyRequired  i18n.MsgCode = "err.agent.deploy_host_key_required"
	ErrAgentDeployInvalidMethod    i18n.MsgCode = "err.agent.deploy_invalid_method"
	ErrAgentDeploySSHKeyInvalid    i18n.MsgCode = "err.agent.deploy_ssh_key_invalid"
	ErrAgentDeployHostKeyMismatch  i18n.MsgCode = "err.agent.deploy_host_key_mismatch"
	ErrAgentDeploySSHConnectFailed i18n.MsgCode = "err.agent.deploy_ssh_connect_failed"
	ErrAgentDeployOSDetectFailed   i18n.MsgCode = "err.agent.deploy_os_detect_failed"
	ErrAgentDeployPrereqFailed     i18n.MsgCode = "err.agent.deploy_prereq_failed"
	ErrAgentPrereqNoneSelected     i18n.MsgCode = "err.agent.prereq_none_selected"
	ErrAgentPrereqNoEscalation     i18n.MsgCode = "err.agent.prereq_no_escalation"
	ErrAgentDeploySecretUnresolved i18n.MsgCode = "err.agent.deploy_secret_unresolved"
	ErrAgentDeployNoSaved          i18n.MsgCode = "err.agent.deploy_no_saved"
	ErrAgentDeployCommandFailed    i18n.MsgCode = "err.agent.deploy_command_failed"
	ErrAgentInstallTokenFailed     i18n.MsgCode = "err.agent.install_token_failed"
	ErrAgentLogsFailed             i18n.MsgCode = "err.agent.logs_failed"
	MsgAgentAccessSaved            i18n.MsgCode = "msg.agent.access_saved"
)

// agentMessages holds the six translations of every code above.
var agentMessages = i18n.Messages{
	i18n.EN: {
		ErrAgentNotFound:               "Agent not found",
		ErrAgentDeployFailed:           "Failed to deploy agent",
		ErrAgentDeploySSHRequired:      "SSH host, user, and key are required for deployment",
		ErrAgentDeployHostKeyRequired:  "SSH host fingerprint is required for deployment",
		ErrAgentDeployInvalidMethod:    "Invalid deployment method",
		ErrAgentDeploySSHKeyInvalid:    "Invalid SSH private key",
		ErrAgentDeployHostKeyMismatch:  "SSH host key verification failed",
		ErrAgentDeploySSHConnectFailed: "SSH connection failed",
		ErrAgentDeployOSDetectFailed:   "Failed to detect remote OS",
		ErrAgentDeployPrereqFailed:     "Installing the prerequisites failed on the remote host",
		ErrAgentPrereqNoneSelected:     "No prerequisites were selected",
		ErrAgentPrereqNoEscalation:     "No way to run privileged commands on this host: the user is not root, sudo is unavailable, and no root password was given",
		ErrAgentDeploySecretUnresolved: "A secret reference in the connection details could not be resolved",
		ErrAgentDeployNoSaved:          "No saved deployment for this environment",
		ErrAgentDeployCommandFailed:    "Deployment command failed",
		ErrAgentInstallTokenFailed:     "Failed to create install token",
		ErrAgentLogsFailed:             "Failed to load agent log",
		MsgAgentAccessSaved:            "Access settings saved",
	},
	i18n.NL: { //nolint:gosec // G101: i18n message text, not a credential
		ErrAgentNotFound:               "Agent niet gevonden",
		ErrAgentDeployFailed:           "Kan agent niet implementeren",
		ErrAgentDeploySSHRequired:      "SSH-host, gebruiker en sleutel zijn vereist voor implementatie",
		ErrAgentDeployHostKeyRequired:  "SSH-hostvingerafdruk is vereist voor implementatie",
		ErrAgentDeployInvalidMethod:    "Ongeldige implementatiemethode",
		ErrAgentDeploySSHKeyInvalid:    "Ongeldige SSH-privesleutel",
		ErrAgentDeployHostKeyMismatch:  "SSH-hostsleutelverificatie mislukt",
		ErrAgentDeploySSHConnectFailed: "SSH-verbinding mislukt",
		ErrAgentDeployOSDetectFailed:   "Kan extern besturingssysteem niet detecteren",
		ErrAgentDeployPrereqFailed:     "Installeren van de vereisten is mislukt op de externe host",
		ErrAgentPrereqNoneSelected:     "Er zijn geen vereisten geselecteerd",
		ErrAgentPrereqNoEscalation:     "Geen manier om opdrachten met verhoogde rechten uit te voeren op deze host: de gebruiker is geen root, sudo ontbreekt en er is geen root-wachtwoord opgegeven",
		ErrAgentDeploySecretUnresolved: "Een geheimverwijzing in de verbindingsgegevens kon niet worden omgezet",
		ErrAgentDeployNoSaved:          "Geen opgeslagen implementatie voor deze omgeving",
		ErrAgentDeployCommandFailed:    "Implementatieopdracht mislukt",
		ErrAgentInstallTokenFailed:     "Kan installatietoken niet aanmaken",
		ErrAgentLogsFailed:             "Agentlog kon niet worden geladen",
		MsgAgentAccessSaved:            "Toegangsinstellingen opgeslagen",
	},
	i18n.DE: { //nolint:gosec // G101: i18n message text, not a credential
		ErrAgentNotFound:               "Agent nicht gefunden",
		ErrAgentDeployFailed:           "Agent konnte nicht bereitgestellt werden",
		ErrAgentDeploySSHRequired:      "SSH-Host, Benutzer und Schlüssel sind für die Bereitstellung erforderlich",
		ErrAgentDeployHostKeyRequired:  "SSH-Host-Fingerprint ist fuer die Bereitstellung erforderlich",
		ErrAgentDeployInvalidMethod:    "Ungültige Bereitstellungsmethode",
		ErrAgentDeploySSHKeyInvalid:    "Ungueltiger SSH-Privatschluessel",
		ErrAgentDeployHostKeyMismatch:  "SSH-Host-Key-Pruefung fehlgeschlagen",
		ErrAgentDeploySSHConnectFailed: "SSH-Verbindung fehlgeschlagen",
		ErrAgentDeployOSDetectFailed:   "Remote-Betriebssystem konnte nicht erkannt werden",
		ErrAgentDeployPrereqFailed:     "Die Installation der Voraussetzungen auf dem Remote-Host ist fehlgeschlagen",
		ErrAgentPrereqNoneSelected:     "Es wurden keine Voraussetzungen ausgewaehlt",
		ErrAgentPrereqNoEscalation:     "Auf diesem Host koennen keine privilegierten Befehle ausgefuehrt werden: der Benutzer ist nicht root, sudo fehlt und es wurde kein Root-Passwort angegeben",
		ErrAgentDeploySecretUnresolved: "Eine Secret-Referenz in den Verbindungsdaten konnte nicht aufgeloest werden",
		ErrAgentDeployNoSaved:          "Keine gespeicherte Bereitstellung für diese Umgebung",
		ErrAgentDeployCommandFailed:    "Bereitstellungsbefehl fehlgeschlagen",
		ErrAgentInstallTokenFailed:     "Installationstoken konnte nicht erstellt werden",
		ErrAgentLogsFailed:             "Agent-Protokoll konnte nicht geladen werden",
		MsgAgentAccessSaved:            "Zugangsdaten gespeichert",
	},
	i18n.ES: { //nolint:gosec // G101: i18n message text, not a credential
		ErrAgentNotFound:               "Agente no encontrado",
		ErrAgentDeployFailed:           "No se pudo implementar el agente",
		ErrAgentDeploySSHRequired:      "Se requieren host, usuario y clave SSH para la implementación",
		ErrAgentDeployHostKeyRequired:  "Se requiere la huella digital del host SSH para la implementación",
		ErrAgentDeployInvalidMethod:    "Método de implementación no válido",
		ErrAgentDeploySSHKeyInvalid:    "Clave privada SSH no válida",
		ErrAgentDeployHostKeyMismatch:  "Error en la verificación de la clave del host SSH",
		ErrAgentDeploySSHConnectFailed: "La conexión SSH falló",
		ErrAgentDeployOSDetectFailed:   "No se pudo detectar el sistema operativo remoto",
		ErrAgentDeployPrereqFailed:     "No se pudieron instalar los requisitos en el host remoto",
		ErrAgentPrereqNoneSelected:     "No se seleccionaron requisitos",
		ErrAgentPrereqNoEscalation:     "No hay forma de ejecutar comandos privilegiados en este host: el usuario no es root, sudo no esta disponible y no se indico contrasena de root",
		ErrAgentDeploySecretUnresolved: "No se pudo resolver una referencia a un secreto en los datos de conexion",
		ErrAgentDeployNoSaved:          "No hay ninguna implementación guardada para este entorno",
		ErrAgentDeployCommandFailed:    "El comando de implementación falló",
		ErrAgentInstallTokenFailed:     "No se pudo crear el token de instalación",
		ErrAgentLogsFailed:             "No se pudo cargar el registro del agente",
		MsgAgentAccessSaved:            "Ajustes de acceso guardados",
	},
	i18n.FR: { //nolint:gosec // G101: i18n message text, not a credential
		ErrAgentNotFound:               "Agent introuvable",
		ErrAgentDeployFailed:           "Échec du déploiement de l'agent",
		ErrAgentDeploySSHRequired:      "L'hôte, l'utilisateur et la clé SSH sont requis pour le déploiement",
		ErrAgentDeployHostKeyRequired:  "L'empreinte digitale de l'hôte SSH est requise pour le déploiement",
		ErrAgentDeployInvalidMethod:    "Méthode de déploiement non valide",
		ErrAgentDeploySSHKeyInvalid:    "Clé privée SSH invalide",
		ErrAgentDeployHostKeyMismatch:  "La vérification de la clé de l'hôte SSH a échoué",
		ErrAgentDeploySSHConnectFailed: "La connexion SSH a échoué",
		ErrAgentDeployOSDetectFailed:   "Échec de la détection du système d'exploitation distant",
		ErrAgentDeployPrereqFailed:     "L'installation des prérequis a échoué sur l'hôte distant",
		ErrAgentPrereqNoneSelected:     "Aucun prérequis n’a été sélectionné",
		ErrAgentPrereqNoEscalation:     "Aucun moyen d’exécuter des commandes privilégiées sur cet hôte : l’utilisateur n’est pas root, sudo est absent et aucun mot de passe root n’a été fourni",
		ErrAgentDeploySecretUnresolved: "Une référence de secret dans les informations de connexion n’a pas pu être résolue",
		ErrAgentDeployNoSaved:          "Aucun déploiement enregistré pour cet environnement",
		ErrAgentDeployCommandFailed:    "La commande de déploiement a échoué",
		ErrAgentInstallTokenFailed:     "Échec de la création du jeton d'installation",
		ErrAgentLogsFailed:             "Impossible de charger le journal de l'agent",
		MsgAgentAccessSaved:            "Parametres d'acces enregistres",
	},
	i18n.PT: { //nolint:gosec // G101: i18n message text, not a credential
		ErrAgentNotFound:               "Agente não encontrado",
		ErrAgentDeployFailed:           "Falha ao implantar o agente",
		ErrAgentDeploySSHRequired:      "Host, usuário e chave SSH são necessários para implantação",
		ErrAgentDeployHostKeyRequired:  "A impressão digital do host SSH é necessária para implantação",
		ErrAgentDeployInvalidMethod:    "Método de implantação inválido",
		ErrAgentDeploySSHKeyInvalid:    "Chave privada SSH inválida",
		ErrAgentDeployHostKeyMismatch:  "Falha na verificação da chave do host SSH",
		ErrAgentDeploySSHConnectFailed: "Falha na conexão SSH",
		ErrAgentDeployOSDetectFailed:   "Falha ao detectar o sistema operacional remoto",
		ErrAgentDeployPrereqFailed:     "Falha ao instalar os pré-requisitos no host remoto",
		ErrAgentPrereqNoneSelected:     "Nenhum pré-requisito foi selecionado",
		ErrAgentPrereqNoEscalation:     "Nao ha como executar comandos privilegiados neste host: o utilizador nao e root, o sudo nao esta disponivel e nenhuma palavra-passe de root foi indicada",
		ErrAgentDeploySecretUnresolved: "Nao foi possivel resolver uma referencia a um segredo nos dados de ligacao",
		ErrAgentDeployNoSaved:          "Nenhuma implantação salva para este ambiente",
		ErrAgentDeployCommandFailed:    "Falha no comando de implantação",
		ErrAgentInstallTokenFailed:     "Falha ao criar token de instalação",
		ErrAgentLogsFailed:             "Não foi possível carregar o registo do agente",
		MsgAgentAccessSaved:            "Definicoes de acesso guardadas",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("agent", agentMessages, rotationMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
