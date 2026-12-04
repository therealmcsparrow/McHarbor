// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package statuspages

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Status page codes: the operator's management routes and the public page's 404.
const (
	ErrStatusPageNotFound             i18n.MsgCode = "err.status_page.not_found"
	ErrStatusPageSlugTaken            i18n.MsgCode = "err.status_page.slug_taken"
	ErrStatusPageInvalidSlug          i18n.MsgCode = "err.status_page.invalid_slug"
	ErrStatusPageInvalidTitle         i18n.MsgCode = "err.status_page.invalid_title"
	ErrStatusPageInvalidDescription   i18n.MsgCode = "err.status_page.invalid_description"
	ErrStatusPageTooManyItems         i18n.MsgCode = "err.status_page.too_many_items"
	ErrStatusPageInvalidItem          i18n.MsgCode = "err.status_page.invalid_item"
	ErrStatusPageUnknownEnvironment   i18n.MsgCode = "err.status_page.unknown_environment"
	ErrStatusPageEnvironmentForbidden i18n.MsgCode = "err.status_page.environment_forbidden"
	ErrStatusPageSaveFailed           i18n.MsgCode = "err.status_page.save_failed"
	ErrStatusPageLoadFailed           i18n.MsgCode = "err.status_page.load_failed"
	ErrStatusPageDeleteFailed         i18n.MsgCode = "err.status_page.delete_failed"
)

// statusPageMessages holds the six translations of the codes above.
var statusPageMessages = i18n.Messages{
	i18n.EN: {
		ErrStatusPageNotFound:             "That status page was not found",
		ErrStatusPageSlugTaken:            "A status page with that address already exists",
		ErrStatusPageInvalidSlug:          "The address must be 1 to 63 lowercase letters, digits or hyphens, and cannot start with a hyphen",
		ErrStatusPageInvalidTitle:         "The page needs a title of at most 120 characters",
		ErrStatusPageInvalidDescription:   "The description is at most 500 characters",
		ErrStatusPageTooManyItems:         "A status page can show between 0 and 50 services",
		ErrStatusPageInvalidItem:          "Every service needs a display name of at most 80 characters, a kind of stack or container, an environment and a name",
		ErrStatusPageUnknownEnvironment:   "That environment does not exist",
		ErrStatusPageEnvironmentForbidden: "You do not have access to view one of the environments used by these services",
		ErrStatusPageSaveFailed:           "Could not save the status page",
		ErrStatusPageLoadFailed:           "Could not load the status page",
		ErrStatusPageDeleteFailed:         "Could not delete the status page",
	},
	i18n.NL: {
		ErrStatusPageNotFound:             "Die statuspagina is niet gevonden",
		ErrStatusPageSlugTaken:            "Er bestaat al een statuspagina met dat adres",
		ErrStatusPageInvalidSlug:          "Het adres bestaat uit 1 tot 63 kleine letters, cijfers of koppeltekens en begint niet met een koppelteken",
		ErrStatusPageInvalidTitle:         "De pagina heeft een titel van maximaal 120 tekens nodig",
		ErrStatusPageInvalidDescription:   "De beschrijving is maximaal 500 tekens",
		ErrStatusPageTooManyItems:         "Een statuspagina kan 0 tot 50 diensten tonen",
		ErrStatusPageInvalidItem:          "Elke dienst heeft een weergavenaam van maximaal 80 tekens, een soort stack of container, een omgeving en een naam nodig",
		ErrStatusPageUnknownEnvironment:   "Die omgeving bestaat niet",
		ErrStatusPageEnvironmentForbidden: "Je hebt geen toegang om een van de omgevingen van deze diensten te bekijken",
		ErrStatusPageSaveFailed:           "De statuspagina kon niet worden opgeslagen",
		ErrStatusPageLoadFailed:           "De statuspagina kon niet worden geladen",
		ErrStatusPageDeleteFailed:         "De statuspagina kon niet worden verwijderd",
	},
	i18n.DE: {
		ErrStatusPageNotFound:             "Diese Statusseite wurde nicht gefunden",
		ErrStatusPageSlugTaken:            "Eine Statusseite mit dieser Adresse existiert bereits",
		ErrStatusPageInvalidSlug:          "Die Adresse besteht aus 1 bis 63 Kleinbuchstaben, Ziffern oder Bindestrichen und beginnt nicht mit einem Bindestrich",
		ErrStatusPageInvalidTitle:         "Die Seite braucht einen Titel mit höchstens 120 Zeichen",
		ErrStatusPageInvalidDescription:   "Die Beschreibung darf höchstens 500 Zeichen lang sein",
		ErrStatusPageTooManyItems:         "Eine Statusseite kann 0 bis 50 Dienste zeigen",
		ErrStatusPageInvalidItem:          "Jeder Dienst braucht einen Anzeigenamen mit höchstens 80 Zeichen, eine Art (Stack oder Container), eine Umgebung und einen Namen",
		ErrStatusPageUnknownEnvironment:   "Diese Umgebung existiert nicht",
		ErrStatusPageEnvironmentForbidden: "Du hast keinen Zugriff auf eine der Umgebungen dieser Dienste",
		ErrStatusPageSaveFailed:           "Die Statusseite konnte nicht gespeichert werden",
		ErrStatusPageLoadFailed:           "Die Statusseite konnte nicht geladen werden",
		ErrStatusPageDeleteFailed:         "Die Statusseite konnte nicht gelöscht werden",
	},
	i18n.ES: {
		ErrStatusPageNotFound:             "No se encontró esa página de estado",
		ErrStatusPageSlugTaken:            "Ya existe una página de estado con esa dirección",
		ErrStatusPageInvalidSlug:          "La dirección debe tener de 1 a 63 letras minúsculas, dígitos o guiones y no puede empezar por guion",
		ErrStatusPageInvalidTitle:         "La página necesita un título de 120 caracteres como máximo",
		ErrStatusPageInvalidDescription:   "La descripción tiene como máximo 500 caracteres",
		ErrStatusPageTooManyItems:         "Una página de estado puede mostrar de 0 a 50 servicios",
		ErrStatusPageInvalidItem:          "Cada servicio necesita un nombre visible de 80 caracteres como máximo, un tipo (stack o contenedor), un entorno y un nombre",
		ErrStatusPageUnknownEnvironment:   "Ese entorno no existe",
		ErrStatusPageEnvironmentForbidden: "No tienes acceso para ver uno de los entornos de estos servicios",
		ErrStatusPageSaveFailed:           "No se pudo guardar la página de estado",
		ErrStatusPageLoadFailed:           "No se pudo cargar la página de estado",
		ErrStatusPageDeleteFailed:         "No se pudo eliminar la página de estado",
	},
	i18n.FR: {
		ErrStatusPageNotFound:             "Cette page d'état est introuvable",
		ErrStatusPageSlugTaken:            "Une page d'état avec cette adresse existe déjà",
		ErrStatusPageInvalidSlug:          "L'adresse comprend de 1 à 63 lettres minuscules, chiffres ou tirets et ne peut pas commencer par un tiret",
		ErrStatusPageInvalidTitle:         "La page a besoin d'un titre de 120 caractères au maximum",
		ErrStatusPageInvalidDescription:   "La description fait 500 caractères au maximum",
		ErrStatusPageTooManyItems:         "Une page d'état peut afficher de 0 à 50 services",
		ErrStatusPageInvalidItem:          "Chaque service a besoin d'un nom affiché de 80 caractères au maximum, d'un type (stack ou conteneur), d'un environnement et d'un nom",
		ErrStatusPageUnknownEnvironment:   "Cet environnement n'existe pas",
		ErrStatusPageEnvironmentForbidden: "Vous n'avez pas accès à l'un des environnements de ces services",
		ErrStatusPageSaveFailed:           "Impossible d'enregistrer la page d'état",
		ErrStatusPageLoadFailed:           "Impossible de charger la page d'état",
		ErrStatusPageDeleteFailed:         "Impossible de supprimer la page d'état",
	},
	i18n.PT: {
		ErrStatusPageNotFound:             "Essa página de estado não foi encontrada",
		ErrStatusPageSlugTaken:            "Já existe uma página de estado com esse endereço",
		ErrStatusPageInvalidSlug:          "O endereço tem de 1 a 63 letras minúsculas, dígitos ou hífenes e não pode começar com hífen",
		ErrStatusPageInvalidTitle:         "A página precisa de um título com no máximo 120 caracteres",
		ErrStatusPageInvalidDescription:   "A descrição tem no máximo 500 caracteres",
		ErrStatusPageTooManyItems:         "Uma página de estado pode mostrar de 0 a 50 serviços",
		ErrStatusPageInvalidItem:          "Cada serviço precisa de um nome de exibição com no máximo 80 caracteres, um tipo (stack ou contentor), um ambiente e um nome",
		ErrStatusPageUnknownEnvironment:   "Esse ambiente não existe",
		ErrStatusPageEnvironmentForbidden: "Não tem acesso para ver um dos ambientes destes serviços",
		ErrStatusPageSaveFailed:           "Não foi possível guardar a página de estado",
		ErrStatusPageLoadFailed:           "Não foi possível carregar a página de estado",
		ErrStatusPageDeleteFailed:         "Não foi possível eliminar a página de estado",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("statuspages", statusPageMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
