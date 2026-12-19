// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"net/http"
	"strings"
)

// msgCode is a stable, translatable message identifier this plugin answers with.
type msgCode string

// The codes, all in the loki namespace.
const (
	codeUnauthorized    msgCode = "loki.unauthorized"
	codeInvalidBody     msgCode = "loki.invalid_body"
	codeEnvRequired     msgCode = "loki.environment_required"
	codeEnvMismatch     msgCode = "loki.environment_mismatch"
	codeInvalidInput    msgCode = "loki.invalid_input"
	codeNoStore         msgCode = "loki.no_store"
	codeStoreExists     msgCode = "loki.store_exists"
	codeStoreEnv        msgCode = "loki.store_other_environment"
	codeShippersExist   msgCode = "loki.shippers_exist"
	codeNoShipper       msgCode = "loki.no_shipper"
	codeNotKubernetes   msgCode = "loki.not_kubernetes"
	codeRetentionBounds msgCode = "loki.retention_bounds"
	codeRetentionRO     msgCode = "loki.retention_read_only"
	codeDestination     msgCode = "loki.destination_refused"
	codeUpstream        msgCode = "loki.upstream_failed"
	codeDocker          msgCode = "loki.docker_failed"
	codeContainersPerm  msgCode = "loki.containers_permission_required"
	codeRevealPerm      msgCode = "loki.reveal_permission_required"
	codeVault           msgCode = "loki.vault_failed"
	codeSealing         msgCode = "loki.sealing_failed"
	codeFailed          msgCode = "loki.failed"
	codeSharedAck       msgCode = "loki.shared_tenant_ack_required"
)

var messages = map[string]map[msgCode]string{
	"en": {
		codeUnauthorized:    "Sign in to use the log store.",
		codeInvalidBody:     "The request could not be read.",
		codeEnvRequired:     "Choose an environment first.",
		codeEnvMismatch:     "The environment in the address differs from the selected environment.",
		codeInvalidInput:    "Some of the values are not valid. Check the address, the filters and the search text.",
		codeNoStore:         "No log store is set up yet.",
		codeStoreExists:     "A log store is already set up. Remove it before setting up another.",
		codeStoreEnv:        "The log store runs on another environment. Select that environment to remove it.",
		codeShippersExist:   "Remove every log shipper before removing the log store.",
		codeNoShipper:       "This environment has no log shipper.",
		codeNotKubernetes:   "This environment's shipper is not a Kubernetes shipper, so it has no manifest.",
		codeRetentionBounds: "Retention must be 1 to 400 days, and the ingest limit 1 to 100 MB/s.",
		codeRetentionRO:     "Retention of a connected Loki is set in that Loki, not in McHarbor.",
		codeDestination:     "That Loki address is not allowed. Use an http or https address that is not this machine or a link-local address.",
		codeUpstream:        "Loki refused or did not answer the request.",
		codeDocker:          "Docker refused or did not answer the request.",
		codeContainersPerm:  "Managing the log store or a shipper needs the containers.manage permission in this environment.",
		codeRevealPerm:      "Using a vault secret needs the secrets.reveal permission in this environment.",
		codeVault:           "The vault secret could not be read. Check its name and your secrets.view permission.",
		codeSealing:         "A credential could not be encrypted or decrypted.",
		codeFailed:          "The log store request failed.",
		codeSharedAck:       "This Loki keeps every environment in one tenant, so environments can forge each other's log entries. Confirm that you accept this to add another environment.",
	},
	"nl": {
		codeUnauthorized:    "Meld u aan om de logopslag te gebruiken.",
		codeInvalidBody:     "De aanvraag kon niet worden gelezen.",
		codeEnvRequired:     "Kies eerst een omgeving.",
		codeEnvMismatch:     "De omgeving in het adres verschilt van de gekozen omgeving.",
		codeInvalidInput:    "Sommige waarden zijn niet geldig. Controleer het adres, de filters en de zoektekst.",
		codeNoStore:         "Er is nog geen logopslag ingesteld.",
		codeStoreExists:     "Er is al een logopslag ingesteld. Verwijder die voordat u een andere instelt.",
		codeStoreEnv:        "De logopslag draait op een andere omgeving. Kies die omgeving om haar te verwijderen.",
		codeShippersExist:   "Verwijder eerst alle logverzenders voordat u de logopslag verwijdert.",
		codeNoShipper:       "Deze omgeving heeft geen logverzender.",
		codeNotKubernetes:   "De verzender van deze omgeving is geen Kubernetes-verzender en heeft dus geen manifest.",
		codeRetentionBounds: "De bewaartermijn moet 1 tot 400 dagen zijn en de opnamelimiet 1 tot 100 MB/s.",
		codeRetentionRO:     "De bewaartermijn van een gekoppelde Loki stelt u in die Loki in, niet in McHarbor.",
		codeDestination:     "Dat Loki-adres is niet toegestaan. Gebruik een http- of https-adres dat niet deze machine of een link-local adres is.",
		codeUpstream:        "Loki weigerde de aanvraag of gaf geen antwoord.",
		codeDocker:          "Docker weigerde de aanvraag of gaf geen antwoord.",
		codeContainersPerm:  "De logopslag of een verzender beheren vereist de machtiging containers.manage in deze omgeving.",
		codeRevealPerm:      "Een kluisgeheim gebruiken vereist de machtiging secrets.reveal in deze omgeving.",
		codeVault:           "Het kluisgeheim kon niet worden gelezen. Controleer de naam en uw machtiging secrets.view.",
		codeSealing:         "Een referentie kon niet worden versleuteld of ontsleuteld.",
		codeFailed:          "De aanvraag aan de logopslag is mislukt.",
		codeSharedAck:       "Deze Loki houdt alle omgevingen in één tenant, dus omgevingen kunnen elkaars logregels vervalsen. Bevestig dat u dit accepteert om nog een omgeving toe te voegen.",
	},
	"de": {
		codeUnauthorized:    "Melden Sie sich an, um den Log-Speicher zu nutzen.",
		codeInvalidBody:     "Die Anfrage konnte nicht gelesen werden.",
		codeEnvRequired:     "Wählen Sie zuerst eine Umgebung.",
		codeEnvMismatch:     "Die Umgebung in der Adresse weicht von der gewählten Umgebung ab.",
		codeInvalidInput:    "Einige Werte sind ungültig. Prüfen Sie die Adresse, die Filter und den Suchtext.",
		codeNoStore:         "Es ist noch kein Log-Speicher eingerichtet.",
		codeStoreExists:     "Es ist bereits ein Log-Speicher eingerichtet. Entfernen Sie ihn, bevor Sie einen anderen einrichten.",
		codeStoreEnv:        "Der Log-Speicher läuft in einer anderen Umgebung. Wählen Sie diese Umgebung, um ihn zu entfernen.",
		codeShippersExist:   "Entfernen Sie alle Log-Versender, bevor Sie den Log-Speicher entfernen.",
		codeNoShipper:       "Diese Umgebung hat keinen Log-Versender.",
		codeNotKubernetes:   "Der Versender dieser Umgebung ist kein Kubernetes-Versender und hat daher kein Manifest.",
		codeRetentionBounds: "Die Aufbewahrung muss 1 bis 400 Tage betragen und das Aufnahmelimit 1 bis 100 MB/s.",
		codeRetentionRO:     "Die Aufbewahrung eines verbundenen Loki wird in diesem Loki festgelegt, nicht in McHarbor.",
		codeDestination:     "Diese Loki-Adresse ist nicht erlaubt. Verwenden Sie eine http- oder https-Adresse, die nicht dieser Rechner oder eine Link-Local-Adresse ist.",
		codeUpstream:        "Loki hat die Anfrage abgelehnt oder nicht beantwortet.",
		codeDocker:          "Docker hat die Anfrage abgelehnt oder nicht beantwortet.",
		codeContainersPerm:  "Zum Verwalten des Log-Speichers oder eines Versenders ist die Berechtigung containers.manage in dieser Umgebung nötig.",
		codeRevealPerm:      "Zum Verwenden eines Tresor-Geheimnisses ist die Berechtigung secrets.reveal in dieser Umgebung nötig.",
		codeVault:           "Das Tresor-Geheimnis konnte nicht gelesen werden. Prüfen Sie den Namen und Ihre Berechtigung secrets.view.",
		codeSealing:         "Eine Zugangsangabe konnte nicht ver- oder entschlüsselt werden.",
		codeFailed:          "Die Anfrage an den Log-Speicher ist fehlgeschlagen.",
		codeSharedAck:       "Dieses Loki hält alle Umgebungen in einem Mandanten, daher können Umgebungen die Logeinträge der anderen fälschen. Bestätigen Sie, dass Sie das akzeptieren, um eine weitere Umgebung hinzuzufügen.",
	},
	"es": {
		codeUnauthorized:    "Inicie sesión para usar el almacén de registros.",
		codeInvalidBody:     "No se pudo leer la solicitud.",
		codeEnvRequired:     "Elija primero un entorno.",
		codeEnvMismatch:     "El entorno de la dirección no coincide con el entorno seleccionado.",
		codeInvalidInput:    "Algunos valores no son válidos. Revise la dirección, los filtros y el texto de búsqueda.",
		codeNoStore:         "Todavía no hay ningún almacén de registros configurado.",
		codeStoreExists:     "Ya hay un almacén de registros configurado. Elimínelo antes de configurar otro.",
		codeStoreEnv:        "El almacén de registros se ejecuta en otro entorno. Seleccione ese entorno para eliminarlo.",
		codeShippersExist:   "Elimine todos los remitentes de registros antes de eliminar el almacén.",
		codeNoShipper:       "Este entorno no tiene remitente de registros.",
		codeNotKubernetes:   "El remitente de este entorno no es de Kubernetes, así que no tiene manifiesto.",
		codeRetentionBounds: "La retención debe ser de 1 a 400 días y el límite de ingesta de 1 a 100 MB/s.",
		codeRetentionRO:     "La retención de un Loki conectado se configura en ese Loki, no en McHarbor.",
		codeDestination:     "Esa dirección de Loki no está permitida. Use una dirección http o https que no sea esta máquina ni una dirección de enlace local.",
		codeUpstream:        "Loki rechazó la solicitud o no respondió.",
		codeDocker:          "Docker rechazó la solicitud o no respondió.",
		codeContainersPerm:  "Gestionar el almacén de registros o un remitente requiere el permiso containers.manage en este entorno.",
		codeRevealPerm:      "Usar un secreto de la bóveda requiere el permiso secrets.reveal en este entorno.",
		codeVault:           "No se pudo leer el secreto de la bóveda. Revise su nombre y su permiso secrets.view.",
		codeSealing:         "No se pudo cifrar ni descifrar una credencial.",
		codeFailed:          "La solicitud al almacén de registros falló.",
		codeSharedAck:       "Este Loki guarda todos los entornos en un solo inquilino, así que los entornos pueden falsificar los registros de los demás. Confirme que lo acepta para añadir otro entorno.",
	},
	"fr": {
		codeUnauthorized:    "Connectez-vous pour utiliser le stockage de journaux.",
		codeInvalidBody:     "La requête n'a pas pu être lue.",
		codeEnvRequired:     "Choisissez d'abord un environnement.",
		codeEnvMismatch:     "L'environnement de l'adresse diffère de l'environnement sélectionné.",
		codeInvalidInput:    "Certaines valeurs ne sont pas valides. Vérifiez l'adresse, les filtres et le texte recherché.",
		codeNoStore:         "Aucun stockage de journaux n'est encore configuré.",
		codeStoreExists:     "Un stockage de journaux est déjà configuré. Supprimez-le avant d'en configurer un autre.",
		codeStoreEnv:        "Le stockage de journaux s'exécute dans un autre environnement. Sélectionnez cet environnement pour le supprimer.",
		codeShippersExist:   "Supprimez tous les expéditeurs de journaux avant de supprimer le stockage.",
		codeNoShipper:       "Cet environnement n'a pas d'expéditeur de journaux.",
		codeNotKubernetes:   "L'expéditeur de cet environnement n'est pas un expéditeur Kubernetes : il n'a donc pas de manifeste.",
		codeRetentionBounds: "La rétention doit être de 1 à 400 jours et la limite d'ingestion de 1 à 100 Mo/s.",
		codeRetentionRO:     "La rétention d'un Loki connecté se règle dans ce Loki, pas dans McHarbor.",
		codeDestination:     "Cette adresse Loki n'est pas autorisée. Utilisez une adresse http ou https qui n'est ni cette machine ni une adresse lien-local.",
		codeUpstream:        "Loki a refusé la requête ou n'a pas répondu.",
		codeDocker:          "Docker a refusé la requête ou n'a pas répondu.",
		codeContainersPerm:  "Gérer le stockage de journaux ou un expéditeur nécessite la permission containers.manage dans cet environnement.",
		codeRevealPerm:      "Utiliser un secret du coffre nécessite la permission secrets.reveal dans cet environnement.",
		codeVault:           "Le secret du coffre n'a pas pu être lu. Vérifiez son nom et votre permission secrets.view.",
		codeSealing:         "Un identifiant n'a pas pu être chiffré ou déchiffré.",
		codeFailed:          "La requête au stockage de journaux a échoué.",
		codeSharedAck:       "Ce Loki garde tous les environnements dans un seul locataire : les environnements peuvent donc falsifier les entrées des autres. Confirmez que vous l'acceptez pour ajouter un autre environnement.",
	},
	"pt": {
		codeUnauthorized:    "Inicie sessão para usar o armazenamento de logs.",
		codeInvalidBody:     "Não foi possível ler o pedido.",
		codeEnvRequired:     "Escolha primeiro um ambiente.",
		codeEnvMismatch:     "O ambiente no endereço é diferente do ambiente selecionado.",
		codeInvalidInput:    "Alguns valores não são válidos. Verifique o endereço, os filtros e o texto de pesquisa.",
		codeNoStore:         "Ainda não há armazenamento de logs configurado.",
		codeStoreExists:     "Já há um armazenamento de logs configurado. Remova-o antes de configurar outro.",
		codeStoreEnv:        "O armazenamento de logs corre noutro ambiente. Selecione esse ambiente para o remover.",
		codeShippersExist:   "Remova todos os remetentes de logs antes de remover o armazenamento.",
		codeNoShipper:       "Este ambiente não tem remetente de logs.",
		codeNotKubernetes:   "O remetente deste ambiente não é um remetente Kubernetes, por isso não tem manifesto.",
		codeRetentionBounds: "A retenção deve ser de 1 a 400 dias e o limite de ingestão de 1 a 100 MB/s.",
		codeRetentionRO:     "A retenção de um Loki ligado define-se nesse Loki, não no McHarbor.",
		codeDestination:     "Esse endereço Loki não é permitido. Use um endereço http ou https que não seja esta máquina nem um endereço link-local.",
		codeUpstream:        "O Loki recusou o pedido ou não respondeu.",
		codeDocker:          "O Docker recusou o pedido ou não respondeu.",
		codeContainersPerm:  "Gerir o armazenamento de logs ou um remetente requer a permissão containers.manage neste ambiente.",
		codeRevealPerm:      "Usar um segredo do cofre requer a permissão secrets.reveal neste ambiente.",
		codeVault:           "Não foi possível ler o segredo do cofre. Verifique o nome e a sua permissão secrets.view.",
		codeSealing:         "Não foi possível cifrar ou decifrar uma credencial.",
		codeFailed:          "O pedido ao armazenamento de logs falhou.",
		codeSharedAck:       "Este Loki mantém todos os ambientes num só inquilino, por isso os ambientes podem falsificar as entradas uns dos outros. Confirme que aceita isto para adicionar outro ambiente.",
	},
}

// translate resolves code in the request's language, falling back to English.
func translate(r *http.Request, code msgCode) string {
	for _, part := range strings.Split(r.Header.Get("Accept-Language"), ",") {
		lang := strings.ToLower(strings.TrimSpace(part))
		if i := strings.IndexAny(lang, "-;"); i >= 0 {
			lang = lang[:i]
		}
		if m, ok := messages[lang]; ok {
			if msg, ok := m[code]; ok {
				return msg
			}
		}
	}
	return messages["en"][code]
}
