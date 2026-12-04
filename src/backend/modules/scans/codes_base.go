// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package scans

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrScanFailed          i18n.MsgCode = "err.scan.failed"
	ErrScanNotFound        i18n.MsgCode = "err.scan.not_found"
	ErrScanListFailed      i18n.MsgCode = "err.scan.list_failed"
	ErrScanCreateFailed    i18n.MsgCode = "err.scan.create_failed"
	ErrScanImageRequired   i18n.MsgCode = "err.scan.image_required"
	ErrScanDeleteFailed    i18n.MsgCode = "err.scan.delete_failed"
	ErrScanSummaryFailed   i18n.MsgCode = "err.scan.summary_failed"
	ErrScannerNotAvailable i18n.MsgCode = "err.scan.scanner_not_available"
	MsgScanDeleted         i18n.MsgCode = "msg.scan.deleted"
	// Scanner administration — the Security > Scanners tab, which
	// configures instances of the plugin-provided scanning engines.
	// ErrScannerUnavailable is deliberately absent: the existing
	// ErrScannerNotAvailable above already says exactly this, and
	// minting a second code for it would leave two strings a
	// translator has to keep in sync and an operator could see either
	// of, depending on which code path they hit.
	ErrCodeScannerAdapterUnknown i18n.MsgCode = "err.scanner.adapter_unknown"
	ErrCodeScannerNotConfigured  i18n.MsgCode = "err.scanner.not_configured"
	ErrCodeNoScannerConfigured   i18n.MsgCode = "err.scanner.none_configured"
	ErrCodeScannerNameRequired   i18n.MsgCode = "err.scanner.name_required"
	ErrCodeScannerFieldRequired  i18n.MsgCode = "err.scanner.field_required"
	ErrScannerListFailed         i18n.MsgCode = "err.scanner.list_failed"
	ErrScannerCreateFailed       i18n.MsgCode = "err.scanner.create_failed"
	ErrScannerSaveFailed         i18n.MsgCode = "err.scanner.save_failed"
	ErrScannerDeleteFailed       i18n.MsgCode = "err.scanner.delete_failed"
	ErrScannerTestFailed         i18n.MsgCode = "err.scanner.test_failed"
	MsgScannerSaved              i18n.MsgCode = "msg.scanner.saved"
	MsgScannerDeleted            i18n.MsgCode = "msg.scanner.deleted"
)

// scansBaseMessages holds the six translations of every code above.
var scansBaseMessages = i18n.Messages{
	i18n.EN: {
		ErrScanFailed:                "Scan operation failed",
		ErrScanNotFound:              "Scan not found",
		ErrScanListFailed:            "Failed to list scans",
		ErrScanCreateFailed:          "Failed to create scan",
		ErrScanImageRequired:         "Image is required for scan",
		ErrScanDeleteFailed:          "Failed to delete scan",
		ErrScanSummaryFailed:         "Failed to fetch scan summary",
		ErrScannerNotAvailable:       "Scanner is not available",
		MsgScanDeleted:               "Scan deleted",
		ErrCodeScannerAdapterUnknown: "No installed plugin provides that scanner",
		ErrCodeScannerNotConfigured:  "Scanner is not configured",
		ErrCodeNoScannerConfigured:   "No scanner is configured",
		ErrCodeScannerNameRequired:   "Scanner name is required",
		ErrCodeScannerFieldRequired:  "A required scanner field is empty",
		ErrScannerListFailed:         "Failed to list scanners",
		ErrScannerCreateFailed:       "Failed to add scanner",
		ErrScannerSaveFailed:         "Failed to save scanner",
		ErrScannerDeleteFailed:       "Failed to remove scanner",
		ErrScannerTestFailed:         "Scanner test failed",
		MsgScannerSaved:              "Scanner saved",
		MsgScannerDeleted:            "Scanner removed",
	},
	i18n.NL: {
		ErrScanFailed:                "Scanbewerking mislukt",
		ErrScanNotFound:              "Scan niet gevonden",
		ErrScanListFailed:            "Kan scans niet ophalen",
		ErrScanCreateFailed:          "Kan scan niet aanmaken",
		ErrScanImageRequired:         "Image is vereist voor scan",
		ErrScanDeleteFailed:          "Kan scan niet verwijderen",
		ErrScanSummaryFailed:         "Kan scansamenvatting niet ophalen",
		ErrScannerNotAvailable:       "Scanner is niet beschikbaar",
		MsgScanDeleted:               "Scan verwijderd",
		ErrCodeScannerAdapterUnknown: "Geen geïnstalleerde plug-in levert die scanner",
		ErrCodeScannerNotConfigured:  "Scanner is niet geconfigureerd",
		ErrCodeNoScannerConfigured:   "Er is geen scanner geconfigureerd",
		ErrCodeScannerNameRequired:   "Scannernaam is verplicht",
		ErrCodeScannerFieldRequired:  "Een verplicht scannerveld is leeg",
		ErrScannerListFailed:         "Kan scanners niet ophalen",
		ErrScannerCreateFailed:       "Kan scanner niet toevoegen",
		ErrScannerSaveFailed:         "Kan scanner niet opslaan",
		ErrScannerDeleteFailed:       "Kan scanner niet verwijderen",
		ErrScannerTestFailed:         "Scannertest mislukt",
		MsgScannerSaved:              "Scanner opgeslagen",
		MsgScannerDeleted:            "Scanner verwijderd",
	},
	i18n.DE: {
		ErrScanFailed:                "Scan-Vorgang fehlgeschlagen",
		ErrScanNotFound:              "Scan nicht gefunden",
		ErrScanListFailed:            "Scans konnten nicht aufgelistet werden",
		ErrScanCreateFailed:          "Scan konnte nicht erstellt werden",
		ErrScanImageRequired:         "Image ist für den Scan erforderlich",
		ErrScanDeleteFailed:          "Scan konnte nicht gelöscht werden",
		ErrScanSummaryFailed:         "Scan-Zusammenfassung konnte nicht abgerufen werden",
		ErrScannerNotAvailable:       "Scanner ist nicht verfügbar",
		MsgScanDeleted:               "Scan gelöscht",
		ErrCodeScannerAdapterUnknown: "Kein installiertes Plug-in stellt diesen Scanner bereit",
		ErrCodeScannerNotConfigured:  "Scanner ist nicht konfiguriert",
		ErrCodeNoScannerConfigured:   "Es ist kein Scanner konfiguriert",
		ErrCodeScannerNameRequired:   "Scannername ist erforderlich",
		ErrCodeScannerFieldRequired:  "Ein erforderliches Scannerfeld ist leer",
		ErrScannerListFailed:         "Scanner konnten nicht aufgelistet werden",
		ErrScannerCreateFailed:       "Scanner konnte nicht hinzugefügt werden",
		ErrScannerSaveFailed:         "Scanner konnte nicht gespeichert werden",
		ErrScannerDeleteFailed:       "Scanner konnte nicht entfernt werden",
		ErrScannerTestFailed:         "Scannertest fehlgeschlagen",
		MsgScannerSaved:              "Scanner gespeichert",
		MsgScannerDeleted:            "Scanner entfernt",
	},
	i18n.ES: {
		ErrScanFailed:                "La operación de escaneo falló",
		ErrScanNotFound:              "Escaneo no encontrado",
		ErrScanListFailed:            "No se pudieron enumerar los escaneos",
		ErrScanCreateFailed:          "No se pudo crear el escaneo",
		ErrScanImageRequired:         "Se requiere imagen para escanear",
		ErrScanDeleteFailed:          "No se pudo eliminar el escaneo",
		ErrScanSummaryFailed:         "No se pudo recuperar el resumen del escaneo",
		ErrScannerNotAvailable:       "El escáner no está disponible",
		MsgScanDeleted:               "Escaneo eliminado",
		ErrCodeScannerAdapterUnknown: "Ningún complemento instalado proporciona ese escáner",
		ErrCodeScannerNotConfigured:  "El escáner no está configurado",
		ErrCodeNoScannerConfigured:   "No hay ningún escáner configurado",
		ErrCodeScannerNameRequired:   "El nombre del escáner es obligatorio",
		ErrCodeScannerFieldRequired:  "Un campo obligatorio del escáner está vacío",
		ErrScannerListFailed:         "No se pudieron enumerar los escáneres",
		ErrScannerCreateFailed:       "No se pudo añadir el escáner",
		ErrScannerSaveFailed:         "No se pudo guardar el escáner",
		ErrScannerDeleteFailed:       "No se pudo eliminar el escáner",
		ErrScannerTestFailed:         "La prueba del escáner falló",
		MsgScannerSaved:              "Escáner guardado",
		MsgScannerDeleted:            "Escáner eliminado",
	},
	i18n.FR: {
		ErrScanFailed:                "L'opération d'analyse a échoué",
		ErrScanNotFound:              "Analyse introuvable",
		ErrScanListFailed:            "Échec de la liste des analyses",
		ErrScanCreateFailed:          "Échec de la création de l'analyse",
		ErrScanImageRequired:         "L'image est requise pour la numérisation",
		ErrScanDeleteFailed:          "Échec de la suppression de l'analyse",
		ErrScanSummaryFailed:         "Échec de la récupération du résumé de l'analyse",
		ErrScannerNotAvailable:       "Le scanner n'est pas disponible",
		MsgScanDeleted:               "Analyse supprimée",
		ErrCodeScannerAdapterUnknown: "Aucun plugin installé ne fournit ce scanner",
		ErrCodeScannerNotConfigured:  "Le scanner n’est pas configuré",
		ErrCodeNoScannerConfigured:   "Aucun scanner n’est configuré",
		ErrCodeScannerNameRequired:   "Le nom du scanner est obligatoire",
		ErrCodeScannerFieldRequired:  "Un champ obligatoire du scanner est vide",
		ErrScannerListFailed:         "Impossible de lister les scanners",
		ErrScannerCreateFailed:       "Impossible d’ajouter le scanner",
		ErrScannerSaveFailed:         "Impossible d’enregistrer le scanner",
		ErrScannerDeleteFailed:       "Impossible de supprimer le scanner",
		ErrScannerTestFailed:         "Échec du test du scanner",
		MsgScannerSaved:              "Scanner enregistré",
		MsgScannerDeleted:            "Scanner supprimé",
	},
	i18n.PT: {
		ErrScanFailed:                "Falha na operação de digitalização",
		ErrScanNotFound:              "Verificação não encontrada",
		ErrScanListFailed:            "Falha ao listar verificações",
		ErrScanCreateFailed:          "Falha ao criar verificação",
		ErrScanImageRequired:         "A imagem é necessária para digitalização",
		ErrScanDeleteFailed:          "Falha ao excluir verificação",
		ErrScanSummaryFailed:         "Falha ao buscar o resumo da verificação",
		ErrScannerNotAvailable:       "O scanner não está disponível",
		MsgScanDeleted:               "Verificação excluída",
		ErrCodeScannerAdapterUnknown: "Nenhum plugin instalado fornece esse scanner",
		ErrCodeScannerNotConfigured:  "O scanner não está configurado",
		ErrCodeNoScannerConfigured:   "Nenhum scanner está configurado",
		ErrCodeScannerNameRequired:   "O nome do scanner é obrigatório",
		ErrCodeScannerFieldRequired:  "Um campo obrigatório do scanner está vazio",
		ErrScannerListFailed:         "Falha ao listar os scanners",
		ErrScannerCreateFailed:       "Falha ao adicionar o scanner",
		ErrScannerSaveFailed:         "Falha ao guardar o scanner",
		ErrScannerDeleteFailed:       "Falha ao remover o scanner",
		ErrScannerTestFailed:         "O teste do scanner falhou",
		MsgScannerSaved:              "Scanner guardado",
		MsgScannerDeleted:            "Scanner removido",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("scans", scansBaseMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
