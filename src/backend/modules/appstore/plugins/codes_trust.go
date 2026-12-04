// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package plugins

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Operator copy for a refused official catalog, one code per catalogtrust sentinel. The Store
// banner, the reconciler log and `mcharbor plugin catalog trust` all show the same message.
const (
	ErrPluginCatalogExpired          i18n.MsgCode = "err.plugin.catalog_expired"
	ErrPluginCatalogReplayed         i18n.MsgCode = "err.plugin.catalog_replayed"
	ErrPluginCatalogUntrustedKey     i18n.MsgCode = "err.plugin.catalog_untrusted_key"
	ErrPluginCatalogTrustUnreadable  i18n.MsgCode = "err.plugin.catalog_trust_unreadable"
	ErrPluginCatalogMetadataMissing  i18n.MsgCode = "err.plugin.catalog_metadata_missing"
	ErrPluginCatalogIndexMismatch    i18n.MsgCode = "err.plugin.catalog_index_mismatch"
	ErrPluginCatalogTrustStatusFails i18n.MsgCode = "err.plugin.catalog_trust_status_failed"
)

var catalogTrustMessages = i18n.Messages{
	i18n.EN: {
		ErrPluginCatalogExpired:          "The plugin catalog's signature has expired and the publisher has not refreshed it yet. Installed plugins keep running; installs and updates from this catalog are paused until a fresh copy is published. If this host's clock is wrong, correct it first.",
		ErrPluginCatalogReplayed:         "This host was offered an older copy of the plugin catalog than one it already accepted, and refused it so plugins cannot be rolled back. It keeps using the newest copy it accepted. Nothing needs fixing here, and plugins do not need reinstalling.",
		ErrPluginCatalogUntrustedKey:     "The plugin catalog is signed with a key this host does not trust, so installs and updates from it are refused. If the publisher announced a key change, update McHarbor; otherwise report this to the publisher.",
		ErrPluginCatalogTrustUnreadable:  "This host could not read its plugin trust list, so it refuses the plugin catalog rather than guess. Installed plugins keep running. Updating McHarbor restores the trust list.",
		ErrPluginCatalogMetadataMissing:  "The plugin catalog arrived without its signature file, although this host has accepted a signed copy before. It keeps using the newest signed copy.",
		ErrPluginCatalogIndexMismatch:    "The plugin catalog does not match its signature, usually because it is being published right now. This host keeps using the newest signed copy and tries again at the next refresh.",
		ErrPluginCatalogTrustStatusFails: "Could not read the plugin catalog trust status",
	},
	i18n.NL: {
		ErrPluginCatalogExpired:          "De handtekening van de plug-incatalogus is verlopen en de uitgever heeft die nog niet vernieuwd. Geïnstalleerde plug-ins blijven draaien; installaties en updates uit deze catalogus zijn gepauzeerd tot er een nieuwe kopie is gepubliceerd. Corrigeer eerst de klok van deze host als die verkeerd staat.",
		ErrPluginCatalogReplayed:         "Deze host kreeg een oudere kopie van de plug-incatalogus aangeboden dan een die hij al had geaccepteerd, en weigerde die zodat plug-ins niet kunnen worden teruggedraaid. Hij blijft de nieuwste geaccepteerde kopie gebruiken. Hier hoeft niets te worden hersteld en plug-ins hoeven niet opnieuw te worden geïnstalleerd.",
		ErrPluginCatalogUntrustedKey:     "De plug-incatalogus is ondertekend met een sleutel die deze host niet vertrouwt, dus installaties en updates eruit worden geweigerd. Werk McHarbor bij als de uitgever een sleutelwissel heeft aangekondigd; meld dit anders aan de uitgever.",
		ErrPluginCatalogTrustUnreadable:  "Deze host kon zijn vertrouwenslijst voor plug-ins niet lezen en weigert daarom de plug-incatalogus in plaats van te gokken. Geïnstalleerde plug-ins blijven draaien. Door McHarbor bij te werken wordt de vertrouwenslijst hersteld.",
		ErrPluginCatalogMetadataMissing:  "De plug-incatalogus kwam binnen zonder zijn handtekeningbestand, hoewel deze host eerder een ondertekende kopie heeft geaccepteerd. Hij blijft de nieuwste ondertekende kopie gebruiken.",
		ErrPluginCatalogIndexMismatch:    "De plug-incatalogus komt niet overeen met zijn handtekening, meestal omdat hij op dit moment wordt gepubliceerd. Deze host blijft de nieuwste ondertekende kopie gebruiken en probeert het bij de volgende verversing opnieuw.",
		ErrPluginCatalogTrustStatusFails: "Kan de vertrouwensstatus van de plug-incatalogus niet lezen",
	},
	i18n.DE: {
		ErrPluginCatalogExpired:          "Die Signatur des Plugin-Katalogs ist abgelaufen, und der Herausgeber hat sie noch nicht erneuert. Installierte Plugins laufen weiter; Installationen und Updates aus diesem Katalog sind pausiert, bis eine neue Kopie veröffentlicht ist. Wenn die Uhr dieses Hosts falsch geht, korrigieren Sie sie zuerst.",
		ErrPluginCatalogReplayed:         "Diesem Host wurde eine ältere Kopie des Plugin-Katalogs angeboten als eine, die er bereits akzeptiert hat. Er hat sie abgelehnt, damit Plugins nicht zurückgesetzt werden können, und verwendet weiter die neueste akzeptierte Kopie. Hier muss nichts behoben werden, und Plugins müssen nicht neu installiert werden.",
		ErrPluginCatalogUntrustedKey:     "Der Plugin-Katalog ist mit einem Schlüssel signiert, dem dieser Host nicht vertraut, daher werden Installationen und Updates daraus abgelehnt. Wenn der Herausgeber einen Schlüsselwechsel angekündigt hat, aktualisieren Sie McHarbor; andernfalls melden Sie dies dem Herausgeber.",
		ErrPluginCatalogTrustUnreadable:  "Dieser Host konnte seine Vertrauensliste für Plugins nicht lesen und lehnt den Plugin-Katalog deshalb ab, statt zu raten. Installierte Plugins laufen weiter. Eine Aktualisierung von McHarbor stellt die Vertrauensliste wieder her.",
		ErrPluginCatalogMetadataMissing:  "Der Plugin-Katalog kam ohne seine Signaturdatei an, obwohl dieser Host schon einmal eine signierte Kopie akzeptiert hat. Er verwendet weiter die neueste signierte Kopie.",
		ErrPluginCatalogIndexMismatch:    "Der Plugin-Katalog passt nicht zu seiner Signatur, meist weil er gerade veröffentlicht wird. Dieser Host verwendet weiter die neueste signierte Kopie und versucht es bei der nächsten Aktualisierung erneut.",
		ErrPluginCatalogTrustStatusFails: "Der Vertrauensstatus des Plugin-Katalogs konnte nicht gelesen werden",
	},
	i18n.ES: {
		ErrPluginCatalogExpired:          "La firma del catálogo de complementos ha caducado y el editor aún no la ha renovado. Los complementos instalados siguen funcionando; las instalaciones y actualizaciones desde este catálogo quedan en pausa hasta que se publique una copia nueva. Si el reloj de este host es incorrecto, corríjalo primero.",
		ErrPluginCatalogReplayed:         "Se ofreció a este host una copia del catálogo de complementos más antigua que una que ya había aceptado, y la rechazó para que los complementos no puedan revertirse. Sigue usando la copia más reciente que aceptó. No hay nada que corregir aquí y no es necesario reinstalar los complementos.",
		ErrPluginCatalogUntrustedKey:     "El catálogo de complementos está firmado con una clave en la que este host no confía, por lo que se rechazan las instalaciones y actualizaciones desde él. Si el editor anunció un cambio de clave, actualice McHarbor; de lo contrario, informe de ello al editor.",
		ErrPluginCatalogTrustUnreadable:  "Este host no pudo leer su lista de confianza de complementos, así que rechaza el catálogo de complementos en lugar de adivinar. Los complementos instalados siguen funcionando. Actualizar McHarbor restaura la lista de confianza.",
		ErrPluginCatalogMetadataMissing:  "El catálogo de complementos llegó sin su archivo de firma, aunque este host ya aceptó antes una copia firmada. Sigue usando la copia firmada más reciente.",
		ErrPluginCatalogIndexMismatch:    "El catálogo de complementos no coincide con su firma, normalmente porque se está publicando en este momento. Este host sigue usando la copia firmada más reciente y vuelve a intentarlo en la próxima actualización.",
		ErrPluginCatalogTrustStatusFails: "No se pudo leer el estado de confianza del catálogo de complementos",
	},
	i18n.FR: {
		ErrPluginCatalogExpired:          "La signature du catalogue de plugins a expiré et l’éditeur ne l’a pas encore renouvelée. Les plugins installés continuent de fonctionner ; les installations et mises à jour depuis ce catalogue sont suspendues jusqu’à la publication d’une nouvelle copie. Si l’horloge de cet hôte est fausse, corrigez-la d’abord.",
		ErrPluginCatalogReplayed:         "Cet hôte s’est vu proposer une copie du catalogue de plugins plus ancienne qu’une copie déjà acceptée, et l’a refusée pour que les plugins ne puissent pas être ramenés à une version antérieure. Il continue d’utiliser la copie la plus récente qu’il a acceptée. Rien n’est à corriger ici et les plugins n’ont pas besoin d’être réinstallés.",
		ErrPluginCatalogUntrustedKey:     "Le catalogue de plugins est signé avec une clé à laquelle cet hôte ne fait pas confiance ; les installations et mises à jour depuis ce catalogue sont donc refusées. Si l’éditeur a annoncé un changement de clé, mettez McHarbor à jour ; sinon, signalez-le à l’éditeur.",
		ErrPluginCatalogTrustUnreadable:  "Cet hôte n’a pas pu lire sa liste de confiance des plugins ; il refuse donc le catalogue de plugins plutôt que de deviner. Les plugins installés continuent de fonctionner. Mettre McHarbor à jour rétablit la liste de confiance.",
		ErrPluginCatalogMetadataMissing:  "Le catalogue de plugins est arrivé sans son fichier de signature, alors que cet hôte a déjà accepté une copie signée. Il continue d’utiliser la copie signée la plus récente.",
		ErrPluginCatalogIndexMismatch:    "Le catalogue de plugins ne correspond pas à sa signature, généralement parce qu’il est en cours de publication. Cet hôte continue d’utiliser la copie signée la plus récente et réessaie à la prochaine actualisation.",
		ErrPluginCatalogTrustStatusFails: "Impossible de lire l’état de confiance du catalogue de plugins",
	},
	i18n.PT: {
		ErrPluginCatalogExpired:          "A assinatura do catálogo de plugins expirou e o editor ainda não a renovou. Os plugins instalados continuam a funcionar; as instalações e atualizações a partir deste catálogo ficam em pausa até ser publicada uma cópia nova. Se o relógio deste host estiver errado, corrija-o primeiro.",
		ErrPluginCatalogReplayed:         "Foi oferecida a este host uma cópia do catálogo de plugins mais antiga do que uma que já tinha aceitado, e ele recusou-a para que os plugins não possam ser revertidos. Continua a usar a cópia mais recente que aceitou. Não há nada a corrigir aqui e os plugins não precisam de ser reinstalados.",
		ErrPluginCatalogUntrustedKey:     "O catálogo de plugins está assinado com uma chave em que este host não confia, por isso as instalações e atualizações a partir dele são recusadas. Se o editor anunciou uma mudança de chave, atualize o McHarbor; caso contrário, comunique isto ao editor.",
		ErrPluginCatalogTrustUnreadable:  "Este host não conseguiu ler a sua lista de confiança de plugins, por isso recusa o catálogo de plugins em vez de adivinhar. Os plugins instalados continuam a funcionar. Atualizar o McHarbor restaura a lista de confiança.",
		ErrPluginCatalogMetadataMissing:  "O catálogo de plugins chegou sem o seu ficheiro de assinatura, embora este host já tenha aceitado uma cópia assinada. Continua a usar a cópia assinada mais recente.",
		ErrPluginCatalogIndexMismatch:    "O catálogo de plugins não corresponde à sua assinatura, normalmente porque está a ser publicado neste momento. Este host continua a usar a cópia assinada mais recente e tenta novamente na próxima atualização.",
		ErrPluginCatalogTrustStatusFails: "Não foi possível ler o estado de confiança do catálogo de plugins",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("appstore/plugins/catalogtrust", catalogTrustMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
