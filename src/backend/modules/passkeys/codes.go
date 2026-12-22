// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package passkeys

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes of the passkey routes.
const (
	ErrPasskeyOff         i18n.MsgCode = "err.passkey.off"
	ErrPasskeySessionOnly i18n.MsgCode = "err.passkey.session_only"
	ErrPasskeyExpired     i18n.MsgCode = "err.passkey.expired"
	ErrPasskeyCloned      i18n.MsgCode = "err.passkey.cloned"
	ErrPasskeyRejected    i18n.MsgCode = "err.passkey.rejected"
	ErrPasskeyTooMany     i18n.MsgCode = "err.passkey.too_many"
	ErrPasskeyNone        i18n.MsgCode = "err.passkey.none"
	ErrPasskeyNotFound    i18n.MsgCode = "err.passkey.not_found"
	ErrPasskeyName        i18n.MsgCode = "err.passkey.name"
	ErrPasskeyPresent     i18n.MsgCode = "err.passkey.present"
	ErrPasskeyOrigin      i18n.MsgCode = "err.passkey.origin"
	MsgPasskeyRenamed     i18n.MsgCode = "msg.passkey.renamed"
	MsgPasskeyRemoved     i18n.MsgCode = "msg.passkey.removed"
)

// passkeyMessages holds the six translations of every code above.
var passkeyMessages = i18n.Messages{
	i18n.EN: { //nolint:gosec // G101: i18n message text, not a credential
		ErrPasskeyOff:         "Passkeys are off: no web address is set for them",
		ErrPasskeySessionOnly: "Passkeys can only be managed from a signed-in browser",
		ErrPasskeyExpired:     "The passkey request expired; try again",
		ErrPasskeyCloned:      "This passkey was refused because it may have been copied; remove it and add a new one",
		ErrPasskeyRejected:    "The passkey could not be verified",
		ErrPasskeyTooMany:     "This account already has 20 passkeys; remove one first",
		ErrPasskeyNone:        "This account has no passkey for this web address",
		ErrPasskeyNotFound:    "Passkey not found",
		ErrPasskeyName:        "Give the passkey a name of at most 64 characters",
		ErrPasskeyPresent:     "This passkey is already registered",
		ErrPasskeyOrigin:      "Enter an https address with a host name, such as https://harbor.example.com; an IP address does not work",
		MsgPasskeyRenamed:     "Passkey renamed",
		MsgPasskeyRemoved:     "Passkey removed",
	},
	i18n.NL: { //nolint:gosec // G101: i18n message text, not a credential
		ErrPasskeyOff:         "Passkeys staan uit: er is geen webadres voor ingesteld",
		ErrPasskeySessionOnly: "Passkeys zijn alleen te beheren vanuit een aangemelde browser",
		ErrPasskeyExpired:     "Het passkeyverzoek is verlopen; probeer het opnieuw",
		ErrPasskeyCloned:      "Deze passkey is geweigerd omdat hij mogelijk is gekopieerd; verwijder hem en voeg een nieuwe toe",
		ErrPasskeyRejected:    "De passkey kon niet worden gecontroleerd",
		ErrPasskeyTooMany:     "Dit account heeft al 20 passkeys; verwijder er eerst een",
		ErrPasskeyNone:        "Dit account heeft geen passkey voor dit webadres",
		ErrPasskeyNotFound:    "Passkey niet gevonden",
		ErrPasskeyName:        "Geef de passkey een naam van maximaal 64 tekens",
		ErrPasskeyPresent:     "Deze passkey is al geregistreerd",
		ErrPasskeyOrigin:      "Voer een https-adres met een hostnaam in, zoals https://harbor.example.com; een IP-adres werkt niet",
		MsgPasskeyRenamed:     "Passkey hernoemd",
		MsgPasskeyRemoved:     "Passkey verwijderd",
	},
	i18n.DE: { //nolint:gosec // G101: i18n message text, not a credential
		ErrPasskeyOff:         "Passkeys sind aus: Es ist keine Webadresse dafür eingestellt",
		ErrPasskeySessionOnly: "Passkeys lassen sich nur in einem angemeldeten Browser verwalten",
		ErrPasskeyExpired:     "Die Passkey-Anfrage ist abgelaufen; versuchen Sie es erneut",
		ErrPasskeyCloned:      "Dieser Passkey wurde abgelehnt, weil er möglicherweise kopiert wurde; entfernen Sie ihn und fügen Sie einen neuen hinzu",
		ErrPasskeyRejected:    "Der Passkey konnte nicht geprüft werden",
		ErrPasskeyTooMany:     "Dieses Konto hat bereits 20 Passkeys; entfernen Sie zuerst einen",
		ErrPasskeyNone:        "Dieses Konto hat keinen Passkey für diese Webadresse",
		ErrPasskeyNotFound:    "Passkey nicht gefunden",
		ErrPasskeyName:        "Geben Sie dem Passkey einen Namen mit höchstens 64 Zeichen",
		ErrPasskeyPresent:     "Dieser Passkey ist bereits registriert",
		ErrPasskeyOrigin:      "Geben Sie eine https-Adresse mit einem Hostnamen ein, etwa https://harbor.example.com; eine IP-Adresse funktioniert nicht",
		MsgPasskeyRenamed:     "Passkey umbenannt",
		MsgPasskeyRemoved:     "Passkey entfernt",
	},
	i18n.ES: { //nolint:gosec // G101: i18n message text, not a credential
		ErrPasskeyOff:         "Las passkeys están desactivadas: no hay una dirección web configurada",
		ErrPasskeySessionOnly: "Las passkeys solo se gestionan desde un navegador con sesión iniciada",
		ErrPasskeyExpired:     "La solicitud de passkey caducó; inténtelo de nuevo",
		ErrPasskeyCloned:      "Esta passkey se rechazó porque puede haber sido copiada; elimínela y añada una nueva",
		ErrPasskeyRejected:    "No se pudo verificar la passkey",
		ErrPasskeyTooMany:     "Esta cuenta ya tiene 20 passkeys; elimine una primero",
		ErrPasskeyNone:        "Esta cuenta no tiene ninguna passkey para esta dirección web",
		ErrPasskeyNotFound:    "Passkey no encontrada",
		ErrPasskeyName:        "Dé a la passkey un nombre de 64 caracteres como máximo",
		ErrPasskeyPresent:     "Esta passkey ya está registrada",
		ErrPasskeyOrigin:      "Introduzca una dirección https con nombre de host, como https://harbor.example.com; una dirección IP no funciona",
		MsgPasskeyRenamed:     "Passkey renombrada",
		MsgPasskeyRemoved:     "Passkey eliminada",
	},
	i18n.FR: { //nolint:gosec // G101: i18n message text, not a credential
		ErrPasskeyOff:         "Les passkeys sont désactivées : aucune adresse web n'est définie",
		ErrPasskeySessionOnly: "Les passkeys se gèrent uniquement depuis un navigateur connecté",
		ErrPasskeyExpired:     "La demande de passkey a expiré ; réessayez",
		ErrPasskeyCloned:      "Cette passkey a été refusée car elle a peut-être été copiée ; supprimez-la et ajoutez-en une nouvelle",
		ErrPasskeyRejected:    "La passkey n'a pas pu être vérifiée",
		ErrPasskeyTooMany:     "Ce compte a déjà 20 passkeys ; supprimez-en une d'abord",
		ErrPasskeyNone:        "Ce compte n'a pas de passkey pour cette adresse web",
		ErrPasskeyNotFound:    "Passkey introuvable",
		ErrPasskeyName:        "Donnez à la passkey un nom de 64 caractères au plus",
		ErrPasskeyPresent:     "Cette passkey est déjà enregistrée",
		ErrPasskeyOrigin:      "Saisissez une adresse https avec un nom d'hôte, comme https://harbor.example.com ; une adresse IP ne fonctionne pas",
		MsgPasskeyRenamed:     "Passkey renommée",
		MsgPasskeyRemoved:     "Passkey supprimée",
	},
	i18n.PT: { //nolint:gosec // G101: i18n message text, not a credential
		ErrPasskeyOff:         "As passkeys estão desligadas: não há um endereço web definido",
		ErrPasskeySessionOnly: "As passkeys só podem ser geridas num navegador com sessão iniciada",
		ErrPasskeyExpired:     "O pedido de passkey expirou; tente novamente",
		ErrPasskeyCloned:      "Esta passkey foi recusada porque pode ter sido copiada; remova-a e adicione uma nova",
		ErrPasskeyRejected:    "Não foi possível verificar a passkey",
		ErrPasskeyTooMany:     "Esta conta já tem 20 passkeys; remova uma primeiro",
		ErrPasskeyNone:        "Esta conta não tem nenhuma passkey para este endereço web",
		ErrPasskeyNotFound:    "Passkey não encontrada",
		ErrPasskeyName:        "Dê à passkey um nome com 64 caracteres no máximo",
		ErrPasskeyPresent:     "Esta passkey já está registada",
		ErrPasskeyOrigin:      "Introduza um endereço https com nome de anfitrião, como https://harbor.example.com; um endereço IP não funciona",
		MsgPasskeyRenamed:     "Passkey renomeada",
		MsgPasskeyRemoved:     "Passkey removida",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("passkeys", passkeyMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
