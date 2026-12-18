// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacksleep

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this module returns.
const (
	// ErrSleepInvalid refuses an idle time or hold time out of range.
	ErrSleepInvalid i18n.MsgCode = "err.stacksleep.invalid"
	// ErrSleepWakeURL refuses a wake address that is missing or not a plain http(s) base URL.
	ErrSleepWakeURL i18n.MsgCode = "err.stacksleep.wake_url"
	// ErrSleepNotFound refuses a stack McHarbor does not manage.
	ErrSleepNotFound i18n.MsgCode = "err.stacksleep.not_found"
	// ErrSleepSelf refuses the stack that runs McHarbor itself.
	ErrSleepSelf i18n.MsgCode = "err.stacksleep.self"
	// ErrSleepNoIngress refuses a policy when no loaded ingress plugin can park routes.
	ErrSleepNoIngress i18n.MsgCode = "err.stacksleep.no_ingress"
	// ErrSleepNoRoute refuses a policy for a stack no ingress route points at.
	ErrSleepNoRoute i18n.MsgCode = "err.stacksleep.no_route"
	// ErrSleepWakeNetwork refuses a stack one of whose containers joined the proxy's wake network.
	ErrSleepWakeNetwork i18n.MsgCode = "err.stacksleep.wake_network"
	// ErrSleepBusy reports a wake refused because a deploy of the stack is running.
	ErrSleepBusy i18n.MsgCode = "err.stacksleep.busy"
	// ErrSleepWakeFailed reports a wake that did not bring the stack up.
	ErrSleepWakeFailed i18n.MsgCode = "err.stacksleep.wake_failed"
	// ErrSleepFailed reports a policy read or write that did not land.
	ErrSleepFailed i18n.MsgCode = "err.stacksleep.failed"
	// ErrSleepStarting is what a held request gets when its stack is not up within the hold time.
	ErrSleepStarting i18n.MsgCode = "err.stacksleep.starting"
	// MsgSleepSaved confirms a saved policy.
	MsgSleepSaved i18n.MsgCode = "msg.stacksleep.saved"
	// MsgSleepWoken confirms a stack woken by hand.
	MsgSleepWoken i18n.MsgCode = "msg.stacksleep.woken"
	// MsgSleepPageTitle heads the page a browser sees while its stack starts; it takes the stack name.
	MsgSleepPageTitle i18n.MsgCode = "msg.stacksleep.page_title"
	// MsgSleepPageBody explains that page.
	MsgSleepPageBody i18n.MsgCode = "msg.stacksleep.page_body"
)

// sleepMessages holds the six translations of every code above.
var sleepMessages = i18n.Messages{
	i18n.EN: { //nolint:gosec // G101: translated operator messages, not credentials
		ErrSleepInvalid:     "The sleep policy is not valid. Sleep after 1 to 10080 minutes without requests, and hold a request for 5 to 300 seconds.",
		ErrSleepWakeURL:     "Set the wake address: the http or https address at which the environment's proxy reaches McHarbor, such as http://mcharbor:8705, with no path, query or credentials.",
		ErrSleepNotFound:    "That stack is not managed by McHarbor",
		ErrSleepSelf:        "This stack runs McHarbor itself and cannot be put to sleep",
		ErrSleepNoIngress:   "Scale-to-zero needs the Ingress and TLS plugin in a version that can park routes. Install or update it first.",
		ErrSleepNoRoute:     "No ingress route points at a container of this stack, so nothing would wake it. Add a route on the Ingress page first.",
		ErrSleepWakeNetwork: "A container of this stack is on the proxy's wake network, which only the proxy and McHarbor may join. Remove that network from the stack's compose file first.",
		ErrSleepBusy:        "A deploy of this stack is running. Try again when it has finished.",
		ErrSleepWakeFailed:  "Waking the stack failed",
		ErrSleepFailed:      "Reading or saving the sleep policy failed",
		ErrSleepStarting:    "The service was asleep and is starting. Retry in a few seconds.",
		MsgSleepSaved:       "Sleep policy saved",
		MsgSleepWoken:       "The stack is awake",
		MsgSleepPageTitle:   "Starting %s…",
		MsgSleepPageBody:    "This site was asleep because nobody used it for a while. It is starting now, and this page reloads by itself when it is ready.",
	},
	i18n.NL: { //nolint:gosec // G101: translated operator messages, not credentials
		ErrSleepInvalid:     "Het slaapbeleid is ongeldig. Slaap na 1 tot 10080 minuten zonder verzoeken, en houd een verzoek 5 tot 300 seconden vast.",
		ErrSleepWakeURL:     "Stel het wekadres in: het http- of https-adres waarop de proxy van de omgeving McHarbor bereikt, zoals http://mcharbor:8705, zonder pad, query of inloggegevens.",
		ErrSleepNotFound:    "Die stack wordt niet door McHarbor beheerd",
		ErrSleepSelf:        "Deze stack draait McHarbor zelf en kan niet in slaap worden gebracht",
		ErrSleepNoIngress:   "Schalen naar nul heeft de plugin Ingress en TLS nodig in een versie die routes kan parkeren. Installeer of werk die eerst bij.",
		ErrSleepNoRoute:     "Geen ingress-route wijst naar een container van deze stack, dus niets zou hem wekken. Voeg eerst een route toe op de Ingress-pagina.",
		ErrSleepWakeNetwork: "Een container van deze stack zit op het weknetwerk van de proxy, waar alleen de proxy en McHarbor op mogen. Verwijder dat netwerk eerst uit het compose-bestand van de stack.",
		ErrSleepBusy:        "Er loopt een deploy van deze stack. Probeer het opnieuw als die klaar is.",
		ErrSleepWakeFailed:  "Het wekken van de stack is mislukt",
		ErrSleepFailed:      "Het lezen of opslaan van het slaapbeleid is mislukt",
		ErrSleepStarting:    "De dienst sliep en start nu. Probeer het over enkele seconden opnieuw.",
		MsgSleepSaved:       "Slaapbeleid opgeslagen",
		MsgSleepWoken:       "De stack is wakker",
		MsgSleepPageTitle:   "%s wordt gestart…",
		MsgSleepPageBody:    "Deze site sliep omdat niemand hem een tijd gebruikte. Hij start nu, en deze pagina laadt vanzelf opnieuw zodra hij klaar is.",
	},
	i18n.DE: { //nolint:gosec // G101: translated operator messages, not credentials
		ErrSleepInvalid:     "Die Ruherichtlinie ist ungültig. Ruhe nach 1 bis 10080 Minuten ohne Anfragen, und halte eine Anfrage 5 bis 300 Sekunden fest.",
		ErrSleepWakeURL:     "Legen Sie die Weckadresse fest: die http- oder https-Adresse, unter der der Proxy der Umgebung McHarbor erreicht, etwa http://mcharbor:8705, ohne Pfad, Query oder Zugangsdaten.",
		ErrSleepNotFound:    "Dieser Stack wird nicht von McHarbor verwaltet",
		ErrSleepSelf:        "Dieser Stack betreibt McHarbor selbst und kann nicht in den Ruhezustand versetzt werden",
		ErrSleepNoIngress:   "Scale-to-Zero braucht das Plugin Ingress und TLS in einer Version, die Routen parken kann. Installieren oder aktualisieren Sie es zuerst.",
		ErrSleepNoRoute:     "Keine Ingress-Route zeigt auf einen Container dieses Stacks, daher würde ihn nichts wecken. Fügen Sie zuerst auf der Ingress-Seite eine Route hinzu.",
		ErrSleepWakeNetwork: "Ein Container dieses Stacks ist im Wecknetzwerk des Proxys, dem nur der Proxy und McHarbor beitreten dürfen. Entfernen Sie dieses Netzwerk zuerst aus der Compose-Datei des Stacks.",
		ErrSleepBusy:        "Ein Deployment dieses Stacks läuft. Versuchen Sie es erneut, wenn es abgeschlossen ist.",
		ErrSleepWakeFailed:  "Das Wecken des Stacks ist fehlgeschlagen",
		ErrSleepFailed:      "Das Lesen oder Speichern der Ruherichtlinie ist fehlgeschlagen",
		ErrSleepStarting:    "Der Dienst war im Ruhezustand und startet gerade. Versuchen Sie es in einigen Sekunden erneut.",
		MsgSleepSaved:       "Ruherichtlinie gespeichert",
		MsgSleepWoken:       "Der Stack ist wach",
		MsgSleepPageTitle:   "%s wird gestartet…",
		MsgSleepPageBody:    "Diese Website war im Ruhezustand, weil sie eine Weile niemand genutzt hat. Sie startet jetzt, und diese Seite lädt sich von selbst neu, sobald sie bereit ist.",
	},
	i18n.ES: { //nolint:gosec // G101: translated operator messages, not credentials
		ErrSleepInvalid:     "La política de suspensión no es válida. Suspenda tras 1 a 10080 minutos sin solicitudes y retenga una solicitud de 5 a 300 segundos.",
		ErrSleepWakeURL:     "Indique la dirección de activación: la dirección http o https en la que el proxy del entorno llega a McHarbor, como http://mcharbor:8705, sin ruta, consulta ni credenciales.",
		ErrSleepNotFound:    "McHarbor no gestiona esa pila",
		ErrSleepSelf:        "Esta pila ejecuta McHarbor y no se puede suspender",
		ErrSleepNoIngress:   "El escalado a cero necesita el plugin Ingress y TLS en una versión que pueda aparcar rutas. Instálelo o actualícelo primero.",
		ErrSleepNoRoute:     "Ninguna ruta de ingress apunta a un contenedor de esta pila, así que nada la despertaría. Añada primero una ruta en la página de Ingress.",
		ErrSleepWakeNetwork: "Un contenedor de esta pila está en la red de activación del proxy, a la que solo pueden unirse el proxy y McHarbor. Quite primero esa red del archivo compose de la pila.",
		ErrSleepBusy:        "Hay un despliegue de esta pila en curso. Inténtelo de nuevo cuando termine.",
		ErrSleepWakeFailed:  "No se pudo despertar la pila",
		ErrSleepFailed:      "No se pudo leer o guardar la política de suspensión",
		ErrSleepStarting:    "El servicio estaba suspendido y se está iniciando. Vuelva a intentarlo en unos segundos.",
		MsgSleepSaved:       "Política de suspensión guardada",
		MsgSleepWoken:       "La pila está despierta",
		MsgSleepPageTitle:   "Iniciando %s…",
		MsgSleepPageBody:    "Este sitio estaba suspendido porque nadie lo usó durante un tiempo. Se está iniciando y esta página se recargará sola cuando esté listo.",
	},
	i18n.FR: { //nolint:gosec // G101: translated operator messages, not credentials
		ErrSleepInvalid:     "La politique de veille n'est pas valide. Mettez en veille après 1 à 10080 minutes sans requête, et retenez une requête de 5 à 300 secondes.",
		ErrSleepWakeURL:     "Indiquez l'adresse de réveil : l'adresse http ou https à laquelle le proxy de l'environnement joint McHarbor, comme http://mcharbor:8705, sans chemin, requête ni identifiants.",
		ErrSleepNotFound:    "Cette pile n'est pas gérée par McHarbor",
		ErrSleepSelf:        "Cette pile exécute McHarbor lui-même et ne peut pas être mise en veille",
		ErrSleepNoIngress:   "La mise à zéro a besoin du plugin Ingress et TLS dans une version qui sait garer des routes. Installez-le ou mettez-le à jour d'abord.",
		ErrSleepNoRoute:     "Aucune route d'ingress ne pointe vers un conteneur de cette pile, rien ne la réveillerait donc. Ajoutez d'abord une route sur la page Ingress.",
		ErrSleepWakeNetwork: "Un conteneur de cette pile est sur le réseau de réveil du proxy, que seuls le proxy et McHarbor peuvent rejoindre. Retirez d'abord ce réseau du fichier compose de la pile.",
		ErrSleepBusy:        "Un déploiement de cette pile est en cours. Réessayez quand il sera terminé.",
		ErrSleepWakeFailed:  "Le réveil de la pile a échoué",
		ErrSleepFailed:      "Impossible de lire ou d'enregistrer la politique de veille",
		ErrSleepStarting:    "Le service était en veille et démarre. Réessayez dans quelques secondes.",
		MsgSleepSaved:       "Politique de veille enregistrée",
		MsgSleepWoken:       "La pile est réveillée",
		MsgSleepPageTitle:   "Démarrage de %s…",
		MsgSleepPageBody:    "Ce site était en veille parce que personne ne l'a utilisé depuis un moment. Il démarre, et cette page se recharge d'elle-même dès qu'il est prêt.",
	},
	i18n.PT: { //nolint:gosec // G101: translated operator messages, not credentials
		ErrSleepInvalid:     "A política de suspensão não é válida. Suspenda após 1 a 10080 minutos sem pedidos e retenha um pedido de 5 a 300 segundos.",
		ErrSleepWakeURL:     "Defina o endereço de despertar: o endereço http ou https em que o proxy do ambiente chega ao McHarbor, como http://mcharbor:8705, sem caminho, consulta nem credenciais.",
		ErrSleepNotFound:    "O McHarbor não gere essa stack",
		ErrSleepSelf:        "Esta stack executa o próprio McHarbor e não pode ser suspensa",
		ErrSleepNoIngress:   "O escalonamento para zero precisa do plugin Ingress e TLS numa versão que consiga estacionar rotas. Instale-o ou atualize-o primeiro.",
		ErrSleepNoRoute:     "Nenhuma rota de ingress aponta para um contentor desta stack, por isso nada a acordaria. Adicione primeiro uma rota na página Ingress.",
		ErrSleepWakeNetwork: "Um contentor desta stack está na rede de despertar do proxy, à qual só o proxy e o McHarbor se podem juntar. Retire primeiro essa rede do ficheiro compose da stack.",
		ErrSleepBusy:        "Está a decorrer uma implementação desta stack. Tente novamente quando terminar.",
		ErrSleepWakeFailed:  "Não foi possível acordar a stack",
		ErrSleepFailed:      "Não foi possível ler ou guardar a política de suspensão",
		ErrSleepStarting:    "O serviço estava suspenso e está a arrancar. Tente novamente dentro de alguns segundos.",
		MsgSleepSaved:       "Política de suspensão guardada",
		MsgSleepWoken:       "A stack está acordada",
		MsgSleepPageTitle:   "A iniciar %s…",
		MsgSleepPageBody:    "Este site estava suspenso porque ninguém o usou durante algum tempo. Está a arrancar e esta página recarrega sozinha quando estiver pronto.",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("stacksleep", sleepMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
