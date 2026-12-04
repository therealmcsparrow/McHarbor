// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package volumes

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrVolumeNotFound      i18n.MsgCode = "err.volume.not_found"
	ErrVolumeListFailed    i18n.MsgCode = "err.volume.list_failed"
	ErrVolumeInspectFailed i18n.MsgCode = "err.volume.inspect_failed"
	ErrVolumeCreateFailed  i18n.MsgCode = "err.volume.create_failed"
	ErrVolumeRemoveFailed  i18n.MsgCode = "err.volume.remove_failed"
	ErrVolumePruneFailed   i18n.MsgCode = "err.volume.prune_failed"
	ErrVolumeNameRequired  i18n.MsgCode = "err.volume.name_required"
)

// volumesMessages holds the six translations of every code above.
var volumesMessages = i18n.Messages{
	i18n.EN: {
		ErrVolumeNotFound:      "Volume not found",
		ErrVolumeListFailed:    "Failed to list volumes",
		ErrVolumeInspectFailed: "Failed to inspect volume",
		ErrVolumeCreateFailed:  "Failed to create volume",
		ErrVolumeRemoveFailed:  "Failed to remove volume",
		ErrVolumePruneFailed:   "Failed to prune volumes",
		ErrVolumeNameRequired:  "Volume name is required",
	},
	i18n.NL: {
		ErrVolumeNotFound:      "Volume niet gevonden",
		ErrVolumeListFailed:    "Kan volumes niet ophalen",
		ErrVolumeInspectFailed: "Kan volume niet inspecteren",
		ErrVolumeCreateFailed:  "Kan volume niet aanmaken",
		ErrVolumeRemoveFailed:  "Kan volume niet verwijderen",
		ErrVolumePruneFailed:   "Kan volumes niet opschonen",
		ErrVolumeNameRequired:  "Volumenaam is vereist",
	},
	i18n.DE: {
		ErrVolumeNotFound:      "Volume nicht gefunden",
		ErrVolumeListFailed:    "Volumes konnten nicht aufgelistet werden",
		ErrVolumeInspectFailed: "Volume konnte nicht inspiziert werden",
		ErrVolumeCreateFailed:  "Volume konnte nicht erstellt werden",
		ErrVolumeRemoveFailed:  "Volume konnte nicht entfernt werden",
		ErrVolumePruneFailed:   "Volumes konnten nicht bereinigt werden",
		ErrVolumeNameRequired:  "Volumename ist erforderlich",
	},
	i18n.ES: {
		ErrVolumeNotFound:      "Volumen no encontrado",
		ErrVolumeListFailed:    "No se pudieron enumerar los volúmenes",
		ErrVolumeInspectFailed: "No se pudo inspeccionar el volumen",
		ErrVolumeCreateFailed:  "No se pudo crear volumen",
		ErrVolumeRemoveFailed:  "No se pudo eliminar el volumen",
		ErrVolumePruneFailed:   "No se pudieron podar los volúmenes",
		ErrVolumeNameRequired:  "El nombre del volumen es obligatorio.",
	},
	i18n.FR: {
		ErrVolumeNotFound:      "Volume introuvable",
		ErrVolumeListFailed:    "Échec de la liste des volumes",
		ErrVolumeInspectFailed: "Échec de l'inspection du volume",
		ErrVolumeCreateFailed:  "Échec de la création du volume",
		ErrVolumeRemoveFailed:  "Échec de la suppression du volume",
		ErrVolumePruneFailed:   "Échec de l'élagage des volumes",
		ErrVolumeNameRequired:  "Le nom du volume est requis",
	},
	i18n.PT: {
		ErrVolumeNotFound:      "Volume não encontrado",
		ErrVolumeListFailed:    "Falha ao listar volumes",
		ErrVolumeInspectFailed: "Falha ao inspecionar o volume",
		ErrVolumeCreateFailed:  "Falha ao criar volume",
		ErrVolumeRemoveFailed:  "Falha ao remover o volume",
		ErrVolumePruneFailed:   "Falha ao remover volumes",
		ErrVolumeNameRequired:  "O nome do volume é obrigatório",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("volumes", volumesMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
