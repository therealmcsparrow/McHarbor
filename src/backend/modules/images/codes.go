// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package images

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrImageNotFound      i18n.MsgCode = "err.image.not_found"
	ErrImageListFailed    i18n.MsgCode = "err.image.list_failed"
	ErrImageInspectFailed i18n.MsgCode = "err.image.inspect_failed"
	ErrImageRemoveFailed  i18n.MsgCode = "err.image.remove_failed"
	ErrImagePullFailed    i18n.MsgCode = "err.image.pull_failed"
	ErrImageTagFailed     i18n.MsgCode = "err.image.tag_failed"
	ErrImageHistoryFailed i18n.MsgCode = "err.image.history_failed"
	ErrImagePruneFailed   i18n.MsgCode = "err.image.prune_failed"
	ErrImageRefRequired   i18n.MsgCode = "err.image.ref_required"
	ErrImageRepoRequired  i18n.MsgCode = "err.image.repo_required"
	ErrImageExportFailed  i18n.MsgCode = "err.image.export_failed"
	ErrImageImportFailed  i18n.MsgCode = "err.image.import_failed"
	MsgImageTagged        i18n.MsgCode = "msg.image.tagged"

	ErrImagePruneOptionsInvalid     i18n.MsgCode = "err.image.prune_options_invalid"
	ErrImageCleanupCronInvalid      i18n.MsgCode = "err.image.cleanup_cron_invalid"
	ErrImageCleanupEnvRequired      i18n.MsgCode = "err.image.cleanup_env_required"
	ErrImageCleanupFailed           i18n.MsgCode = "err.image.cleanup_schedule_failed"
	ErrImageCleanupNotFound         i18n.MsgCode = "err.image.cleanup_schedule_not_found"
	ErrImageCleanupIntervalTooShort i18n.MsgCode = "err.image.cleanup_interval_too_short"
	ErrImageCleanupNeverRuns        i18n.MsgCode = "err.image.cleanup_never_runs"
	MsgImageCleanupSaved            i18n.MsgCode = "msg.image.cleanup_schedule_saved"
	MsgImageCleanupDeleted          i18n.MsgCode = "msg.image.cleanup_schedule_deleted"
)

// imagesMessages holds the six translations of every code above.
var imagesMessages = i18n.Messages{
	i18n.EN: {
		ErrImageNotFound:      "Image not found",
		ErrImageListFailed:    "Failed to list images",
		ErrImageInspectFailed: "Failed to inspect image",
		ErrImageRemoveFailed:  "Failed to remove image",
		ErrImagePullFailed:    "Failed to pull image",
		ErrImageTagFailed:     "Failed to tag image",
		ErrImageHistoryFailed: "Failed to fetch image history",
		ErrImagePruneFailed:   "Failed to prune images",
		ErrImageRefRequired:   "Image reference is required",
		ErrImageRepoRequired:  "Repository name is required",
		ErrImageExportFailed:  "Failed to export image",
		ErrImageImportFailed:  "Failed to import image",
		MsgImageTagged:        "Image tagged",

		ErrImagePruneOptionsInvalid:     "The prune options are not valid",
		ErrImageCleanupCronInvalid:      "The cleanup schedule is not a valid cron expression",
		ErrImageCleanupEnvRequired:      "Choose an environment for the cleanup schedule",
		ErrImageCleanupFailed:           "Failed to save the cleanup schedule",
		ErrImageCleanupNotFound:         "This environment has no cleanup schedule",
		ErrImageCleanupIntervalTooShort: "A cleanup schedule must run at most once every 15 minutes",
		ErrImageCleanupNeverRuns:        "This cleanup schedule never runs, for example because the date does not exist",
		MsgImageCleanupSaved:            "Cleanup schedule saved",
		MsgImageCleanupDeleted:          "Cleanup schedule deleted",
	},
	i18n.NL: {
		ErrImageNotFound:      "Image niet gevonden",
		ErrImageListFailed:    "Kan images niet ophalen",
		ErrImageInspectFailed: "Kan image niet inspecteren",
		ErrImageRemoveFailed:  "Kan image niet verwijderen",
		ErrImagePullFailed:    "Kan image niet downloaden",
		ErrImageTagFailed:     "Kan image niet taggen",
		ErrImageHistoryFailed: "Kan imagegeschiedenis niet ophalen",
		ErrImagePruneFailed:   "Kan images niet opschonen",
		ErrImageRefRequired:   "Image-referentie is vereist",
		ErrImageRepoRequired:  "Repositorynaam is vereist",
		ErrImageExportFailed:  "Kan image niet exporteren",
		ErrImageImportFailed:  "Kan image niet importeren",
		MsgImageTagged:        "Image getagd",

		ErrImagePruneOptionsInvalid:     "De opschoonopties zijn ongeldig",
		ErrImageCleanupCronInvalid:      "Het opschoonschema is geen geldige cron-expressie",
		ErrImageCleanupEnvRequired:      "Kies een omgeving voor het opschoonschema",
		ErrImageCleanupFailed:           "Kan het opschoonschema niet opslaan",
		ErrImageCleanupNotFound:         "Deze omgeving heeft geen opschoonschema",
		ErrImageCleanupIntervalTooShort: "Een opschoonschema mag hooguit elke 15 minuten draaien",
		ErrImageCleanupNeverRuns:        "Dit opschoonschema draait nooit, bijvoorbeeld omdat de datum niet bestaat",
		MsgImageCleanupSaved:            "Opschoonschema opgeslagen",
		MsgImageCleanupDeleted:          "Opschoonschema verwijderd",
	},
	i18n.DE: {
		ErrImageNotFound:      "Image nicht gefunden",
		ErrImageListFailed:    "Images konnten nicht aufgelistet werden",
		ErrImageInspectFailed: "Image konnte nicht inspiziert werden",
		ErrImageRemoveFailed:  "Image konnte nicht entfernt werden",
		ErrImagePullFailed:    "Image konnte nicht heruntergeladen werden",
		ErrImageTagFailed:     "Image konnte nicht getaggt werden",
		ErrImageHistoryFailed: "Image-Verlauf konnte nicht abgerufen werden",
		ErrImagePruneFailed:   "Images konnten nicht bereinigt werden",
		ErrImageRefRequired:   "Image-Referenz ist erforderlich",
		ErrImageRepoRequired:  "Repository-Name ist erforderlich",
		ErrImageExportFailed:  "Image konnte nicht exportiert werden",
		ErrImageImportFailed:  "Image konnte nicht importiert werden",
		MsgImageTagged:        "Image getaggt",

		ErrImagePruneOptionsInvalid:     "Die Bereinigungsoptionen sind ungültig",
		ErrImageCleanupCronInvalid:      "Der Bereinigungsplan ist kein gültiger Cron-Ausdruck",
		ErrImageCleanupEnvRequired:      "Wählen Sie eine Umgebung für den Bereinigungsplan",
		ErrImageCleanupFailed:           "Der Bereinigungsplan konnte nicht gespeichert werden",
		ErrImageCleanupNotFound:         "Diese Umgebung hat keinen Bereinigungsplan",
		ErrImageCleanupIntervalTooShort: "Ein Bereinigungsplan darf höchstens alle 15 Minuten laufen",
		ErrImageCleanupNeverRuns:        "Dieser Bereinigungsplan läuft nie, zum Beispiel weil das Datum nicht existiert",
		MsgImageCleanupSaved:            "Bereinigungsplan gespeichert",
		MsgImageCleanupDeleted:          "Bereinigungsplan gelöscht",
	},
	i18n.ES: {
		ErrImageNotFound:      "Imagen no encontrada",
		ErrImageListFailed:    "No se pudieron enumerar las imágenes",
		ErrImageInspectFailed: "No se pudo inspeccionar la imagen",
		ErrImageRemoveFailed:  "No se pudo eliminar la imagen",
		ErrImagePullFailed:    "No se pudo extraer la imagen",
		ErrImageTagFailed:     "No se pudo etiquetar la imagen",
		ErrImageHistoryFailed: "No se pudo recuperar el historial de imágenes",
		ErrImagePruneFailed:   "No se pudieron podar las imágenes",
		ErrImageRefRequired:   "Se requiere referencia de imagen",
		ErrImageRepoRequired:  "El nombre del repositorio es obligatorio.",
		ErrImageExportFailed:  "No se pudo exportar la imagen",
		ErrImageImportFailed:  "No se pudo importar la imagen",
		MsgImageTagged:        "Imagen etiquetada",

		ErrImagePruneOptionsInvalid:     "Las opciones de poda no son válidas",
		ErrImageCleanupCronInvalid:      "La programación de limpieza no es una expresión cron válida",
		ErrImageCleanupEnvRequired:      "Elija un entorno para la programación de limpieza",
		ErrImageCleanupFailed:           "No se pudo guardar la programación de limpieza",
		ErrImageCleanupNotFound:         "Este entorno no tiene programación de limpieza",
		ErrImageCleanupIntervalTooShort: "Una programación de limpieza debe ejecutarse como máximo cada 15 minutos",
		ErrImageCleanupNeverRuns:        "Esta programación de limpieza nunca se ejecuta, por ejemplo porque la fecha no existe",
		MsgImageCleanupSaved:            "Programación de limpieza guardada",
		MsgImageCleanupDeleted:          "Programación de limpieza eliminada",
	},
	i18n.FR: {
		ErrImageNotFound:      "Image introuvable",
		ErrImageListFailed:    "Échec de la liste des images",
		ErrImageInspectFailed: "Échec de l'inspection de l'image",
		ErrImageRemoveFailed:  "Échec de la suppression de l'image",
		ErrImagePullFailed:    "Échec de l'extraction de l'image",
		ErrImageTagFailed:     "Échec du marquage de l'image",
		ErrImageHistoryFailed: "Échec de la récupération de l'historique des images",
		ErrImagePruneFailed:   "Échec de l'élagage des images",
		ErrImageRefRequired:   "La référence de l'image est requise",
		ErrImageRepoRequired:  "Le nom du référentiel est requis",
		ErrImageExportFailed:  "Échec de l'exportation de l'image",
		ErrImageImportFailed:  "Échec de l'importation de l'image",
		MsgImageTagged:        "Image taguée",

		ErrImagePruneOptionsInvalid:     "Les options d'élagage ne sont pas valides",
		ErrImageCleanupCronInvalid:      "Le calendrier de nettoyage n'est pas une expression cron valide",
		ErrImageCleanupEnvRequired:      "Choisissez un environnement pour le calendrier de nettoyage",
		ErrImageCleanupFailed:           "Échec de l'enregistrement du calendrier de nettoyage",
		ErrImageCleanupNotFound:         "Cet environnement n'a pas de calendrier de nettoyage",
		ErrImageCleanupIntervalTooShort: "Un calendrier de nettoyage ne peut pas s'exécuter plus d'une fois toutes les 15 minutes",
		ErrImageCleanupNeverRuns:        "Ce calendrier de nettoyage ne s'exécute jamais, par exemple parce que la date n'existe pas",
		MsgImageCleanupSaved:            "Calendrier de nettoyage enregistré",
		MsgImageCleanupDeleted:          "Calendrier de nettoyage supprimé",
	},
	i18n.PT: {
		ErrImageNotFound:      "Imagem não encontrada",
		ErrImageListFailed:    "Falha ao listar imagens",
		ErrImageInspectFailed: "Falha ao inspecionar a imagem",
		ErrImageRemoveFailed:  "Falha ao remover imagem",
		ErrImagePullFailed:    "Falha ao extrair imagem",
		ErrImageTagFailed:     "Falha ao marcar a imagem",
		ErrImageHistoryFailed: "Falha ao buscar o histórico de imagens",
		ErrImagePruneFailed:   "Falha ao remover imagens",
		ErrImageRefRequired:   "A referência da imagem é obrigatória",
		ErrImageRepoRequired:  "O nome do repositório é obrigatório",
		ErrImageExportFailed:  "Falha ao exportar imagem",
		ErrImageImportFailed:  "Falha ao importar imagem",
		MsgImageTagged:        "Imagem marcada",

		ErrImagePruneOptionsInvalid:     "As opções de limpeza não são válidas",
		ErrImageCleanupCronInvalid:      "O agendamento de limpeza não é uma expressão cron válida",
		ErrImageCleanupEnvRequired:      "Escolha um ambiente para o agendamento de limpeza",
		ErrImageCleanupFailed:           "Falha ao guardar o agendamento de limpeza",
		ErrImageCleanupNotFound:         "Este ambiente não tem agendamento de limpeza",
		ErrImageCleanupIntervalTooShort: "Um agendamento de limpeza deve executar no máximo a cada 15 minutos",
		ErrImageCleanupNeverRuns:        "Este agendamento de limpeza nunca é executado, por exemplo porque a data não existe",
		MsgImageCleanupSaved:            "Agendamento de limpeza guardado",
		MsgImageCleanupDeleted:          "Agendamento de limpeza eliminado",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("images", imagesMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
