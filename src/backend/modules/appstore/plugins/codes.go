// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package plugins

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrPluginListFailed           i18n.MsgCode = "err.plugin.list_failed"
	ErrCodePluginNotFound         i18n.MsgCode = "err.plugin.not_found"
	ErrPluginInstallFailed        i18n.MsgCode = "err.plugin.install_failed"
	ErrPluginRemoveFailed         i18n.MsgCode = "err.plugin.remove_failed"
	ErrPluginSlugRequired         i18n.MsgCode = "err.plugin.slug_required"
	ErrPluginURLOrTarballRequired i18n.MsgCode = "err.plugin.url_or_tarball_required"
	ErrPluginUpdateNoCatalogEntry i18n.MsgCode = "err.plugin.update_no_catalog_entry"
	ErrPluginUpdateFailed         i18n.MsgCode = "err.plugin.update_failed"
	ErrPluginSignatureInvalid     i18n.MsgCode = "err.plugin.signature_invalid"
	ErrPluginAlreadyInstalled     i18n.MsgCode = "err.plugin.already_installed"
	ErrPluginUnsignedUnconfirmed  i18n.MsgCode = "err.plugin.unsigned_confirmation_required"
	ErrPluginManifestInvalid      i18n.MsgCode = "err.plugin.manifest_invalid"
	ErrPluginPermissionInUse      i18n.MsgCode = "err.plugin.permission_in_use"
	ErrPluginSBOMUnreadable       i18n.MsgCode = "err.plugin.sbom_unreadable"
	ErrPluginWrongProcessor       i18n.MsgCode = "err.plugin.wrong_processor"
)

// pluginsMessages holds the six translations of every code above.
var pluginsMessages = i18n.Messages{
	i18n.EN: {
		ErrPluginListFailed:           "Failed to list plugins",
		ErrCodePluginNotFound:         "Plugin not found",
		ErrPluginInstallFailed:        "Failed to install plugin",
		ErrPluginRemoveFailed:         "Failed to remove plugin",
		ErrPluginSlugRequired:         "A plugin identifier is required",
		ErrPluginURLOrTarballRequired: "A plugin URL or package is required",
		ErrPluginUpdateNoCatalogEntry: "No catalog entry exists for this plugin",
		ErrPluginUpdateFailed:         "The plugin update failed",
		ErrPluginSignatureInvalid:     "Invalid plugin signature",
		ErrPluginAlreadyInstalled:     "The plugin is already installed",
		ErrPluginUnsignedUnconfirmed:  "The plugin is not signed by a trusted key; confirm the unsigned install to continue",
		ErrPluginManifestInvalid:      "Invalid plugin manifest",
		ErrPluginPermissionInUse:      "The plugin permission is still in use",
		ErrPluginSBOMUnreadable:       "This host could not download the SBOM for this release",
		ErrPluginWrongProcessor:       "This plugin has no version for the processor of this server",
	},
	i18n.NL: {
		ErrPluginListFailed:           "Kan plug-ins niet ophalen",
		ErrCodePluginNotFound:         "Plug-in niet gevonden",
		ErrPluginInstallFailed:        "Kan plug-in niet installeren",
		ErrPluginRemoveFailed:         "Kan plug-in niet verwijderen",
		ErrPluginSlugRequired:         "Een plug-inidentificatie is verplicht",
		ErrPluginURLOrTarballRequired: "Een plug-in-URL of -pakket is verplicht",
		ErrPluginUpdateNoCatalogEntry: "Er bestaat geen catalogusvermelding voor deze plug-in",
		ErrPluginUpdateFailed:         "Bijwerken van de plug-in mislukt",
		ErrPluginSignatureInvalid:     "Ongeldige plug-inhandtekening",
		ErrPluginAlreadyInstalled:     "De plug-in is al geïnstalleerd",
		ErrPluginUnsignedUnconfirmed:  "The plugin is not signed by a trusted key; confirm the unsigned install to continue",
		ErrPluginManifestInvalid:      "Ongeldig plug-inmanifest",
		ErrPluginPermissionInUse:      "De plug-inpermissie is nog in gebruik",
		ErrPluginSBOMUnreadable:       "Deze host kon de SBOM van deze release niet downloaden",
		ErrPluginWrongProcessor:       "Deze plug-in heeft geen versie voor de processor van deze server",
	},
	i18n.DE: {
		ErrPluginListFailed:           "Plugins konnten nicht aufgelistet werden",
		ErrCodePluginNotFound:         "Plugin nicht gefunden",
		ErrPluginInstallFailed:        "Plugin konnte nicht installiert werden",
		ErrPluginRemoveFailed:         "Plugin konnte nicht entfernt werden",
		ErrPluginSlugRequired:         "Eine Plugin-Kennung ist erforderlich",
		ErrPluginURLOrTarballRequired: "Eine Plugin-URL oder ein Paket ist erforderlich",
		ErrPluginUpdateNoCatalogEntry: "Für dieses Plugin existiert kein Katalogeintrag",
		ErrPluginUpdateFailed:         "Plugin-Aktualisierung fehlgeschlagen",
		ErrPluginSignatureInvalid:     "Ungültige Plugin-Signatur",
		ErrPluginAlreadyInstalled:     "Das Plugin ist bereits installiert",
		ErrPluginUnsignedUnconfirmed:  "The plugin is not signed by a trusted key; confirm the unsigned install to continue",
		ErrPluginManifestInvalid:      "Ungültiges Plugin-Manifest",
		ErrPluginPermissionInUse:      "Die Plugin-Berechtigung wird noch verwendet",
		ErrPluginSBOMUnreadable:       "Dieser Host konnte die SBOM dieses Releases nicht herunterladen",
		ErrPluginWrongProcessor:       "Für den Prozessor dieses Servers gibt es keine Version dieses Plugins",
	},
	i18n.ES: {
		ErrPluginListFailed:           "No se pudieron enumerar los complementos",
		ErrCodePluginNotFound:         "Complemento no encontrado",
		ErrPluginInstallFailed:        "No se pudo instalar el complemento",
		ErrPluginRemoveFailed:         "No se pudo eliminar el complemento",
		ErrPluginSlugRequired:         "Se requiere un identificador de complemento",
		ErrPluginURLOrTarballRequired: "Se requiere una URL o un paquete de complemento",
		ErrPluginUpdateNoCatalogEntry: "No existe una entrada de catálogo para este complemento",
		ErrPluginUpdateFailed:         "La actualización del complemento falló",
		ErrPluginSignatureInvalid:     "Firma del complemento no válida",
		ErrPluginAlreadyInstalled:     "El complemento ya está instalado",
		ErrPluginUnsignedUnconfirmed:  "The plugin is not signed by a trusted key; confirm the unsigned install to continue",
		ErrPluginManifestInvalid:      "Manifiesto de complemento no válido",
		ErrPluginPermissionInUse:      "El permiso del complemento aún está en uso",
		ErrPluginSBOMUnreadable:       "Este host no pudo descargar la SBOM de esta versión",
		ErrPluginWrongProcessor:       "Este complemento no tiene una versión para el procesador de este servidor",
	},
	i18n.FR: {
		ErrPluginListFailed:           "Échec de la liste des plugins",
		ErrCodePluginNotFound:         "Plugin introuvable",
		ErrPluginInstallFailed:        "Échec de l'installation du plugin",
		ErrPluginRemoveFailed:         "Échec de la suppression du plugin",
		ErrPluginSlugRequired:         "Un identifiant de plugin est obligatoire",
		ErrPluginURLOrTarballRequired: "Une URL ou un paquet de plugin est obligatoire",
		ErrPluginUpdateNoCatalogEntry: "Aucune entrée de catalogue n’existe pour ce plugin",
		ErrPluginUpdateFailed:         "La mise à jour du plugin a échoué",
		ErrPluginSignatureInvalid:     "Signature de plugin invalide",
		ErrPluginAlreadyInstalled:     "Le plugin est déjà installé",
		ErrPluginUnsignedUnconfirmed:  "The plugin is not signed by a trusted key; confirm the unsigned install to continue",
		ErrPluginManifestInvalid:      "Manifeste de plugin invalide",
		ErrPluginPermissionInUse:      "L’autorisation du plugin est encore utilisée",
		ErrPluginSBOMUnreadable:       "Cet hôte n’a pas pu télécharger la SBOM de cette version",
		ErrPluginWrongProcessor:       "Ce plugin n’a pas de version pour le processeur de ce serveur",
	},
	i18n.PT: {
		ErrPluginListFailed:           "Falha ao listar plug-ins",
		ErrCodePluginNotFound:         "Plug-in não encontrado",
		ErrPluginInstallFailed:        "Falha ao instalar o plug-in",
		ErrPluginRemoveFailed:         "Falha ao remover o plug-in",
		ErrPluginSlugRequired:         "É obrigatório indicar um identificador de plugin",
		ErrPluginURLOrTarballRequired: "É obrigatório indicar um URL ou um pacote de plugin",
		ErrPluginUpdateNoCatalogEntry: "Não existe uma entrada de catálogo para este plugin",
		ErrPluginUpdateFailed:         "A atualização do plugin falhou",
		ErrPluginSignatureInvalid:     "Assinatura do plugin inválida",
		ErrPluginAlreadyInstalled:     "O plugin já está instalado",
		ErrPluginUnsignedUnconfirmed:  "The plugin is not signed by a trusted key; confirm the unsigned install to continue",
		ErrPluginManifestInvalid:      "Manifesto de plugin inválido",
		ErrPluginPermissionInUse:      "A permissão do plugin ainda está em utilização",
		ErrPluginSBOMUnreadable:       "Este anfitrião não conseguiu transferir a SBOM desta versão",
		ErrPluginWrongProcessor:       "Este plugin não tem uma versão para o processador deste servidor",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("appstore/plugins", pluginsMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
