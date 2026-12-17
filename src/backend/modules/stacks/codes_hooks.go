// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
)

// Message codes of the stack deploy hooks.
const (
	// ErrStackDeployRefusedByHook answers a deploy a before-deploy hook refused. Its message holds
	// one %s, the workflow's name, and the response data carries the workflow and the run.
	ErrStackDeployRefusedByHook i18n.MsgCode = "err.stack.deploy_refused_by_hook"
	// ErrStackDeployHookRecursion refuses a deploy started from inside the hook of the same stack,
	// or past the cap on deploys that hook and deploy-event workflows may make of one stack.
	ErrStackDeployHookRecursion i18n.MsgCode = "err.stack.deploy_hook_recursion"
	// ErrStackDeployInProgress refuses a deploy while another deploy of the stack waits on its before-hook.
	ErrStackDeployInProgress i18n.MsgCode = "err.stack.deploy_in_progress"
	// ErrStackDeployLoopCheckFailed refuses a deploy a hook or deploy-event workflow started when the
	// count of such deploys could not be read: the loop guard fails closed.
	ErrStackDeployLoopCheckFailed i18n.MsgCode = "err.stack.deploy_loop_check_failed"
	// ErrStackInOtherEnvironment refuses an owned or workflow deploy of a name that already lives in
	// another environment. Its message holds two %s: the stack's name and that environment's name.
	ErrStackInOtherEnvironment i18n.MsgCode = stacksc.CodeStackInOtherEnvironment
	// ErrStackHooksUnavailable refuses setting a hook while no workflow runner is present.
	ErrStackHooksUnavailable i18n.MsgCode = "err.stack.hooks_unavailable"
	// ErrStackHooksInvalid refuses hook settings that fail validation.
	ErrStackHooksInvalid i18n.MsgCode = "err.stack.hooks_invalid"
	// ErrStackHooksNeedRun refuses a hook whose workflow the caller may not run.
	ErrStackHooksNeedRun i18n.MsgCode = "err.stack.hooks_need_workflows_run"
	// ErrStackHooksFailed is a failed read or write of the hook settings or the deploy history.
	ErrStackHooksFailed i18n.MsgCode = "err.stack.hooks_failed"
	// MsgStackHooksUpdated confirms saved hook settings.
	MsgStackHooksUpdated i18n.MsgCode = "msg.stack.hooks_updated"
	// MsgStackDeployAccepted confirms a deploy that waits on its before-hook and runs in the background.
	MsgStackDeployAccepted i18n.MsgCode = "msg.stack.deploy_accepted"
)

// hookMessages holds the six translations of the codes above.
var hookMessages = i18n.Messages{
	i18n.EN: {
		ErrStackDeployRefusedByHook:   "The deploy was refused because its before-deploy hook workflow \"%s\" failed or timed out. Open the workflow run to see why.",
		ErrStackDeployHookRecursion:   "The deploy was refused to stop a loop: a hook workflow tried to deploy the stack it belongs to, or hook and deploy-event workflows have deployed this stack too often in the last 10 minutes.",
		ErrStackDeployInProgress:      "Another deploy of this stack is waiting on its before-deploy hook. Try again when it has finished.",
		ErrStackDeployLoopCheckFailed: "The deploy was refused because McHarbor could not check whether it is part of a loop. Try again; the server log has the cause.",
		ErrStackInOtherEnvironment:    "A stack named \"%s\" already exists in the environment \"%s\". Stack names are unique across environments, so nothing was deployed or taken down. To move the stack, remove it from that environment first (Stacks → Delete, or mcharbor stack rm).",
		ErrStackHooksUnavailable:      "Deploy hooks need the workflows module, which is not available here.",
		ErrStackHooksInvalid:          "The deploy hook settings are not valid. Pick an existing workflow, a timeout from 1 second to 60 minutes and a supported mode.",
		ErrStackHooksNeedRun:          "Setting a deploy hook also needs the workflows.run permission, because the workflow runs as the system on every deploy.",
		ErrStackHooksFailed:           "Reading or saving the deploy hooks failed",
		MsgStackHooksUpdated:          "Deploy hooks saved",
		MsgStackDeployAccepted:        "Deploy started; it is waiting on its before-deploy hook",
	},
	i18n.NL: {
		ErrStackDeployRefusedByHook:   "De uitrol is geweigerd omdat de workflow \"%s\" van de hook vóór de uitrol is mislukt of een time-out kreeg. Open de workflow-run om te zien waarom.",
		ErrStackDeployHookRecursion:   "De uitrol is geweigerd om een lus te stoppen: een hook-workflow probeerde de stack uit te rollen waartoe hij behoort, of hook- en uitrol-gebeurtenisworkflows hebben deze stack de laatste 10 minuten te vaak uitgerold.",
		ErrStackDeployInProgress:      "Een andere uitrol van deze stack wacht op zijn hook vóór de uitrol. Probeer het opnieuw als die klaar is.",
		ErrStackDeployLoopCheckFailed: "De uitrol is geweigerd omdat McHarbor niet kon controleren of hij deel van een lus is. Probeer het opnieuw; het serverlogboek noemt de oorzaak.",
		ErrStackInOtherEnvironment:    "Er bestaat al een stack met de naam \"%s\" in de omgeving \"%s\". Stacknamen zijn uniek over alle omgevingen, dus er is niets uitgerold of verwijderd. Wilt u de stack verplaatsen, verwijder hem dan eerst uit die omgeving (Stacks → Verwijderen, of mcharbor stack rm).",
		ErrStackHooksUnavailable:      "Uitrol-hooks hebben de workflows-module nodig, die hier niet beschikbaar is.",
		ErrStackHooksInvalid:          "De instellingen van de uitrol-hook zijn ongeldig. Kies een bestaande workflow, een time-out van 1 seconde tot 60 minuten en een ondersteunde modus.",
		ErrStackHooksNeedRun:          "Een uitrol-hook instellen vereist ook de machtiging workflows.run, omdat de workflow bij elke uitrol als het systeem draait.",
		ErrStackHooksFailed:           "Het lezen of opslaan van de uitrol-hooks is mislukt",
		MsgStackHooksUpdated:          "Uitrol-hooks opgeslagen",
		MsgStackDeployAccepted:        "Uitrol gestart; hij wacht op zijn hook vóór de uitrol",
	},
	i18n.DE: {
		ErrStackDeployRefusedByHook:   "Das Deployment wurde abgelehnt, weil der Workflow \"%s\" des Hooks vor dem Deployment fehlgeschlagen ist oder eine Zeitüberschreitung hatte. Öffnen Sie den Workflow-Lauf, um den Grund zu sehen.",
		ErrStackDeployHookRecursion:   "Das Deployment wurde abgelehnt, um eine Schleife zu stoppen: Ein Hook-Workflow hat versucht, den Stack bereitzustellen, zu dem er gehört, oder Hook- und Deploy-Ereignis-Workflows haben diesen Stack in den letzten 10 Minuten zu oft bereitgestellt.",
		ErrStackDeployInProgress:      "Ein anderes Deployment dieses Stacks wartet auf seinen Hook vor dem Deployment. Versuchen Sie es erneut, wenn es beendet ist.",
		ErrStackDeployLoopCheckFailed: "Das Deployment wurde abgelehnt, weil McHarbor nicht prüfen konnte, ob es Teil einer Schleife ist. Versuchen Sie es erneut; das Server-Log nennt die Ursache.",
		ErrStackInOtherEnvironment:    "Ein Stack namens \"%s\" existiert bereits in der Umgebung \"%s\". Stack-Namen sind umgebungsübergreifend eindeutig, daher wurde nichts bereitgestellt oder entfernt. Um den Stack zu verschieben, entfernen Sie ihn zuerst aus dieser Umgebung (Stacks → Löschen oder mcharbor stack rm).",
		ErrStackHooksUnavailable:      "Deploy-Hooks benötigen das Workflows-Modul, das hier nicht verfügbar ist.",
		ErrStackHooksInvalid:          "Die Deploy-Hook-Einstellungen sind ungültig. Wählen Sie einen vorhandenen Workflow, ein Zeitlimit von 1 Sekunde bis 60 Minuten und einen unterstützten Modus.",
		ErrStackHooksNeedRun:          "Zum Einrichten eines Deploy-Hooks ist auch die Berechtigung workflows.run nötig, weil der Workflow bei jedem Deployment als System läuft.",
		ErrStackHooksFailed:           "Das Lesen oder Speichern der Deploy-Hooks ist fehlgeschlagen",
		MsgStackHooksUpdated:          "Deploy-Hooks gespeichert",
		MsgStackDeployAccepted:        "Deployment gestartet; es wartet auf seinen Hook vor dem Deployment",
	},
	i18n.ES: {
		ErrStackDeployRefusedByHook:   "Se rechazó el despliegue porque el workflow \"%s\" del hook previo al despliegue falló o superó el tiempo límite. Abra la ejecución del workflow para ver el motivo.",
		ErrStackDeployHookRecursion:   "Se rechazó el despliegue para detener un bucle: el workflow de un hook intentó desplegar el stack al que pertenece, o los workflows de hooks y de eventos de despliegue han desplegado este stack demasiadas veces en los últimos 10 minutos.",
		ErrStackDeployInProgress:      "Otro despliegue de este stack espera a su hook previo. Inténtelo de nuevo cuando termine.",
		ErrStackDeployLoopCheckFailed: "Se rechazó el despliegue porque McHarbor no pudo comprobar si forma parte de un bucle. Inténtelo de nuevo; el registro del servidor indica la causa.",
		ErrStackInOtherEnvironment:    "Ya existe un stack llamado \"%s\" en el entorno \"%s\". Los nombres de stack son únicos entre entornos, así que no se desplegó ni se detuvo nada. Para mover el stack, elimínelo primero de ese entorno (Stacks → Eliminar, o mcharbor stack rm).",
		ErrStackHooksUnavailable:      "Los hooks de despliegue necesitan el módulo de workflows, que no está disponible aquí.",
		ErrStackHooksInvalid:          "La configuración del hook de despliegue no es válida. Elija un workflow existente, un tiempo límite de 1 segundo a 60 minutos y un modo compatible.",
		ErrStackHooksNeedRun:          "Configurar un hook de despliegue requiere también el permiso workflows.run, porque el workflow se ejecuta como el sistema en cada despliegue.",
		ErrStackHooksFailed:           "No se pudieron leer ni guardar los hooks de despliegue",
		MsgStackHooksUpdated:          "Hooks de despliegue guardados",
		MsgStackDeployAccepted:        "Despliegue iniciado; espera a su hook previo",
	},
	i18n.FR: {
		ErrStackDeployRefusedByHook:   "Le déploiement a été refusé car le workflow « %s » du hook avant déploiement a échoué ou a dépassé le délai. Ouvrez l'exécution du workflow pour en voir la raison.",
		ErrStackDeployHookRecursion:   "Le déploiement a été refusé pour arrêter une boucle : le workflow d'un hook a tenté de déployer la stack à laquelle il appartient, ou des workflows de hooks et d'événements de déploiement ont déployé cette stack trop souvent ces 10 dernières minutes.",
		ErrStackDeployInProgress:      "Un autre déploiement de cette stack attend son hook avant déploiement. Réessayez quand il sera terminé.",
		ErrStackDeployLoopCheckFailed: "Le déploiement a été refusé car McHarbor n'a pas pu vérifier s'il fait partie d'une boucle. Réessayez ; le journal du serveur indique la cause.",
		ErrStackInOtherEnvironment:    "Une stack nommée « %s » existe déjà dans l'environnement « %s ». Les noms de stack sont uniques d'un environnement à l'autre : rien n'a été déployé ni arrêté. Pour déplacer la stack, supprimez-la d'abord de cet environnement (Stacks → Supprimer, ou mcharbor stack rm).",
		ErrStackHooksUnavailable:      "Les hooks de déploiement nécessitent le module de workflows, qui n'est pas disponible ici.",
		ErrStackHooksInvalid:          "Les paramètres du hook de déploiement ne sont pas valides. Choisissez un workflow existant, un délai de 1 seconde à 60 minutes et un mode pris en charge.",
		ErrStackHooksNeedRun:          "Définir un hook de déploiement demande aussi la permission workflows.run, car le workflow s'exécute comme le système à chaque déploiement.",
		ErrStackHooksFailed:           "La lecture ou l'enregistrement des hooks de déploiement a échoué",
		MsgStackHooksUpdated:          "Hooks de déploiement enregistrés",
		MsgStackDeployAccepted:        "Déploiement démarré ; il attend son hook avant déploiement",
	},
	i18n.PT: {
		ErrStackDeployRefusedByHook:   "A implantação foi recusada porque o workflow \"%s\" do hook anterior à implantação falhou ou excedeu o tempo limite. Abra a execução do workflow para ver o motivo.",
		ErrStackDeployHookRecursion:   "A implantação foi recusada para interromper um ciclo: o workflow de um hook tentou implantar a stack a que pertence, ou workflows de hooks e de eventos de implantação implantaram esta stack vezes demais nos últimos 10 minutos.",
		ErrStackDeployInProgress:      "Outra implantação desta stack está aguardando o hook anterior à implantação. Tente novamente quando ela terminar.",
		ErrStackDeployLoopCheckFailed: "A implantação foi recusada porque o McHarbor não conseguiu verificar se ela faz parte de um ciclo. Tente novamente; o log do servidor indica a causa.",
		ErrStackInOtherEnvironment:    "Já existe uma stack chamada \"%s\" no ambiente \"%s\". Os nomes de stack são únicos entre ambientes, então nada foi implantado nem removido. Para mover a stack, remova-a primeiro desse ambiente (Stacks → Excluir, ou mcharbor stack rm).",
		ErrStackHooksUnavailable:      "Os hooks de implantação precisam do módulo de workflows, que não está disponível aqui.",
		ErrStackHooksInvalid:          "As configurações do hook de implantação não são válidas. Escolha um workflow existente, um tempo limite de 1 segundo a 60 minutos e um modo compatível.",
		ErrStackHooksNeedRun:          "Definir um hook de implantação exige também a permissão workflows.run, porque o workflow é executado como o sistema em cada implantação.",
		ErrStackHooksFailed:           "Falha ao ler ou salvar os hooks de implantação",
		MsgStackHooksUpdated:          "Hooks de implantação salvos",
		MsgStackDeployAccepted:        "Implantação iniciada; aguarda o hook anterior à implantação",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("stacks", hookMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
