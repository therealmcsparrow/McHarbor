// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package scans

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// SBOM codes: generating, reading and searching per-image software bills of materials.
const (
	ErrSBOMUnsupported    i18n.MsgCode = "err.sbom.unsupported"
	ErrSBOMInvalidFormat  i18n.MsgCode = "err.sbom.invalid_format"
	ErrSBOMImageRequired  i18n.MsgCode = "err.sbom.image_required"
	ErrSBOMImageNotFound  i18n.MsgCode = "err.sbom.image_not_found"
	ErrSBOMGenerateFailed i18n.MsgCode = "err.sbom.generate_failed"
	ErrSBOMParseFailed    i18n.MsgCode = "err.sbom.parse_failed"
	ErrSBOMTooLarge       i18n.MsgCode = "err.sbom.too_large"
	ErrSBOMNotFound       i18n.MsgCode = "err.sbom.not_found"
	ErrSBOMReadFailed     i18n.MsgCode = "err.sbom.read_failed"
	ErrSBOMQueryRequired  i18n.MsgCode = "err.sbom.query_required"
	ErrSBOMSearchFailed   i18n.MsgCode = "err.sbom.search_failed"
)

// sbomMessages holds the six translations of the codes above.
var sbomMessages = i18n.Messages{
	i18n.EN: {
		ErrSBOMUnsupported:    "No enabled scanner can generate an SBOM in that format",
		ErrSBOMInvalidFormat:  "The SBOM format must be cyclonedx or spdx",
		ErrSBOMImageRequired:  "An image reference is required",
		ErrSBOMImageNotFound:  "That image was not found in this environment",
		ErrSBOMGenerateFailed: "Generating the SBOM failed",
		ErrSBOMParseFailed:    "The scanner returned an SBOM that could not be read",
		ErrSBOMTooLarge:       "The SBOM is larger than the 64 MiB limit",
		ErrSBOMNotFound:       "No SBOM has been generated for this image in that format",
		ErrSBOMReadFailed:     "Could not read the stored SBOMs",
		ErrSBOMQueryRequired:  "A package name is required",
		ErrSBOMSearchFailed:   "The SBOM search failed",
	},
	i18n.NL: {
		ErrSBOMUnsupported:    "Geen ingeschakelde scanner kan een SBOM in dat formaat maken",
		ErrSBOMInvalidFormat:  "Het SBOM-formaat moet cyclonedx of spdx zijn",
		ErrSBOMImageRequired:  "Een image-verwijzing is verplicht",
		ErrSBOMImageNotFound:  "Dat image is in deze omgeving niet gevonden",
		ErrSBOMGenerateFailed: "Het maken van de SBOM is mislukt",
		ErrSBOMParseFailed:    "De scanner gaf een SBOM terug die niet gelezen kon worden",
		ErrSBOMTooLarge:       "De SBOM is groter dan de limiet van 64 MiB",
		ErrSBOMNotFound:       "Voor dit image is in dat formaat nog geen SBOM gemaakt",
		ErrSBOMReadFailed:     "De opgeslagen SBOM's konden niet worden gelezen",
		ErrSBOMQueryRequired:  "Een pakketnaam is verplicht",
		ErrSBOMSearchFailed:   "Het zoeken in de SBOM's is mislukt",
	},
	i18n.DE: {
		ErrSBOMUnsupported:    "Kein aktivierter Scanner kann eine SBOM in diesem Format erzeugen",
		ErrSBOMInvalidFormat:  "Das SBOM-Format muss cyclonedx oder spdx sein",
		ErrSBOMImageRequired:  "Eine Image-Referenz ist erforderlich",
		ErrSBOMImageNotFound:  "Dieses Image wurde in dieser Umgebung nicht gefunden",
		ErrSBOMGenerateFailed: "Das Erzeugen der SBOM ist fehlgeschlagen",
		ErrSBOMParseFailed:    "Der Scanner hat eine SBOM geliefert, die nicht gelesen werden konnte",
		ErrSBOMTooLarge:       "Die SBOM überschreitet die Grenze von 64 MiB",
		ErrSBOMNotFound:       "Für dieses Image wurde in diesem Format noch keine SBOM erzeugt",
		ErrSBOMReadFailed:     "Die gespeicherten SBOMs konnten nicht gelesen werden",
		ErrSBOMQueryRequired:  "Ein Paketname ist erforderlich",
		ErrSBOMSearchFailed:   "Die SBOM-Suche ist fehlgeschlagen",
	},
	i18n.ES: {
		ErrSBOMUnsupported:    "Ningún escáner habilitado puede generar un SBOM en ese formato",
		ErrSBOMInvalidFormat:  "El formato del SBOM debe ser cyclonedx o spdx",
		ErrSBOMImageRequired:  "Se requiere una referencia de imagen",
		ErrSBOMImageNotFound:  "No se encontró esa imagen en este entorno",
		ErrSBOMGenerateFailed: "No se pudo generar el SBOM",
		ErrSBOMParseFailed:    "El escáner devolvió un SBOM que no se pudo leer",
		ErrSBOMTooLarge:       "El SBOM supera el límite de 64 MiB",
		ErrSBOMNotFound:       "Todavía no se ha generado un SBOM para esta imagen en ese formato",
		ErrSBOMReadFailed:     "No se pudieron leer los SBOM almacenados",
		ErrSBOMQueryRequired:  "Se requiere un nombre de paquete",
		ErrSBOMSearchFailed:   "La búsqueda en los SBOM falló",
	},
	i18n.FR: {
		ErrSBOMUnsupported:    "Aucun scanner activé ne peut générer de SBOM dans ce format",
		ErrSBOMInvalidFormat:  "Le format du SBOM doit être cyclonedx ou spdx",
		ErrSBOMImageRequired:  "Une référence d'image est requise",
		ErrSBOMImageNotFound:  "Cette image est introuvable dans cet environnement",
		ErrSBOMGenerateFailed: "La génération du SBOM a échoué",
		ErrSBOMParseFailed:    "Le scanner a renvoyé un SBOM illisible",
		ErrSBOMTooLarge:       "Le SBOM dépasse la limite de 64 Mio",
		ErrSBOMNotFound:       "Aucun SBOM n'a encore été généré pour cette image dans ce format",
		ErrSBOMReadFailed:     "Impossible de lire les SBOM enregistrés",
		ErrSBOMQueryRequired:  "Un nom de paquet est requis",
		ErrSBOMSearchFailed:   "La recherche dans les SBOM a échoué",
	},
	i18n.PT: {
		ErrSBOMUnsupported:    "Nenhum scanner ativado consegue gerar um SBOM nesse formato",
		ErrSBOMInvalidFormat:  "O formato do SBOM deve ser cyclonedx ou spdx",
		ErrSBOMImageRequired:  "É necessária uma referência de imagem",
		ErrSBOMImageNotFound:  "Essa imagem não foi encontrada neste ambiente",
		ErrSBOMGenerateFailed: "Falha ao gerar o SBOM",
		ErrSBOMParseFailed:    "O scanner devolveu um SBOM que não pôde ser lido",
		ErrSBOMTooLarge:       "O SBOM excede o limite de 64 MiB",
		ErrSBOMNotFound:       "Ainda não foi gerado um SBOM para esta imagem nesse formato",
		ErrSBOMReadFailed:     "Não foi possível ler os SBOM armazenados",
		ErrSBOMQueryRequired:  "É necessário um nome de pacote",
		ErrSBOMSearchFailed:   "A pesquisa nos SBOM falhou",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("scans", sbomMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
