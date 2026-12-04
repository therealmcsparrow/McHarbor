// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package composeconvert

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Codes for converting running containers to a Compose stack.
const (
	// ErrComposeGenNoContainers refuses a conversion that names no container.
	ErrComposeGenNoContainers i18n.MsgCode = "err.composegen.no_containers"
	// ErrComposeGenTooMany refuses a conversion naming more containers than one project takes.
	ErrComposeGenTooMany i18n.MsgCode = "err.composegen.too_many"
	// ErrComposeGenSelf refuses converting a McHarbor container, which would stop McHarbor itself.
	ErrComposeGenSelf i18n.MsgCode = "err.composegen.self"
	// ErrComposeGenInProject refuses adopting a container that already belongs to a Compose project.
	ErrComposeGenInProject i18n.MsgCode = "err.composegen.in_project"
	// ErrComposeGenFailed reports that the Compose file could not be generated.
	ErrComposeGenFailed i18n.MsgCode = "err.composegen.generate_failed"
	// ErrComposeGenAdoptFailed reports that the stack could not be created from the generated file.
	ErrComposeGenAdoptFailed i18n.MsgCode = "err.composegen.adopt_failed"
	// ErrComposeGenRecreateFailed reports that the stack failed to start and the original
	// containers were put back.
	ErrComposeGenRecreateFailed i18n.MsgCode = "err.composegen.recreate_failed"
)

// composeGenMessages holds the six translations of the composegen codes.
var composeGenMessages = i18n.Messages{
	i18n.EN: {
		ErrComposeGenNoContainers:   "Choose at least one container to convert",
		ErrComposeGenTooMany:        "A single Compose project takes at most 50 containers",
		ErrComposeGenSelf:           "A McHarbor container cannot be converted, because recreating it would stop McHarbor",
		ErrComposeGenInProject:      "A container that already belongs to a Compose project cannot be adopted again",
		ErrComposeGenFailed:         "The Compose file could not be generated",
		ErrComposeGenAdoptFailed:    "The stack could not be created from the generated Compose file",
		ErrComposeGenRecreateFailed: "The stack failed to start, so the original containers were put back",
	},
	i18n.NL: {
		ErrComposeGenNoContainers:   "Kies minstens één container om te converteren",
		ErrComposeGenTooMany:        "Eén Compose-project neemt maximaal 50 containers",
		ErrComposeGenSelf:           "Een McHarbor-container kan niet worden geconverteerd, omdat opnieuw aanmaken McHarbor zelf zou stoppen",
		ErrComposeGenInProject:      "Een container die al bij een Compose-project hoort, kan niet opnieuw worden overgenomen",
		ErrComposeGenFailed:         "Het Compose-bestand kon niet worden gegenereerd",
		ErrComposeGenAdoptFailed:    "De stack kon niet worden aangemaakt uit het gegenereerde Compose-bestand",
		ErrComposeGenRecreateFailed: "De stack kon niet starten, daarom zijn de oorspronkelijke containers teruggezet",
	},
	i18n.DE: {
		ErrComposeGenNoContainers:   "Wählen Sie mindestens einen Container zur Umwandlung aus",
		ErrComposeGenTooMany:        "Ein Compose-Projekt nimmt höchstens 50 Container auf",
		ErrComposeGenSelf:           "Ein McHarbor-Container kann nicht umgewandelt werden, weil das Neuerstellen McHarbor selbst stoppen würde",
		ErrComposeGenInProject:      "Ein Container, der bereits zu einem Compose-Projekt gehört, kann nicht erneut übernommen werden",
		ErrComposeGenFailed:         "Die Compose-Datei konnte nicht erzeugt werden",
		ErrComposeGenAdoptFailed:    "Der Stack konnte aus der erzeugten Compose-Datei nicht angelegt werden",
		ErrComposeGenRecreateFailed: "Der Stack konnte nicht starten, daher wurden die ursprünglichen Container wiederhergestellt",
	},
	i18n.ES: {
		ErrComposeGenNoContainers:   "Elija al menos un contenedor para convertir",
		ErrComposeGenTooMany:        "Un proyecto de Compose admite como máximo 50 contenedores",
		ErrComposeGenSelf:           "Un contenedor de McHarbor no se puede convertir, porque recrearlo detendría McHarbor",
		ErrComposeGenInProject:      "Un contenedor que ya pertenece a un proyecto de Compose no se puede adoptar de nuevo",
		ErrComposeGenFailed:         "No se pudo generar el archivo de Compose",
		ErrComposeGenAdoptFailed:    "No se pudo crear el stack a partir del archivo de Compose generado",
		ErrComposeGenRecreateFailed: "El stack no pudo iniciarse, así que se restauraron los contenedores originales",
	},
	i18n.FR: {
		ErrComposeGenNoContainers:   "Choisissez au moins un conteneur à convertir",
		ErrComposeGenTooMany:        "Un projet Compose accepte au maximum 50 conteneurs",
		ErrComposeGenSelf:           "Un conteneur McHarbor ne peut pas être converti, car le recréer arrêterait McHarbor lui-même",
		ErrComposeGenInProject:      "Un conteneur qui appartient déjà à un projet Compose ne peut pas être adopté de nouveau",
		ErrComposeGenFailed:         "Le fichier Compose n'a pas pu être généré",
		ErrComposeGenAdoptFailed:    "La pile n'a pas pu être créée à partir du fichier Compose généré",
		ErrComposeGenRecreateFailed: "La pile n'a pas pu démarrer, les conteneurs d'origine ont donc été remis en place",
	},
	i18n.PT: {
		ErrComposeGenNoContainers:   "Escolha pelo menos um contentor para converter",
		ErrComposeGenTooMany:        "Um projeto Compose aceita no máximo 50 contentores",
		ErrComposeGenSelf:           "Um contentor do McHarbor não pode ser convertido, porque recriá-lo pararia o próprio McHarbor",
		ErrComposeGenInProject:      "Um contentor que já pertence a um projeto Compose não pode ser adotado novamente",
		ErrComposeGenFailed:         "Não foi possível gerar o ficheiro Compose",
		ErrComposeGenAdoptFailed:    "Não foi possível criar a stack a partir do ficheiro Compose gerado",
		ErrComposeGenRecreateFailed: "A stack não conseguiu iniciar, por isso os contentores originais foram repostos",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("composeconvert", composeGenMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
