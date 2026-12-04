// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package widgets

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrWidgetListFailed      i18n.MsgCode = "err.widget.list_failed"
	ErrWidgetNotFound        i18n.MsgCode = "err.widget.not_found"
	ErrWidgetInstallFailed   i18n.MsgCode = "err.widget.install_failed"
	ErrWidgetUninstallFailed i18n.MsgCode = "err.widget.uninstall_failed"
	ErrWidgetUpdateFailed    i18n.MsgCode = "err.widget.update_failed"
	ErrWidgetKeyRequired     i18n.MsgCode = "err.widget.key_required"
	ErrWidgetKeyExists       i18n.MsgCode = "err.widget.key_exists"
	ErrWidgetBuiltinDelete   i18n.MsgCode = "err.widget.builtin_cannot_delete"
	MsgWidgetUninstalled     i18n.MsgCode = "msg.widget.uninstalled"
)

// widgetsBaseMessages holds the six translations of every code above.
var widgetsBaseMessages = i18n.Messages{
	i18n.EN: {
		ErrWidgetListFailed:      "Failed to list widgets",
		ErrWidgetNotFound:        "Widget not found",
		ErrWidgetInstallFailed:   "Failed to install widget",
		ErrWidgetUninstallFailed: "Failed to uninstall widget",
		ErrWidgetUpdateFailed:    "Failed to update widget",
		ErrWidgetKeyRequired:     "Widget key is required",
		ErrWidgetKeyExists:       "Widget with this key already exists",
		ErrWidgetBuiltinDelete:   "Built-in widgets cannot be deleted",
		MsgWidgetUninstalled:     "Widget uninstalled",
	},
	i18n.NL: {
		ErrWidgetListFailed:      "Kan widgets niet ophalen",
		ErrWidgetNotFound:        "Widget niet gevonden",
		ErrWidgetInstallFailed:   "Kan widget niet installeren",
		ErrWidgetUninstallFailed: "Kan widget niet verwijderen",
		ErrWidgetUpdateFailed:    "Kan widget niet bijwerken",
		ErrWidgetKeyRequired:     "Widgetsleutel is vereist",
		ErrWidgetKeyExists:       "Widget met deze sleutel bestaat al",
		ErrWidgetBuiltinDelete:   "Ingebouwde widgets kunnen niet worden verwijderd",
		MsgWidgetUninstalled:     "Widget verwijderd",
	},
	i18n.DE: {
		ErrWidgetListFailed:      "Widgets konnten nicht aufgelistet werden",
		ErrWidgetNotFound:        "Widget nicht gefunden",
		ErrWidgetInstallFailed:   "Widget konnte nicht installiert werden",
		ErrWidgetUninstallFailed: "Widget konnte nicht deinstalliert werden",
		ErrWidgetUpdateFailed:    "Widget konnte nicht aktualisiert werden",
		ErrWidgetKeyRequired:     "Widget-Schlüssel ist erforderlich",
		ErrWidgetKeyExists:       "Widget mit diesem Schlüssel existiert bereits",
		ErrWidgetBuiltinDelete:   "Eingebaute Widgets können nicht gelöscht werden",
		MsgWidgetUninstalled:     "Widget deinstalliert",
	},
	i18n.ES: {
		ErrWidgetListFailed:      "No se pudieron enumerar los widgets",
		ErrWidgetNotFound:        "No se encontró el widget",
		ErrWidgetInstallFailed:   "No se pudo instalar el widget",
		ErrWidgetUninstallFailed: "No se pudo desinstalar el widget",
		ErrWidgetUpdateFailed:    "No se pudo actualizar el widget",
		ErrWidgetKeyRequired:     "Se requiere clave de widget",
		ErrWidgetKeyExists:       "El widget con esta clave ya existe",
		ErrWidgetBuiltinDelete:   "Los widgets integrados no se pueden eliminar",
		MsgWidgetUninstalled:     "Widget desinstalado",
	},
	i18n.FR: {
		ErrWidgetListFailed:      "Échec de la liste des widgets",
		ErrWidgetNotFound:        "Widget introuvable",
		ErrWidgetInstallFailed:   "Échec de l'installation du widget",
		ErrWidgetUninstallFailed: "Échec de la désinstallation du widget",
		ErrWidgetUpdateFailed:    "Échec de la mise à jour du widget",
		ErrWidgetKeyRequired:     "La clé du widget est requise",
		ErrWidgetKeyExists:       "Le widget avec cette clé existe déjà",
		ErrWidgetBuiltinDelete:   "Les widgets intégrés ne peuvent pas être supprimés",
		MsgWidgetUninstalled:     "Widget désinstallé",
	},
	i18n.PT: {
		ErrWidgetListFailed:      "Falha ao listar widgets",
		ErrWidgetNotFound:        "Widget não encontrado",
		ErrWidgetInstallFailed:   "Falha ao instalar o widget",
		ErrWidgetUninstallFailed: "Falha ao desinstalar o widget",
		ErrWidgetUpdateFailed:    "Falha ao atualizar o widget",
		ErrWidgetKeyRequired:     "A chave do widget é obrigatória",
		ErrWidgetKeyExists:       "O widget com esta chave já existe",
		ErrWidgetBuiltinDelete:   "Widgets integrados não podem ser excluídos",
		MsgWidgetUninstalled:     "Widget desinstalado",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("widgets", widgetsBaseMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
