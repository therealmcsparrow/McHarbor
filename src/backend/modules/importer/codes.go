// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package importer

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Codes of the importer's refusals and failures.
const (
	ErrImporterArchiveCorrupt        i18n.MsgCode = "err.importer.archive_corrupt"
	ErrImporterArchiveTooLarge       i18n.MsgCode = "err.importer.archive_too_large"
	ErrImporterArchiveTooManyEntries i18n.MsgCode = "err.importer.archive_too_many_entries"
	ErrImporterEntryTooLarge         i18n.MsgCode = "err.importer.entry_too_large"
	ErrImporterUploadTooLarge        i18n.MsgCode = "err.importer.upload_too_large"
	ErrImporterScanTimeout           i18n.MsgCode = "err.importer.scan_timeout"
	ErrImporterPasswordRequired      i18n.MsgCode = "err.importer.password_required"
	ErrImporterWrongPassword         i18n.MsgCode = "err.importer.wrong_password"
	ErrImporterEncryptedStore        i18n.MsgCode = "err.importer.encrypted_store"
	ErrImporterWrongSecretKey        i18n.MsgCode = "err.importer.wrong_secret_key"
	ErrImporterInconsistentStore     i18n.MsgCode = "err.importer.inconsistent_store"
	ErrImporterNoDatabase            i18n.MsgCode = "err.importer.no_database"
	ErrImporterDatabaseCorrupt       i18n.MsgCode = "err.importer.database_corrupt"
	ErrImporterUnsupportedVersion    i18n.MsgCode = "err.importer.unsupported_version"
	ErrImporterToolNotFound          i18n.MsgCode = "err.importer.tool_not_found"
	ErrImporterPathRefused           i18n.MsgCode = "err.importer.path_refused"
	ErrImporterTooManyStacks         i18n.MsgCode = "err.importer.too_many_stacks"
	ErrImporterSourceTooLarge        i18n.MsgCode = "err.importer.source_too_large"
	ErrImporterPortainerUnreachable  i18n.MsgCode = "err.importer.portainer_unreachable"
	ErrImporterPortainerAuth         i18n.MsgCode = "err.importer.portainer_auth"
	ErrImporterPortainerDestination  i18n.MsgCode = "err.importer.portainer_destination"
	ErrImporterPortainerResponse     i18n.MsgCode = "err.importer.portainer_response"
	ErrImporterBadCA                 i18n.MsgCode = "err.importer.bad_ca"
	ErrImporterBusy                  i18n.MsgCode = "err.importer.busy"
	ErrImporterNotFound              i18n.MsgCode = "err.importer.not_found"
	ErrImporterSessionClosed         i18n.MsgCode = "err.importer.session_closed"
	ErrImporterInvalidChoice         i18n.MsgCode = "err.importer.invalid_choice"
	ErrImporterForbidden             i18n.MsgCode = "err.importer.forbidden"
	ErrImporterScanFailed            i18n.MsgCode = "err.importer.scan_failed"
	ErrImporterFailed                i18n.MsgCode = "err.importer.failed"
	ErrImporterApplyFailed           i18n.MsgCode = "err.importer.apply_failed"
	ErrImporterItemBlocked           i18n.MsgCode = "err.importer.item_blocked"
	ErrImporterItemForbidden         i18n.MsgCode = "err.importer.item_forbidden"
	ErrImporterVaultForbidden        i18n.MsgCode = "err.importer.vault_forbidden"
	ErrImporterStackCreateFailed     i18n.MsgCode = "err.importer.stack_create_failed"
	ErrImporterEnvImportFailed       i18n.MsgCode = "err.importer.env_import_failed"
	ErrImporterCopyFailed            i18n.MsgCode = "err.importer.copy_failed"
	ErrImporterCopyNeedsStop         i18n.MsgCode = "err.importer.copy_needs_stop"
	ErrImporterRegistryFailed        i18n.MsgCode = "err.importer.registry_failed"
	ErrImporterRegistryExists        i18n.MsgCode = "err.importer.registry_exists"
	ErrImporterGitOpsFailed          i18n.MsgCode = "err.importer.gitops_failed"
	ErrImporterNoStackImporter       i18n.MsgCode = "err.importer.stack_import_unavailable"
	ErrImporterStackImportFailed     i18n.MsgCode = "err.importer.stack_import_failed"
	MsgImporterDiscarded             i18n.MsgCode = "msg.importer.discarded"
)

// importerMessages holds the six translations of the importer codes.
var importerMessages = i18n.Messages{
	i18n.EN: { //nolint:gosec // G101 reads "password" in i18n message codes; none of these is a credential
		ErrImporterArchiveCorrupt:        "The backup file is damaged or cut off",
		ErrImporterArchiveTooLarge:       "The backup unpacks to more than 1 GiB, which the import does not read",
		ErrImporterArchiveTooManyEntries: "The backup holds more than 50,000 files, which the import does not read",
		ErrImporterEntryTooLarge:         "A compose or env file is larger than 1 MiB, or the database larger than 512 MiB",
		ErrImporterUploadTooLarge:        "The upload is larger than 256 MiB",
		ErrImporterScanTimeout:           "Reading the source took too long and was stopped",
		ErrImporterPasswordRequired:      "This backup is encrypted. Enter the password it was created with",
		ErrImporterWrongPassword:         "The backup password is wrong, or the file is damaged",
		ErrImporterEncryptedStore:        "This backup holds an encrypted Portainer database (portainer.edb). Enter the content of Portainer's secret key file, or import through the Portainer API instead",
		ErrImporterWrongSecretKey:        "The Portainer secret key does not open this database",
		ErrImporterInconsistentStore:     "The backup holds both an encrypted and a plain Portainer database, so it cannot be trusted",
		ErrImporterNoDatabase:            "The file is not a Portainer backup: it holds no Portainer database",
		ErrImporterDatabaseCorrupt:       "The Portainer database in the backup could not be read",
		ErrImporterUnsupportedVersion:    "This version is not supported. The import reads Portainer 2.x, Dockge 1.x and Arcane 2.x and 3.x",
		ErrImporterToolNotFound:          "No container of this tool was found on the environment. Give its stacks folder instead",
		ErrImporterPathRefused:           "That folder may not be read: it must be an absolute path that is not the root or a system folder",
		ErrImporterTooManyStacks:         "The source holds more than 500 stacks, which one import does not take",
		ErrImporterSourceTooLarge:        "The stack files add up to more than 64 MiB, which one import does not take",
		ErrImporterPortainerUnreachable:  "Portainer could not be reached",
		ErrImporterPortainerAuth:         "Portainer refused the access token",
		ErrImporterPortainerDestination:  "That Portainer address is not allowed: use an http(s) address without credentials that is not this host or a cloud metadata address",
		ErrImporterPortainerResponse:     "Portainer answered with something the import cannot read",
		ErrImporterBadCA:                 "The CA certificate is not valid PEM",
		ErrImporterBusy:                  "Other backups are being read right now. Try again in a minute",
		ErrImporterNotFound:              "Import session not found",
		ErrImporterSessionClosed:         "This import was already applied, discarded or has expired",
		ErrImporterInvalidChoice:         "That choice is not valid for this item",
		ErrImporterForbidden:             "You may not import into that environment",
		ErrImporterScanFailed:            "The source could not be read",
		ErrImporterFailed:                "The import could not be loaded or saved",
		ErrImporterApplyFailed:           "The import could not be applied",
		ErrImporterItemBlocked:           "This item still has a blocking finding. Resolve it or skip the item",
		ErrImporterItemForbidden:         "You lack the permission this item needs on its target",
		ErrImporterVaultForbidden:        "Moving values to the vault needs secrets.manage and secrets.use on the target environment",
		ErrImporterStackCreateFailed:     "The stack could not be created",
		ErrImporterEnvImportFailed:       "The stack's environment could not be imported, so the stack was removed again",
		ErrImporterCopyFailed:            "Copying the data failed, so the stack was removed again",
		ErrImporterCopyNeedsStop:         "The old stack is still running. Stop it in the old tool before its data is copied",
		ErrImporterRegistryFailed:        "The registry could not be created",
		ErrImporterRegistryExists:        "A registry of that name already exists",
		ErrImporterGitOpsFailed:          "The GitOps source could not be created",
		ErrImporterNoStackImporter:       "No loaded plugin can take this stack type, or the chosen one is no longer installed",
		ErrImporterStackImportFailed:     "The plugin did not store the stack",
		MsgImporterDiscarded:             "Import discarded",
	},
	i18n.NL: { //nolint:gosec // G101 reads "password" in i18n message codes; none of these is a credential
		ErrImporterArchiveCorrupt:        "Het back-upbestand is beschadigd of afgekapt",
		ErrImporterArchiveTooLarge:       "De back-up pakt uit tot meer dan 1 GiB, wat de import niet leest",
		ErrImporterArchiveTooManyEntries: "De back-up bevat meer dan 50.000 bestanden, wat de import niet leest",
		ErrImporterEntryTooLarge:         "Een compose- of env-bestand is groter dan 1 MiB, of de database groter dan 512 MiB",
		ErrImporterUploadTooLarge:        "De upload is groter dan 256 MiB",
		ErrImporterScanTimeout:           "Het lezen van de bron duurde te lang en is gestopt",
		ErrImporterPasswordRequired:      "Deze back-up is versleuteld. Voer het wachtwoord in waarmee hij is gemaakt",
		ErrImporterWrongPassword:         "Het back-upwachtwoord is onjuist, of het bestand is beschadigd",
		ErrImporterEncryptedStore:        "Deze back-up bevat een versleutelde Portainer-database (portainer.edb). Voer de inhoud van het geheime sleutelbestand van Portainer in, of importeer via de Portainer-API",
		ErrImporterWrongSecretKey:        "De geheime sleutel van Portainer opent deze database niet",
		ErrImporterInconsistentStore:     "De back-up bevat zowel een versleutelde als een gewone Portainer-database en is daarom niet te vertrouwen",
		ErrImporterNoDatabase:            "Het bestand is geen Portainer-back-up: er zit geen Portainer-database in",
		ErrImporterDatabaseCorrupt:       "De Portainer-database in de back-up kon niet worden gelezen",
		ErrImporterUnsupportedVersion:    "Deze versie wordt niet ondersteund. De import leest Portainer 2.x, Dockge 1.x en Arcane 2.x en 3.x",
		ErrImporterToolNotFound:          "Er is geen container van deze tool gevonden in de omgeving. Geef in plaats daarvan de stackmap op",
		ErrImporterPathRefused:           "Die map mag niet worden gelezen: het moet een absoluut pad zijn dat niet de hoofdmap of een systeemmap is",
		ErrImporterTooManyStacks:         "De bron bevat meer dan 500 stacks, wat één import niet aankan",
		ErrImporterSourceTooLarge:        "De stackbestanden zijn samen groter dan 64 MiB, wat één import niet aankan",
		ErrImporterPortainerUnreachable:  "Portainer is niet bereikbaar",
		ErrImporterPortainerAuth:         "Portainer weigerde het toegangstoken",
		ErrImporterPortainerDestination:  "Dat Portainer-adres is niet toegestaan: gebruik een http(s)-adres zonder inloggegevens dat niet deze host of een cloud-metadata-adres is",
		ErrImporterPortainerResponse:     "Portainer antwoordde met iets wat de import niet kan lezen",
		ErrImporterBadCA:                 "Het CA-certificaat is geen geldige PEM",
		ErrImporterBusy:                  "Er worden nu andere back-ups gelezen. Probeer het over een minuut opnieuw",
		ErrImporterNotFound:              "Importsessie niet gevonden",
		ErrImporterSessionClosed:         "Deze import is al toegepast, verworpen of verlopen",
		ErrImporterInvalidChoice:         "Die keuze is niet geldig voor dit item",
		ErrImporterForbidden:             "U mag niet naar die omgeving importeren",
		ErrImporterScanFailed:            "De bron kon niet worden gelezen",
		ErrImporterFailed:                "De import kon niet worden geladen of opgeslagen",
		ErrImporterApplyFailed:           "De import kon niet worden toegepast",
		ErrImporterItemBlocked:           "Dit item heeft nog een blokkerende bevinding. Los die op of sla het item over",
		ErrImporterItemForbidden:         "U mist de toestemming die dit item op zijn doel nodig heeft",
		ErrImporterVaultForbidden:        "Waarden naar de kluis verplaatsen vereist secrets.manage en secrets.use op de doelomgeving",
		ErrImporterStackCreateFailed:     "De stack kon niet worden aangemaakt",
		ErrImporterEnvImportFailed:       "De omgeving van de stack kon niet worden geïmporteerd, daarom is de stack weer verwijderd",
		ErrImporterCopyFailed:            "Het kopiëren van de gegevens mislukte, daarom is de stack weer verwijderd",
		ErrImporterCopyNeedsStop:         "De oude stack draait nog. Stop hem in de oude tool voordat de gegevens worden gekopieerd",
		ErrImporterRegistryFailed:        "Het register kon niet worden aangemaakt",
		ErrImporterRegistryExists:        "Er bestaat al een register met die naam",
		ErrImporterGitOpsFailed:          "De GitOps-bron kon niet worden aangemaakt",
		ErrImporterNoStackImporter:       "Geen geladen plug-in kan dit stacktype opnemen, of de gekozen plug-in is niet meer geïnstalleerd",
		ErrImporterStackImportFailed:     "De plug-in heeft de stack niet opgeslagen",
		MsgImporterDiscarded:             "Import verworpen",
	},
	i18n.DE: { //nolint:gosec // G101 reads "password" in i18n message codes; none of these is a credential
		ErrImporterArchiveCorrupt:        "Die Sicherungsdatei ist beschädigt oder abgeschnitten",
		ErrImporterArchiveTooLarge:       "Die Sicherung entpackt sich auf mehr als 1 GiB, was der Import nicht liest",
		ErrImporterArchiveTooManyEntries: "Die Sicherung enthält mehr als 50.000 Dateien, was der Import nicht liest",
		ErrImporterEntryTooLarge:         "Eine Compose- oder Env-Datei ist größer als 1 MiB oder die Datenbank größer als 512 MiB",
		ErrImporterUploadTooLarge:        "Der Upload ist größer als 256 MiB",
		ErrImporterScanTimeout:           "Das Lesen der Quelle dauerte zu lange und wurde abgebrochen",
		ErrImporterPasswordRequired:      "Diese Sicherung ist verschlüsselt. Geben Sie das Passwort ein, mit dem sie erstellt wurde",
		ErrImporterWrongPassword:         "Das Sicherungspasswort ist falsch oder die Datei ist beschädigt",
		ErrImporterEncryptedStore:        "Diese Sicherung enthält eine verschlüsselte Portainer-Datenbank (portainer.edb). Geben Sie den Inhalt der geheimen Schlüsseldatei von Portainer ein oder importieren Sie stattdessen über die Portainer-API",
		ErrImporterWrongSecretKey:        "Der geheime Schlüssel von Portainer öffnet diese Datenbank nicht",
		ErrImporterInconsistentStore:     "Die Sicherung enthält eine verschlüsselte und eine unverschlüsselte Portainer-Datenbank und ist daher nicht vertrauenswürdig",
		ErrImporterNoDatabase:            "Die Datei ist keine Portainer-Sicherung: Sie enthält keine Portainer-Datenbank",
		ErrImporterDatabaseCorrupt:       "Die Portainer-Datenbank in der Sicherung konnte nicht gelesen werden",
		ErrImporterUnsupportedVersion:    "Diese Version wird nicht unterstützt. Der Import liest Portainer 2.x, Dockge 1.x sowie Arcane 2.x und 3.x",
		ErrImporterToolNotFound:          "In der Umgebung wurde kein Container dieses Werkzeugs gefunden. Geben Sie stattdessen seinen Stack-Ordner an",
		ErrImporterPathRefused:           "Dieser Ordner darf nicht gelesen werden: Er muss ein absoluter Pfad sein, der weder das Stammverzeichnis noch ein Systemordner ist",
		ErrImporterTooManyStacks:         "Die Quelle enthält mehr als 500 Stacks, was ein Import nicht aufnimmt",
		ErrImporterSourceTooLarge:        "Die Stack-Dateien sind zusammen größer als 64 MiB, was ein Import nicht aufnimmt",
		ErrImporterPortainerUnreachable:  "Portainer ist nicht erreichbar",
		ErrImporterPortainerAuth:         "Portainer hat das Zugriffstoken abgelehnt",
		ErrImporterPortainerDestination:  "Diese Portainer-Adresse ist nicht erlaubt: Verwenden Sie eine http(s)-Adresse ohne Zugangsdaten, die weder dieser Host noch eine Cloud-Metadatenadresse ist",
		ErrImporterPortainerResponse:     "Portainer hat etwas geantwortet, das der Import nicht lesen kann",
		ErrImporterBadCA:                 "Das CA-Zertifikat ist kein gültiges PEM",
		ErrImporterBusy:                  "Gerade werden andere Sicherungen gelesen. Versuchen Sie es in einer Minute erneut",
		ErrImporterNotFound:              "Importsitzung nicht gefunden",
		ErrImporterSessionClosed:         "Dieser Import wurde bereits angewendet, verworfen oder ist abgelaufen",
		ErrImporterInvalidChoice:         "Diese Auswahl ist für diesen Eintrag nicht gültig",
		ErrImporterForbidden:             "Sie dürfen nicht in diese Umgebung importieren",
		ErrImporterScanFailed:            "Die Quelle konnte nicht gelesen werden",
		ErrImporterFailed:                "Der Import konnte nicht geladen oder gespeichert werden",
		ErrImporterApplyFailed:           "Der Import konnte nicht angewendet werden",
		ErrImporterItemBlocked:           "Dieser Eintrag hat noch einen blockierenden Befund. Beheben Sie ihn oder überspringen Sie den Eintrag",
		ErrImporterItemForbidden:         "Ihnen fehlt die Berechtigung, die dieser Eintrag an seinem Ziel benötigt",
		ErrImporterVaultForbidden:        "Werte in den Tresor zu verschieben erfordert secrets.manage und secrets.use in der Zielumgebung",
		ErrImporterStackCreateFailed:     "Der Stack konnte nicht angelegt werden",
		ErrImporterEnvImportFailed:       "Die Umgebung des Stacks konnte nicht importiert werden, daher wurde der Stack wieder entfernt",
		ErrImporterCopyFailed:            "Das Kopieren der Daten ist fehlgeschlagen, daher wurde der Stack wieder entfernt",
		ErrImporterCopyNeedsStop:         "Der alte Stack läuft noch. Stoppen Sie ihn im alten Werkzeug, bevor seine Daten kopiert werden",
		ErrImporterRegistryFailed:        "Die Registry konnte nicht angelegt werden",
		ErrImporterRegistryExists:        "Eine Registry mit diesem Namen existiert bereits",
		ErrImporterGitOpsFailed:          "Die GitOps-Quelle konnte nicht angelegt werden",
		ErrImporterNoStackImporter:       "Kein geladenes Plugin kann diesen Stack-Typ aufnehmen, oder das gewählte ist nicht mehr installiert",
		ErrImporterStackImportFailed:     "Das Plugin hat den Stack nicht gespeichert",
		MsgImporterDiscarded:             "Import verworfen",
	},
	i18n.ES: { //nolint:gosec // G101 reads "password" in i18n message codes; none of these is a credential
		ErrImporterArchiveCorrupt:        "El archivo de copia de seguridad está dañado o incompleto",
		ErrImporterArchiveTooLarge:       "La copia de seguridad se descomprime en más de 1 GiB, que la importación no lee",
		ErrImporterArchiveTooManyEntries: "La copia de seguridad contiene más de 50.000 archivos, que la importación no lee",
		ErrImporterEntryTooLarge:         "Un archivo compose o env supera 1 MiB, o la base de datos supera 512 MiB",
		ErrImporterUploadTooLarge:        "La subida supera 256 MiB",
		ErrImporterScanTimeout:           "Leer el origen tardó demasiado y se detuvo",
		ErrImporterPasswordRequired:      "Esta copia de seguridad está cifrada. Introduzca la contraseña con la que se creó",
		ErrImporterWrongPassword:         "La contraseña de la copia de seguridad es incorrecta o el archivo está dañado",
		ErrImporterEncryptedStore:        "Esta copia de seguridad contiene una base de datos de Portainer cifrada (portainer.edb). Introduzca el contenido del archivo de clave secreta de Portainer, o importe mediante la API de Portainer",
		ErrImporterWrongSecretKey:        "La clave secreta de Portainer no abre esta base de datos",
		ErrImporterInconsistentStore:     "La copia de seguridad contiene una base de datos de Portainer cifrada y otra sin cifrar, por lo que no es fiable",
		ErrImporterNoDatabase:            "El archivo no es una copia de seguridad de Portainer: no contiene ninguna base de datos de Portainer",
		ErrImporterDatabaseCorrupt:       "No se pudo leer la base de datos de Portainer de la copia de seguridad",
		ErrImporterUnsupportedVersion:    "Esta versión no es compatible. La importación lee Portainer 2.x, Dockge 1.x y Arcane 2.x y 3.x",
		ErrImporterToolNotFound:          "No se encontró ningún contenedor de esta herramienta en el entorno. Indique su carpeta de stacks",
		ErrImporterPathRefused:           "Esa carpeta no se puede leer: debe ser una ruta absoluta que no sea la raíz ni una carpeta del sistema",
		ErrImporterTooManyStacks:         "El origen contiene más de 500 stacks, más de lo que admite una importación",
		ErrImporterSourceTooLarge:        "Los archivos de los stacks suman más de 64 MiB, más de lo que admite una importación",
		ErrImporterPortainerUnreachable:  "No se pudo conectar con Portainer",
		ErrImporterPortainerAuth:         "Portainer rechazó el token de acceso",
		ErrImporterPortainerDestination:  "Esa dirección de Portainer no está permitida: use una dirección http(s) sin credenciales que no sea este host ni una dirección de metadatos de la nube",
		ErrImporterPortainerResponse:     "Portainer respondió con algo que la importación no puede leer",
		ErrImporterBadCA:                 "El certificado de la CA no es un PEM válido",
		ErrImporterBusy:                  "Ahora se están leyendo otras copias de seguridad. Vuelva a intentarlo en un minuto",
		ErrImporterNotFound:              "Sesión de importación no encontrada",
		ErrImporterSessionClosed:         "Esta importación ya se aplicó, se descartó o ha caducado",
		ErrImporterInvalidChoice:         "Esa elección no es válida para este elemento",
		ErrImporterForbidden:             "No puede importar en ese entorno",
		ErrImporterScanFailed:            "No se pudo leer el origen",
		ErrImporterFailed:                "No se pudo cargar o guardar la importación",
		ErrImporterApplyFailed:           "No se pudo aplicar la importación",
		ErrImporterItemBlocked:           "Este elemento aún tiene un hallazgo bloqueante. Resuélvalo u omita el elemento",
		ErrImporterItemForbidden:         "Le falta el permiso que este elemento necesita en su destino",
		ErrImporterVaultForbidden:        "Mover valores a la bóveda requiere secrets.manage y secrets.use en el entorno de destino",
		ErrImporterStackCreateFailed:     "No se pudo crear el stack",
		ErrImporterEnvImportFailed:       "No se pudo importar el entorno del stack, así que el stack se eliminó de nuevo",
		ErrImporterCopyFailed:            "La copia de los datos falló, así que el stack se eliminó de nuevo",
		ErrImporterCopyNeedsStop:         "El stack antiguo sigue en ejecución. Deténgalo en la herramienta antigua antes de copiar sus datos",
		ErrImporterRegistryFailed:        "No se pudo crear el registro",
		ErrImporterRegistryExists:        "Ya existe un registro con ese nombre",
		ErrImporterGitOpsFailed:          "No se pudo crear el origen GitOps",
		ErrImporterNoStackImporter:       "Ningún plugin cargado puede recibir este tipo de stack, o el elegido ya no está instalado",
		ErrImporterStackImportFailed:     "El plugin no guardó la stack",
		MsgImporterDiscarded:             "Importación descartada",
	},
	i18n.FR: { //nolint:gosec // G101 reads "password" in i18n message codes; none of these is a credential
		ErrImporterArchiveCorrupt:        "Le fichier de sauvegarde est endommagé ou tronqué",
		ErrImporterArchiveTooLarge:       "La sauvegarde se décompresse en plus de 1 Gio, ce que l'import ne lit pas",
		ErrImporterArchiveTooManyEntries: "La sauvegarde contient plus de 50 000 fichiers, ce que l'import ne lit pas",
		ErrImporterEntryTooLarge:         "Un fichier compose ou env dépasse 1 Mio, ou la base de données dépasse 512 Mio",
		ErrImporterUploadTooLarge:        "Le téléversement dépasse 256 Mio",
		ErrImporterScanTimeout:           "La lecture de la source a pris trop de temps et a été arrêtée",
		ErrImporterPasswordRequired:      "Cette sauvegarde est chiffrée. Saisissez le mot de passe avec lequel elle a été créée",
		ErrImporterWrongPassword:         "Le mot de passe de la sauvegarde est incorrect, ou le fichier est endommagé",
		ErrImporterEncryptedStore:        "Cette sauvegarde contient une base de données Portainer chiffrée (portainer.edb). Saisissez le contenu du fichier de clé secrète de Portainer, ou importez plutôt via l'API Portainer",
		ErrImporterWrongSecretKey:        "La clé secrète de Portainer n'ouvre pas cette base de données",
		ErrImporterInconsistentStore:     "La sauvegarde contient à la fois une base de données Portainer chiffrée et une non chiffrée, elle n'est donc pas fiable",
		ErrImporterNoDatabase:            "Le fichier n'est pas une sauvegarde Portainer : il ne contient aucune base de données Portainer",
		ErrImporterDatabaseCorrupt:       "La base de données Portainer de la sauvegarde n'a pas pu être lue",
		ErrImporterUnsupportedVersion:    "Cette version n'est pas prise en charge. L'import lit Portainer 2.x, Dockge 1.x et Arcane 2.x et 3.x",
		ErrImporterToolNotFound:          "Aucun conteneur de cet outil n'a été trouvé dans l'environnement. Indiquez plutôt son dossier de piles",
		ErrImporterPathRefused:           "Ce dossier ne peut pas être lu : il doit s'agir d'un chemin absolu qui n'est ni la racine ni un dossier système",
		ErrImporterTooManyStacks:         "La source contient plus de 500 piles, ce qu'un import n'accepte pas",
		ErrImporterSourceTooLarge:        "Les fichiers des piles dépassent 64 Mio au total, ce qu'un import n'accepte pas",
		ErrImporterPortainerUnreachable:  "Portainer est injoignable",
		ErrImporterPortainerAuth:         "Portainer a refusé le jeton d'accès",
		ErrImporterPortainerDestination:  "Cette adresse Portainer n'est pas autorisée : utilisez une adresse http(s) sans identifiants qui n'est ni cet hôte ni une adresse de métadonnées cloud",
		ErrImporterPortainerResponse:     "Portainer a répondu quelque chose que l'import ne sait pas lire",
		ErrImporterBadCA:                 "Le certificat de l'AC n'est pas un PEM valide",
		ErrImporterBusy:                  "D'autres sauvegardes sont en cours de lecture. Réessayez dans une minute",
		ErrImporterNotFound:              "Session d'import introuvable",
		ErrImporterSessionClosed:         "Cet import a déjà été appliqué, abandonné ou a expiré",
		ErrImporterInvalidChoice:         "Ce choix n'est pas valide pour cet élément",
		ErrImporterForbidden:             "Vous ne pouvez pas importer dans cet environnement",
		ErrImporterScanFailed:            "La source n'a pas pu être lue",
		ErrImporterFailed:                "L'import n'a pas pu être chargé ou enregistré",
		ErrImporterApplyFailed:           "L'import n'a pas pu être appliqué",
		ErrImporterItemBlocked:           "Cet élément a encore un constat bloquant. Résolvez-le ou ignorez l'élément",
		ErrImporterItemForbidden:         "Il vous manque l'autorisation dont cet élément a besoin sur sa cible",
		ErrImporterVaultForbidden:        "Déplacer des valeurs vers le coffre nécessite secrets.manage et secrets.use sur l'environnement cible",
		ErrImporterStackCreateFailed:     "La pile n'a pas pu être créée",
		ErrImporterEnvImportFailed:       "L'environnement de la pile n'a pas pu être importé, la pile a donc été supprimée",
		ErrImporterCopyFailed:            "La copie des données a échoué, la pile a donc été supprimée",
		ErrImporterCopyNeedsStop:         "L'ancienne pile tourne encore. Arrêtez-la dans l'ancien outil avant de copier ses données",
		ErrImporterRegistryFailed:        "Le registre n'a pas pu être créé",
		ErrImporterRegistryExists:        "Un registre de ce nom existe déjà",
		ErrImporterGitOpsFailed:          "La source GitOps n'a pas pu être créée",
		ErrImporterNoStackImporter:       "Aucun plugin chargé ne peut recevoir ce type de stack, ou celui choisi n'est plus installé",
		ErrImporterStackImportFailed:     "Le plugin n'a pas enregistré la stack",
		MsgImporterDiscarded:             "Import abandonné",
	},
	i18n.PT: { //nolint:gosec // G101 reads "password" in i18n message codes; none of these is a credential
		ErrImporterArchiveCorrupt:        "O ficheiro de cópia de segurança está danificado ou incompleto",
		ErrImporterArchiveTooLarge:       "A cópia de segurança descomprime para mais de 1 GiB, o que a importação não lê",
		ErrImporterArchiveTooManyEntries: "A cópia de segurança contém mais de 50 000 ficheiros, o que a importação não lê",
		ErrImporterEntryTooLarge:         "Um ficheiro compose ou env tem mais de 1 MiB, ou a base de dados mais de 512 MiB",
		ErrImporterUploadTooLarge:        "O carregamento tem mais de 256 MiB",
		ErrImporterScanTimeout:           "A leitura da origem demorou demasiado e foi interrompida",
		ErrImporterPasswordRequired:      "Esta cópia de segurança está cifrada. Introduza a palavra-passe com que foi criada",
		ErrImporterWrongPassword:         "A palavra-passe da cópia de segurança está errada ou o ficheiro está danificado",
		ErrImporterEncryptedStore:        "Esta cópia de segurança contém uma base de dados do Portainer cifrada (portainer.edb). Introduza o conteúdo do ficheiro de chave secreta do Portainer, ou importe através da API do Portainer",
		ErrImporterWrongSecretKey:        "A chave secreta do Portainer não abre esta base de dados",
		ErrImporterInconsistentStore:     "A cópia de segurança contém uma base de dados do Portainer cifrada e outra não cifrada, por isso não é fiável",
		ErrImporterNoDatabase:            "O ficheiro não é uma cópia de segurança do Portainer: não contém nenhuma base de dados do Portainer",
		ErrImporterDatabaseCorrupt:       "Não foi possível ler a base de dados do Portainer na cópia de segurança",
		ErrImporterUnsupportedVersion:    "Esta versão não é suportada. A importação lê Portainer 2.x, Dockge 1.x e Arcane 2.x e 3.x",
		ErrImporterToolNotFound:          "Não foi encontrado nenhum contentor desta ferramenta no ambiente. Indique a pasta das stacks",
		ErrImporterPathRefused:           "Essa pasta não pode ser lida: tem de ser um caminho absoluto que não seja a raiz nem uma pasta do sistema",
		ErrImporterTooManyStacks:         "A origem contém mais de 500 stacks, mais do que uma importação aceita",
		ErrImporterSourceTooLarge:        "Os ficheiros das stacks somam mais de 64 MiB, mais do que uma importação aceita",
		ErrImporterPortainerUnreachable:  "Não foi possível contactar o Portainer",
		ErrImporterPortainerAuth:         "O Portainer recusou o token de acesso",
		ErrImporterPortainerDestination:  "Esse endereço do Portainer não é permitido: use um endereço http(s) sem credenciais que não seja este anfitrião nem um endereço de metadados da nuvem",
		ErrImporterPortainerResponse:     "O Portainer respondeu com algo que a importação não consegue ler",
		ErrImporterBadCA:                 "O certificado da CA não é um PEM válido",
		ErrImporterBusy:                  "Estão a ser lidas outras cópias de segurança. Tente de novo dentro de um minuto",
		ErrImporterNotFound:              "Sessão de importação não encontrada",
		ErrImporterSessionClosed:         "Esta importação já foi aplicada, descartada ou expirou",
		ErrImporterInvalidChoice:         "Essa escolha não é válida para este item",
		ErrImporterForbidden:             "Não pode importar para esse ambiente",
		ErrImporterScanFailed:            "Não foi possível ler a origem",
		ErrImporterFailed:                "Não foi possível carregar ou guardar a importação",
		ErrImporterApplyFailed:           "Não foi possível aplicar a importação",
		ErrImporterItemBlocked:           "Este item ainda tem uma constatação bloqueante. Resolva-a ou ignore o item",
		ErrImporterItemForbidden:         "Falta-lhe a permissão de que este item precisa no seu destino",
		ErrImporterVaultForbidden:        "Mover valores para o cofre requer secrets.manage e secrets.use no ambiente de destino",
		ErrImporterStackCreateFailed:     "Não foi possível criar a stack",
		ErrImporterEnvImportFailed:       "Não foi possível importar o ambiente da stack, por isso a stack foi removida de novo",
		ErrImporterCopyFailed:            "A cópia dos dados falhou, por isso a stack foi removida de novo",
		ErrImporterCopyNeedsStop:         "A stack antiga ainda está em execução. Pare-a na ferramenta antiga antes de copiar os dados",
		ErrImporterRegistryFailed:        "Não foi possível criar o registo",
		ErrImporterRegistryExists:        "Já existe um registo com esse nome",
		ErrImporterGitOpsFailed:          "Não foi possível criar a origem GitOps",
		ErrImporterNoStackImporter:       "Nenhum plugin carregado consegue receber este tipo de stack, ou o escolhido já não está instalado",
		ErrImporterStackImportFailed:     "O plugin não guardou a stack",
		MsgImporterDiscarded:             "Importação descartada",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("importer", importerMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
