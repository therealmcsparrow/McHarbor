// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package environments

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Environment location codes: the optional map position of an environment.
const (
	ErrEnvInvalidLocation  i18n.MsgCode = "err.env.invalid_location"
	ErrEnvLocationSaveFail i18n.MsgCode = "err.env.location_save_failed"
)

// envLocationMessages holds the six translations of the codes above.
var envLocationMessages = i18n.Messages{
	i18n.EN: {
		ErrEnvInvalidLocation:  "Latitude must be between -90 and 90, longitude between -180 and 180, and both must be given together",
		ErrEnvLocationSaveFail: "Could not save the environment location",
	},
	i18n.NL: {
		ErrEnvInvalidLocation:  "De breedtegraad moet tussen -90 en 90 liggen, de lengtegraad tussen -180 en 180, en beide moeten samen worden opgegeven",
		ErrEnvLocationSaveFail: "De locatie van de omgeving kon niet worden opgeslagen",
	},
	i18n.DE: {
		ErrEnvInvalidLocation:  "Der Breitengrad muss zwischen -90 und 90 liegen, der Längengrad zwischen -180 und 180, und beide müssen zusammen angegeben werden",
		ErrEnvLocationSaveFail: "Der Standort der Umgebung konnte nicht gespeichert werden",
	},
	i18n.ES: {
		ErrEnvInvalidLocation:  "La latitud debe estar entre -90 y 90, la longitud entre -180 y 180, y ambas deben indicarse juntas",
		ErrEnvLocationSaveFail: "No se pudo guardar la ubicación del entorno",
	},
	i18n.FR: {
		ErrEnvInvalidLocation:  "La latitude doit être comprise entre -90 et 90, la longitude entre -180 et 180, et les deux doivent être fournies ensemble",
		ErrEnvLocationSaveFail: "Impossible d'enregistrer l'emplacement de l'environnement",
	},
	i18n.PT: {
		ErrEnvInvalidLocation:  "A latitude deve estar entre -90 e 90, a longitude entre -180 e 180, e ambas devem ser indicadas em conjunto",
		ErrEnvLocationSaveFail: "Não foi possível guardar a localização do ambiente",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("environments", envLocationMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
