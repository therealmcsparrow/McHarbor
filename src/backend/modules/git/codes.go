// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package git

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Git SSH-key repository codes: URL validation, pinned host keys, the private key and the host-key fetch.
const (
	ErrGitSSHInvalidURL         i18n.MsgCode = "err.git.ssh_invalid_url"
	ErrGitSSHHostKeyNotPinned   i18n.MsgCode = "err.git.ssh_host_key_not_pinned"
	ErrGitSSHInvalidHostKeys    i18n.MsgCode = "err.git.ssh_invalid_host_keys"
	ErrGitSSHHostKeyMismatch    i18n.MsgCode = "err.git.ssh_host_key_mismatch"
	ErrGitSSHKeyRequired        i18n.MsgCode = "err.git.ssh_key_required"
	ErrGitSSHKeyInvalid         i18n.MsgCode = "err.git.ssh_key_invalid"
	ErrGitSSHKeyPassphrase      i18n.MsgCode = "err.git.ssh_key_passphrase"
	ErrGitSSHAuthMismatch       i18n.MsgCode = "err.git.ssh_auth_mismatch"
	ErrGitSSHFetchHostKeyFailed i18n.MsgCode = "err.git.ssh_fetch_host_key_failed"
	ErrGitDestinationRefused    i18n.MsgCode = "err.git.destination_refused"
)

// gitSSHMessages holds the six translations of the codes above.
var gitSSHMessages = i18n.Messages{
	i18n.EN: { //nolint:gosec // G101: i18n message text, not a credential
		ErrGitSSHInvalidURL:         "The repository URL is not a valid SSH address. Use ssh://user@host[:port]/path or user@host:path; options, ext:: and paths starting with a dash are refused.",
		ErrGitSSHHostKeyNotPinned:   "This SSH repository has no pinned host key. Use Fetch host key, compare the fingerprint with the one your Git host publishes, and save it, or paste a known_hosts line.",
		ErrGitSSHInvalidHostKeys:    "The pinned host keys are not valid. Give one known_hosts line (host, key type, key) or one SHA256 fingerprint per line; wildcards and markers are not accepted.",
		ErrGitSSHHostKeyMismatch:    "The Git server's host key matches none of the pinned keys. Check the fingerprint with your Git host before you change the pin.",
		ErrGitSSHKeyRequired:        "An SSH repository needs a private key.",
		ErrGitSSHKeyInvalid:         "The SSH private key could not be read. Paste an unencrypted OpenSSH or PEM private key.",
		ErrGitSSHKeyPassphrase:      "This SSH key is passphrase-protected and the passphrase is missing or does not open it. Enter the key's passphrase, or use a deploy key without one.",
		ErrGitSSHAuthMismatch:       "An SSH URL needs SSH key authentication, and SSH key authentication needs an SSH URL.",
		ErrGitSSHFetchHostKeyFailed: "Could not read a host key from the Git server.",
		ErrGitDestinationRefused:    "The repository host resolves to an address McHarbor may not reach. Allow it on purpose with MCHARBOR_GIT_EGRESS_ALLOW.",
	},
	i18n.NL: { //nolint:gosec // G101: i18n message text, not a credential
		ErrGitSSHInvalidURL:         "De repository-URL is geen geldig SSH-adres. Gebruik ssh://gebruiker@host[:poort]/pad of gebruiker@host:pad; opties, ext:: en paden die met een streepje beginnen worden geweigerd.",
		ErrGitSSHHostKeyNotPinned:   "Voor deze SSH-repository is geen hostsleutel vastgezet. Gebruik Hostsleutel ophalen, vergelijk de vingerafdruk met die van je Git-host en sla hem op, of plak een known_hosts-regel.",
		ErrGitSSHInvalidHostKeys:    "De vastgezette hostsleutels zijn ongeldig. Geef per regel één known_hosts-regel (host, sleuteltype, sleutel) of één SHA256-vingerafdruk; jokertekens en markeringen worden niet geaccepteerd.",
		ErrGitSSHHostKeyMismatch:    "De hostsleutel van de Git-server komt met geen enkele vastgezette sleutel overeen. Controleer de vingerafdruk bij je Git-host voordat je de vastgezette sleutel wijzigt.",
		ErrGitSSHKeyRequired:        "Een SSH-repository heeft een privésleutel nodig.",
		ErrGitSSHKeyInvalid:         "De SSH-privésleutel kon niet worden gelezen. Plak een onversleutelde OpenSSH- of PEM-privésleutel.",
		ErrGitSSHKeyPassphrase:      "Deze SSH-sleutel is beveiligd met een wachtwoordzin, en die ontbreekt of opent de sleutel niet. Vul de wachtwoordzin van de sleutel in, of gebruik een deploysleutel zonder wachtwoordzin.",
		ErrGitSSHAuthMismatch:       "Een SSH-URL vereist SSH-sleutelauthenticatie, en SSH-sleutelauthenticatie vereist een SSH-URL.",
		ErrGitSSHFetchHostKeyFailed: "Er kon geen hostsleutel van de Git-server worden gelezen.",
		ErrGitDestinationRefused:    "De repository-host verwijst naar een adres dat McHarbor niet mag bereiken. Sta het bewust toe met MCHARBOR_GIT_EGRESS_ALLOW.",
	},
	i18n.DE: { //nolint:gosec // G101: i18n message text, not a credential
		ErrGitSSHInvalidURL:         "Die Repository-URL ist keine gültige SSH-Adresse. Verwende ssh://benutzer@host[:port]/pfad oder benutzer@host:pfad; Optionen, ext:: und Pfade, die mit einem Bindestrich beginnen, werden abgelehnt.",
		ErrGitSSHHostKeyNotPinned:   "Für dieses SSH-Repository ist kein Hostschlüssel hinterlegt. Nutze „Hostschlüssel abrufen“, vergleiche den Fingerabdruck mit dem deines Git-Hosts und speichere ihn, oder füge eine known_hosts-Zeile ein.",
		ErrGitSSHInvalidHostKeys:    "Die hinterlegten Hostschlüssel sind ungültig. Gib pro Zeile eine known_hosts-Zeile (Host, Schlüsseltyp, Schlüssel) oder einen SHA256-Fingerabdruck an; Platzhalter und Markierungen werden nicht akzeptiert.",
		ErrGitSSHHostKeyMismatch:    "Der Hostschlüssel des Git-Servers passt zu keinem hinterlegten Schlüssel. Prüfe den Fingerabdruck bei deinem Git-Host, bevor du die Hinterlegung änderst.",
		ErrGitSSHKeyRequired:        "Ein SSH-Repository benötigt einen privaten Schlüssel.",
		ErrGitSSHKeyInvalid:         "Der private SSH-Schlüssel konnte nicht gelesen werden. Füge einen unverschlüsselten privaten OpenSSH- oder PEM-Schlüssel ein.",
		ErrGitSSHKeyPassphrase:      "Dieser SSH-Schlüssel ist mit einer Passphrase geschützt, und sie fehlt oder öffnet ihn nicht. Gib die Passphrase des Schlüssels ein oder verwende einen Deploy-Schlüssel ohne Passphrase.",
		ErrGitSSHAuthMismatch:       "Eine SSH-URL erfordert SSH-Schlüssel-Authentifizierung, und SSH-Schlüssel-Authentifizierung erfordert eine SSH-URL.",
		ErrGitSSHFetchHostKeyFailed: "Vom Git-Server konnte kein Hostschlüssel gelesen werden.",
		ErrGitDestinationRefused:    "Der Repository-Host verweist auf eine Adresse, die McHarbor nicht erreichen darf. Erlaube sie gezielt mit MCHARBOR_GIT_EGRESS_ALLOW.",
	},
	i18n.ES: { //nolint:gosec // G101: i18n message text, not a credential
		ErrGitSSHInvalidURL:         "La URL del repositorio no es una dirección SSH válida. Usa ssh://usuario@host[:puerto]/ruta o usuario@host:ruta; se rechazan opciones, ext:: y rutas que empiezan por un guion.",
		ErrGitSSHHostKeyNotPinned:   "Este repositorio SSH no tiene ninguna clave de host fijada. Usa Obtener clave de host, compara la huella con la que publica tu proveedor Git y guárdala, o pega una línea de known_hosts.",
		ErrGitSSHInvalidHostKeys:    "Las claves de host fijadas no son válidas. Indica una línea de known_hosts (host, tipo de clave, clave) o una huella SHA256 por línea; no se aceptan comodines ni marcadores.",
		ErrGitSSHHostKeyMismatch:    "La clave de host del servidor Git no coincide con ninguna clave fijada. Comprueba la huella con tu proveedor Git antes de cambiarla.",
		ErrGitSSHKeyRequired:        "Un repositorio SSH necesita una clave privada.",
		ErrGitSSHKeyInvalid:         "No se pudo leer la clave privada SSH. Pega una clave privada OpenSSH o PEM sin cifrar.",
		ErrGitSSHKeyPassphrase:      "Esta clave SSH está protegida con frase de contraseña y la frase falta o no la abre. Introduce la frase de contraseña de la clave o usa una clave de despliegue sin ella.",
		ErrGitSSHAuthMismatch:       "Una URL SSH requiere autenticación con clave SSH, y la autenticación con clave SSH requiere una URL SSH.",
		ErrGitSSHFetchHostKeyFailed: "No se pudo leer una clave de host del servidor Git.",
		ErrGitDestinationRefused:    "El host del repositorio resuelve a una dirección a la que McHarbor no puede acceder. Permítela expresamente con MCHARBOR_GIT_EGRESS_ALLOW.",
	},
	i18n.FR: { //nolint:gosec // G101: i18n message text, not a credential
		ErrGitSSHInvalidURL:         "L’URL du dépôt n’est pas une adresse SSH valide. Utilisez ssh://utilisateur@hôte[:port]/chemin ou utilisateur@hôte:chemin ; les options, ext:: et les chemins commençant par un tiret sont refusés.",
		ErrGitSSHHostKeyNotPinned:   "Aucune clé d’hôte n’est épinglée pour ce dépôt SSH. Utilisez Récupérer la clé d’hôte, comparez l’empreinte à celle publiée par votre hébergeur Git et enregistrez-la, ou collez une ligne known_hosts.",
		ErrGitSSHInvalidHostKeys:    "Les clés d’hôte épinglées ne sont pas valides. Indiquez une ligne known_hosts (hôte, type de clé, clé) ou une empreinte SHA256 par ligne ; les jokers et les marqueurs ne sont pas acceptés.",
		ErrGitSSHHostKeyMismatch:    "La clé d’hôte du serveur Git ne correspond à aucune clé épinglée. Vérifiez l’empreinte auprès de votre hébergeur Git avant de modifier l’épinglage.",
		ErrGitSSHKeyRequired:        "Un dépôt SSH nécessite une clé privée.",
		ErrGitSSHKeyInvalid:         "Impossible de lire la clé privée SSH. Collez une clé privée OpenSSH ou PEM non chiffrée.",
		ErrGitSSHKeyPassphrase:      "Cette clé SSH est protégée par une phrase secrète, et celle-ci est absente ou ne l'ouvre pas. Saisissez la phrase secrète de la clé, ou utilisez une clé de déploiement sans phrase secrète.",
		ErrGitSSHAuthMismatch:       "Une URL SSH exige l’authentification par clé SSH, et l’authentification par clé SSH exige une URL SSH.",
		ErrGitSSHFetchHostKeyFailed: "Impossible de lire une clé d’hôte sur le serveur Git.",
		ErrGitDestinationRefused:    "L’hôte du dépôt correspond à une adresse que McHarbor ne doit pas joindre. Autorisez-la explicitement avec MCHARBOR_GIT_EGRESS_ALLOW.",
	},
	i18n.PT: { //nolint:gosec // G101: i18n message text, not a credential
		ErrGitSSHInvalidURL:         "A URL do repositório não é um endereço SSH válido. Use ssh://usuario@host[:porta]/caminho ou usuario@host:caminho; opções, ext:: e caminhos que começam com hífen são recusados.",
		ErrGitSSHHostKeyNotPinned:   "Este repositório SSH não tem nenhuma chave de host fixada. Use Obter chave de host, compare a impressão digital com a publicada pelo seu provedor Git e salve-a, ou cole uma linha de known_hosts.",
		ErrGitSSHInvalidHostKeys:    "As chaves de host fixadas não são válidas. Informe uma linha de known_hosts (host, tipo de chave, chave) ou uma impressão digital SHA256 por linha; curingas e marcadores não são aceitos.",
		ErrGitSSHHostKeyMismatch:    "A chave de host do servidor Git não corresponde a nenhuma chave fixada. Confira a impressão digital com seu provedor Git antes de alterar a fixação.",
		ErrGitSSHKeyRequired:        "Um repositório SSH precisa de uma chave privada.",
		ErrGitSSHKeyInvalid:         "Não foi possível ler a chave privada SSH. Cole uma chave privada OpenSSH ou PEM sem criptografia.",
		ErrGitSSHKeyPassphrase:      "Esta chave SSH é protegida por frase secreta, e a frase está ausente ou não a abre. Informe a frase secreta da chave ou use uma chave de implantação sem frase secreta.",
		ErrGitSSHAuthMismatch:       "Uma URL SSH exige autenticação por chave SSH, e a autenticação por chave SSH exige uma URL SSH.",
		ErrGitSSHFetchHostKeyFailed: "Não foi possível ler uma chave de host do servidor Git.",
		ErrGitDestinationRefused:    "O host do repositório resolve para um endereço que o McHarbor não pode acessar. Permita-o de propósito com MCHARBOR_GIT_EGRESS_ALLOW.",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("git", gitSSHMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
