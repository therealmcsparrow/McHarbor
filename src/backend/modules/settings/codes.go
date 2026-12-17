// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package settings

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrSettingsNoSettings            i18n.MsgCode = "err.settings.no_settings"
	ErrSettingsTLSInvalid            i18n.MsgCode = "err.settings.tls_invalid"
	ErrSettingsTLSPairReq            i18n.MsgCode = "err.settings.tls_pair_required"
	ErrSettingsTLSRegenerate         i18n.MsgCode = "err.settings.tls_regenerate"
	ErrSettingsTLSRegenUserCert      i18n.MsgCode = "err.settings.tls_regen_user_cert"
	ErrSettingsTLSNoCA               i18n.MsgCode = "err.settings.tls_no_ca"
	ErrSettingsTLSPFXPassword        i18n.MsgCode = "err.settings.tls_pfx_password"
	ErrSettingsTLSFileUnknown        i18n.MsgCode = "err.settings.tls_file_unknown"
	ErrSettingsTLSFileTooLarge       i18n.MsgCode = "err.settings.tls_file_too_large"
	ErrSettingsTLSKeyEncrypted       i18n.MsgCode = "err.settings.tls_key_encrypted"
	ErrSettingsTLSKeyMismatch        i18n.MsgCode = "err.settings.tls_key_mismatch"
	ErrSettingsTLSChainMismatch      i18n.MsgCode = "err.settings.tls_chain_mismatch"
	ErrSettingsTLSChainFetch         i18n.MsgCode = "err.settings.tls_chain_fetch"
	ErrSettingsTLSNoUploadedCert     i18n.MsgCode = "err.settings.tls_no_uploaded_cert"
	ErrSettingsBackupKeyInvalid      i18n.MsgCode = "err.settings.backup_key_invalid"
	ErrSettingsComposeProjectMissing i18n.MsgCode = "err.settings.compose_project_missing"
	ErrSettingsIdleTimeoutInvalid    i18n.MsgCode = "err.settings.idle_timeout_invalid"
	ErrSettingsMFARequirementInvalid i18n.MsgCode = "err.settings.mfa_requirement_invalid"
	ErrSettingsSignInHistoryInvalid  i18n.MsgCode = "err.settings.signin_history_invalid"
	MsgAgentSettingsUpdated          i18n.MsgCode = "msg.agent_settings.updated"
	ErrAgentSettingsInvalid          i18n.MsgCode = "err.agent_settings.invalid"
	ErrRetentionSettingsInvalid      i18n.MsgCode = "err.retention_settings.invalid"
	MsgRetentionSettingsUpdated      i18n.MsgCode = "msg.retention_settings.updated"
	ErrToastSettingsInvalid          i18n.MsgCode = "err.toast_settings.invalid"
	MsgToastSettingsUpdated          i18n.MsgCode = "msg.toast_settings.updated"
	ErrAppearanceSettingsInvalid     i18n.MsgCode = "err.appearance_settings.invalid"
	MsgAppearanceSettingsUpdated     i18n.MsgCode = "msg.appearance_settings.updated"
	ErrBrandingInvalid               i18n.MsgCode = "err.branding.invalid"
	MsgBrandingUpdated               i18n.MsgCode = "msg.branding.updated"
	ErrScannerSettingsInvalid        i18n.MsgCode = "err.scanner.settings_invalid"
	MsgScannerSettingsUpdated        i18n.MsgCode = "msg.scanner.settings_updated"
)

// settingsMessages holds the six translations of every code above.
var settingsMessages = i18n.Messages{
	i18n.EN: {
		ErrSettingsNoSettings:            "No settings provided",
		ErrSettingsTLSInvalid:            "Invalid certificate or private key",
		ErrSettingsTLSPairReq:            "Both certificate and key must be provided together",
		ErrSettingsTLSRegenerate:         "Failed to regenerate the TLS certificate",
		ErrSettingsTLSRegenUserCert:      "A user-supplied certificate cannot be regenerated",
		ErrSettingsTLSNoCA:               "No local root certificate authority is available",
		ErrSettingsTLSPFXPassword:        "The PFX password is incorrect",
		ErrSettingsTLSFileUnknown:        "The file is not a certificate, private key or PFX bundle",
		ErrSettingsTLSFileTooLarge:       "The certificate file is larger than 1 MiB",
		ErrSettingsTLSKeyEncrypted:       "The private key is password-protected; export it without a password or upload the PFX instead",
		ErrSettingsTLSKeyMismatch:        "The private key does not belong to any of the certificates",
		ErrSettingsTLSChainMismatch:      "An intermediate certificate does not belong to this certificate's chain",
		ErrSettingsTLSChainFetch:         "The intermediate certificate could not be downloaded; upload it in the Intermediate chain field",
		ErrSettingsTLSNoUploadedCert:     "No uploaded certificate is installed",
		ErrSettingsBackupKeyInvalid:      "Backup key must be a base64-encoded 32-byte value",
		ErrSettingsComposeProjectMissing: "McHarbor compose project path was not found; the mcharbor_backup_key install requires the Compose labels",
		ErrSettingsIdleTimeoutInvalid:    "Automatic sign-out must be 0 (off) or between 60 and 86400 seconds",
		ErrSettingsMFARequirementInvalid: "Two-factor requirement must be off, admins or all",
		ErrSettingsSignInHistoryInvalid:  "Sign-in history must be kept between 7 and 365 days",
		MsgAgentSettingsUpdated:          "Agent settings updated",
		ErrAgentSettingsInvalid:          "Invalid agent settings",
		ErrRetentionSettingsInvalid:      "Invalid retention settings",
		MsgRetentionSettingsUpdated:      "Retention settings updated",
		ErrToastSettingsInvalid:          "Invalid notification settings",
		MsgToastSettingsUpdated:          "Notification settings updated",
		ErrAppearanceSettingsInvalid:     "Invalid appearance settings",
		MsgAppearanceSettingsUpdated:     "Appearance settings updated",
		ErrBrandingInvalid:               "Invalid logo image",
		MsgBrandingUpdated:               "Custom logo updated",
		ErrScannerSettingsInvalid:        "Invalid scanner settings",
		MsgScannerSettingsUpdated:        "Scanner settings updated",
	},
	i18n.NL: { //nolint:gosec // G101: translated text naming a PFX password, not a credential
		ErrSettingsNoSettings:            "Geen instellingen opgegeven",
		ErrSettingsTLSInvalid:            "Ongeldig certificaat of priv\u00e9sleutel",
		ErrSettingsTLSPairReq:            "Certificaat en sleutel moeten samen worden opgegeven",
		ErrSettingsTLSRegenerate:         "Opnieuw genereren van het TLS-certificaat mislukt",
		ErrSettingsTLSRegenUserCert:      "Een door de gebruiker aangeleverd certificaat kan niet opnieuw worden gegenereerd",
		ErrSettingsTLSNoCA:               "Geen lokale root-certificeringsinstantie beschikbaar",
		ErrSettingsTLSPFXPassword:        "Het PFX-wachtwoord is onjuist",
		ErrSettingsTLSFileUnknown:        "Het bestand is geen certificaat, privésleutel of PFX-bundel",
		ErrSettingsTLSFileTooLarge:       "Het certificaatbestand is groter dan 1 MiB",
		ErrSettingsTLSKeyEncrypted:       "De privésleutel is met een wachtwoord beveiligd; exporteer hem zonder wachtwoord of upload de PFX",
		ErrSettingsTLSKeyMismatch:        "De privésleutel hoort bij geen van de certificaten",
		ErrSettingsTLSChainMismatch:      "Een tussencertificaat hoort niet bij de keten van dit certificaat",
		ErrSettingsTLSChainFetch:         "Het tussencertificaat kon niet worden gedownload; upload het in het veld Tussenketen",
		ErrSettingsTLSNoUploadedCert:     "Er is geen geüpload certificaat geïnstalleerd",
		ErrSettingsBackupKeyInvalid:      "Back-upsleutel moet een base64-gecodeerde 32-byte waarde zijn",
		ErrSettingsComposeProjectMissing: "McHarbor compose-projectpad is niet gevonden; de installatie van mcharbor_backup_key vereist de Compose-labels",
		ErrSettingsIdleTimeoutInvalid:    "Automatisch afmelden moet 0 (uit) zijn of tussen 60 en 86400 seconden liggen",
		ErrSettingsMFARequirementInvalid: "Tweefactorvereiste moet off, admins of all zijn",
		ErrSettingsSignInHistoryInvalid:  "De aanmeldgeschiedenis moet tussen 7 en 365 dagen bewaard worden",
		MsgAgentSettingsUpdated:          "Agent-instellingen bijgewerkt",
		ErrAgentSettingsInvalid:          "Ongeldige agent-instellingen",
		ErrRetentionSettingsInvalid:      "Ongeldige bewaarinstellingen",
		MsgRetentionSettingsUpdated:      "Bewaarinstellingen bijgewerkt",
		ErrToastSettingsInvalid:          "Ongeldige meldingsinstellingen",
		MsgToastSettingsUpdated:          "Meldingsinstellingen bijgewerkt",
		ErrAppearanceSettingsInvalid:     "Ongeldige weergave-instellingen",
		MsgAppearanceSettingsUpdated:     "Weergave-instellingen bijgewerkt",
		ErrBrandingInvalid:               "Ongeldige logoafbeelding",
		MsgBrandingUpdated:               "Aangepast logo bijgewerkt",
		ErrScannerSettingsInvalid:        "Ongeldige scannerinstellingen",
		MsgScannerSettingsUpdated:        "Scannerinstellingen bijgewerkt",
	},
	i18n.DE: { //nolint:gosec // G101: translated text naming a PFX password, not a credential
		ErrSettingsNoSettings:            "Keine Einstellungen angegeben",
		ErrSettingsTLSInvalid:            "Ung\u00fcltiges Zertifikat oder privater Schl\u00fcssel",
		ErrSettingsTLSPairReq:            "Zertifikat und Schl\u00fcssel m\u00fcssen zusammen angegeben werden",
		ErrSettingsTLSRegenerate:         "Neuerstellen des TLS-Zertifikats fehlgeschlagen",
		ErrSettingsTLSRegenUserCert:      "Ein selbst bereitgestelltes Zertifikat kann nicht neu erstellt werden",
		ErrSettingsTLSNoCA:               "Keine lokale Stammzertifizierungsstelle verfügbar",
		ErrSettingsTLSPFXPassword:        "Das PFX-Passwort ist falsch",
		ErrSettingsTLSFileUnknown:        "Die Datei ist kein Zertifikat, privater Schlüssel oder PFX-Bundle",
		ErrSettingsTLSFileTooLarge:       "Die Zertifikatsdatei ist größer als 1 MiB",
		ErrSettingsTLSKeyEncrypted:       "Der private Schlüssel ist passwortgeschützt; exportieren Sie ihn ohne Passwort oder laden Sie die PFX hoch",
		ErrSettingsTLSKeyMismatch:        "Der private Schlüssel gehört zu keinem der Zertifikate",
		ErrSettingsTLSChainMismatch:      "Ein Zwischenzertifikat gehört nicht zur Kette dieses Zertifikats",
		ErrSettingsTLSChainFetch:         "Das Zwischenzertifikat konnte nicht heruntergeladen werden; laden Sie es im Feld Zwischenkette hoch",
		ErrSettingsTLSNoUploadedCert:     "Es ist kein hochgeladenes Zertifikat installiert",
		ErrSettingsBackupKeyInvalid:      "Backup-Schlüssel muss ein Base64-codierter 32-Byte-Wert sein",
		ErrSettingsComposeProjectMissing: "McHarbor-Compose-Projektpfad wurde nicht gefunden; die Installation von mcharbor_backup_key erfordert die Compose-Labels",
		ErrSettingsIdleTimeoutInvalid:    "Automatische Abmeldung muss 0 (aus) oder zwischen 60 und 86400 Sekunden betragen",
		ErrSettingsMFARequirementInvalid: "Die Zwei-Faktor-Pflicht muss off, admins oder all sein",
		ErrSettingsSignInHistoryInvalid:  "Der Anmeldeverlauf muss zwischen 7 und 365 Tagen aufbewahrt werden",
		MsgAgentSettingsUpdated:          "Agent-Einstellungen aktualisiert",
		ErrAgentSettingsInvalid:          "Ungültige Agent-Einstellungen",
		ErrRetentionSettingsInvalid:      "Ungültige Aufbewahrungseinstellungen",
		MsgRetentionSettingsUpdated:      "Aufbewahrungseinstellungen aktualisiert",
		ErrToastSettingsInvalid:          "Ungültige Benachrichtigungseinstellungen",
		MsgToastSettingsUpdated:          "Benachrichtigungseinstellungen aktualisiert",
		ErrAppearanceSettingsInvalid:     "Ungültige Darstellungseinstellungen",
		MsgAppearanceSettingsUpdated:     "Darstellungseinstellungen aktualisiert",
		ErrBrandingInvalid:               "Ungültiges Logobild",
		MsgBrandingUpdated:               "Eigenes Logo aktualisiert",
		ErrScannerSettingsInvalid:        "Ungültige Scanner-Einstellungen",
		MsgScannerSettingsUpdated:        "Scanner-Einstellungen aktualisiert",
	},
	i18n.ES: { //nolint:gosec // G101: translated text naming a PFX password, not a credential
		ErrSettingsNoSettings:            "No se proporcionan configuraciones",
		ErrSettingsTLSInvalid:            "Certificado o clave privada no válida",
		ErrSettingsTLSPairReq:            "Tanto el certificado como la clave deben proporcionarse juntos.",
		ErrSettingsTLSRegenerate:         "No se pudo regenerar el certificado TLS",
		ErrSettingsTLSRegenUserCert:      "No se puede regenerar un certificado proporcionado por el usuario",
		ErrSettingsTLSNoCA:               "No hay ninguna autoridad de certificación raíz local disponible",
		ErrSettingsTLSPFXPassword:        "La contraseña del PFX es incorrecta",
		ErrSettingsTLSFileUnknown:        "El archivo no es un certificado, una clave privada ni un paquete PFX",
		ErrSettingsTLSFileTooLarge:       "El archivo del certificado supera 1 MiB",
		ErrSettingsTLSKeyEncrypted:       "La clave privada está protegida con contraseña; expórtela sin contraseña o suba el PFX",
		ErrSettingsTLSKeyMismatch:        "La clave privada no corresponde a ninguno de los certificados",
		ErrSettingsTLSChainMismatch:      "Un certificado intermedio no pertenece a la cadena de este certificado",
		ErrSettingsTLSChainFetch:         "No se pudo descargar el certificado intermedio; súbalo en el campo Cadena intermedia",
		ErrSettingsTLSNoUploadedCert:     "No hay ningún certificado subido instalado",
		ErrSettingsBackupKeyInvalid:      "La clave de copia de seguridad debe ser un valor base64 de 32 bytes",
		ErrSettingsComposeProjectMissing: "No se encontró la ruta del proyecto Compose de McHarbor; la instalación de mcharbor_backup_key requiere las etiquetas de Compose",
		ErrSettingsIdleTimeoutInvalid:    "El cierre de sesión automático debe ser 0 (desactivado) o estar entre 60 y 86400 segundos",
		ErrSettingsMFARequirementInvalid: "El requisito de dos factores debe ser off, admins o all",
		ErrSettingsSignInHistoryInvalid:  "El historial de inicios de sesión debe conservarse entre 7 y 365 días",
		MsgAgentSettingsUpdated:          "Configuración del agente actualizada",
		ErrAgentSettingsInvalid:          "Configuración de agente no válida",
		ErrRetentionSettingsInvalid:      "Configuración de retención no válida",
		MsgRetentionSettingsUpdated:      "Configuración de retención actualizada",
		ErrToastSettingsInvalid:          "Configuración de notificaciones no válida",
		MsgToastSettingsUpdated:          "Configuración de notificaciones actualizada",
		ErrAppearanceSettingsInvalid:     "Configuración de apariencia no válida",
		MsgAppearanceSettingsUpdated:     "Configuración de apariencia actualizada",
		ErrBrandingInvalid:               "Imagen de logotipo no válida",
		MsgBrandingUpdated:               "Logotipo personalizado actualizado",
		ErrScannerSettingsInvalid:        "Configuración del escáner no válida",
		MsgScannerSettingsUpdated:        "Configuración del escáner actualizada",
	},
	i18n.FR: { //nolint:gosec // G101: translated text naming a PFX password, not a credential
		ErrSettingsNoSettings:            "Aucun paramètre fourni",
		ErrSettingsTLSInvalid:            "Certificat ou clé privée invalide",
		ErrSettingsTLSPairReq:            "Le certificat et la clé doivent être fournis ensemble",
		ErrSettingsTLSRegenerate:         "Échec de la régénération du certificat TLS",
		ErrSettingsTLSRegenUserCert:      "Un certificat fourni par l’utilisateur ne peut pas être régénéré",
		ErrSettingsTLSNoCA:               "Aucune autorité de certification racine locale n’est disponible",
		ErrSettingsTLSPFXPassword:        "Le mot de passe PFX est incorrect",
		ErrSettingsTLSFileUnknown:        "Le fichier n’est ni un certificat, ni une clé privée, ni un paquet PFX",
		ErrSettingsTLSFileTooLarge:       "Le fichier de certificat dépasse 1 Mio",
		ErrSettingsTLSKeyEncrypted:       "La clé privée est protégée par un mot de passe ; exportez-la sans mot de passe ou importez le PFX",
		ErrSettingsTLSKeyMismatch:        "La clé privée ne correspond à aucun des certificats",
		ErrSettingsTLSChainMismatch:      "Un certificat intermédiaire n’appartient pas à la chaîne de ce certificat",
		ErrSettingsTLSChainFetch:         "Le certificat intermédiaire n’a pas pu être téléchargé ; importez-le dans le champ Chaîne intermédiaire",
		ErrSettingsTLSNoUploadedCert:     "Aucun certificat importé n’est installé",
		ErrSettingsBackupKeyInvalid:      "La clé de sauvegarde doit être une valeur de 32 octets encodée en base64",
		ErrSettingsComposeProjectMissing: "Le chemin du projet Compose de McHarbor n'a pas été trouvé ; l'installation de mcharbor_backup_key nécessite les labels Compose",
		ErrSettingsIdleTimeoutInvalid:    "La déconnexion automatique doit valoir 0 (désactivée) ou être comprise entre 60 et 86400 secondes",
		ErrSettingsMFARequirementInvalid: "L'exigence de double authentification doit valoir off, admins ou all",
		ErrSettingsSignInHistoryInvalid:  "L'historique des connexions doit être conservé entre 7 et 365 jours",
		MsgAgentSettingsUpdated:          "Paramètres de l'agent mis à jour",
		ErrAgentSettingsInvalid:          "Paramètres d'agent non valides",
		ErrRetentionSettingsInvalid:      "Paramètres de conservation non valides",
		MsgRetentionSettingsUpdated:      "Paramètres de rétention mis à jour",
		ErrToastSettingsInvalid:          "Paramètres de notification invalides",
		MsgToastSettingsUpdated:          "Paramètres de notification mis à jour",
		ErrAppearanceSettingsInvalid:     "Paramètres d’apparence invalides",
		MsgAppearanceSettingsUpdated:     "Paramètres d’apparence mis à jour",
		ErrBrandingInvalid:               "Image de logo invalide",
		MsgBrandingUpdated:               "Logo personnalisé mis à jour",
		ErrScannerSettingsInvalid:        "Paramètres du scanner invalides",
		MsgScannerSettingsUpdated:        "Paramètres du scanner mis à jour",
	},
	i18n.PT: { //nolint:gosec // G101: translated text naming a PFX password, not a credential
		ErrSettingsNoSettings:            "Nenhuma configuração fornecida",
		ErrSettingsTLSInvalid:            "Certificado ou chave privada inválida",
		ErrSettingsTLSPairReq:            "O certificado e a chave devem ser fornecidos juntos",
		ErrSettingsTLSRegenerate:         "Falha ao regenerar o certificado TLS",
		ErrSettingsTLSRegenUserCert:      "Um certificado fornecido pelo utilizador não pode ser regenerado",
		ErrSettingsTLSNoCA:               "Nenhuma autoridade de certificação raiz local disponível",
		ErrSettingsTLSPFXPassword:        "A senha do PFX está incorreta",
		ErrSettingsTLSFileUnknown:        "O arquivo não é um certificado, chave privada ou pacote PFX",
		ErrSettingsTLSFileTooLarge:       "O arquivo do certificado é maior que 1 MiB",
		ErrSettingsTLSKeyEncrypted:       "A chave privada está protegida por senha; exporte-a sem senha ou envie o PFX",
		ErrSettingsTLSKeyMismatch:        "A chave privada não pertence a nenhum dos certificados",
		ErrSettingsTLSChainMismatch:      "Um certificado intermediário não pertence à cadeia deste certificado",
		ErrSettingsTLSChainFetch:         "Não foi possível baixar o certificado intermediário; envie-o no campo Cadeia intermediária",
		ErrSettingsTLSNoUploadedCert:     "Nenhum certificado enviado está instalado",
		ErrSettingsBackupKeyInvalid:      "A chave de backup deve ser um valor base64 de 32 bytes",
		ErrSettingsComposeProjectMissing: "Caminho do projeto Compose do McHarbor não encontrado; a instalação de mcharbor_backup_key requer os rótulos Compose",
		ErrSettingsIdleTimeoutInvalid:    "O encerramento de sessão automático deve ser 0 (desativado) ou estar entre 60 e 86400 segundos",
		ErrSettingsMFARequirementInvalid: "O requisito de dois fatores deve ser off, admins ou all",
		ErrSettingsSignInHistoryInvalid:  "O histórico de inícios de sessão deve ser mantido entre 7 e 365 dias",
		MsgAgentSettingsUpdated:          "Configurações do agente atualizadas",
		ErrAgentSettingsInvalid:          "Configurações de agente inválidas",
		ErrRetentionSettingsInvalid:      "Configurações de retenção inválidas",
		MsgRetentionSettingsUpdated:      "Configurações de retenção atualizadas",
		ErrToastSettingsInvalid:          "Configurações de notificação inválidas",
		MsgToastSettingsUpdated:          "Configurações de notificação atualizadas",
		ErrAppearanceSettingsInvalid:     "Configurações de aparência inválidas",
		MsgAppearanceSettingsUpdated:     "Configurações de aparência atualizadas",
		ErrBrandingInvalid:               "Imagem de logótipo inválida",
		MsgBrandingUpdated:               "Logótipo personalizado atualizado",
		ErrScannerSettingsInvalid:        "Configurações de scanner inválidas",
		MsgScannerSettingsUpdated:        "Configurações do scanner atualizadas",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("settings", settingsMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
