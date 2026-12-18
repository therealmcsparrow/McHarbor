// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package autoscaler

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this module returns.
const (
	// ErrAutoscalerInvalid refuses a policy whose bounds, targets or cooldowns do not hold together.
	ErrAutoscalerInvalid i18n.MsgCode = "err.autoscaler.invalid"
	// ErrAutoscalerNotFound refuses a policy for a stack or service McHarbor does not manage.
	ErrAutoscalerNotFound i18n.MsgCode = "err.autoscaler.not_found"
	// ErrAutoscalerContainerName refuses a service that sets container_name, which allows one container.
	ErrAutoscalerContainerName i18n.MsgCode = "err.autoscaler.container_name"
	// ErrAutoscalerFixedPorts refuses a service that publishes a fixed host port, which one replica holds.
	ErrAutoscalerFixedPorts i18n.MsgCode = "err.autoscaler.fixed_ports"
	// ErrAutoscalerSelf refuses a stack that runs McHarbor itself.
	ErrAutoscalerSelf i18n.MsgCode = "err.autoscaler.self"
	// ErrAutoscalerFailed reports a policy read or write that did not land.
	ErrAutoscalerFailed i18n.MsgCode = "err.autoscaler.failed"
	// MsgAutoscalerSaved confirms a saved policy.
	MsgAutoscalerSaved i18n.MsgCode = "msg.autoscaler.saved"
)

// autoscalerMessages holds the six translations of every code above.
var autoscalerMessages = i18n.Messages{
	i18n.EN: {
		ErrAutoscalerInvalid:       "The autoscaling policy is not valid. The minimum must be at least 1 and not above the maximum, targets must be in range, and an enabled policy needs at least one target.",
		ErrAutoscalerNotFound:      "That stack or service is not managed by McHarbor",
		ErrAutoscalerContainerName: "This service sets container_name, so it can only ever run one container. Remove container_name from the compose file to autoscale it.",
		ErrAutoscalerFixedPorts:    "This service publishes a fixed host port, which only one replica can hold. Publish only the container port, or put the service behind the ingress proxy, to autoscale it.",
		ErrAutoscalerSelf:          "This stack runs McHarbor itself and cannot be autoscaled",
		ErrAutoscalerFailed:        "Reading or saving the autoscaling policy failed",
		MsgAutoscalerSaved:         "Autoscaling policy saved",
	},
	i18n.NL: {
		ErrAutoscalerInvalid:       "Het autoscaling-beleid is ongeldig. Het minimum moet minstens 1 zijn en niet boven het maximum liggen, doelen moeten binnen bereik zijn en een ingeschakeld beleid heeft minstens één doel nodig.",
		ErrAutoscalerNotFound:      "Die stack of service wordt niet door McHarbor beheerd",
		ErrAutoscalerContainerName: "Deze service stelt container_name in en kan dus maar één container draaien. Verwijder container_name uit het compose-bestand om hem te autoscalen.",
		ErrAutoscalerFixedPorts:    "Deze service publiceert een vaste hostpoort, die maar één replica kan bezetten. Publiceer alleen de containerpoort, of zet de service achter de ingress-proxy, om hem te autoscalen.",
		ErrAutoscalerSelf:          "Deze stack draait McHarbor zelf en kan niet worden geautoscaled",
		ErrAutoscalerFailed:        "Het lezen of opslaan van het autoscaling-beleid is mislukt",
		MsgAutoscalerSaved:         "Autoscaling-beleid opgeslagen",
	},
	i18n.DE: {
		ErrAutoscalerInvalid:       "Die Autoscaling-Richtlinie ist ungültig. Das Minimum muss mindestens 1 sein und darf das Maximum nicht überschreiten, Zielwerte müssen im Bereich liegen, und eine aktive Richtlinie braucht mindestens ein Ziel.",
		ErrAutoscalerNotFound:      "Dieser Stack oder Dienst wird nicht von McHarbor verwaltet",
		ErrAutoscalerContainerName: "Dieser Dienst setzt container_name und kann daher nur einen Container ausführen. Entfernen Sie container_name aus der Compose-Datei, um ihn zu skalieren.",
		ErrAutoscalerFixedPorts:    "Dieser Dienst veröffentlicht einen festen Host-Port, den nur ein Replikat belegen kann. Veröffentlichen Sie nur den Container-Port oder stellen Sie den Dienst hinter den Ingress-Proxy, um ihn zu skalieren.",
		ErrAutoscalerSelf:          "Dieser Stack betreibt McHarbor selbst und kann nicht automatisch skaliert werden",
		ErrAutoscalerFailed:        "Das Lesen oder Speichern der Autoscaling-Richtlinie ist fehlgeschlagen",
		MsgAutoscalerSaved:         "Autoscaling-Richtlinie gespeichert",
	},
	i18n.ES: {
		ErrAutoscalerInvalid:       "La política de autoescalado no es válida. El mínimo debe ser al menos 1 y no superar el máximo, los objetivos deben estar en rango y una política activa necesita al menos un objetivo.",
		ErrAutoscalerNotFound:      "McHarbor no gestiona esa pila o ese servicio",
		ErrAutoscalerContainerName: "Este servicio define container_name, así que solo puede ejecutar un contenedor. Quite container_name del archivo compose para autoescalarlo.",
		ErrAutoscalerFixedPorts:    "Este servicio publica un puerto fijo del host, que solo una réplica puede ocupar. Publique solo el puerto del contenedor, o ponga el servicio tras el proxy de ingress, para autoescalarlo.",
		ErrAutoscalerSelf:          "Esta pila ejecuta McHarbor y no se puede autoescalar",
		ErrAutoscalerFailed:        "No se pudo leer o guardar la política de autoescalado",
		MsgAutoscalerSaved:         "Política de autoescalado guardada",
	},
	i18n.FR: {
		ErrAutoscalerInvalid:       "La politique d'autoscaling n'est pas valide. Le minimum doit valoir au moins 1 sans dépasser le maximum, les cibles doivent être dans les limites et une politique activée a besoin d'au moins une cible.",
		ErrAutoscalerNotFound:      "Cette pile ou ce service n'est pas géré par McHarbor",
		ErrAutoscalerContainerName: "Ce service définit container_name et ne peut donc exécuter qu'un seul conteneur. Retirez container_name du fichier compose pour l'autoscaler.",
		ErrAutoscalerFixedPorts:    "Ce service publie un port fixe de l'hôte, qu'une seule réplique peut occuper. Publiez seulement le port du conteneur, ou placez le service derrière le proxy d'ingress, pour l'autoscaler.",
		ErrAutoscalerSelf:          "Cette pile exécute McHarbor lui-même et ne peut pas être autoscalée",
		ErrAutoscalerFailed:        "Impossible de lire ou d'enregistrer la politique d'autoscaling",
		MsgAutoscalerSaved:         "Politique d'autoscaling enregistrée",
	},
	i18n.PT: {
		ErrAutoscalerInvalid:       "A política de autoescalonamento não é válida. O mínimo deve ser pelo menos 1 e não superar o máximo, os alvos devem estar no intervalo e uma política ativa precisa de pelo menos um alvo.",
		ErrAutoscalerNotFound:      "O McHarbor não gere essa stack ou esse serviço",
		ErrAutoscalerContainerName: "Este serviço define container_name, por isso só pode executar um contentor. Remova container_name do ficheiro compose para o autoescalar.",
		ErrAutoscalerFixedPorts:    "Este serviço publica uma porta fixa do anfitrião, que só uma réplica pode ocupar. Publique apenas a porta do contentor, ou ponha o serviço atrás do proxy de ingress, para o autoescalar.",
		ErrAutoscalerSelf:          "Esta stack executa o próprio McHarbor e não pode ser autoescalada",
		ErrAutoscalerFailed:        "Não foi possível ler ou guardar a política de autoescalonamento",
		MsgAutoscalerSaved:         "Política de autoescalonamento guardada",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("autoscaler", autoscalerMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
