// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package unseal

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes of the vault seal; they live here, not in core/i18n, so consumers in any module and
// the unseal module itself refuse with the same code.
const (
	ErrVaultSealed           i18n.MsgCode = "err.seal.vault_sealed"
	ErrSignInSealed          i18n.MsgCode = "err.seal.sign_in_sealed"
	ErrNotEnabled            i18n.MsgCode = "err.seal.not_enabled"
	ErrAlreadyEnabled        i18n.MsgCode = "err.seal.already_enabled"
	ErrAlreadyUnsealed       i18n.MsgCode = "err.seal.already_unsealed"
	ErrBadCredential         i18n.MsgCode = "err.seal.bad_credential" //nolint:gosec // G101: a message code, not a credential
	ErrLocked                i18n.MsgCode = "err.seal.locked"
	ErrBusy                  i18n.MsgCode = "err.seal.busy"
	ErrRingMismatch          i18n.MsgCode = "err.seal.ring_mismatch"
	ErrRingNotLoaded         i18n.MsgCode = "err.seal.ring_not_loaded"
	ErrChangedElsewhere      i18n.MsgCode = "err.seal.changed_elsewhere"
	ErrRunActive             i18n.MsgCode = "err.seal.run_active"
	ErrClusterUnsupported    i18n.MsgCode = "err.seal.cluster_unsupported"
	ErrPassphraseShort       i18n.MsgCode = "err.seal.passphrase_too_short" //nolint:gosec // G101: a message code, not a credential
	ErrPassphraseLong        i18n.MsgCode = "err.seal.passphrase_too_long"  //nolint:gosec // G101: a message code, not a credential
	ErrPassphraseBad         i18n.MsgCode = "err.seal.passphrase_invalid"   //nolint:gosec // G101: a message code, not a credential
	ErrRecoveryMalformed     i18n.MsgCode = "err.seal.recovery_malformed"
	ErrRecoveryChecksum      i18n.MsgCode = "err.seal.recovery_checksum"
	ErrResetDisallowed       i18n.MsgCode = "err.seal.reset_disallowed"
	ErrConfirmRequired       i18n.MsgCode = "err.seal.confirm_required"
	ErrKeyMaterialConfigured i18n.MsgCode = "err.seal.key_material_configured"
	ErrDemoMode              i18n.MsgCode = "err.seal.demo_mode"
	ErrInvalidSetting        i18n.MsgCode = "err.seal.invalid_setting"
	ErrFailed                i18n.MsgCode = "err.seal.failed"
	ErrStatusFailed          i18n.MsgCode = "err.seal.status_failed"
	ErrPreviousNeeded        i18n.MsgCode = "err.seal.previous_master_needed"
	ErrPreviousNotLoaded     i18n.MsgCode = "err.seal.previous_master_not_loaded"
	ErrShareMalformed        i18n.MsgCode = "err.seal.share_malformed"
	ErrShareTypo             i18n.MsgCode = "err.seal.share_checksum"
	ErrShareStale            i18n.MsgCode = "err.seal.share_stale"
	ErrShareDuplicate        i18n.MsgCode = "err.seal.share_duplicate"
	ErrShareCounts           i18n.MsgCode = "err.seal.share_limits"
	ErrWrongMode             i18n.MsgCode = "err.seal.wrong_mode"
	ErrSessionActive         i18n.MsgCode = "err.seal.share_session_active"
	ErrNoSession             i18n.MsgCode = "err.seal.share_session_missing"
	ErrAutoKeyLimit          i18n.MsgCode = "err.seal.auto_key_invalid"
	ErrAutoKeyNotFound       i18n.MsgCode = "err.seal.auto_key_not_found"
	ErrPairingCode           i18n.MsgCode = "err.seal.pairing_code"
	ErrNoSealedNode          i18n.MsgCode = "err.seal.no_sealed_node"
)

// sealMessages holds the six translations of every code above.
var sealMessages = i18n.Messages{
	i18n.EN: { //nolint:gosec // G101: message text keyed by seal codes, not a credential
		ErrVaultSealed:           "McHarbor is sealed, so stored secrets cannot be used. An administrator can unseal it.",
		ErrSignInSealed:          "McHarbor is sealed, so two-factor and single sign-on cannot be checked. Unseal McHarbor first, then sign in.",
		ErrShareMalformed:        "This is not a key share. It starts with MHS1-.",
		ErrShareTypo:             "The share has a typo. Check it and try again.",
		ErrShareStale:            "This share belongs to an older set and no longer works. Use the share you received last.",
		ErrShareDuplicate:        "This share was already entered. Another holder has to enter a different one.",
		ErrShareCounts:           "Choose 2 to 10 shares, and require at least 2 and at most all of them",
		ErrWrongMode:             "This is not possible in the current seal mode. Use Reshare to switch between a passphrase and shares.",
		ErrSessionActive:         "The share holders were already asked for their shares. Finish or cancel that request first.",
		ErrNoSession:             "There is no completed share request of yours. It may have expired or been used already.",
		ErrAutoKeyLimit:          "Give the auto-unseal key a name of at most 80 characters. An install can have 20 of them.",
		ErrAutoKeyNotFound:       "That auto-unseal key does not exist",
		ErrPairingCode:           "The pairing code does not match. Read it again on the sealed node's unseal page.",
		ErrNoSealedNode:          "That node is not running, not sealed, or not part of this install",
		ErrNotEnabled:            "The vault seal is not turned on",
		ErrAlreadyEnabled:        "The vault seal is already turned on",
		ErrAlreadyUnsealed:       "McHarbor is already unsealed",
		ErrBadCredential:         "The passphrase or recovery key is not correct",
		ErrLocked:                "Too many failed unseal attempts. Try again later.",
		ErrBusy:                  "Another unseal attempt is running on this node. Try again in a moment.",
		ErrRingMismatch:          "The encryption key ring does not open with the unsealed key, so McHarbor stays sealed",
		ErrRingNotLoaded:         "Switch to the encryption key ring before turning the seal on",
		ErrChangedElsewhere:      "The seal was changed on another node at the same time. Nothing was changed here; look at the new state and try again.",
		ErrRunActive:             "A re-encryption run is in progress. Wait for it to finish.",
		ErrClusterUnsupported:    "Every running node must report its seal state first. Upgrade all nodes to this version, wait a minute and try again.",
		ErrPassphraseShort:       "The passphrase must be at least 15 characters",
		ErrPassphraseLong:        "The passphrase must be at most 1024 bytes",
		ErrPassphraseBad:         "The passphrase contains characters that are not valid text",
		ErrRecoveryMalformed:     "This is not a recovery key. It starts with MHR1-.",
		ErrRecoveryChecksum:      "The recovery key has a typo. Check it and try again.",
		ErrResetDisallowed:       "Resetting the seal credentials without the passphrase is turned off for this install",
		ErrConfirmRequired:       "Type the confirmation word to continue",
		ErrKeyMaterialConfigured: "Remove ENCRYPTION_KEY, ENCRYPTION_KEY_FILE and /run/secrets/mcharbor_master_key from this node, restart it, unseal it, then turn the seal off",
		ErrPreviousNeeded:        "Values sealed with the master key from before the seal still need it. Re-encrypt them in Settings, Security, then try again.",
		ErrPreviousNotLoaded:     "The master key from before the seal is stored but not loaded on this node, so turning the seal off could lose data. Restart and unseal, then try again.",
		ErrDemoMode:              "The vault seal cannot be changed in demo mode",
		ErrInvalidSetting:        "That seal setting value is not valid",
		ErrFailed:                "The vault seal operation failed",
		ErrStatusFailed:          "Could not read the vault seal status",
	},
	i18n.NL: { //nolint:gosec // G101: message text keyed by seal codes, not a credential
		ErrVaultSealed:           "McHarbor is verzegeld, dus opgeslagen geheimen kunnen niet worden gebruikt. Een beheerder kan het ontzegelen.",
		ErrSignInSealed:          "McHarbor is verzegeld, dus tweefactorauthenticatie en single sign-on kunnen niet worden gecontroleerd. Ontzegel McHarbor eerst en log daarna in.",
		ErrShareMalformed:        "Dit is geen sleuteldeel. Het begint met MHS1-.",
		ErrShareTypo:             "Het sleuteldeel bevat een typfout. Controleer het en probeer het opnieuw.",
		ErrShareStale:            "Dit sleuteldeel hoort bij een oudere set en werkt niet meer. Gebruik het deel dat u het laatst hebt gekregen.",
		ErrShareDuplicate:        "Dit sleuteldeel is al ingevoerd. Een andere houder moet een ander deel invoeren.",
		ErrShareCounts:           "Kies 2 tot 10 sleuteldelen en vereis er minimaal 2 en maximaal allemaal",
		ErrWrongMode:             "Dit kan niet in de huidige verzegelingsmodus. Gebruik Opnieuw verdelen om te wisselen tussen een wachtzin en sleuteldelen.",
		ErrSessionActive:         "De houders is al om hun sleuteldelen gevraagd. Rond dat verzoek eerst af of annuleer het.",
		ErrNoSession:             "Er is geen voltooid verzoek om sleuteldelen van u. Het is mogelijk verlopen of al gebruikt.",
		ErrAutoKeyLimit:          "Geef de sleutel voor automatisch ontzegelen een naam van maximaal 80 tekens. Een installatie kan er 20 hebben.",
		ErrAutoKeyNotFound:       "Die sleutel voor automatisch ontzegelen bestaat niet",
		ErrPairingCode:           "De koppelcode klopt niet. Lees hem opnieuw af op de ontzegelpagina van de verzegelde node.",
		ErrNoSealedNode:          "Die node draait niet, is niet verzegeld of hoort niet bij deze installatie",
		ErrNotEnabled:            "De kluisverzegeling staat niet aan",
		ErrAlreadyEnabled:        "De kluisverzegeling staat al aan",
		ErrAlreadyUnsealed:       "McHarbor is al ontzegeld",
		ErrBadCredential:         "De wachtzin of herstelsleutel is niet juist",
		ErrLocked:                "Te veel mislukte ontzegelpogingen. Probeer het later opnieuw.",
		ErrBusy:                  "Er loopt al een ontzegelpoging op deze node. Probeer het zo opnieuw.",
		ErrRingMismatch:          "De sleutelring opent niet met de ontzegelde sleutel, dus McHarbor blijft verzegeld",
		ErrRingNotLoaded:         "Schakel eerst over naar de sleutelring voordat je de verzegeling aanzet",
		ErrChangedElsewhere:      "De verzegeling is tegelijk op een andere node gewijzigd. Hier is niets gewijzigd; bekijk de nieuwe toestand en probeer het opnieuw.",
		ErrRunActive:             "Er loopt een herversleuteling. Wacht tot die klaar is.",
		ErrClusterUnsupported:    "Alle actieve nodes moeten eerst hun verzegelingsstatus melden. Werk alle nodes bij naar deze versie, wacht een minuut en probeer het opnieuw.",
		ErrPassphraseShort:       "De wachtzin moet minstens 15 tekens lang zijn",
		ErrPassphraseLong:        "De wachtzin mag hoogstens 1024 bytes zijn",
		ErrPassphraseBad:         "De wachtzin bevat tekens die geen geldige tekst zijn",
		ErrRecoveryMalformed:     "Dit is geen herstelsleutel. Die begint met MHR1-.",
		ErrRecoveryChecksum:      "De herstelsleutel bevat een tikfout. Controleer hem en probeer het opnieuw.",
		ErrResetDisallowed:       "Het resetten van de verzegelingsgegevens zonder wachtzin staat uit voor deze installatie",
		ErrConfirmRequired:       "Typ het bevestigingswoord om door te gaan",
		ErrKeyMaterialConfigured: "Verwijder ENCRYPTION_KEY, ENCRYPTION_KEY_FILE en /run/secrets/mcharbor_master_key van deze node, herstart hem, ontzegel hem en zet daarna de verzegeling uit",
		ErrPreviousNeeded:        "Waarden die met de hoofdsleutel van voor de verzegeling zijn versleuteld hebben die nog nodig. Versleutel ze opnieuw via Instellingen, Beveiliging en probeer het dan opnieuw.",
		ErrPreviousNotLoaded:     "De hoofdsleutel van voor de verzegeling is opgeslagen maar niet geladen op deze node, dus uitzetten zou gegevens kunnen kosten. Herstart en ontzegel, en probeer het dan opnieuw.",
		ErrDemoMode:              "De kluisverzegeling kan niet worden gewijzigd in demomodus",
		ErrInvalidSetting:        "Die waarde voor de verzegelingsinstelling is niet geldig",
		ErrFailed:                "De bewerking op de kluisverzegeling is mislukt",
		ErrStatusFailed:          "De status van de kluisverzegeling kon niet worden gelezen",
	},
	i18n.DE: { //nolint:gosec // G101: message text keyed by seal codes, not a credential
		ErrVaultSealed:           "McHarbor ist versiegelt, gespeicherte Geheimnisse sind nicht nutzbar. Ein Administrator kann es entsiegeln.",
		ErrSignInSealed:          "McHarbor ist versiegelt, daher können Zwei-Faktor-Anmeldung und Single Sign-on nicht geprüft werden. Entsiegeln Sie McHarbor zuerst und melden Sie sich dann an.",
		ErrShareMalformed:        "Das ist kein Schlüsselanteil. Er beginnt mit MHS1-.",
		ErrShareTypo:             "Der Schlüsselanteil enthält einen Tippfehler. Prüfen Sie ihn und versuchen Sie es erneut.",
		ErrShareStale:            "Dieser Anteil gehört zu einem älteren Satz und gilt nicht mehr. Verwenden Sie den zuletzt erhaltenen Anteil.",
		ErrShareDuplicate:        "Dieser Anteil wurde bereits eingegeben. Eine andere Person muss einen anderen Anteil eingeben.",
		ErrShareCounts:           "Wählen Sie 2 bis 10 Anteile und verlangen Sie mindestens 2 und höchstens alle",
		ErrWrongMode:             "Das ist im aktuellen Versiegelungsmodus nicht möglich. Wechseln Sie mit Neu aufteilen zwischen Passphrase und Anteilen.",
		ErrSessionActive:         "Die Anteile wurden bereits angefordert. Schließen Sie diese Anfrage zuerst ab oder brechen Sie sie ab.",
		ErrNoSession:             "Es gibt keine abgeschlossene Anteilsanfrage von Ihnen. Sie ist möglicherweise abgelaufen oder bereits verwendet.",
		ErrAutoKeyLimit:          "Geben Sie dem Schlüssel zum automatischen Entsiegeln einen Namen mit höchstens 80 Zeichen. Eine Installation kann 20 davon haben.",
		ErrAutoKeyNotFound:       "Dieser Schlüssel zum automatischen Entsiegeln existiert nicht",
		ErrPairingCode:           "Der Kopplungscode stimmt nicht. Lesen Sie ihn erneut auf der Entsiegelungsseite des versiegelten Knotens ab.",
		ErrNoSealedNode:          "Dieser Knoten läuft nicht, ist nicht versiegelt oder gehört nicht zu dieser Installation",
		ErrNotEnabled:            "Die Tresorversiegelung ist nicht eingeschaltet",
		ErrAlreadyEnabled:        "Die Tresorversiegelung ist bereits eingeschaltet",
		ErrAlreadyUnsealed:       "McHarbor ist bereits entsiegelt",
		ErrBadCredential:         "Die Passphrase oder der Wiederherstellungsschlüssel ist falsch",
		ErrLocked:                "Zu viele fehlgeschlagene Entsiegelungsversuche. Versuchen Sie es später erneut.",
		ErrBusy:                  "Auf diesem Knoten läuft bereits ein Entsiegelungsversuch. Versuchen Sie es gleich erneut.",
		ErrRingMismatch:          "Der Schlüsselring lässt sich mit dem entsiegelten Schlüssel nicht öffnen, McHarbor bleibt versiegelt",
		ErrRingNotLoaded:         "Wechseln Sie zum Schlüsselring, bevor Sie die Versiegelung einschalten",
		ErrChangedElsewhere:      "Die Versiegelung wurde gleichzeitig auf einem anderen Knoten geändert. Hier wurde nichts geändert; prüfen Sie den neuen Zustand und versuchen Sie es erneut.",
		ErrRunActive:             "Eine Neuverschlüsselung läuft. Warten Sie, bis sie fertig ist.",
		ErrClusterUnsupported:    "Alle laufenden Knoten müssen zuerst ihren Versiegelungsstatus melden. Aktualisieren Sie alle Knoten auf diese Version, warten Sie eine Minute und versuchen Sie es erneut.",
		ErrPassphraseShort:       "Die Passphrase muss mindestens 15 Zeichen lang sein",
		ErrPassphraseLong:        "Die Passphrase darf höchstens 1024 Bytes lang sein",
		ErrPassphraseBad:         "Die Passphrase enthält Zeichen, die kein gültiger Text sind",
		ErrRecoveryMalformed:     "Das ist kein Wiederherstellungsschlüssel. Er beginnt mit MHR1-.",
		ErrRecoveryChecksum:      "Der Wiederherstellungsschlüssel enthält einen Tippfehler. Prüfen Sie ihn und versuchen Sie es erneut.",
		ErrResetDisallowed:       "Das Zurücksetzen der Versiegelungsdaten ohne Passphrase ist für diese Installation ausgeschaltet",
		ErrConfirmRequired:       "Geben Sie das Bestätigungswort ein, um fortzufahren",
		ErrKeyMaterialConfigured: "Entfernen Sie ENCRYPTION_KEY, ENCRYPTION_KEY_FILE und /run/secrets/mcharbor_master_key von diesem Knoten, starten Sie ihn neu, entsiegeln Sie ihn und schalten Sie dann die Versiegelung aus",
		ErrPreviousNeeded:        "Werte, die mit dem Hauptschlüssel von vor der Versiegelung verschlüsselt sind, brauchen ihn noch. Verschlüsseln Sie sie unter Einstellungen, Sicherheit neu und versuchen Sie es dann erneut.",
		ErrPreviousNotLoaded:     "Der Hauptschlüssel von vor der Versiegelung ist gespeichert, aber auf diesem Knoten nicht geladen; das Ausschalten könnte Daten kosten. Starten Sie neu, entsiegeln Sie und versuchen Sie es dann erneut.",
		ErrDemoMode:              "Die Tresorversiegelung kann im Demomodus nicht geändert werden",
		ErrInvalidSetting:        "Dieser Wert für die Versiegelungseinstellung ist ungültig",
		ErrFailed:                "Der Vorgang an der Tresorversiegelung ist fehlgeschlagen",
		ErrStatusFailed:          "Der Status der Tresorversiegelung konnte nicht gelesen werden",
	},
	i18n.ES: { //nolint:gosec // G101: message text keyed by seal codes, not a credential
		ErrVaultSealed:           "McHarbor está sellado, así que no se pueden usar los secretos guardados. Un administrador puede desellarlo.",
		ErrSignInSealed:          "McHarbor está sellado, por lo que no se pueden comprobar el segundo factor ni el inicio de sesión único. Deselle primero McHarbor y después inicie sesión.",
		ErrShareMalformed:        "Esto no es un fragmento de clave. Empieza por MHS1-.",
		ErrShareTypo:             "El fragmento de clave contiene un error. Revíselo e inténtelo de nuevo.",
		ErrShareStale:            "Este fragmento pertenece a un conjunto anterior y ya no sirve. Use el último que recibió.",
		ErrShareDuplicate:        "Este fragmento ya se introdujo. Otra persona debe introducir uno distinto.",
		ErrShareCounts:           "Elija de 2 a 10 fragmentos y exija al menos 2 y como máximo todos",
		ErrWrongMode:             "No es posible en el modo de sellado actual. Use Volver a repartir para cambiar entre frase de contraseña y fragmentos.",
		ErrSessionActive:         "Ya se pidieron los fragmentos a sus titulares. Termine o cancele antes esa solicitud.",
		ErrNoSession:             "No hay ninguna solicitud de fragmentos completada por usted. Puede haber caducado o haberse usado ya.",
		ErrAutoKeyLimit:          "Dé a la clave de desellado automático un nombre de 80 caracteres como máximo. Una instalación puede tener 20.",
		ErrAutoKeyNotFound:       "Esa clave de desellado automático no existe",
		ErrPairingCode:           "El código de emparejamiento no coincide. Vuelva a leerlo en la página de desellado del nodo sellado.",
		ErrNoSealedNode:          "Ese nodo no está en marcha, no está sellado o no pertenece a esta instalación",
		ErrNotEnabled:            "El sellado de la bóveda no está activado",
		ErrAlreadyEnabled:        "El sellado de la bóveda ya está activado",
		ErrAlreadyUnsealed:       "McHarbor ya está desellado",
		ErrBadCredential:         "La frase de contraseña o la clave de recuperación no es correcta",
		ErrLocked:                "Demasiados intentos fallidos de desellado. Inténtelo más tarde.",
		ErrBusy:                  "Ya hay un intento de desellado en curso en este nodo. Inténtelo de nuevo en un momento.",
		ErrRingMismatch:          "El anillo de claves no se abre con la clave desellada, así que McHarbor sigue sellado",
		ErrRingNotLoaded:         "Cambie al anillo de claves antes de activar el sellado",
		ErrChangedElsewhere:      "El sellado se cambió en otro nodo al mismo tiempo. Aquí no se cambió nada; revise el nuevo estado e inténtelo de nuevo.",
		ErrRunActive:             "Hay un recifrado en curso. Espere a que termine.",
		ErrClusterUnsupported:    "Todos los nodos en marcha deben informar antes de su estado de sellado. Actualice todos los nodos a esta versión, espere un minuto e inténtelo de nuevo.",
		ErrPassphraseShort:       "La frase de contraseña debe tener al menos 15 caracteres",
		ErrPassphraseLong:        "La frase de contraseña puede tener como máximo 1024 bytes",
		ErrPassphraseBad:         "La frase de contraseña contiene caracteres que no son texto válido",
		ErrRecoveryMalformed:     "Esto no es una clave de recuperación. Empieza por MHR1-.",
		ErrRecoveryChecksum:      "La clave de recuperación tiene un error tipográfico. Revísela e inténtelo de nuevo.",
		ErrResetDisallowed:       "Restablecer las credenciales del sellado sin la frase de contraseña está desactivado en esta instalación",
		ErrConfirmRequired:       "Escriba la palabra de confirmación para continuar",
		ErrKeyMaterialConfigured: "Quite ENCRYPTION_KEY, ENCRYPTION_KEY_FILE y /run/secrets/mcharbor_master_key de este nodo, reinícielo, deséllelo y después desactive el sellado",
		ErrPreviousNeeded:        "Hay valores cifrados con la clave maestra de antes del sellado que todavía la necesitan. Recífrelos en Ajustes, Seguridad y vuelva a intentarlo.",
		ErrPreviousNotLoaded:     "La clave maestra de antes del sellado está guardada pero no cargada en este nodo, así que desactivar el sellado podría perder datos. Reinicie y desselle, y vuelva a intentarlo.",
		ErrDemoMode:              "El sellado de la bóveda no se puede cambiar en modo demo",
		ErrInvalidSetting:        "Ese valor del ajuste de sellado no es válido",
		ErrFailed:                "La operación del sellado de la bóveda ha fallado",
		ErrStatusFailed:          "No se pudo leer el estado del sellado de la bóveda",
	},
	i18n.FR: { //nolint:gosec // G101: message text keyed by seal codes, not a credential
		ErrVaultSealed:           "McHarbor est scellé, les secrets enregistrés ne sont donc pas utilisables. Un administrateur peut le desceller.",
		ErrSignInSealed:          "McHarbor est scellé : la double authentification et l'authentification unique ne peuvent pas être vérifiées. Descellez d'abord McHarbor, puis connectez-vous.",
		ErrShareMalformed:        "Ce n'est pas un fragment de clé. Il commence par MHS1-.",
		ErrShareTypo:             "Le fragment de clé contient une faute de frappe. Vérifiez-le et réessayez.",
		ErrShareStale:            "Ce fragment appartient à un ancien jeu et ne fonctionne plus. Utilisez le dernier fragment reçu.",
		ErrShareDuplicate:        "Ce fragment a déjà été saisi. Un autre détenteur doit en saisir un différent.",
		ErrShareCounts:           "Choisissez de 2 à 10 fragments et exigez-en au moins 2 et au plus tous",
		ErrWrongMode:             "Impossible dans le mode de scellement actuel. Utilisez Redistribuer pour passer d'une phrase secrète à des fragments.",
		ErrSessionActive:         "Les fragments ont déjà été demandés aux détenteurs. Terminez ou annulez d'abord cette demande.",
		ErrNoSession:             "Vous n'avez aucune demande de fragments terminée. Elle a peut-être expiré ou déjà servi.",
		ErrAutoKeyLimit:          "Donnez à la clé de descellement automatique un nom de 80 caractères au plus. Une installation peut en avoir 20.",
		ErrAutoKeyNotFound:       "Cette clé de descellement automatique n'existe pas",
		ErrPairingCode:           "Le code d'appairage ne correspond pas. Relisez-le sur la page de descellement du nœud scellé.",
		ErrNoSealedNode:          "Ce nœud n'est pas démarré, n'est pas scellé ou ne fait pas partie de cette installation",
		ErrNotEnabled:            "Le scellement du coffre n'est pas activé",
		ErrAlreadyEnabled:        "Le scellement du coffre est déjà activé",
		ErrAlreadyUnsealed:       "McHarbor est déjà descellé",
		ErrBadCredential:         "La phrase secrète ou la clé de récupération est incorrecte",
		ErrLocked:                "Trop de tentatives de descellement échouées. Réessayez plus tard.",
		ErrBusy:                  "Une tentative de descellement est déjà en cours sur ce nœud. Réessayez dans un instant.",
		ErrRingMismatch:          "Le trousseau de clés ne s'ouvre pas avec la clé descellée, McHarbor reste donc scellé",
		ErrRingNotLoaded:         "Passez au trousseau de clés avant d'activer le scellement",
		ErrChangedElsewhere:      "Le scellement a été modifié sur un autre nœud au même moment. Rien n'a été modifié ici ; vérifiez le nouvel état et réessayez.",
		ErrRunActive:             "Un rechiffrement est en cours. Attendez qu'il se termine.",
		ErrClusterUnsupported:    "Tous les nœuds démarrés doivent d'abord signaler leur état de scellement. Mettez-les tous à jour vers cette version, attendez une minute et réessayez.",
		ErrPassphraseShort:       "La phrase secrète doit comporter au moins 15 caractères",
		ErrPassphraseLong:        "La phrase secrète ne doit pas dépasser 1024 octets",
		ErrPassphraseBad:         "La phrase secrète contient des caractères qui ne sont pas du texte valide",
		ErrRecoveryMalformed:     "Ce n'est pas une clé de récupération. Elle commence par MHR1-.",
		ErrRecoveryChecksum:      "La clé de récupération contient une faute de frappe. Vérifiez-la et réessayez.",
		ErrResetDisallowed:       "La réinitialisation des identifiants de scellement sans phrase secrète est désactivée pour cette installation",
		ErrConfirmRequired:       "Saisissez le mot de confirmation pour continuer",
		ErrKeyMaterialConfigured: "Retirez ENCRYPTION_KEY, ENCRYPTION_KEY_FILE et /run/secrets/mcharbor_master_key de ce nœud, redémarrez-le, descellez-le, puis désactivez le scellement",
		ErrPreviousNeeded:        "Des valeurs chiffrées avec la clé maîtresse d'avant le scellement en ont encore besoin. Rechiffrez-les dans Paramètres, Sécurité, puis réessayez.",
		ErrPreviousNotLoaded:     "La clé maîtresse d'avant le scellement est stockée mais pas chargée sur ce nœud ; désactiver le scellement pourrait perdre des données. Redémarrez et descellez, puis réessayez.",
		ErrDemoMode:              "Le scellement du coffre ne peut pas être modifié en mode démo",
		ErrInvalidSetting:        "Cette valeur du paramètre de scellement n'est pas valide",
		ErrFailed:                "L'opération sur le scellement du coffre a échoué",
		ErrStatusFailed:          "Impossible de lire l'état du scellement du coffre",
	},
	i18n.PT: { //nolint:gosec // G101: message text keyed by seal codes, not a credential
		ErrVaultSealed:           "O McHarbor está selado, por isso os segredos guardados não podem ser usados. Um administrador pode deselá-lo.",
		ErrSignInSealed:          "O McHarbor está selado, por isso não é possível verificar o segundo fator nem o início de sessão único. Desele primeiro o McHarbor e depois inicie sessão.",
		ErrShareMalformed:        "Isto não é uma parte da chave. Começa por MHS1-.",
		ErrShareTypo:             "A parte da chave tem um erro de digitação. Verifique-a e tente novamente.",
		ErrShareStale:            "Esta parte pertence a um conjunto antigo e já não funciona. Use a última que recebeu.",
		ErrShareDuplicate:        "Esta parte já foi introduzida. Outra pessoa tem de introduzir uma diferente.",
		ErrShareCounts:           "Escolha de 2 a 10 partes e exija pelo menos 2 e no máximo todas",
		ErrWrongMode:             "Não é possível no modo de selagem atual. Use Redistribuir para alternar entre frase-passe e partes.",
		ErrSessionActive:         "As partes já foram pedidas aos titulares. Conclua ou cancele primeiro esse pedido.",
		ErrNoSession:             "Não existe nenhum pedido de partes seu concluído. Pode ter expirado ou já ter sido usado.",
		ErrAutoKeyLimit:          "Dê à chave de deselagem automática um nome com 80 caracteres no máximo. Uma instalação pode ter 20.",
		ErrAutoKeyNotFound:       "Essa chave de deselagem automática não existe",
		ErrPairingCode:           "O código de emparelhamento não corresponde. Leia-o de novo na página de deselagem do nó selado.",
		ErrNoSealedNode:          "Esse nó não está em execução, não está selado ou não pertence a esta instalação",
		ErrNotEnabled:            "A selagem do cofre não está ativada",
		ErrAlreadyEnabled:        "A selagem do cofre já está ativada",
		ErrAlreadyUnsealed:       "O McHarbor já está deselado",
		ErrBadCredential:         "A frase-passe ou a chave de recuperação não está correta",
		ErrLocked:                "Demasiadas tentativas de deselagem falhadas. Tente mais tarde.",
		ErrBusy:                  "Já há uma tentativa de deselagem em curso neste nó. Tente novamente daqui a pouco.",
		ErrRingMismatch:          "O anel de chaves não abre com a chave deselada, por isso o McHarbor continua selado",
		ErrRingNotLoaded:         "Mude para o anel de chaves antes de ativar a selagem",
		ErrChangedElsewhere:      "A selagem foi alterada noutro nó ao mesmo tempo. Nada foi alterado aqui; veja o novo estado e tente novamente.",
		ErrRunActive:             "Está a decorrer uma recifragem. Aguarde que termine.",
		ErrClusterUnsupported:    "Todos os nós em execução têm primeiro de comunicar o seu estado de selagem. Atualize todos os nós para esta versão, aguarde um minuto e tente novamente.",
		ErrPassphraseShort:       "A frase-passe tem de ter pelo menos 15 caracteres",
		ErrPassphraseLong:        "A frase-passe pode ter no máximo 1024 bytes",
		ErrPassphraseBad:         "A frase-passe contém caracteres que não são texto válido",
		ErrRecoveryMalformed:     "Isto não é uma chave de recuperação. Começa por MHR1-.",
		ErrRecoveryChecksum:      "A chave de recuperação tem um erro de digitação. Verifique-a e tente novamente.",
		ErrResetDisallowed:       "Repor as credenciais da selagem sem a frase-passe está desativado nesta instalação",
		ErrConfirmRequired:       "Escreva a palavra de confirmação para continuar",
		ErrKeyMaterialConfigured: "Remova ENCRYPTION_KEY, ENCRYPTION_KEY_FILE e /run/secrets/mcharbor_master_key deste nó, reinicie-o, desele-o e depois desative a selagem",
		ErrPreviousNeeded:        "Há valores cifrados com a chave mestra de antes da selagem que ainda precisam dela. Recifre-os em Definições, Segurança e tente novamente.",
		ErrPreviousNotLoaded:     "A chave mestra de antes da selagem está guardada mas não carregada neste nó, por isso desativar a selagem poderia perder dados. Reinicie e desele, e tente novamente.",
		ErrDemoMode:              "A selagem do cofre não pode ser alterada no modo de demonstração",
		ErrInvalidSetting:        "Esse valor da definição de selagem não é válido",
		ErrFailed:                "A operação na selagem do cofre falhou",
		ErrStatusFailed:          "Não foi possível ler o estado da selagem do cofre",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule(MigrationOwner, sealMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
