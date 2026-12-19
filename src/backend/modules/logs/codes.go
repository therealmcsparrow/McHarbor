// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package logs

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrLogsContainerReq       i18n.MsgCode = "err.logs.container_required"
	ErrLogsStoreMissing       i18n.MsgCode = "err.logs.store_missing"
	ErrLogsStoredEnvRequired  i18n.MsgCode = "err.logs.stored_env_required"
	ErrLogsStoredInvalid      i18n.MsgCode = "err.logs.stored_invalid"
	ErrLogsStoredRange        i18n.MsgCode = "err.logs.stored_range"
	ErrLogsStoredFailed       i18n.MsgCode = "err.logs.stored_failed"
	ErrLogsStoredDenied       i18n.MsgCode = "err.logs.stored_denied"
	ErrLogsApplierMissing     i18n.MsgCode = "err.logs.applier_missing"
	ErrLogsShipperApplyFailed i18n.MsgCode = "err.logs.shipper_apply_failed"
	MsgLogsShipperApplied     i18n.MsgCode = "msg.logs.shipper_applied"
)

// logsMessages holds the six translations of every code above.
var logsMessages = i18n.Messages{
	i18n.EN: {
		ErrLogsContainerReq:       "Container ID is required",
		ErrLogsStoreMissing:       "No log store is installed, so only live logs are available.",
		ErrLogsStoredEnvRequired:  "Choose an environment to search its stored logs.",
		ErrLogsStoredInvalid:      "The stored-log search is not valid. Check the filters and the search text.",
		ErrLogsStoredRange:        "The time range must end after it starts and span at most 30 days.",
		ErrLogsStoredFailed:       "Reading stored logs failed.",
		ErrLogsStoredDenied:       "Reading stored logs needs the log store's own permission in this environment.",
		ErrLogsApplierMissing:     "No installed plugin can apply a manifest to a Kubernetes cluster. Download the manifest and apply it yourself.",
		ErrLogsShipperApplyFailed: "Applying the log shipper to the cluster failed.",
		MsgLogsShipperApplied:     "The log shipper was applied to the cluster.",
	},
	i18n.NL: {
		ErrLogsContainerReq:       "Container-ID is vereist",
		ErrLogsStoreMissing:       "Er is geen logopslag geïnstalleerd, dus alleen live logs zijn beschikbaar.",
		ErrLogsStoredEnvRequired:  "Kies een omgeving om de opgeslagen logs te doorzoeken.",
		ErrLogsStoredInvalid:      "De zoekopdracht in opgeslagen logs is niet geldig. Controleer de filters en de zoektekst.",
		ErrLogsStoredRange:        "De periode moet na het begin eindigen en mag hoogstens 30 dagen beslaan.",
		ErrLogsStoredFailed:       "Het lezen van opgeslagen logs is mislukt.",
		ErrLogsStoredDenied:       "Opgeslagen logs lezen vereist de eigen machtiging van de logopslag in deze omgeving.",
		ErrLogsApplierMissing:     "Geen geïnstalleerde plugin kan een manifest op een Kubernetes-cluster toepassen. Download het manifest en pas het zelf toe.",
		ErrLogsShipperApplyFailed: "Het toepassen van de logverzender op het cluster is mislukt.",
		MsgLogsShipperApplied:     "De logverzender is op het cluster toegepast.",
	},
	i18n.DE: {
		ErrLogsContainerReq:       "Container-ID ist erforderlich",
		ErrLogsStoreMissing:       "Es ist kein Log-Speicher installiert, daher sind nur Live-Logs verfügbar.",
		ErrLogsStoredEnvRequired:  "Wählen Sie eine Umgebung, um ihre gespeicherten Logs zu durchsuchen.",
		ErrLogsStoredInvalid:      "Die Suche in gespeicherten Logs ist ungültig. Prüfen Sie die Filter und den Suchtext.",
		ErrLogsStoredRange:        "Der Zeitraum muss nach seinem Beginn enden und darf höchstens 30 Tage umfassen.",
		ErrLogsStoredFailed:       "Das Lesen gespeicherter Logs ist fehlgeschlagen.",
		ErrLogsStoredDenied:       "Zum Lesen gespeicherter Logs ist die eigene Berechtigung des Log-Speichers in dieser Umgebung nötig.",
		ErrLogsApplierMissing:     "Kein installiertes Plugin kann ein Manifest auf einen Kubernetes-Cluster anwenden. Laden Sie das Manifest herunter und wenden Sie es selbst an.",
		ErrLogsShipperApplyFailed: "Das Anwenden des Log-Versenders auf den Cluster ist fehlgeschlagen.",
		MsgLogsShipperApplied:     "Der Log-Versender wurde auf den Cluster angewendet.",
	},
	i18n.ES: {
		ErrLogsContainerReq:       "Se requiere identificación del contenedor",
		ErrLogsStoreMissing:       "No hay ningún almacén de registros instalado, así que solo están disponibles los registros en vivo.",
		ErrLogsStoredEnvRequired:  "Elija un entorno para buscar en sus registros almacenados.",
		ErrLogsStoredInvalid:      "La búsqueda en registros almacenados no es válida. Revise los filtros y el texto de búsqueda.",
		ErrLogsStoredRange:        "El intervalo debe terminar después de empezar y abarcar como máximo 30 días.",
		ErrLogsStoredFailed:       "No se pudieron leer los registros almacenados.",
		ErrLogsStoredDenied:       "Leer registros almacenados requiere el permiso propio del almacén de registros en este entorno.",
		ErrLogsApplierMissing:     "Ningún plugin instalado puede aplicar un manifiesto a un clúster de Kubernetes. Descargue el manifiesto y aplíquelo usted mismo.",
		ErrLogsShipperApplyFailed: "No se pudo aplicar el remitente de registros al clúster.",
		MsgLogsShipperApplied:     "El remitente de registros se aplicó al clúster.",
	},
	i18n.FR: {
		ErrLogsContainerReq:       "L'ID du conteneur est requis",
		ErrLogsStoreMissing:       "Aucun stockage de journaux n'est installé : seuls les journaux en direct sont disponibles.",
		ErrLogsStoredEnvRequired:  "Choisissez un environnement pour rechercher dans ses journaux stockés.",
		ErrLogsStoredInvalid:      "La recherche dans les journaux stockés n'est pas valide. Vérifiez les filtres et le texte recherché.",
		ErrLogsStoredRange:        "La période doit se terminer après son début et couvrir au plus 30 jours.",
		ErrLogsStoredFailed:       "La lecture des journaux stockés a échoué.",
		ErrLogsStoredDenied:       "Lire les journaux stockés nécessite la permission propre du stockage de journaux dans cet environnement.",
		ErrLogsApplierMissing:     "Aucun plugin installé ne peut appliquer un manifeste à un cluster Kubernetes. Téléchargez le manifeste et appliquez-le vous-même.",
		ErrLogsShipperApplyFailed: "L'application de l'expéditeur de journaux au cluster a échoué.",
		MsgLogsShipperApplied:     "L'expéditeur de journaux a été appliqué au cluster.",
	},
	i18n.PT: {
		ErrLogsContainerReq:       "O ID do contêiner é obrigatório",
		ErrLogsStoreMissing:       "Não há armazenamento de logs instalado, por isso só estão disponíveis os logs ao vivo.",
		ErrLogsStoredEnvRequired:  "Escolha um ambiente para pesquisar os seus logs armazenados.",
		ErrLogsStoredInvalid:      "A pesquisa em logs armazenados não é válida. Verifique os filtros e o texto de pesquisa.",
		ErrLogsStoredRange:        "O intervalo deve terminar depois de começar e abranger no máximo 30 dias.",
		ErrLogsStoredFailed:       "Falha ao ler os logs armazenados.",
		ErrLogsStoredDenied:       "Ler logs armazenados requer a permissão própria do armazenamento de logs neste ambiente.",
		ErrLogsApplierMissing:     "Nenhum plugin instalado consegue aplicar um manifesto a um cluster Kubernetes. Descarregue o manifesto e aplique-o você mesmo.",
		ErrLogsShipperApplyFailed: "Falha ao aplicar o remetente de logs ao cluster.",
		MsgLogsShipperApplied:     "O remetente de logs foi aplicado ao cluster.",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("logs", logsMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
