// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// ErrGitOpsRouteInvalid answers a pipeline save whose preview-routing settings cannot be acted on,
// and ErrGitOpsRoutesHeld a pipeline delete refused while preview hostnames are still published.
const (
	ErrGitOpsRouteInvalid i18n.MsgCode = "err.gitops.route_invalid"
	ErrGitOpsRoutesHeld   i18n.MsgCode = "err.gitops.routes_held"
)

// gitopsRouteMessages holds the six translations of the code above.
var gitopsRouteMessages = i18n.Messages{
	i18n.EN: {ErrGitOpsRouteInvalid: "The preview routing settings are not valid", ErrGitOpsRoutesHeld: "The pipeline was not deleted: some preview hostnames could not be released"},
	i18n.NL: {ErrGitOpsRouteInvalid: "De routeringsinstellingen van de preview zijn ongeldig", ErrGitOpsRoutesHeld: "De pipeline is niet verwijderd: sommige preview-hostnamen konden niet worden vrijgegeven"},
	i18n.DE: {ErrGitOpsRouteInvalid: "Die Routing-Einstellungen der Vorschau sind ungültig", ErrGitOpsRoutesHeld: "Die Pipeline wurde nicht gelöscht: einige Vorschau-Hostnamen konnten nicht freigegeben werden"},
	i18n.ES: {ErrGitOpsRouteInvalid: "La configuración de enrutamiento de la vista previa no es válida", ErrGitOpsRoutesHeld: "No se eliminó el pipeline: algunos nombres de host de vistas previas no se pudieron liberar"},
	i18n.FR: {ErrGitOpsRouteInvalid: "Les paramètres de routage de l'aperçu ne sont pas valides", ErrGitOpsRoutesHeld: "Le pipeline n'a pas été supprimé : certains noms d'hôte de prévisualisation n'ont pas pu être libérés"},
	i18n.PT: {ErrGitOpsRouteInvalid: "As definições de roteamento da pré-visualização não são válidas", ErrGitOpsRoutesHeld: "O pipeline não foi eliminado: alguns nomes de host de pré-visualização não puderam ser libertados"},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("gitops", gitopsRouteMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
