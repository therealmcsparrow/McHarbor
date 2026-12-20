// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Image build codes: definitions, builders, runs, the webhook and the cache prune.
const (
	ErrBuildListFailed          i18n.MsgCode = "err.build.list_failed"
	ErrBuildNotFound            i18n.MsgCode = "err.build.not_found"
	ErrBuildRunNotFound         i18n.MsgCode = "err.build.run_not_found"
	ErrBuildInvalidName         i18n.MsgCode = "err.build.invalid_name"
	ErrBuildInvalidRepoURL      i18n.MsgCode = "err.build.invalid_repo_url"
	ErrBuildInvalidRef          i18n.MsgCode = "err.build.invalid_ref"
	ErrBuildInvalidPath         i18n.MsgCode = "err.build.invalid_path"
	ErrBuildInvalidTag          i18n.MsgCode = "err.build.invalid_tag"
	ErrBuildInvalidRepository   i18n.MsgCode = "err.build.invalid_repository"
	ErrBuildInvalidPlatform     i18n.MsgCode = "err.build.invalid_platform"
	ErrBuildInvalidArg          i18n.MsgCode = "err.build.invalid_arg"
	ErrBuildInvalidSchedule     i18n.MsgCode = "err.build.invalid_schedule"
	ErrBuildInvalidSecretRef    i18n.MsgCode = "err.build.invalid_secret_ref"
	ErrBuildNotBuilder          i18n.MsgCode = "err.build.not_builder"
	ErrBuildEnvMismatch         i18n.MsgCode = "err.build.env_mismatch"
	ErrBuildNameTaken           i18n.MsgCode = "err.build.name_taken"
	ErrBuildSaveFailed          i18n.MsgCode = "err.build.save_failed"
	ErrBuildDeleteFailed        i18n.MsgCode = "err.build.delete_failed"
	ErrBuildRunStartFailed      i18n.MsgCode = "err.build.run_start_failed"
	ErrBuildAlreadyRunning      i18n.MsgCode = "err.build.already_running"
	ErrBuildRunNotActive        i18n.MsgCode = "err.build.run_not_active"
	ErrBuildCancelFailed        i18n.MsgCode = "err.build.cancel_failed"
	ErrBuildBuilderSaveFailed   i18n.MsgCode = "err.build.builder_save_failed"
	ErrBuildCachePruneFailed    i18n.MsgCode = "err.build.cache_prune_failed"
	ErrBuildWebhookRefused      i18n.MsgCode = "err.build.webhook_refused"
	ErrBuildWebhookReplay       i18n.MsgCode = "err.build.webhook_replay"
	ErrBuildWebhookSecretFailed i18n.MsgCode = "err.build.webhook_secret_failed"
	ErrBuildDemoMode            i18n.MsgCode = "err.build.demo_mode"
	ErrBuildRunnerUnavailable   i18n.MsgCode = "err.build.runner_unavailable"

	ErrBuildMultiPlatformNeedsPush   i18n.MsgCode = "err.build.multi_platform_needs_push"
	ErrBuildMultiPlatformUnsupported i18n.MsgCode = "err.build.multi_platform_unsupported"
	ErrBuildMultiPlatformConnection  i18n.MsgCode = "err.build.multi_platform_connection"
	ErrBuildInvalidBuilder           i18n.MsgCode = "err.build.invalid_builder"
	ErrBuildBuilderSingleArch        i18n.MsgCode = "err.build.builder_single_platform"
	ErrBuildRailpackNeedsPush        i18n.MsgCode = "err.build.railpack_needs_push"
	ErrBuildPlanNetworkRequired      i18n.MsgCode = "err.build.plan_network_required"
	ErrBuildRailpackAgentTooOld      i18n.MsgCode = "err.build.railpack_agent_too_old"
	ErrBuildRailpackNeedsBuildx      i18n.MsgCode = "err.build.railpack_needs_buildx"

	ErrBuildContextNodeDown    i18n.MsgCode = "err.build.context_node_down"
	ErrBuildContextUnavailable i18n.MsgCode = "err.build.context_unavailable"
)

// buildMessages holds the six translations of the codes above.
var buildMessages = i18n.Messages{
	i18n.EN: { //nolint:gosec // G101: i18n message text, not a credential
		ErrBuildListFailed:               "Could not list image builds",
		ErrBuildNotFound:                 "That build definition was not found",
		ErrBuildRunNotFound:              "That build run was not found",
		ErrBuildInvalidName:              "The name must be 1 to 100 characters",
		ErrBuildInvalidRepoURL:           "The repository must be an https:// or http:// Git URL without credentials in it",
		ErrBuildInvalidRef:               "The Git ref must be a branch, tag or full commit SHA without spaces",
		ErrBuildInvalidPath:              "The context and Dockerfile paths must be relative paths inside the repository",
		ErrBuildInvalidTag:               "A tag template is invalid: use letters, digits, '.', '_', '-' and {{commit}}, {{short_commit}}, {{date}} or {{ref}}",
		ErrBuildInvalidRepository:        "The destination repository is not a valid image repository name",
		ErrBuildInvalidPlatform:          "Give at most 8 target platforms, each in the form os/arch or os/arch/variant",
		ErrBuildInvalidArg:               "A build argument name must be letters, digits and underscores",
		ErrBuildInvalidSchedule:          "The schedule is not a valid five-field cron expression",
		ErrBuildInvalidSecretRef:         "The Git token must be a ${secret:NAME} reference to the secrets vault",
		ErrBuildNotBuilder:               "That environment is not flagged as a builder",
		ErrBuildEnvMismatch:              "The builder environment does not match the environment of the request",
		ErrBuildNameTaken:                "A build definition with that name already exists",
		ErrBuildSaveFailed:               "Could not save the build definition",
		ErrBuildDeleteFailed:             "Could not delete the build definition",
		ErrBuildRunStartFailed:           "Could not start the build",
		ErrBuildAlreadyRunning:           "A build of this definition is already running",
		ErrBuildRunNotActive:             "That build is not running",
		ErrBuildCancelFailed:             "Could not cancel the build",
		ErrBuildBuilderSaveFailed:        "Could not change the builder flag of the environment",
		ErrBuildCachePruneFailed:         "Pruning the build cache failed",
		ErrBuildWebhookRefused:           "The webhook delivery was refused",
		ErrBuildWebhookReplay:            "This webhook delivery was already received",
		ErrBuildWebhookSecretFailed:      "Could not generate the webhook secret",
		ErrBuildDemoMode:                 "Builds do not run in demo mode",
		ErrBuildRunnerUnavailable:        "The build runner is not active on this server",
		ErrBuildMultiPlatformNeedsPush:   "A build for several platforms must push: the builder cannot keep a multi-platform image locally",
		ErrBuildMultiPlatformUnsupported: "Multi-platform builds need docker buildx on the builder: an agent at 2026.12.01 or newer (this delivery's build) with the docker buildx plugin installed on its host, or the McHarbor host's own socket",
		ErrBuildMultiPlatformConnection:  "Multi-platform builds run on a local-socket or agent builder; a TCP, TLS or SSH builder builds one platform",
		ErrBuildInvalidBuilder:           "The builder must be dockerfile, railpack or nixpacks, and a buildpack takes no build target",
		ErrBuildBuilderSingleArch:        "Railpack builds one platform at a time; give at most one target platform, or use Nixpacks or a Dockerfile for several",
		ErrBuildRailpackNeedsPush:        "A Railpack build must push to the registry: it builds with docker buildx, which cannot keep the image on the builder",
		ErrBuildPlanNetworkRequired:      "Railpack downloads its tooling while planning, so it needs outbound network access: turn on Allow network during planning",
		ErrBuildRailpackAgentTooOld:      "Railpack builds on an agent builder need a newer agent: this agent refuses the Railpack BuildKit frontend argument. Update the agent",
		ErrBuildRailpackNeedsBuildx:      "Railpack builds with docker buildx, which this builder does not have: update the agent and install the buildx plugin on its host, or use a local-socket builder",
		ErrBuildContextNodeDown:          "The cluster node that started this build cannot be reached, so its build context cannot be handed to the agent",
		ErrBuildContextUnavailable:       "The build context could not be handed to the agent",
	},
	i18n.NL: { //nolint:gosec // G101: i18n message text, not a credential
		ErrBuildListFailed:               "De image-builds konden niet worden opgehaald",
		ErrBuildNotFound:                 "Die builddefinitie is niet gevonden",
		ErrBuildRunNotFound:              "Die buildrun is niet gevonden",
		ErrBuildInvalidName:              "De naam moet 1 tot 100 tekens lang zijn",
		ErrBuildInvalidRepoURL:           "De repository moet een https:// of http:// Git-URL zijn zonder inloggegevens erin",
		ErrBuildInvalidRef:               "De Git-ref moet een branch, tag of volledige commit-SHA zonder spaties zijn",
		ErrBuildInvalidPath:              "De context- en Dockerfile-paden moeten relatieve paden binnen de repository zijn",
		ErrBuildInvalidTag:               "Een tagsjabloon is ongeldig: gebruik letters, cijfers, '.', '_', '-' en {{commit}}, {{short_commit}}, {{date}} of {{ref}}",
		ErrBuildInvalidRepository:        "De doelrepository is geen geldige naam voor een image-repository",
		ErrBuildInvalidPlatform:          "Geef hoogstens 8 doelplatforms op, elk in de vorm os/arch of os/arch/variant",
		ErrBuildInvalidArg:               "De naam van een buildargument mag alleen letters, cijfers en underscores bevatten",
		ErrBuildInvalidSchedule:          "De planning is geen geldige cron-expressie met vijf velden",
		ErrBuildInvalidSecretRef:         "Het Git-token moet een ${secret:NAME}-verwijzing naar de geheimenkluis zijn",
		ErrBuildNotBuilder:               "Die omgeving is niet als builder gemarkeerd",
		ErrBuildEnvMismatch:              "De builderomgeving komt niet overeen met de omgeving van het verzoek",
		ErrBuildNameTaken:                "Er bestaat al een builddefinitie met die naam",
		ErrBuildSaveFailed:               "De builddefinitie kon niet worden opgeslagen",
		ErrBuildDeleteFailed:             "De builddefinitie kon niet worden verwijderd",
		ErrBuildRunStartFailed:           "De build kon niet worden gestart",
		ErrBuildAlreadyRunning:           "Er loopt al een build van deze definitie",
		ErrBuildRunNotActive:             "Die build loopt niet",
		ErrBuildCancelFailed:             "De build kon niet worden geannuleerd",
		ErrBuildBuilderSaveFailed:        "De buildermarkering van de omgeving kon niet worden gewijzigd",
		ErrBuildCachePruneFailed:         "Het opschonen van de buildcache is mislukt",
		ErrBuildWebhookRefused:           "De webhooklevering is geweigerd",
		ErrBuildWebhookReplay:            "Deze webhooklevering is al ontvangen",
		ErrBuildWebhookSecretFailed:      "Het webhookgeheim kon niet worden aangemaakt",
		ErrBuildDemoMode:                 "Builds draaien niet in de demomodus",
		ErrBuildRunnerUnavailable:        "De builduitvoerder is op deze server niet actief",
		ErrBuildMultiPlatformNeedsPush:   "Een build voor meerdere platforms moet pushen: de builder kan een image voor meerdere platforms niet lokaal bewaren",
		ErrBuildMultiPlatformUnsupported: "Builds voor meerdere platforms hebben docker buildx op de builder nodig: een agent van 2026.12.01 of nieuwer (de build van deze levering) met de docker buildx-plugin op de host, of de eigen socket van de McHarbor-host",
		ErrBuildMultiPlatformConnection:  "Builds voor meerdere platforms draaien op een builder met lokale socket of agent; een TCP-, TLS- of SSH-builder bouwt één platform",
		ErrBuildInvalidBuilder:           "De builder moet dockerfile, railpack of nixpacks zijn, en een buildpack kent geen build-target",
		ErrBuildBuilderSingleArch:        "Railpack bouwt één platform tegelijk; geef hoogstens één doelplatform op, of gebruik Nixpacks of een Dockerfile voor meerdere",
		ErrBuildRailpackNeedsPush:        "Een Railpack-build moet naar de registry pushen: hij bouwt met docker buildx, dat het image niet op de builder kan bewaren",
		ErrBuildPlanNetworkRequired:      "Railpack downloadt zijn gereedschap tijdens het plannen en heeft dus uitgaande netwerktoegang nodig: zet Netwerk toestaan tijdens plannen aan",
		ErrBuildRailpackAgentTooOld:      "Railpack-builds op een agent-builder hebben een nieuwere agent nodig: deze agent weigert het argument voor het Railpack BuildKit-frontend. Werk de agent bij",
		ErrBuildRailpackNeedsBuildx:      "Railpack bouwt met docker buildx, dat deze builder niet heeft: werk de agent bij en installeer de buildx-plugin op de host, of gebruik een builder met lokale socket",
		ErrBuildContextNodeDown:          "Het clusterknooppunt dat deze build startte is niet bereikbaar, dus de buildcontext kan niet aan de agent worden gegeven",
		ErrBuildContextUnavailable:       "De buildcontext kon niet aan de agent worden gegeven",
	},
	i18n.DE: { //nolint:gosec // G101: i18n message text, not a credential
		ErrBuildListFailed:               "Die Image-Builds konnten nicht aufgelistet werden",
		ErrBuildNotFound:                 "Diese Build-Definition wurde nicht gefunden",
		ErrBuildRunNotFound:              "Dieser Build-Lauf wurde nicht gefunden",
		ErrBuildInvalidName:              "Der Name muss 1 bis 100 Zeichen lang sein",
		ErrBuildInvalidRepoURL:           "Das Repository muss eine https://- oder http://-Git-URL ohne Zugangsdaten sein",
		ErrBuildInvalidRef:               "Die Git-Ref muss ein Branch, ein Tag oder ein vollständiger Commit-SHA ohne Leerzeichen sein",
		ErrBuildInvalidPath:              "Kontext- und Dockerfile-Pfad müssen relative Pfade innerhalb des Repositorys sein",
		ErrBuildInvalidTag:               "Eine Tag-Vorlage ist ungültig: erlaubt sind Buchstaben, Ziffern, '.', '_', '-' und {{commit}}, {{short_commit}}, {{date}} oder {{ref}}",
		ErrBuildInvalidRepository:        "Das Ziel-Repository ist kein gültiger Image-Repository-Name",
		ErrBuildInvalidPlatform:          "Geben Sie höchstens 8 Zielplattformen an, jede in der Form os/arch oder os/arch/variant",
		ErrBuildInvalidArg:               "Der Name eines Build-Arguments darf nur Buchstaben, Ziffern und Unterstriche enthalten",
		ErrBuildInvalidSchedule:          "Der Zeitplan ist kein gültiger Cron-Ausdruck mit fünf Feldern",
		ErrBuildInvalidSecretRef:         "Das Git-Token muss ein ${secret:NAME}-Verweis auf den Geheimnistresor sein",
		ErrBuildNotBuilder:               "Diese Umgebung ist nicht als Builder markiert",
		ErrBuildEnvMismatch:              "Die Builder-Umgebung stimmt nicht mit der Umgebung der Anfrage überein",
		ErrBuildNameTaken:                "Es gibt bereits eine Build-Definition mit diesem Namen",
		ErrBuildSaveFailed:               "Die Build-Definition konnte nicht gespeichert werden",
		ErrBuildDeleteFailed:             "Die Build-Definition konnte nicht gelöscht werden",
		ErrBuildRunStartFailed:           "Der Build konnte nicht gestartet werden",
		ErrBuildAlreadyRunning:           "Ein Build dieser Definition läuft bereits",
		ErrBuildRunNotActive:             "Dieser Build läuft nicht",
		ErrBuildCancelFailed:             "Der Build konnte nicht abgebrochen werden",
		ErrBuildBuilderSaveFailed:        "Die Builder-Markierung der Umgebung konnte nicht geändert werden",
		ErrBuildCachePruneFailed:         "Das Bereinigen des Build-Caches ist fehlgeschlagen",
		ErrBuildWebhookRefused:           "Die Webhook-Zustellung wurde abgelehnt",
		ErrBuildWebhookReplay:            "Diese Webhook-Zustellung wurde bereits empfangen",
		ErrBuildWebhookSecretFailed:      "Das Webhook-Geheimnis konnte nicht erzeugt werden",
		ErrBuildDemoMode:                 "Im Demomodus laufen keine Builds",
		ErrBuildRunnerUnavailable:        "Der Build-Runner ist auf diesem Server nicht aktiv",
		ErrBuildMultiPlatformNeedsPush:   "Ein Build für mehrere Plattformen muss pushen: Der Builder kann ein Multiplattform-Image nicht lokal behalten",
		ErrBuildMultiPlatformUnsupported: "Multiplattform-Builds brauchen docker buildx auf dem Builder: einen Agent ab 2026.12.01 (Build dieser Auslieferung) mit installiertem docker-buildx-Plugin auf seinem Host oder den eigenen Socket des McHarbor-Hosts",
		ErrBuildMultiPlatformConnection:  "Multiplattform-Builds laufen auf einem Builder mit lokalem Socket oder Agent; ein TCP-, TLS- oder SSH-Builder baut eine Plattform",
		ErrBuildInvalidBuilder:           "Der Builder muss dockerfile, railpack oder nixpacks sein, und ein Buildpack kennt kein Build-Target",
		ErrBuildBuilderSingleArch:        "Railpack baut jeweils eine Plattform; geben Sie höchstens eine Zielplattform an oder nutzen Sie Nixpacks oder ein Dockerfile für mehrere",
		ErrBuildRailpackNeedsPush:        "Ein Railpack-Build muss in die Registry pushen: Er baut mit docker buildx, das das Image nicht auf dem Builder behalten kann",
		ErrBuildPlanNetworkRequired:      "Railpack lädt beim Planen sein Werkzeug herunter und braucht daher ausgehenden Netzwerkzugriff: Schalten Sie Netzwerk beim Planen erlauben ein",
		ErrBuildRailpackAgentTooOld:      "Railpack-Builds auf einem Agent-Builder brauchen einen neueren Agent: Dieser Agent lehnt das Argument für das Railpack-BuildKit-Frontend ab. Aktualisieren Sie den Agent",
		ErrBuildRailpackNeedsBuildx:      "Railpack baut mit docker buildx, das dieser Builder nicht hat: Aktualisieren Sie den Agent und installieren Sie das buildx-Plugin auf seinem Host, oder nutzen Sie einen Builder mit lokalem Socket",
		ErrBuildContextNodeDown:          "Der Cluster-Knoten, der diesen Build gestartet hat, ist nicht erreichbar, daher kann der Build-Kontext nicht an den Agent übergeben werden",
		ErrBuildContextUnavailable:       "Der Build-Kontext konnte nicht an den Agent übergeben werden",
	},
	i18n.ES: { //nolint:gosec // G101: i18n message text, not a credential
		ErrBuildListFailed:               "No se pudieron listar las compilaciones de imágenes",
		ErrBuildNotFound:                 "No se encontró esa definición de compilación",
		ErrBuildRunNotFound:              "No se encontró esa ejecución de compilación",
		ErrBuildInvalidName:              "El nombre debe tener entre 1 y 100 caracteres",
		ErrBuildInvalidRepoURL:           "El repositorio debe ser una URL de Git https:// o http:// sin credenciales",
		ErrBuildInvalidRef:               "La referencia de Git debe ser una rama, una etiqueta o un SHA de commit completo sin espacios",
		ErrBuildInvalidPath:              "Las rutas del contexto y del Dockerfile deben ser rutas relativas dentro del repositorio",
		ErrBuildInvalidTag:               "Una plantilla de etiqueta no es válida: use letras, dígitos, '.', '_', '-' y {{commit}}, {{short_commit}}, {{date}} o {{ref}}",
		ErrBuildInvalidRepository:        "El repositorio de destino no es un nombre de repositorio de imágenes válido",
		ErrBuildInvalidPlatform:          "Indique como máximo 8 plataformas de destino, cada una con la forma os/arch u os/arch/variant",
		ErrBuildInvalidArg:               "El nombre de un argumento de compilación solo puede contener letras, dígitos y guiones bajos",
		ErrBuildInvalidSchedule:          "La programación no es una expresión cron válida de cinco campos",
		ErrBuildInvalidSecretRef:         "El token de Git debe ser una referencia ${secret:NAME} al almacén de secretos",
		ErrBuildNotBuilder:               "Ese entorno no está marcado como compilador",
		ErrBuildEnvMismatch:              "El entorno compilador no coincide con el entorno de la solicitud",
		ErrBuildNameTaken:                "Ya existe una definición de compilación con ese nombre",
		ErrBuildSaveFailed:               "No se pudo guardar la definición de compilación",
		ErrBuildDeleteFailed:             "No se pudo eliminar la definición de compilación",
		ErrBuildRunStartFailed:           "No se pudo iniciar la compilación",
		ErrBuildAlreadyRunning:           "Ya hay una compilación de esta definición en curso",
		ErrBuildRunNotActive:             "Esa compilación no está en curso",
		ErrBuildCancelFailed:             "No se pudo cancelar la compilación",
		ErrBuildBuilderSaveFailed:        "No se pudo cambiar la marca de compilador del entorno",
		ErrBuildCachePruneFailed:         "Falló la limpieza de la caché de compilación",
		ErrBuildWebhookRefused:           "Se rechazó la entrega del webhook",
		ErrBuildWebhookReplay:            "Esta entrega del webhook ya se recibió",
		ErrBuildWebhookSecretFailed:      "No se pudo generar el secreto del webhook",
		ErrBuildDemoMode:                 "Las compilaciones no se ejecutan en modo demo",
		ErrBuildRunnerUnavailable:        "El ejecutor de compilaciones no está activo en este servidor",
		ErrBuildMultiPlatformNeedsPush:   "Una compilación para varias plataformas debe publicarse: el compilador no puede guardar localmente una imagen multiplataforma",
		ErrBuildMultiPlatformUnsupported: "Las compilaciones multiplataforma necesitan docker buildx en el compilador: un agente 2026.12.01 o posterior (la compilación de esta entrega) con el plugin docker buildx instalado en su host, o el socket propio del host de McHarbor",
		ErrBuildMultiPlatformConnection:  "Las compilaciones multiplataforma se ejecutan en un compilador con socket local o agente; un compilador TCP, TLS o SSH compila una sola plataforma",
		ErrBuildInvalidBuilder:           "El constructor debe ser dockerfile, railpack o nixpacks, y un buildpack no admite un destino de compilación",
		ErrBuildBuilderSingleArch:        "Railpack compila una plataforma a la vez; indique como máximo una plataforma de destino, o use Nixpacks o un Dockerfile para varias",
		ErrBuildRailpackNeedsPush:        "Una compilación de Railpack debe publicarse en el registro: compila con docker buildx, que no puede conservar la imagen en el compilador",
		ErrBuildPlanNetworkRequired:      "Railpack descarga sus herramientas al planificar, así que necesita acceso de red saliente: active Permitir red durante la planificación",
		ErrBuildRailpackAgentTooOld:      "Las compilaciones de Railpack en un compilador de agente necesitan un agente más reciente: este agente rechaza el argumento del frontend BuildKit de Railpack. Actualice el agente",
		ErrBuildRailpackNeedsBuildx:      "Railpack compila con docker buildx, que este compilador no tiene: actualice el agente e instale el complemento buildx en su host, o use un compilador con socket local",
		ErrBuildContextNodeDown:          "No se puede contactar con el nodo del clúster que inició esta compilación, así que su contexto de compilación no puede entregarse al agente",
		ErrBuildContextUnavailable:       "No se pudo entregar el contexto de compilación al agente",
	},
	i18n.FR: { //nolint:gosec // G101: i18n message text, not a credential
		ErrBuildListFailed:               "Impossible de lister les builds d'images",
		ErrBuildNotFound:                 "Cette définition de build est introuvable",
		ErrBuildRunNotFound:              "Cette exécution de build est introuvable",
		ErrBuildInvalidName:              "Le nom doit comporter de 1 à 100 caractères",
		ErrBuildInvalidRepoURL:           "Le dépôt doit être une URL Git https:// ou http:// sans identifiants",
		ErrBuildInvalidRef:               "La référence Git doit être une branche, une étiquette ou un SHA de commit complet sans espaces",
		ErrBuildInvalidPath:              "Les chemins du contexte et du Dockerfile doivent être relatifs et situés dans le dépôt",
		ErrBuildInvalidTag:               "Un modèle d'étiquette est invalide : utilisez lettres, chiffres, '.', '_', '-' et {{commit}}, {{short_commit}}, {{date}} ou {{ref}}",
		ErrBuildInvalidRepository:        "Le dépôt de destination n'est pas un nom de dépôt d'images valide",
		ErrBuildInvalidPlatform:          "Indiquez au plus 8 plateformes cibles, chacune sous la forme os/arch ou os/arch/variant",
		ErrBuildInvalidArg:               "Le nom d'un argument de build ne peut contenir que des lettres, des chiffres et des tirets bas",
		ErrBuildInvalidSchedule:          "La planification n'est pas une expression cron valide à cinq champs",
		ErrBuildInvalidSecretRef:         "Le jeton Git doit être une référence ${secret:NAME} vers le coffre de secrets",
		ErrBuildNotBuilder:               "Cet environnement n'est pas marqué comme constructeur",
		ErrBuildEnvMismatch:              "L'environnement constructeur ne correspond pas à l'environnement de la requête",
		ErrBuildNameTaken:                "Une définition de build porte déjà ce nom",
		ErrBuildSaveFailed:               "Impossible d'enregistrer la définition de build",
		ErrBuildDeleteFailed:             "Impossible de supprimer la définition de build",
		ErrBuildRunStartFailed:           "Impossible de démarrer le build",
		ErrBuildAlreadyRunning:           "Un build de cette définition est déjà en cours",
		ErrBuildRunNotActive:             "Ce build n'est pas en cours",
		ErrBuildCancelFailed:             "Impossible d'annuler le build",
		ErrBuildBuilderSaveFailed:        "Impossible de modifier le marquage constructeur de l'environnement",
		ErrBuildCachePruneFailed:         "Le nettoyage du cache de build a échoué",
		ErrBuildWebhookRefused:           "La livraison du webhook a été refusée",
		ErrBuildWebhookReplay:            "Cette livraison du webhook a déjà été reçue",
		ErrBuildWebhookSecretFailed:      "Impossible de générer le secret du webhook",
		ErrBuildDemoMode:                 "Les builds ne s'exécutent pas en mode démo",
		ErrBuildRunnerUnavailable:        "L'exécuteur de builds n'est pas actif sur ce serveur",
		ErrBuildMultiPlatformNeedsPush:   "Un build pour plusieurs plateformes doit pousser : le constructeur ne peut pas garder localement une image multiplateforme",
		ErrBuildMultiPlatformUnsupported: "Les builds multiplateformes exigent docker buildx sur le constructeur : un agent 2026.12.01 ou plus récent (le build de cette livraison) avec le plugin docker buildx installé sur son hôte, ou le socket propre de l'hôte McHarbor",
		ErrBuildMultiPlatformConnection:  "Les builds multiplateformes s'exécutent sur un constructeur à socket local ou à agent ; un constructeur TCP, TLS ou SSH construit une seule plateforme",
		ErrBuildInvalidBuilder:           "Le constructeur doit être dockerfile, railpack ou nixpacks, et un buildpack n'accepte pas de cible de build",
		ErrBuildBuilderSingleArch:        "Railpack construit une plateforme à la fois ; indiquez au plus une plateforme cible, ou utilisez Nixpacks ou un Dockerfile pour plusieurs",
		ErrBuildRailpackNeedsPush:        "Un build Railpack doit pousser vers le registre : il construit avec docker buildx, qui ne peut pas garder l'image sur le constructeur",
		ErrBuildPlanNetworkRequired:      "Railpack télécharge ses outils pendant la planification et a donc besoin d'un accès réseau sortant : activez Autoriser le réseau pendant la planification",
		ErrBuildRailpackAgentTooOld:      "Les builds Railpack sur un constructeur à agent nécessitent un agent plus récent : cet agent refuse l'argument du frontend BuildKit de Railpack. Mettez l'agent à jour",
		ErrBuildRailpackNeedsBuildx:      "Railpack construit avec docker buildx, que ce constructeur n'a pas : mettez l'agent à jour et installez le plugin buildx sur son hôte, ou utilisez un constructeur à socket local",
		ErrBuildContextNodeDown:          "Le nœud du cluster qui a lancé ce build est injoignable, son contexte de build ne peut donc pas être remis à l'agent",
		ErrBuildContextUnavailable:       "Le contexte de build n'a pas pu être remis à l'agent",
	},
	i18n.PT: { //nolint:gosec // G101: i18n message text, not a credential
		ErrBuildListFailed:               "Não foi possível listar as compilações de imagens",
		ErrBuildNotFound:                 "Essa definição de compilação não foi encontrada",
		ErrBuildRunNotFound:              "Essa execução de compilação não foi encontrada",
		ErrBuildInvalidName:              "O nome deve ter de 1 a 100 caracteres",
		ErrBuildInvalidRepoURL:           "O repositório deve ser uma URL Git https:// ou http:// sem credenciais",
		ErrBuildInvalidRef:               "A referência Git deve ser um branch, uma tag ou um SHA de commit completo sem espaços",
		ErrBuildInvalidPath:              "Os caminhos do contexto e do Dockerfile devem ser relativos e estar dentro do repositório",
		ErrBuildInvalidTag:               "Um modelo de tag é inválido: use letras, dígitos, '.', '_', '-' e {{commit}}, {{short_commit}}, {{date}} ou {{ref}}",
		ErrBuildInvalidRepository:        "O repositório de destino não é um nome de repositório de imagens válido",
		ErrBuildInvalidPlatform:          "Indique no máximo 8 plataformas de destino, cada uma no formato os/arch ou os/arch/variant",
		ErrBuildInvalidArg:               "O nome de um argumento de compilação só pode ter letras, dígitos e sublinhados",
		ErrBuildInvalidSchedule:          "O agendamento não é uma expressão cron válida de cinco campos",
		ErrBuildInvalidSecretRef:         "O token Git deve ser uma referência ${secret:NAME} ao cofre de segredos",
		ErrBuildNotBuilder:               "Esse ambiente não está marcado como compilador",
		ErrBuildEnvMismatch:              "O ambiente compilador não corresponde ao ambiente da solicitação",
		ErrBuildNameTaken:                "Já existe uma definição de compilação com esse nome",
		ErrBuildSaveFailed:               "Não foi possível guardar a definição de compilação",
		ErrBuildDeleteFailed:             "Não foi possível excluir a definição de compilação",
		ErrBuildRunStartFailed:           "Não foi possível iniciar a compilação",
		ErrBuildAlreadyRunning:           "Já existe uma compilação desta definição em andamento",
		ErrBuildRunNotActive:             "Essa compilação não está em andamento",
		ErrBuildCancelFailed:             "Não foi possível cancelar a compilação",
		ErrBuildBuilderSaveFailed:        "Não foi possível alterar a marca de compilador do ambiente",
		ErrBuildCachePruneFailed:         "A limpeza do cache de compilação falhou",
		ErrBuildWebhookRefused:           "A entrega do webhook foi recusada",
		ErrBuildWebhookReplay:            "Esta entrega do webhook já foi recebida",
		ErrBuildWebhookSecretFailed:      "Não foi possível gerar o segredo do webhook",
		ErrBuildDemoMode:                 "As compilações não são executadas no modo de demonstração",
		ErrBuildRunnerUnavailable:        "O executor de compilações não está ativo neste servidor",
		ErrBuildMultiPlatformNeedsPush:   "Uma compilação para várias plataformas deve publicar: o compilador não pode manter localmente uma imagem multiplataforma",
		ErrBuildMultiPlatformUnsupported: "As compilações multiplataforma precisam do docker buildx no compilador: um agente 2026.12.01 ou mais recente (a compilação desta entrega) com o plugin docker buildx instalado no host, ou o socket próprio do host McHarbor",
		ErrBuildMultiPlatformConnection:  "As compilações multiplataforma são executadas num compilador com socket local ou agente; um compilador TCP, TLS ou SSH compila uma só plataforma",
		ErrBuildInvalidBuilder:           "O compilador deve ser dockerfile, railpack ou nixpacks, e um buildpack não aceita um destino de compilação",
		ErrBuildBuilderSingleArch:        "O Railpack compila uma plataforma de cada vez; indique no máximo uma plataforma de destino, ou use o Nixpacks ou um Dockerfile para várias",
		ErrBuildRailpackNeedsPush:        "Uma compilação Railpack deve publicar no registo: compila com docker buildx, que não pode manter a imagem no compilador",
		ErrBuildPlanNetworkRequired:      "O Railpack descarrega as suas ferramentas ao planear, por isso precisa de acesso de rede de saída: ative Permitir rede durante o planeamento",
		ErrBuildRailpackAgentTooOld:      "As compilações Railpack num compilador de agente precisam de um agente mais recente: este agente recusa o argumento do frontend BuildKit do Railpack. Atualize o agente",
		ErrBuildRailpackNeedsBuildx:      "O Railpack compila com docker buildx, que este compilador não tem: atualize o agente e instale o plugin buildx no seu anfitrião, ou use um compilador com socket local",
		ErrBuildContextNodeDown:          "Não é possível contactar o nó do cluster que iniciou esta compilação, por isso o seu contexto de compilação não pode ser entregue ao agente",
		ErrBuildContextUnavailable:       "Não foi possível entregar o contexto de compilação ao agente",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("builds", buildMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
