// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes of the native-agent sealed storage setup and verification.
const (
	ErrSealedSetupInvalid    i18n.MsgCode = "err.sealed.setup_invalid"
	ErrSealedSetupNeedsAgent i18n.MsgCode = "err.sealed.setup_needs_agent"
	ErrSealedSetupFailed     i18n.MsgCode = "err.sealed.setup_failed"
	ErrSealedVerifyFailed    i18n.MsgCode = "err.sealed.verify_failed"
	ErrSealedSetupBusy       i18n.MsgCode = "err.sealed.setup_busy"
)

// sealedAgentMessages holds the six translations of every code above.
var sealedAgentMessages = i18n.Messages{
	i18n.EN: {
		ErrSealedSetupInvalid:    "The sealed root must be /var/lib/mcharbor-sealed or one folder below it (letters, digits, / . _ -) and the size between 64 MiB and 64 GiB",
		ErrSealedSetupNeedsAgent: "TPM setup needs the native McHarbor agent on a Linux host running systemd; use the manual setup script on this host",
		ErrSealedSetupFailed:     "The TPM sealed storage setup failed on the host",
		ErrSealedVerifyFailed:    "The sealed storage could not be checked; the host did not answer",
		ErrSealedSetupBusy:       "Another TPM setup is already running for this environment; wait for it to finish",
	},
	i18n.NL: {
		ErrSealedSetupInvalid:    "De verzegelde hoofdmap moet /var/lib/mcharbor-sealed of één map daaronder zijn (letters, cijfers, / . _ -) en de grootte tussen 64 MiB en 64 GiB",
		ErrSealedSetupNeedsAgent: "TPM-instelling vereist de native McHarbor-agent op een Linux-host met systemd; gebruik op deze host het handmatige installatiescript",
		ErrSealedSetupFailed:     "Het instellen van verzegelde TPM-opslag is op de host mislukt",
		ErrSealedVerifyFailed:    "De verzegelde opslag kon niet worden gecontroleerd; de host gaf geen antwoord",
		ErrSealedSetupBusy:       "Er loopt al een andere TPM-instelling voor deze omgeving; wacht tot die klaar is",
	},
	i18n.DE: {
		ErrSealedSetupInvalid:    "Das versiegelte Stammverzeichnis muss /var/lib/mcharbor-sealed oder ein Ordner direkt darunter sein (Buchstaben, Ziffern, / . _ -) und die Größe zwischen 64 MiB und 64 GiB liegen",
		ErrSealedSetupNeedsAgent: "Die TPM-Einrichtung braucht den nativen McHarbor-Agenten auf einem Linux-Host mit systemd; nutze auf diesem Host das manuelle Einrichtungsskript",
		ErrSealedSetupFailed:     "Die Einrichtung des versiegelten TPM-Speichers ist auf dem Host fehlgeschlagen",
		ErrSealedVerifyFailed:    "Der versiegelte Speicher konnte nicht geprüft werden; der Host hat nicht geantwortet",
		ErrSealedSetupBusy:       "Für diese Umgebung läuft bereits eine andere TPM-Einrichtung; warte, bis sie fertig ist",
	},
	i18n.ES: {
		ErrSealedSetupInvalid:    "La raíz sellada debe ser /var/lib/mcharbor-sealed o una carpeta justo debajo (letras, dígitos, / . _ -) y el tamaño entre 64 MiB y 64 GiB",
		ErrSealedSetupNeedsAgent: "La configuración TPM necesita el agente nativo de McHarbor en un host Linux con systemd; usa el script de configuración manual en este host",
		ErrSealedSetupFailed:     "La configuración del almacenamiento sellado con TPM falló en el host",
		ErrSealedVerifyFailed:    "No se pudo comprobar el almacenamiento sellado; el host no respondió",
		ErrSealedSetupBusy:       "Ya hay otra configuración TPM en curso para este entorno; espera a que termine",
	},
	i18n.FR: {
		ErrSealedSetupInvalid:    "La racine scellée doit être /var/lib/mcharbor-sealed ou un dossier juste en dessous (lettres, chiffres, / . _ -) et la taille comprise entre 64 Mio et 64 Gio",
		ErrSealedSetupNeedsAgent: "La configuration TPM nécessite l'agent McHarbor natif sur un hôte Linux avec systemd ; utilisez le script de configuration manuelle sur cet hôte",
		ErrSealedSetupFailed:     "La configuration du stockage scellé TPM a échoué sur l'hôte",
		ErrSealedVerifyFailed:    "Le stockage scellé n'a pas pu être vérifié ; l'hôte n'a pas répondu",
		ErrSealedSetupBusy:       "Une autre configuration TPM est déjà en cours pour cet environnement ; attendez qu'elle se termine",
	},
	i18n.PT: {
		ErrSealedSetupInvalid:    "A raiz selada deve ser /var/lib/mcharbor-sealed ou uma pasta logo abaixo (letras, dígitos, / . _ -) e o tamanho entre 64 MiB e 64 GiB",
		ErrSealedSetupNeedsAgent: "A configuração TPM requer o agente nativo do McHarbor em um host Linux com systemd; use o script de configuração manual neste host",
		ErrSealedSetupFailed:     "A configuração do armazenamento selado com TPM falhou no host",
		ErrSealedVerifyFailed:    "Não foi possível verificar o armazenamento selado; o host não respondeu",
		ErrSealedSetupBusy:       "Já há outra configuração TPM em andamento para este ambiente; aguarde a conclusão",
	},
}
