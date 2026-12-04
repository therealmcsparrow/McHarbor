// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package i18n

// Plugin refusal codes that used to share a broader code and carry the reason only in the cause text.
const (
	// ErrPluginRequiresNewerHost replaces ErrPluginBuiltForMismatch: the plugin's minimum McHarbor is newer than this host.
	ErrPluginRequiresNewerHost MsgCode = "err.plugin.requires_newer_host"
	// ErrPluginPrereleaseNotEnabled refuses a sideloaded, updated or reconciled prerelease plugin while its override is off.
	ErrPluginPrereleaseNotEnabled MsgCode = "err.plugin.prerelease_not_enabled"
	// ErrPluginReconcileFailed reports a declarative plugin pin that could not be applied.
	ErrPluginReconcileFailed MsgCode = "err.plugin.reconcile_failed"
	// ErrForbiddenCrossSite refuses an unsafe browser request that carries a foreign Origin or a cross-site fetch mark.
	ErrForbiddenCrossSite MsgCode = "err.forbidden_cross_site"
)

// pluginCoreMessages holds the six translations of the codes above.
var pluginCoreMessages = map[Lang]map[MsgCode]string{
	EN: {
		ErrPluginRequiresNewerHost:    "This plugin needs a newer McHarbor release than the one running here. Update McHarbor first, then install it",
		ErrPluginPrereleaseNotEnabled: "This plugin version is a prerelease and prereleases are off for it. Turn on its prerelease override first",
		ErrPluginReconcileFailed:      "The plugin could not be brought to the requested version",
		ErrForbiddenCrossSite:         "This request was refused because it came from another site. Open McHarbor on its own address, or add the address to the allowed origins",
	},
	NL: {
		ErrPluginRequiresNewerHost:    "Deze plug-in vereist een nieuwere McHarbor-release dan die hier draait. Werk McHarbor eerst bij en installeer de plug-in daarna",
		ErrPluginPrereleaseNotEnabled: "Deze pluginversie is een prerelease en prereleases staan voor deze plug-in uit. Zet eerst de prerelease-instelling van de plug-in aan",
		ErrPluginReconcileFailed:      "De plug-in kon niet naar de gevraagde versie worden gebracht",
		ErrForbiddenCrossSite:         "Dit verzoek is geweigerd omdat het van een andere site kwam. Open McHarbor op het eigen adres, of voeg dat adres toe aan de toegestane origins",
	},
	DE: {
		ErrPluginRequiresNewerHost:    "Dieses Plugin benötigt eine neuere McHarbor-Version als die hier laufende. Aktualisieren Sie zuerst McHarbor und installieren Sie es dann",
		ErrPluginPrereleaseNotEnabled: "Diese Plugin-Version ist eine Vorabversion, und Vorabversionen sind dafür ausgeschaltet. Schalten Sie zuerst die Vorabversions-Einstellung des Plugins ein",
		ErrPluginReconcileFailed:      "Das Plugin konnte nicht auf die angeforderte Version gebracht werden",
		ErrForbiddenCrossSite:         "Diese Anfrage wurde abgelehnt, weil sie von einer anderen Website kam. Öffnen Sie McHarbor über die eigene Adresse oder tragen Sie die Adresse bei den erlaubten Origins ein",
	},
	ES: {
		ErrPluginRequiresNewerHost:    "Este complemento necesita una versión de McHarbor más reciente que la que se ejecuta aquí. Actualice primero McHarbor y luego instálelo",
		ErrPluginPrereleaseNotEnabled: "Esta versión del complemento es preliminar y las versiones preliminares están desactivadas para él. Active primero su opción de versiones preliminares",
		ErrPluginReconcileFailed:      "No se pudo llevar el complemento a la versión solicitada",
		ErrForbiddenCrossSite:         "Se rechazó la solicitud porque procedía de otro sitio. Abra McHarbor desde su propia dirección o añada esa dirección a los orígenes permitidos",
	},
	FR: {
		ErrPluginRequiresNewerHost:    "Ce plugin nécessite une version de McHarbor plus récente que celle qui s'exécute ici. Mettez d'abord McHarbor à jour, puis installez-le",
		ErrPluginPrereleaseNotEnabled: "Cette version du plugin est une préversion et les préversions sont désactivées pour lui. Activez d'abord son option de préversions",
		ErrPluginReconcileFailed:      "Le plugin n'a pas pu être amené à la version demandée",
		ErrForbiddenCrossSite:         "La requête a été refusée car elle provenait d'un autre site. Ouvrez McHarbor sur sa propre adresse ou ajoutez cette adresse aux origines autorisées",
	},
	PT: {
		ErrPluginRequiresNewerHost:    "Este plug-in precisa de uma versão do McHarbor mais recente do que a que está em execução aqui. Atualize primeiro o McHarbor e depois instale-o",
		ErrPluginPrereleaseNotEnabled: "Esta versão do plug-in é uma pré-versão e as pré-versões estão desativadas para ele. Ative primeiro a opção de pré-versões do plug-in",
		ErrPluginReconcileFailed:      "Não foi possível levar o plug-in à versão solicitada",
		ErrForbiddenCrossSite:         "O pedido foi recusado porque veio de outro site. Abra o McHarbor no seu próprio endereço ou adicione esse endereço às origens permitidas",
	},
}

// init folds pluginCoreMessages into the per-language maps T() reads, as codes_updatechannels.go does.
func init() {
	for lang, msgs := range pluginCoreMessages {
		target, ok := translations[lang]
		if !ok {
			continue
		}
		for code, text := range msgs {
			target[code] = text
		}
	}
}
