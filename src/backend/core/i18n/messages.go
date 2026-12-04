// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package i18n

import "fmt"

// translations holds all message translations indexed by language then code.
var translations = map[Lang]map[MsgCode]string{
	EN: messagesEN,
	NL: messagesNL,
	DE: messagesDE,
	ES: messagesES,
	FR: messagesFR,
	PT: messagesPT,
}

// T returns the translated message for the given language and code.
// Falls back to English if the language or code is not found.
func T(lang Lang, code MsgCode) string {
	if msgs, ok := translations[lang]; ok {
		if msg, ok := msgs[code]; ok {
			return msg
		}
	}
	if msg, ok := messagesEN[code]; ok {
		return msg
	}
	return string(code)
}

// Tf returns a formatted translated message with arguments.
func Tf(lang Lang, code MsgCode, args ...any) string {
	return fmt.Sprintf(T(lang, code), args...)
}

// --- English ---
var messagesEN = map[MsgCode]string{
	// --- Step-up re-authentication ---
	ErrSudoRequired: "Confirm your password or authentication code to continue",

	// --- Secrets vault ---
	ErrSecretDecryptFailed:    "Failed to read the stored secret value",
	ErrSecretRevealDenied:     "Revealing a secret requires an approved elevation for secrets.reveal",
	MsgSecretCreated:          "Secret created",
	MsgSecretRotated:          "Secret rotated",
	MsgSecretUpdated:          "Secret updated",
	MsgSecretRolledBack:       "Secret rolled back",
	MsgSecretRevealed:         "Secret revealed",
	MsgSecretApplied:          "Rotation applied",
	MsgSecretReferencesPruned: "Stale references removed",

	// Common
	ErrUnauthorized:    "Unauthorized",
	ErrForbidden:       "Forbidden",
	ErrNotFound:        "Not found",
	ErrInternalServer:  "Internal server error",
	ErrInvalidBody:     "Invalid request body",
	ErrRateLimitExceed: "Rate limit exceeded",
	ErrPanicRecovery:   "Internal server error",
	ErrSelfTarget:      "Cannot perform this action on the McHarbor container from its own UI",
	ErrProtectedTarget: "This McHarbor resource is locked to keep the application running",
	ErrInvalidPath:     "Invalid path",
	ErrPathTraversal:   "Invalid path: path traversal not allowed",
	ErrAbsolutePathReq: "Invalid path: must be absolute",

	// Auth
	ErrAuthRequired:         "Authentication required",
	ErrAuthAccountDisabled:  "Account is disabled",
	ErrAuthUsernameTaken:    "Username already taken",
	ErrAuthUsernameRequired: "Username and password are required",
	ErrAuthPasswordShort:    "Password must be at least 8 characters",
	MsgAuthLoggedOut:        "Logged out",

	// Containers
	ErrContainerNotFound:      "Container not found",
	ErrContainerInspectFailed: "Failed to inspect container",
	ErrContainerActionFailed:  "Container action failed",

	// Container Image Updates
	ErrContainerImageUpdateFailed: "Failed to update container image",

	// Images
	MsgImageRemoved:  "Image removed",
	MsgImageImported: "Image imported",

	// Volumes
	MsgVolumeCreated: "Volume created",
	MsgVolumeRemoved: "Volume removed",

	// Networks
	MsgNetworkCreated: "Network created",
	MsgNetworkRemoved: "Network removed",

	// Stacks
	ErrStackListFailed:   "Failed to list stacks",
	ErrStackNameRequired: "Stack name is required",
	MsgStackDeployed:     "Stack deployed",
	MsgStackAdopted:      "Stack adopted successfully",
	MsgStackPruned:       "Orphaned services pruned",

	// Environments
	ErrEnvNotFound:           "Environment not found",
	ErrEnvListFailed:         "Failed to list environments",
	ErrEnvCreateFailed:       "Failed to create environment",
	ErrEnvRemoveFailed:       "Failed to remove environment",
	ErrEnvConnFailed:         "Failed to connect to environment",
	MsgEnvMigrated:           "Environment connection migrated",
	MsgEnvMigrationPending:   "Waiting for the agent to connect; the environment keeps working until it does",
	MsgEnvMigrationCancelled: "Connection migration cancelled",
	MsgEnvMerged:             "Environments merged",
	MsgEnvCreated:            "Environment created",
	MsgEnvRemoved:            "Environment removed",

	// Terminal
	ErrTerminalFailed:  "Terminal connection failed",
	ErrTerminalUpgrade: "Failed to upgrade to WebSocket",

	// Logs
	ErrLogsFailed: "Failed to fetch logs",

	// Dashboard
	ErrDashboardFailed: "Failed to fetch dashboard data",

	// Blueprints
	ErrBlueprintNotFound:        "Blueprint not found",
	ErrBlueprintListFailed:      "Failed to list blueprints",
	ErrBlueprintCreateFailed:    "Failed to create blueprint",
	ErrBlueprintUpdateFailed:    "Failed to update blueprint",
	ErrBlueprintRemoveFailed:    "Failed to remove blueprint",
	ErrBlueprintNameRequired:    "Name is required",
	ErrBlueprintComposeRequired: "Compose YAML is required",
	ErrBlueprintStackNameReq:    "Stack name is required",

	// Reconciler
	ErrReconcilerRemoveFailed: "Failed to remove reconciler rule",

	// Git
	ErrGitCloneFailed:  "Failed to clone repository",
	ErrGitRemoveFailed: "Failed to remove Git repository",

	// GitOps
	ErrGitOpsPreviewFailed:        "Failed to manage PR preview environment",
	ErrGitOpsStageOrderInvalid:    "Pipeline stages must have unique ordered indices",
	ErrGitOpsTargetEnvRequired:    "Each stage must have a target environment",
	ErrGitOpsNoCommitDetected:     "No new commit detected on the watched branch",
	ErrGitOpsWebhookSecretMissing: "Webhook secret is not configured for this repository",
	ErrGitOpsPreviewQuotaReached:  "This pipeline is already running its maximum number of preview environments",

	// Webhooks
	ErrWebhookRemoveFailed: "Failed to remove webhook",

	// Agent
	ErrAgentListFailed:       "Failed to list agents",
	ErrAgentStatusFailed:     "Failed to get agent status",
	ErrAgentTokenFailed:      "Failed to regenerate token",
	MsgAgentTokenRegenerated: "Agent token regenerated",
	MsgAgentDeployed:         "Agent deployed successfully",

	// Settings
	ErrSettingsFailed:       "Failed to fetch settings",
	ErrSettingsUpdateFailed: "Failed to update settings",
	MsgSettingsUpdated:      "Settings updated",
	MsgAuditLogPurged:       "Audit log cleared ({{count}} entries removed)",
	MsgActivityLogPurged:    "Activity log cleared ({{count}} events removed)",

	// Users
	ErrUserNotFound:     "User not found",
	ErrUserRemoveFailed: "Failed to remove user",

	// Activity
	ErrActivityListFailed: "Failed to fetch activity",

	// Audit
	ErrAuditListFailed: "Failed to fetch audit log",

	// Notifications
	ErrNotificationNotFound:     "Notification channel not found",
	ErrNotificationListFailed:   "Failed to fetch notifications",
	ErrNotificationCreateFailed: "Failed to create notification channel",
	ErrNotificationUpdateFailed: "Failed to update notification channel",
	ErrNotificationRemoveFailed: "Failed to remove notification channel",
	ErrNotificationNameRequired: "Notification channel name is required",
	ErrNotificationTypeRequired: "Notification type is required",
	ErrNotificationInvalidType:  "Invalid notification type",

	// Scans
	ErrScannerInvalid:     "Invalid scanner",
	ErrScanAlreadyRunning: "A scan is already running for this image",
	MsgScanStarted:        "Scan started",
	MsgScannerTested:      "Scanner test succeeded",

	// Updates
	ErrUpdateCheckFailed: "Failed to check for updates",

	// Plugins
	ErrPluginBuiltForMismatch: "This plugin was built for a different McHarbor release and cannot be installed",
	ErrPluginNameRequired:     "Plugin name is required",
	ErrPluginSourceRequired:   "Plugin source is required",

	// Metrics
	ErrMetricsStatsFailed: "Failed to fetch metrics statistics",

	// Workflows
	ErrWorkflowListFailed:     "Failed to list workflows",
	ErrWorkflowCreateFailed:   "Failed to create workflow",
	ErrWorkflowUpdateFailed:   "Failed to update workflow",
	ErrWorkflowRemoveFailed:   "Failed to remove workflow",
	ErrWorkflowRunFailed:      "Failed to run workflow",
	ErrLinkMessageFetchFailed: "Failed to fetch link message",

	// App Store
	ErrAppStoreListFailed:      "Failed to list apps",
	ErrAppStoreInstallFailed:   "Failed to install app",
	ErrAppStoreUninstallFailed: "Failed to uninstall app",

	// RBAC
	ErrRBACPermissionDenied: "You do not have permission to perform this action",

	// System
	ErrSystemRestartNotLocal: "Restart is only supported when McHarbor runs as a local Docker container",

	// Roles
	ErrRoleNotFound: "Role not found",
	MsgRoleCreated:  "Role created",
	MsgRoleUpdated:  "Role updated",
	MsgRoleRemoved:  "Role removed",

	// Groups
	MsgGroupCreated: "Group created",
	MsgGroupUpdated: "Group updated",
	MsgGroupRemoved: "Group removed",

	// API Keys
	ErrAPIKeyGrantsRequired:     "Assign at least one role or permission to the API key",
	ErrAPIKeyGrantInvalid:       "One or more roles, permissions, or environments do not exist",
	ErrAPIKeyGrantExceedsCaller: "You cannot grant roles or permissions you do not hold",
	MsgAPIKeyUpdated:            "API key updated",
	MsgAPIKeyUsageCleared:       "API key usage history cleared",
	ErrAPIKeyInvalid:            "Invalid API key",
	ErrAPIKeyRevoked:            "API key has been revoked",
	ErrAPIKeyExpired:            "API key has expired",
	MsgAPIKeyCreated:            "API key created",

	// User Roles
	ErrUserRoleExists: "Role already assigned to user",

	// Widgets
	MsgWidgetInstalled: "Widget installed",

	// Identity Providers
	ErrIdentityClientRequired:   "Client ID is required",
	ErrIdentitySecretRequired:   "Client secret is required",
	ErrIdentityTenantRequired:   "Tenant ID is required for Entra ID providers",
	ErrIdentityIssuerRequired:   "Issuer URL is required for generic OIDC providers",
	ErrIdentityMetadataRequired: "Metadata URL is required for SAML 2.0 providers",
	ErrIdentityDisabled:         "Identity provider is disabled",
	ErrOIDCStateFailed:          "Failed to initiate authentication",
	ErrOIDCStateInvalid:         "Invalid or expired authentication state",
	ErrOIDCStateExpired:         "Authentication session expired",
	ErrOIDCExchangeFailed:       "Failed to complete authentication",
	ErrOIDCUserInfoFailed:       "Failed to retrieve user information",
	MsgIdentityCreated:          "Identity provider created",
	MsgIdentityUpdated:          "Identity provider updated",
	MsgIdentityTestSuccess:      "Connection successful",

	// Communication Channels
	ErrCommChannelWebhookRequired:       "Webhook URL is required",
	ErrCommChannelServerRequired:        "Server URL is required",
	ErrCommChannelTokenRequired:         "Token is required",
	ErrCommChannelTopicRequired:         "Topic is required",
	ErrCommChannelChatIDRequired:        "Chat ID is required",
	ErrCommChannelPhoneRequired:         "Phone number is required",
	ErrCommChannelSenderRequired:        "Sender number is required",
	ErrCommChannelRecipientsRequired:    "At least one recipient is required",
	ErrCommChannelPriorityInvalid:       "Invalid priority value",
	ErrCommChannelTelegramAdminRequired: "The Telegram bot must be an administrator in the target channel or group chat",
	MsgCommChannelCreated:               "Communication channel created",
	MsgCommChannelUpdated:               "Communication channel updated",
	MsgCommChannelRemoved:               "Communication channel removed",
	MsgCommChannelTestSent:              "Test notification sent successfully",

	// --- Password reset / policy ---
	ErrPasswordTooShort:      "Password is too short for the current password policy",
	ErrPasswordTooWeak:       "Password does not meet the current password policy",
	ErrPasswordReused:        "This password was used recently. Choose one you have not used before",
	ErrPasswordNoUpper:       "Password must contain at least one uppercase letter",
	ErrPasswordNoLower:       "Password must contain at least one lowercase letter",
	ErrPasswordNoDigit:       "Password must contain at least one number",
	ErrPasswordNoSymbol:      "Password must contain at least one symbol",
	MsgPasswordResetSent:     "If the account exists, a password reset link has been sent",
	MsgPasswordResetConsumed: "Your password has been reset. Please sign in again",

	// Added 2026-09-09: codes that had no message in any language map.
	// AI provider connections
	ErrAIDisabled: "AI assistant is disabled",
	// Alerts
	MsgAlertTestSent: "Test alert sent",
	// Audit log forwarders
	MsgAuditForwarderCreated: "Log forwarder created",
	// Container backups
	// Containers
	// Environments
	// Metrics
	// Two-factor authentication
	ErrMFAInvalidCode: "Invalid two-factor code",
	ErrMFARequired:    "Two-factor authentication is required",
	// Permissions
	// Platform
	ErrPlatformUnsupported: "Not supported on this platform",
	// Plugins
	ErrPluginInvalidTarball:   "Invalid plugin package",
	ErrPluginNotInstalled:     "The plugin is not installed",
	ErrPluginUninstallBlocked: "The plugin cannot be uninstalled while it is in use",
	ErrPluginValuesRequired:   "Plugin configuration values are required",
	MsgPluginInstalled:        "Plugin installed",
	MsgPluginUninstalled:      "Plugin uninstalled",
	MsgPluginUpdated:          "Plugin updated",
	// Access policies
	ErrRBACPolicyCreateFailed:      "Failed to create the policy",
	ErrRBACPolicyDeleteFailed:      "Failed to delete the policy",
	ErrRBACPolicyExpressionInvalid: "Invalid policy expression",
	ErrRBACPolicyExpressionTimeout: "The policy expression timed out",
	ErrRBACPolicyUpdateFailed:      "Failed to update the policy",
	ErrRBACTestFailed:              "The policy test failed",
	MsgRBACPolicyCreated:           "Policy created",
	MsgRBACPolicyUpdated:           "Policy updated",
	MsgRBACPolicyEnabled:           "Policy enabled",
	MsgRBACPolicyDisabled:          "Policy disabled",
	// SCIM
	ErrSCIMCreateFailed:    "Failed to create the SCIM endpoint",
	ErrSCIMDeleteFailed:    "Failed to delete the SCIM endpoint",
	ErrSCIMNotFound:        "SCIM resource not found",
	ErrSCIMUpdateFailed:    "Failed to update the SCIM endpoint",
	MsgSCIMEndpointCreated: "SCIM endpoint created",
	MsgSCIMEndpointUpdated: "SCIM endpoint updated",
	// Settings — TLS
	// System reset
	// Users
	ErrUserPasswordSetFailed: "Failed to set the password",
	MsgUserPasswordAdminSet:  "Password updated",
	MsgUserSessionsRevoked:   "All sessions revoked",

	// Compute (core half). EN carries the real strings; the other locales
	// fall back to EN until translated.
	ErrComputeUnsupportedOS: "Compute requires a Linux host. This agent runs on a platform that cannot host virtual machines or system containers.",
	ErrConsoleUnavailable:   "This guest's console is not available.",
}

// --- Dutch ---
var messagesNL = map[MsgCode]string{
	// --- Step-up re-authentication ---
	ErrSudoRequired: "Bevestig je wachtwoord of authenticatiecode om door te gaan",

	// --- Secrets vault ---
	ErrSecretDecryptFailed:    "Kan de opgeslagen secretwaarde niet lezen",
	ErrSecretRevealDenied:     "Een secret tonen vereist een goedgekeurde verhoging voor secrets.reveal",
	MsgSecretCreated:          "Secret aangemaakt",
	MsgSecretRotated:          "Secret geroteerd",
	MsgSecretUpdated:          "Secret bijgewerkt",
	MsgSecretRolledBack:       "Secret teruggedraaid",
	MsgSecretRevealed:         "Secret getoond",
	MsgSecretApplied:          "Rotatie toegepast",
	MsgSecretReferencesPruned: "Verouderde verwijzingen verwijderd",

	// Common
	ErrUnauthorized:    "Niet geautoriseerd",
	ErrForbidden:       "Geen toegang",
	ErrNotFound:        "Niet gevonden",
	ErrInternalServer:  "Interne serverfout",
	ErrInvalidBody:     "Ongeldig verzoek",
	ErrRateLimitExceed: "Limiet overschreden",
	ErrPanicRecovery:   "Interne serverfout",
	ErrSelfTarget:      "Kan deze actie niet uitvoeren op de McHarbor-container vanuit de eigen UI",
	ErrProtectedTarget: "Deze McHarbor-resource is vergrendeld om de applicatie actief te houden",
	ErrInvalidPath:     "Ongeldig pad",
	ErrPathTraversal:   "Ongeldig pad: padtraversal niet toegestaan",
	ErrAbsolutePathReq: "Ongeldig pad: moet absoluut zijn",

	// Auth
	ErrAuthRequired:         "Authenticatie vereist",
	ErrAuthAccountDisabled:  "Account is uitgeschakeld",
	ErrAuthUsernameTaken:    "Gebruikersnaam is al in gebruik",
	ErrAuthUsernameRequired: "Gebruikersnaam en wachtwoord zijn vereist",
	ErrAuthPasswordShort:    "Wachtwoord moet minimaal 8 tekens bevatten",
	MsgAuthLoggedOut:        "Uitgelogd",

	// Containers
	ErrContainerNotFound:      "Container niet gevonden",
	ErrContainerInspectFailed: "Kan container niet inspecteren",
	ErrContainerActionFailed:  "Containeractie mislukt",

	// Container Image Updates
	ErrContainerImageUpdateFailed: "Container image update mislukt",

	// Images
	MsgImageRemoved:  "Image verwijderd",
	MsgImageImported: "Image geïmporteerd",

	// Volumes
	MsgVolumeCreated: "Volume aangemaakt",
	MsgVolumeRemoved: "Volume verwijderd",

	// Networks
	MsgNetworkCreated: "Netwerk aangemaakt",
	MsgNetworkRemoved: "Netwerk verwijderd",

	// Stacks
	ErrStackListFailed:   "Kan stacks niet ophalen",
	ErrStackNameRequired: "Stacknaam is vereist",
	MsgStackDeployed:     "Stack gedeployed",
	MsgStackAdopted:      "Stack succesvol overgenomen",
	MsgStackPruned:       "Verweesde services opgeruimd",

	// Environments
	ErrEnvNotFound:           "Omgeving niet gevonden",
	ErrEnvListFailed:         "Kan omgevingen niet ophalen",
	ErrEnvCreateFailed:       "Kan omgeving niet aanmaken",
	ErrEnvRemoveFailed:       "Kan omgeving niet verwijderen",
	ErrEnvConnFailed:         "Kan niet verbinden met omgeving",
	MsgEnvMigrated:           "Omgevingsverbinding gemigreerd",
	MsgEnvMigrationPending:   "Wachten tot de agent verbinding maakt; de omgeving blijft tot dan werken",
	MsgEnvMigrationCancelled: "Verbindingsmigratie geannuleerd",
	MsgEnvMerged:             "Omgevingen samengevoegd",
	MsgEnvCreated:            "Omgeving aangemaakt",
	MsgEnvRemoved:            "Omgeving verwijderd",

	// Terminal
	ErrTerminalFailed:  "Terminalverbinding mislukt",
	ErrTerminalUpgrade: "Kan niet upgraden naar WebSocket",

	// Logs
	ErrLogsFailed: "Kan logboeken niet ophalen",

	// Dashboard
	ErrDashboardFailed: "Kan dashboardgegevens niet ophalen",

	// Blueprints
	ErrBlueprintNotFound:        "Blauwdruk niet gevonden",
	ErrBlueprintListFailed:      "Kan blauwdrukken niet ophalen",
	ErrBlueprintCreateFailed:    "Kan blauwdruk niet aanmaken",
	ErrBlueprintUpdateFailed:    "Kan blauwdruk niet bijwerken",
	ErrBlueprintRemoveFailed:    "Kan blauwdruk niet verwijderen",
	ErrBlueprintNameRequired:    "Naam is vereist",
	ErrBlueprintComposeRequired: "Compose-YAML is vereist",
	ErrBlueprintStackNameReq:    "Stacknaam is vereist",

	// Reconciler
	ErrReconcilerRemoveFailed: "Kan reconciler-regel niet verwijderen",

	// Git
	ErrGitCloneFailed:  "Kan repository niet klonen",
	ErrGitRemoveFailed: "Kan Git-repository niet verwijderen",

	// GitOps
	ErrGitOpsPreviewFailed:        "Kan PR-preview-omgeving niet beheren",
	ErrGitOpsStageOrderInvalid:    "Pipeline-fasen moeten unieke geordende indices hebben",
	ErrGitOpsTargetEnvRequired:    "Elke fase heeft een doelomgeving nodig",
	ErrGitOpsNoCommitDetected:     "Geen nieuwe commit gedetecteerd op de bewaakte branch",
	ErrGitOpsWebhookSecretMissing: "Webhook secret is not configured for this repository",
	ErrGitOpsPreviewQuotaReached:  "This pipeline is already running its maximum number of preview environments",

	// Webhooks
	ErrWebhookRemoveFailed: "Kan webhook niet verwijderen",

	// Agent
	ErrAgentListFailed:       "Kan agents niet ophalen",
	ErrAgentStatusFailed:     "Kan agentstatus niet ophalen",
	ErrAgentTokenFailed:      "Kan token niet opnieuw genereren",
	MsgAgentTokenRegenerated: "Agent-token opnieuw gegenereerd",
	MsgAgentDeployed:         "Agent succesvol geïmplementeerd",

	// Settings
	ErrSettingsFailed:       "Kan instellingen niet ophalen",
	ErrSettingsUpdateFailed: "Kan instellingen niet bijwerken",
	MsgSettingsUpdated:      "Instellingen bijgewerkt",
	MsgAuditLogPurged:       "Auditlogboek gewist ({{count}} items verwijderd)",
	MsgActivityLogPurged:    "Activiteitenlog gewist ({{count}} events verwijderd)",

	// Users
	ErrUserNotFound:     "Gebruiker niet gevonden",
	ErrUserRemoveFailed: "Kan gebruiker niet verwijderen",

	// Activity
	ErrActivityListFailed: "Kan activiteiten niet ophalen",

	// Audit
	ErrAuditListFailed: "Kan auditlogboek niet ophalen",

	// Notifications
	ErrNotificationNotFound:     "Meldingskanaal niet gevonden",
	ErrNotificationListFailed:   "Kan meldingen niet ophalen",
	ErrNotificationCreateFailed: "Kan meldingskanaal niet aanmaken",
	ErrNotificationUpdateFailed: "Kan meldingskanaal niet bijwerken",
	ErrNotificationRemoveFailed: "Kan meldingskanaal niet verwijderen",
	ErrNotificationNameRequired: "Naam van meldingskanaal is vereist",
	ErrNotificationTypeRequired: "Meldingstype is vereist",
	ErrNotificationInvalidType:  "Ongeldig meldingstype",

	// Scans
	ErrScannerInvalid:     "Ongeldige scanner",
	ErrScanAlreadyRunning: "Er loopt al een scan voor deze image",
	MsgScanStarted:        "Scan gestart",
	MsgScannerTested:      "Scannertest geslaagd",

	// Updates
	ErrUpdateCheckFailed: "Kan niet controleren op updates",

	// Plugins
	ErrPluginBuiltForMismatch: "Deze plug-in is gebouwd voor een andere McHarbor-release en kan niet worden geïnstalleerd",
	ErrPluginNameRequired:     "Plug-innaam is vereist",
	ErrPluginSourceRequired:   "Plug-inbron is vereist",

	// Metrics
	ErrMetricsStatsFailed: "Kan metrieken niet ophalen",

	// Workflows
	ErrWorkflowListFailed:     "Kan workflows niet ophalen",
	ErrWorkflowCreateFailed:   "Kan workflow niet aanmaken",
	ErrWorkflowUpdateFailed:   "Kan workflow niet bijwerken",
	ErrWorkflowRemoveFailed:   "Kan workflow niet verwijderen",
	ErrWorkflowRunFailed:      "Kan workflow niet uitvoeren",
	ErrLinkMessageFetchFailed: "Kan linkbericht niet ophalen",

	// App Store
	ErrAppStoreListFailed:      "Kan apps niet ophalen",
	ErrAppStoreInstallFailed:   "Kan app niet installeren",
	ErrAppStoreUninstallFailed: "Kan app niet deinstalleren",

	// RBAC
	ErrRBACPermissionDenied: "U heeft geen toestemming om deze actie uit te voeren",

	// System
	ErrSystemRestartNotLocal: "Herstart wordt alleen ondersteund wanneer McHarbor als lokale Docker-container draait",

	// Roles
	ErrRoleNotFound: "Rol niet gevonden",
	MsgRoleCreated:  "Rol aangemaakt",
	MsgRoleUpdated:  "Rol bijgewerkt",
	MsgRoleRemoved:  "Rol verwijderd",

	// Groups
	MsgGroupCreated: "Groep aangemaakt",
	MsgGroupUpdated: "Groep bijgewerkt",
	MsgGroupRemoved: "Groep verwijderd",

	// API Keys
	ErrAPIKeyGrantsRequired:     "Wijs minstens één rol of permissie toe aan de API-sleutel",
	ErrAPIKeyGrantInvalid:       "Een of meer rollen, permissies of omgevingen bestaan niet",
	ErrAPIKeyGrantExceedsCaller: "U kunt geen rollen of permissies toekennen die u zelf niet heeft",
	MsgAPIKeyUpdated:            "API-sleutel bijgewerkt",
	MsgAPIKeyUsageCleared:       "Gebruiksgeschiedenis van API-sleutels gewist",
	ErrAPIKeyInvalid:            "Ongeldige API-sleutel",
	ErrAPIKeyRevoked:            "API-sleutel is ingetrokken",
	ErrAPIKeyExpired:            "API-sleutel is verlopen",
	MsgAPIKeyCreated:            "API-sleutel aangemaakt",

	// User Roles
	ErrUserRoleExists: "Rol is al toegewezen aan gebruiker",

	// Widgets
	MsgWidgetInstalled: "Widget geïnstalleerd",

	// Identity Providers
	ErrIdentityClientRequired:   "Client-ID is vereist",
	ErrIdentitySecretRequired:   "Clientgeheim is vereist",
	ErrIdentityTenantRequired:   "Tenant-ID is vereist voor Entra ID-providers",
	ErrIdentityIssuerRequired:   "Issuer-URL is vereist voor generieke OIDC-providers",
	ErrIdentityMetadataRequired: "Metadata-URL is vereist voor SAML 2.0-providers",
	ErrIdentityDisabled:         "Identiteitsprovider is uitgeschakeld",
	ErrOIDCStateFailed:          "Kan authenticatie niet starten",
	ErrOIDCStateInvalid:         "Ongeldige of verlopen authenticatiestatus",
	ErrOIDCStateExpired:         "Authenticatiesessie verlopen",
	ErrOIDCExchangeFailed:       "Kan authenticatie niet voltooien",
	ErrOIDCUserInfoFailed:       "Kan gebruikersinformatie niet ophalen",
	MsgIdentityCreated:          "Identiteitsprovider aangemaakt",
	MsgIdentityUpdated:          "Identiteitsprovider bijgewerkt",
	MsgIdentityTestSuccess:      "Verbinding geslaagd",

	// Communication Channels
	ErrCommChannelWebhookRequired:       "Webhook-URL is vereist",
	ErrCommChannelServerRequired:        "Server-URL is vereist",
	ErrCommChannelTokenRequired:         "Token is vereist",
	ErrCommChannelTopicRequired:         "Onderwerp is vereist",
	ErrCommChannelChatIDRequired:        "Chat-ID is vereist",
	ErrCommChannelPhoneRequired:         "Telefoonnummer is vereist",
	ErrCommChannelSenderRequired:        "Afzendernummer is vereist",
	ErrCommChannelRecipientsRequired:    "Minimaal één ontvanger is vereist",
	ErrCommChannelPriorityInvalid:       "Ongeldige prioriteitswaarde",
	ErrCommChannelTelegramAdminRequired: "De Telegram-bot moet beheerder zijn in het doelkanaal of de groepschat",
	MsgCommChannelCreated:               "Communicatiekanaal aangemaakt",
	MsgCommChannelUpdated:               "Communicatiekanaal bijgewerkt",
	MsgCommChannelRemoved:               "Communicatiekanaal verwijderd",
	MsgCommChannelTestSent:              "Testmelding succesvol verzonden",

	// --- Password reset / policy ---
	ErrPasswordTooShort:      "Wachtwoord is te kort voor het huidige wachtwoordbeleid",
	ErrPasswordTooWeak:       "Wachtwoord voldoet niet aan het huidige wachtwoordbeleid",
	ErrPasswordReused:        "Dit wachtwoord is onlangs gebruikt. Kies er een die u nog niet eerder hebt gebruikt",
	ErrPasswordNoUpper:       "Wachtwoord moet minimaal één hoofdletter bevatten",
	ErrPasswordNoLower:       "Wachtwoord moet minimaal één kleine letter bevatten",
	ErrPasswordNoDigit:       "Wachtwoord moet minimaal één cijfer bevatten",
	ErrPasswordNoSymbol:      "Wachtwoord moet minimaal één symbool bevatten",
	MsgPasswordResetSent:     "Als het account bestaat, is er een link voor wachtwoordherstel verzonden",
	MsgPasswordResetConsumed: "Uw wachtwoord is opnieuw ingesteld. Meld u opnieuw aan",

	// Added 2026-09-09: codes that had no message in any language map.
	// AI provider connections
	ErrAIDisabled: "AI-assistent is uitgeschakeld",
	// Alerts
	MsgAlertTestSent: "Testwaarschuwing verzonden",
	// Audit log forwarders
	MsgAuditForwarderCreated: "Logdoorstuurder aangemaakt",
	// Container backups
	// Containers
	// Environments
	// Metrics
	// Two-factor authentication
	ErrMFAInvalidCode: "Ongeldige tweefactorcode",
	ErrMFARequired:    "Tweefactorauthenticatie is vereist",
	// Permissions
	// Platform
	ErrPlatformUnsupported: "Niet ondersteund op dit platform",
	// Plugins
	ErrPluginInvalidTarball:   "Ongeldig plug-inpakket",
	ErrPluginNotInstalled:     "De plug-in is niet geïnstalleerd",
	ErrPluginUninstallBlocked: "De plug-in kan niet worden verwijderd zolang deze in gebruik is",
	ErrPluginValuesRequired:   "Plug-inconfiguratiewaarden zijn verplicht",
	MsgPluginInstalled:        "Plug-in geïnstalleerd",
	MsgPluginUninstalled:      "Plug-in verwijderd",
	MsgPluginUpdated:          "Plug-in bijgewerkt",
	// Access policies
	ErrRBACPolicyCreateFailed:      "Aanmaken van het beleid mislukt",
	ErrRBACPolicyDeleteFailed:      "Verwijderen van het beleid mislukt",
	ErrRBACPolicyExpressionInvalid: "Ongeldige beleidsexpressie",
	ErrRBACPolicyExpressionTimeout: "De beleidsexpressie is verlopen",
	ErrRBACPolicyUpdateFailed:      "Bijwerken van het beleid mislukt",
	ErrRBACTestFailed:              "Beleidstest mislukt",
	MsgRBACPolicyCreated:           "Beleid aangemaakt",
	MsgRBACPolicyUpdated:           "Beleid bijgewerkt",
	MsgRBACPolicyEnabled:           "Beleid ingeschakeld",
	MsgRBACPolicyDisabled:          "Beleid uitgeschakeld",
	// SCIM
	ErrSCIMCreateFailed:    "Aanmaken van het SCIM-eindpunt mislukt",
	ErrSCIMDeleteFailed:    "Verwijderen van het SCIM-eindpunt mislukt",
	ErrSCIMNotFound:        "SCIM-resource niet gevonden",
	ErrSCIMUpdateFailed:    "Bijwerken van het SCIM-eindpunt mislukt",
	MsgSCIMEndpointCreated: "SCIM-eindpunt aangemaakt",
	MsgSCIMEndpointUpdated: "SCIM-eindpunt bijgewerkt",
	// Settings — TLS
	// System reset
	// Users
	ErrUserPasswordSetFailed: "Instellen van het wachtwoord mislukt",
	MsgUserPasswordAdminSet:  "Wachtwoord bijgewerkt",
	MsgUserSessionsRevoked:   "Alle sessies ingetrokken",

	// Compute (core half). EN carries the real strings; the other locales
	// fall back to EN until translated.
	ErrComputeUnsupportedOS: "Compute requires a Linux host. This agent runs on a platform that cannot host virtual machines or system containers.",
	ErrConsoleUnavailable:   "This guest's console is not available.",
}

// --- German ---
var messagesDE = map[MsgCode]string{
	// --- Step-up re-authentication ---
	ErrSudoRequired: "Bestätigen Sie Ihr Passwort oder Ihren Authentifizierungscode, um fortzufahren",

	// --- Secrets vault ---
	ErrSecretDecryptFailed:    "Der gespeicherte Secret-Wert konnte nicht gelesen werden",
	ErrSecretRevealDenied:     "Das Anzeigen eines Secrets erfordert eine genehmigte Erhöhung für secrets.reveal",
	MsgSecretCreated:          "Secret angelegt",
	MsgSecretRotated:          "Secret rotiert",
	MsgSecretUpdated:          "Secret aktualisiert",
	MsgSecretRolledBack:       "Secret zurückgesetzt",
	MsgSecretRevealed:         "Secret angezeigt",
	MsgSecretApplied:          "Rotation angewendet",
	MsgSecretReferencesPruned: "Veraltete Referenzen entfernt",

	// Common
	ErrUnauthorized:    "Nicht autorisiert",
	ErrForbidden:       "Zugriff verweigert",
	ErrNotFound:        "Nicht gefunden",
	ErrInternalServer:  "Interner Serverfehler",
	ErrInvalidBody:     "Ung\u00fcltige Anfrage",
	ErrRateLimitExceed: "Anfragelimit \u00fcberschritten",
	ErrPanicRecovery:   "Interner Serverfehler",
	ErrSelfTarget:      "Diese Aktion kann nicht auf dem McHarbor-Container \u00fcber die eigene Oberfl\u00e4che ausgef\u00fchrt werden",
	ErrProtectedTarget: "Diese McHarbor-Ressource ist gesperrt, damit die Anwendung weiterlaeuft",
	ErrInvalidPath:     "Ung\u00fcltiger Pfad",
	ErrPathTraversal:   "Ung\u00fcltiger Pfad: Pfad-Traversal nicht erlaubt",
	ErrAbsolutePathReq: "Ung\u00fcltiger Pfad: muss absolut sein",

	// Auth
	ErrAuthRequired:         "Authentifizierung erforderlich",
	ErrAuthAccountDisabled:  "Konto ist deaktiviert",
	ErrAuthUsernameTaken:    "Benutzername bereits vergeben",
	ErrAuthUsernameRequired: "Benutzername und Passwort sind erforderlich",
	ErrAuthPasswordShort:    "Passwort muss mindestens 8 Zeichen lang sein",
	MsgAuthLoggedOut:        "Abgemeldet",

	// Containers
	ErrContainerNotFound:      "Container nicht gefunden",
	ErrContainerInspectFailed: "Container konnte nicht inspiziert werden",
	ErrContainerActionFailed:  "Containeraktion fehlgeschlagen",

	// Container Image Updates
	ErrContainerImageUpdateFailed: "Container-Image-Update fehlgeschlagen",

	// Images
	MsgImageRemoved:  "Image entfernt",
	MsgImageImported: "Image importiert",

	// Volumes
	MsgVolumeCreated: "Volume erstellt",
	MsgVolumeRemoved: "Volume entfernt",

	// Networks
	MsgNetworkCreated: "Netzwerk erstellt",
	MsgNetworkRemoved: "Netzwerk entfernt",

	// Stacks
	ErrStackListFailed:   "Stacks konnten nicht aufgelistet werden",
	ErrStackNameRequired: "Stackname ist erforderlich",
	MsgStackDeployed:     "Stack bereitgestellt",
	MsgStackAdopted:      "Stack erfolgreich übernommen",
	MsgStackPruned:       "Verwaiste Dienste bereinigt",

	// Environments
	ErrEnvNotFound:           "Umgebung nicht gefunden",
	ErrEnvListFailed:         "Umgebungen konnten nicht aufgelistet werden",
	ErrEnvCreateFailed:       "Umgebung konnte nicht erstellt werden",
	ErrEnvRemoveFailed:       "Umgebung konnte nicht entfernt werden",
	ErrEnvConnFailed:         "Verbindung zur Umgebung fehlgeschlagen",
	MsgEnvMigrated:           "Umgebungsverbindung migriert",
	MsgEnvMigrationPending:   "Warten auf den Agenten; bis dahin bleibt die Umgebung funktionsfähig",
	MsgEnvMigrationCancelled: "Verbindungsmigration abgebrochen",
	MsgEnvMerged:             "Umgebungen zusammengeführt",
	MsgEnvCreated:            "Umgebung erstellt",
	MsgEnvRemoved:            "Umgebung entfernt",

	// Terminal
	ErrTerminalFailed:  "Terminalverbindung fehlgeschlagen",
	ErrTerminalUpgrade: "WebSocket-Upgrade fehlgeschlagen",

	// Logs
	ErrLogsFailed: "Protokolle konnten nicht abgerufen werden",

	// Dashboard
	ErrDashboardFailed: "Dashboard-Daten konnten nicht abgerufen werden",

	// Blueprints
	ErrBlueprintNotFound:        "Vorlage nicht gefunden",
	ErrBlueprintListFailed:      "Vorlagen konnten nicht aufgelistet werden",
	ErrBlueprintCreateFailed:    "Vorlage konnte nicht erstellt werden",
	ErrBlueprintUpdateFailed:    "Vorlage konnte nicht aktualisiert werden",
	ErrBlueprintRemoveFailed:    "Vorlage konnte nicht entfernt werden",
	ErrBlueprintNameRequired:    "Name ist erforderlich",
	ErrBlueprintComposeRequired: "Compose-YAML ist erforderlich",
	ErrBlueprintStackNameReq:    "Stackname ist erforderlich",

	// Reconciler
	ErrReconcilerRemoveFailed: "Reconciler-Regel konnte nicht entfernt werden",

	// Git
	ErrGitCloneFailed:  "Repository konnte nicht geklont werden",
	ErrGitRemoveFailed: "Git-Repository konnte nicht entfernt werden",

	// GitOps
	ErrGitOpsPreviewFailed:        "PR-Vorschauumgebung konnte nicht verwaltet werden",
	ErrGitOpsStageOrderInvalid:    "Pipeline-Phasen müssen eindeutige geordnete Indizes haben",
	ErrGitOpsTargetEnvRequired:    "Jede Phase benötigt eine Zielumgebung",
	ErrGitOpsNoCommitDetected:     "Kein neuer Commit im überwachten Branch erkannt",
	ErrGitOpsWebhookSecretMissing: "Webhook secret is not configured for this repository",
	ErrGitOpsPreviewQuotaReached:  "This pipeline is already running its maximum number of preview environments",

	// Webhooks
	ErrWebhookRemoveFailed: "Webhook konnte nicht entfernt werden",

	// Agent
	ErrAgentListFailed:       "Agents konnten nicht aufgelistet werden",
	ErrAgentStatusFailed:     "Agentstatus konnte nicht abgerufen werden",
	ErrAgentTokenFailed:      "Token konnte nicht neu generiert werden",
	MsgAgentTokenRegenerated: "Agent-Token neu generiert",
	MsgAgentDeployed:         "Agent erfolgreich bereitgestellt",

	// Settings
	ErrSettingsFailed:       "Einstellungen konnten nicht abgerufen werden",
	ErrSettingsUpdateFailed: "Einstellungen konnten nicht aktualisiert werden",
	MsgSettingsUpdated:      "Einstellungen aktualisiert",
	MsgAuditLogPurged:       "Audit-Log gelöscht ({{count}} Einträge entfernt)",
	MsgActivityLogPurged:    "Aktivitäts-Log gelöscht ({{count}} Ereignisse entfernt)",

	// Users
	ErrUserNotFound:     "Benutzer nicht gefunden",
	ErrUserRemoveFailed: "Benutzer konnte nicht entfernt werden",

	// Activity
	ErrActivityListFailed: "Aktivit\u00e4ten konnten nicht abgerufen werden",

	// Audit
	ErrAuditListFailed: "Auditprotokoll konnte nicht abgerufen werden",

	// Notifications
	ErrNotificationNotFound:     "Benachrichtigungskanal nicht gefunden",
	ErrNotificationListFailed:   "Benachrichtigungen konnten nicht abgerufen werden",
	ErrNotificationCreateFailed: "Benachrichtigungskanal konnte nicht erstellt werden",
	ErrNotificationUpdateFailed: "Benachrichtigungskanal konnte nicht aktualisiert werden",
	ErrNotificationRemoveFailed: "Benachrichtigungskanal konnte nicht entfernt werden",
	ErrNotificationNameRequired: "Name des Benachrichtigungskanals ist erforderlich",
	ErrNotificationTypeRequired: "Benachrichtigungstyp ist erforderlich",
	ErrNotificationInvalidType:  "Ungültiger Benachrichtigungstyp",

	// Scans
	ErrScannerInvalid:     "Ungültiger Scanner",
	ErrScanAlreadyRunning: "Für dieses Image läuft bereits ein Scan",
	MsgScanStarted:        "Scan gestartet",
	MsgScannerTested:      "Scannertest erfolgreich",

	// Updates
	ErrUpdateCheckFailed: "Update-Prüfung fehlgeschlagen",

	// Plugins
	ErrPluginBuiltForMismatch: "Dieses Plugin wurde für eine andere McHarbor-Version erstellt und kann nicht installiert werden",
	ErrPluginNameRequired:     "Plugin-Name ist erforderlich",
	ErrPluginSourceRequired:   "Plugin-Quelle ist erforderlich",

	// Metrics
	ErrMetricsStatsFailed: "Metrik-Statistiken konnten nicht abgerufen werden",

	// Workflows
	ErrWorkflowListFailed:     "Workflows konnten nicht aufgelistet werden",
	ErrWorkflowCreateFailed:   "Workflow konnte nicht erstellt werden",
	ErrWorkflowUpdateFailed:   "Workflow konnte nicht aktualisiert werden",
	ErrWorkflowRemoveFailed:   "Workflow konnte nicht entfernt werden",
	ErrWorkflowRunFailed:      "Workflow konnte nicht ausgef\u00fchrt werden",
	ErrLinkMessageFetchFailed: "Link-Nachricht konnte nicht abgerufen werden",

	// App Store
	ErrAppStoreListFailed:      "Apps konnten nicht aufgelistet werden",
	ErrAppStoreInstallFailed:   "App konnte nicht installiert werden",
	ErrAppStoreUninstallFailed: "App konnte nicht deinstalliert werden",

	// RBAC
	ErrRBACPermissionDenied: "Sie haben keine Berechtigung, diese Aktion auszuführen",

	// System
	ErrSystemRestartNotLocal: "Neustart wird nur unterstützt, wenn McHarbor als lokaler Docker-Container läuft",

	// Roles
	ErrRoleNotFound: "Rolle nicht gefunden",
	MsgRoleCreated:  "Rolle erstellt",
	MsgRoleUpdated:  "Rolle aktualisiert",
	MsgRoleRemoved:  "Rolle entfernt",

	// Groups
	MsgGroupCreated: "Gruppe erstellt",
	MsgGroupUpdated: "Gruppe aktualisiert",
	MsgGroupRemoved: "Gruppe entfernt",

	// API Keys
	ErrAPIKeyGrantsRequired:     "Weisen Sie dem API-Schlüssel mindestens eine Rolle oder Berechtigung zu",
	ErrAPIKeyGrantInvalid:       "Eine oder mehrere Rollen, Berechtigungen oder Umgebungen existieren nicht",
	ErrAPIKeyGrantExceedsCaller: "Sie können keine Rollen oder Berechtigungen vergeben, die Sie selbst nicht besitzen",
	MsgAPIKeyUpdated:            "API-Schlüssel aktualisiert",
	MsgAPIKeyUsageCleared:       "Nutzungsverlauf der API-Schlüssel gelöscht",
	ErrAPIKeyInvalid:            "Ungültiger API-Schlüssel",
	ErrAPIKeyRevoked:            "API-Schlüssel wurde widerrufen",
	ErrAPIKeyExpired:            "API-Schlüssel ist abgelaufen",
	MsgAPIKeyCreated:            "API-Schlüssel erstellt",

	// User Roles
	ErrUserRoleExists: "Rolle ist bereits dem Benutzer zugewiesen",

	// Widgets
	MsgWidgetInstalled: "Widget installiert",

	// Identity Providers
	ErrIdentityClientRequired:   "Client-ID ist erforderlich",
	ErrIdentitySecretRequired:   "Clientgeheimnis ist erforderlich",
	ErrIdentityTenantRequired:   "Mandanten-ID ist für Entra ID-Anbieter erforderlich",
	ErrIdentityIssuerRequired:   "Issuer-URL ist für generische OIDC-Anbieter erforderlich",
	ErrIdentityMetadataRequired: "Metadaten-URL ist fuer SAML 2.0-Anbieter erforderlich",
	ErrIdentityDisabled:         "Identitätsanbieter ist deaktiviert",
	ErrOIDCStateFailed:          "Authentifizierung konnte nicht gestartet werden",
	ErrOIDCStateInvalid:         "Ungültiger oder abgelaufener Authentifizierungsstatus",
	ErrOIDCStateExpired:         "Authentifizierungssitzung abgelaufen",
	ErrOIDCExchangeFailed:       "Authentifizierung konnte nicht abgeschlossen werden",
	ErrOIDCUserInfoFailed:       "Benutzerinformationen konnten nicht abgerufen werden",
	MsgIdentityCreated:          "Identitätsanbieter erstellt",
	MsgIdentityUpdated:          "Identitätsanbieter aktualisiert",
	MsgIdentityTestSuccess:      "Verbindung erfolgreich",

	// Communication Channels
	ErrCommChannelWebhookRequired:       "Webhook-URL ist erforderlich",
	ErrCommChannelServerRequired:        "Server-URL ist erforderlich",
	ErrCommChannelTokenRequired:         "Token ist erforderlich",
	ErrCommChannelTopicRequired:         "Thema ist erforderlich",
	ErrCommChannelChatIDRequired:        "Chat-ID ist erforderlich",
	ErrCommChannelPhoneRequired:         "Telefonnummer ist erforderlich",
	ErrCommChannelSenderRequired:        "Absendernummer ist erforderlich",
	ErrCommChannelRecipientsRequired:    "Mindestens ein Empfänger ist erforderlich",
	ErrCommChannelPriorityInvalid:       "Ungültiger Prioritätswert",
	ErrCommChannelTelegramAdminRequired: "Der Telegram-Bot muss Administrator im Zielkanal oder Gruppenchat sein",
	MsgCommChannelCreated:               "Kommunikationskanal erstellt",
	MsgCommChannelUpdated:               "Kommunikationskanal aktualisiert",
	MsgCommChannelRemoved:               "Kommunikationskanal entfernt",
	MsgCommChannelTestSent:              "Testbenachrichtigung erfolgreich gesendet",

	// --- Password reset / policy ---
	ErrPasswordTooShort:      "Das Passwort ist für die aktuelle Passwortrichtlinie zu kurz",
	ErrPasswordTooWeak:       "Das Passwort erfüllt die aktuelle Passwortrichtlinie nicht",
	ErrPasswordReused:        "Dieses Passwort wurde kürzlich verwendet. Bitte wählen Sie ein anderes",
	ErrPasswordNoUpper:       "Das Passwort muss mindestens einen Großbuchstaben enthalten",
	ErrPasswordNoLower:       "Das Passwort muss mindestens einen Kleinbuchstaben enthalten",
	ErrPasswordNoDigit:       "Das Passwort muss mindestens eine Ziffer enthalten",
	ErrPasswordNoSymbol:      "Das Passwort muss mindestens ein Sonderzeichen enthalten",
	MsgPasswordResetSent:     "Falls das Konto existiert, wurde ein Link zum Zurücksetzen des Passworts gesendet",
	MsgPasswordResetConsumed: "Ihr Passwort wurde zurückgesetzt. Bitte melden Sie sich erneut an",

	// Added 2026-09-09: codes that had no message in any language map.
	// Agents
	// AI provider connections
	ErrAIDisabled: "KI-Assistent ist deaktiviert",
	// Alerts
	MsgAlertTestSent: "Testalarm gesendet",
	// Audit log forwarders
	MsgAuditForwarderCreated: "Log-Weiterleitung erstellt",
	// Container backups
	// Containers
	// Environments
	// Metrics
	// Two-factor authentication
	ErrMFAInvalidCode: "Ungültiger Zwei-Faktor-Code",
	ErrMFARequired:    "Zwei-Faktor-Authentifizierung ist erforderlich",
	// Permissions
	// Platform
	ErrPlatformUnsupported: "Auf dieser Plattform nicht unterstützt",
	// Plugins
	ErrPluginInvalidTarball:   "Ungültiges Plugin-Paket",
	ErrPluginNotInstalled:     "Das Plugin ist nicht installiert",
	ErrPluginUninstallBlocked: "Das Plugin kann nicht deinstalliert werden, solange es verwendet wird",
	ErrPluginValuesRequired:   "Plugin-Konfigurationswerte sind erforderlich",
	MsgPluginInstalled:        "Plugin installiert",
	MsgPluginUninstalled:      "Plugin deinstalliert",
	MsgPluginUpdated:          "Plugin aktualisiert",
	// Access policies
	ErrRBACPolicyCreateFailed:      "Erstellen der Richtlinie fehlgeschlagen",
	ErrRBACPolicyDeleteFailed:      "Löschen der Richtlinie fehlgeschlagen",
	ErrRBACPolicyExpressionInvalid: "Ungültiger Richtlinienausdruck",
	ErrRBACPolicyExpressionTimeout: "Zeitüberschreitung beim Richtlinienausdruck",
	ErrRBACPolicyUpdateFailed:      "Aktualisieren der Richtlinie fehlgeschlagen",
	ErrRBACTestFailed:              "Richtlinientest fehlgeschlagen",
	MsgRBACPolicyCreated:           "Richtlinie erstellt",
	MsgRBACPolicyUpdated:           "Richtlinie aktualisiert",
	MsgRBACPolicyEnabled:           "Richtlinie aktiviert",
	MsgRBACPolicyDisabled:          "Richtlinie deaktiviert",
	// SCIM
	ErrSCIMCreateFailed:    "Erstellen des SCIM-Endpunkts fehlgeschlagen",
	ErrSCIMDeleteFailed:    "Löschen des SCIM-Endpunkts fehlgeschlagen",
	ErrSCIMNotFound:        "SCIM-Ressource nicht gefunden",
	ErrSCIMUpdateFailed:    "Aktualisieren des SCIM-Endpunkts fehlgeschlagen",
	MsgSCIMEndpointCreated: "SCIM-Endpunkt erstellt",
	MsgSCIMEndpointUpdated: "SCIM-Endpunkt aktualisiert",
	// Settings — TLS
	// System reset
	// Users
	ErrUserPasswordSetFailed: "Festlegen des Passworts fehlgeschlagen",
	MsgUserPasswordAdminSet:  "Passwort aktualisiert",
	MsgUserSessionsRevoked:   "Alle Sitzungen widerrufen",

	// Compute (core half). EN carries the real strings; the other locales
	// fall back to EN until translated.
	ErrComputeUnsupportedOS: "Compute requires a Linux host. This agent runs on a platform that cannot host virtual machines or system containers.",
	ErrConsoleUnavailable:   "This guest's console is not available.",
}

var messagesES = map[MsgCode]string{
	// --- Step-up re-authentication ---
	ErrSudoRequired: "Confirme su contraseña o código de autenticación para continuar",

	// --- Secrets vault ---
	ErrSecretDecryptFailed:    "No se pudo leer el valor almacenado del secreto",
	ErrSecretRevealDenied:     "Revelar un secreto requiere una elevación aprobada para secrets.reveal",
	MsgSecretCreated:          "Secreto creado",
	MsgSecretRotated:          "Secreto rotado",
	MsgSecretUpdated:          "Secreto actualizado",
	MsgSecretRolledBack:       "Secreto revertido",
	MsgSecretRevealed:         "Secreto revelado",
	MsgSecretApplied:          "Rotación aplicada",
	MsgSecretReferencesPruned: "Referencias obsoletas eliminadas",

	// Common
	ErrUnauthorized:    "No autorizado",
	ErrForbidden:       "Prohibido",
	ErrNotFound:        "Extraviado",
	ErrInternalServer:  "Error Interno del Servidor",
	ErrInvalidBody:     "Cuerpo de solicitud no válido",
	ErrRateLimitExceed: "Límite de tarifa excedido",
	ErrPanicRecovery:   "Error Interno del Servidor",
	ErrSelfTarget:      "No se puede realizar esta acción en el contenedor McHarbor desde su propia interfaz de usuario",
	ErrProtectedTarget: "Este recurso de McHarbor esta bloqueado para mantener la aplicacion en ejecucion",
	ErrInvalidPath:     "Ruta no válida",
	ErrPathTraversal:   "Ruta no válida: recorrido de ruta no permitido",
	ErrAbsolutePathReq: "Ruta no válida: debe ser absoluta",

	// Auth
	ErrAuthRequired:         "Se requiere autenticación",
	ErrAuthAccountDisabled:  "La cuenta está deshabilitada",
	ErrAuthUsernameTaken:    "Nombre de usuario ya tomado",
	ErrAuthUsernameRequired: "Se requiere nombre de usuario y contraseña",
	ErrAuthPasswordShort:    "La contraseña debe tener al menos 8 caracteres.",
	MsgAuthLoggedOut:        "Cerrado sesión",

	// Containers
	ErrContainerNotFound:      "Contenedor no encontrado",
	ErrContainerInspectFailed: "No se pudo inspeccionar el contenedor",
	ErrContainerActionFailed:  "La acción del contenedor falló",

	// Container Image Updates
	ErrContainerImageUpdateFailed: "No se pudo actualizar la imagen del contenedor",

	// Images
	MsgImageRemoved:  "Imagen eliminada",
	MsgImageImported: "Imagen importada",

	// Volumes
	MsgVolumeCreated: "Volumen creado",
	MsgVolumeRemoved: "Volumen eliminado",

	// Networks
	MsgNetworkCreated: "Red creada",
	MsgNetworkRemoved: "Red eliminada",

	// Stacks
	ErrStackListFailed:   "No se pudieron enumerar las pilas",
	ErrStackNameRequired: "El nombre de la pila es obligatorio.",
	MsgStackDeployed:     "Pila implementada",
	MsgStackAdopted:      "Pila adoptada con éxito",
	MsgStackPruned:       "Servicios huérfanos eliminados",

	// Environments
	ErrEnvNotFound:           "Entorno no encontrado",
	ErrEnvListFailed:         "No se pudieron enumerar los entornos",
	ErrEnvCreateFailed:       "No se pudo crear el entorno",
	ErrEnvRemoveFailed:       "No se pudo eliminar el entorno",
	ErrEnvConnFailed:         "No se pudo conectar con el entorno",
	MsgEnvMigrated:           "Conexión del entorno migrada",
	MsgEnvMigrationPending:   "Esperando a que el agente conecte; el entorno sigue funcionando mientras tanto",
	MsgEnvMigrationCancelled: "Migración de conexión cancelada",
	MsgEnvMerged:             "Entornos fusionados",
	MsgEnvCreated:            "Entorno creado",
	MsgEnvRemoved:            "Entorno eliminado",

	// Terminal
	ErrTerminalFailed:  "La conexión del terminal falló",
	ErrTerminalUpgrade: "No se pudo actualizar a WebSocket",

	// Logs
	ErrLogsFailed: "No se pudieron recuperar los registros",

	// Dashboard
	ErrDashboardFailed: "No se pudieron recuperar los datos del panel",

	// Blueprints
	ErrBlueprintNotFound:        "Plano no encontrado",
	ErrBlueprintListFailed:      "No se pudieron enumerar los planos",
	ErrBlueprintCreateFailed:    "No se pudo crear el plano",
	ErrBlueprintUpdateFailed:    "No se pudo actualizar el plano",
	ErrBlueprintRemoveFailed:    "No se pudo eliminar el plano",
	ErrBlueprintNameRequired:    "El nombre es obligatorio",
	ErrBlueprintComposeRequired: "Compose Se requiere YAML",
	ErrBlueprintStackNameReq:    "El nombre de la pila es obligatorio.",

	// Reconciler
	ErrReconcilerRemoveFailed: "No se pudo eliminar la regla del conciliador",

	// Git
	ErrGitCloneFailed:  "No se pudo clonar el repositorio",
	ErrGitRemoveFailed: "No se pudo eliminar el repositorio de Git",

	// GitOps
	ErrGitOpsPreviewFailed:        "No se pudo administrar el entorno de vista previa de PR",
	ErrGitOpsStageOrderInvalid:    "Las etapas de la pipeline deben tener índices únicos ordenados",
	ErrGitOpsTargetEnvRequired:    "Cada etapa necesita un entorno de destino",
	ErrGitOpsNoCommitDetected:     "No se detectaron nuevos commits en la rama vigilada",
	ErrGitOpsWebhookSecretMissing: "Webhook secret is not configured for this repository",
	ErrGitOpsPreviewQuotaReached:  "This pipeline is already running its maximum number of preview environments",

	// Webhooks
	ErrWebhookRemoveFailed: "No se pudo eliminar el webhook",

	// Agent
	ErrAgentListFailed:       "No se pudieron enumerar los agentes",
	ErrAgentStatusFailed:     "No se pudo obtener el estado del agente",
	ErrAgentTokenFailed:      "No se pudo regenerar el token",
	MsgAgentTokenRegenerated: "Token de agente regenerado",
	MsgAgentDeployed:         "Agente implementado exitosamente",

	// Settings
	ErrSettingsFailed:       "No se pudo recuperar la configuración",
	ErrSettingsUpdateFailed: "No se pudo actualizar la configuración",
	MsgSettingsUpdated:      "Configuraciones actualizadas",
	MsgAuditLogPurged:       "Registro de auditoría borrado ({{count}} entradas eliminadas)",
	MsgActivityLogPurged:    "Registro de actividad borrado ({{count}} eventos eliminados)",

	// Users
	ErrUserNotFound:     "Usuario no encontrado",
	ErrUserRemoveFailed: "No se pudo eliminar el usuario",

	// Activity
	ErrActivityListFailed: "No se pudo recuperar la actividad",

	// Audit
	ErrAuditListFailed: "No se pudo recuperar el registro de auditoría",

	// Notifications
	ErrNotificationNotFound:     "Canal de notificación no encontrado",
	ErrNotificationListFailed:   "No se pudieron recuperar las notificaciones",
	ErrNotificationCreateFailed: "No se pudo crear el canal de notificación",
	ErrNotificationUpdateFailed: "No se pudo actualizar el canal de notificación",
	ErrNotificationRemoveFailed: "No se pudo eliminar el canal de notificación",
	ErrNotificationNameRequired: "El nombre del canal de notificación es obligatorio.",
	ErrNotificationTypeRequired: "El tipo de notificación es obligatorio.",
	ErrNotificationInvalidType:  "Tipo de notificación no válido",

	// Scans
	ErrScannerInvalid:     "Escáner no válido",
	ErrScanAlreadyRunning: "Ya se está ejecutando un análisis para esta imagen.",
	MsgScanStarted:        "Escaneo iniciado",
	MsgScannerTested:      "Prueba del escáner correcta",

	// Updates
	ErrUpdateCheckFailed: "No se pudo buscar actualizaciones",

	// Plugins
	ErrPluginBuiltForMismatch: "Este complemento se compiló para otra versión de McHarbor y no se puede instalar",
	ErrPluginNameRequired:     "El nombre del complemento es obligatorio",
	ErrPluginSourceRequired:   "Se requiere la fuente del complemento",

	// Metrics
	ErrMetricsStatsFailed: "No se pudieron recuperar las estadísticas de métricas",

	// Workflows
	ErrWorkflowListFailed:     "No se pudieron enumerar los flujos de trabajo",
	ErrWorkflowCreateFailed:   "No se pudo crear el flujo de trabajo",
	ErrWorkflowUpdateFailed:   "No se pudo actualizar el flujo de trabajo",
	ErrWorkflowRemoveFailed:   "No se pudo eliminar el flujo de trabajo",
	ErrWorkflowRunFailed:      "No se pudo ejecutar el flujo de trabajo",
	ErrLinkMessageFetchFailed: "No se pudo recuperar el mensaje del enlace",

	// App Store
	ErrAppStoreListFailed:      "No se pudieron enumerar las aplicaciones",
	ErrAppStoreInstallFailed:   "No se pudo instalar la aplicación",
	ErrAppStoreUninstallFailed: "No se pudo desinstalar la aplicación",

	// RBAC
	ErrRBACPermissionDenied: "No tienes permiso para realizar esta acción",

	// System
	ErrSystemRestartNotLocal: "El reinicio solo es compatible cuando McHarbor se ejecuta como un contenedor Docker local",

	// Roles
	ErrRoleNotFound: "Rol no encontrado",
	MsgRoleCreated:  "Rol creado",
	MsgRoleUpdated:  "Rol actualizado",
	MsgRoleRemoved:  "Rol eliminado",

	// Groups
	MsgGroupCreated: "Grupo creado",
	MsgGroupUpdated: "Grupo actualizado",
	MsgGroupRemoved: "Grupo eliminado",

	// API Keys
	ErrAPIKeyGrantsRequired:     "Asigne al menos un rol o permiso a la clave API",
	ErrAPIKeyGrantInvalid:       "Uno o más roles, permisos o entornos no existen",
	ErrAPIKeyGrantExceedsCaller: "No puede otorgar roles o permisos que usted no posee",
	MsgAPIKeyUpdated:            "Clave API actualizada",
	MsgAPIKeyUsageCleared:       "Historial de uso de claves API borrado",
	ErrAPIKeyInvalid:            "Clave API no válida",
	ErrAPIKeyRevoked:            "La clave API ha sido revocada",
	ErrAPIKeyExpired:            "La clave API ha caducado",
	MsgAPIKeyCreated:            "Clave API creada",

	// User Roles
	ErrUserRoleExists: "Rol ya asignado al usuario",

	// Widgets
	MsgWidgetInstalled: "Widget instalado",

	// Identity Providers
	ErrIdentityClientRequired:   "Se requiere ID de cliente",
	ErrIdentitySecretRequired:   "Se requiere secreto de cliente",
	ErrIdentityTenantRequired:   "Se requiere identificación de inquilino para los proveedores de Entra ID",
	ErrIdentityIssuerRequired:   "La URL del emisor es obligatoria para los proveedores genéricos de OIDC",
	ErrIdentityMetadataRequired: "La URL de metadatos es obligatoria para los proveedores de SAML 2.0",
	ErrIdentityDisabled:         "El proveedor de identidad está deshabilitado",
	ErrOIDCStateFailed:          "No se pudo iniciar la autenticación",
	ErrOIDCStateInvalid:         "Estado de autenticación no válido o caducado",
	ErrOIDCStateExpired:         "La sesión de autenticación expiró",
	ErrOIDCExchangeFailed:       "No se pudo completar la autenticación",
	ErrOIDCUserInfoFailed:       "No se pudo recuperar la información del usuario",
	MsgIdentityCreated:          "Proveedor de identidad creado",
	MsgIdentityUpdated:          "Proveedor de identidad actualizado",
	MsgIdentityTestSuccess:      "Conexión exitosa",

	// Communication Channels
	ErrCommChannelWebhookRequired:       "Se requiere la URL del webhook",
	ErrCommChannelServerRequired:        "Se requiere la URL del servidor",
	ErrCommChannelTokenRequired:         "Se requiere token",
	ErrCommChannelTopicRequired:         "Se requiere tema",
	ErrCommChannelChatIDRequired:        "Se requiere ID de chat",
	ErrCommChannelPhoneRequired:         "Se requiere número de teléfono",
	ErrCommChannelSenderRequired:        "Se requiere el número del remitente",
	ErrCommChannelRecipientsRequired:    "Se requiere al menos un destinatario",
	ErrCommChannelPriorityInvalid:       "Valor de prioridad no válido",
	ErrCommChannelTelegramAdminRequired: "El bot Telegram debe ser administrador en el canal de destino o chat grupal",
	MsgCommChannelCreated:               "Canal de comunicación creado",
	MsgCommChannelUpdated:               "Canal de comunicación actualizado",
	MsgCommChannelRemoved:               "Canal de comunicación eliminado",
	MsgCommChannelTestSent:              "Notificación de prueba enviada exitosamente",

	// --- Password reset / policy ---
	ErrPasswordTooShort:      "La contraseña es demasiado corta para la política de contraseñas actual",
	ErrPasswordTooWeak:       "La contraseña no cumple la política de contraseñas actual",
	ErrPasswordReused:        "Esta contraseña se ha utilizado recientemente. Elija una que no haya usado antes",
	ErrPasswordNoUpper:       "La contraseña debe contener al menos una letra mayúscula",
	ErrPasswordNoLower:       "La contraseña debe contener al menos una letra minúscula",
	ErrPasswordNoDigit:       "La contraseña debe contener al menos un número",
	ErrPasswordNoSymbol:      "La contraseña debe contener al menos un símbolo",
	MsgPasswordResetSent:     "Si la cuenta existe, se ha enviado un enlace para restablecer la contraseña",
	MsgPasswordResetConsumed: "Su contraseña se ha restablecido. Inicie sesión de nuevo",

	// Added 2026-09-09: codes that had no message in any language map.
	// Agents
	// AI provider connections
	ErrAIDisabled: "El asistente de IA está desactivado",
	// Alerts
	MsgAlertTestSent: "Alerta de prueba enviada",
	// Audit log forwarders
	MsgAuditForwarderCreated: "Reenviador de registros creado",
	// Container backups
	// Containers
	// Environments
	// Metrics
	// Two-factor authentication
	ErrMFAInvalidCode: "Código de dos factores no válido",
	ErrMFARequired:    "Se requiere autenticación de dos factores",
	// Permissions
	// Platform
	ErrPlatformUnsupported: "No compatible con esta plataforma",
	// Plugins
	ErrPluginInvalidTarball:   "Paquete de complemento no válido",
	ErrPluginNotInstalled:     "El complemento no está instalado",
	ErrPluginUninstallBlocked: "El complemento no se puede desinstalar mientras esté en uso",
	ErrPluginValuesRequired:   "Se requieren valores de configuración del complemento",
	MsgPluginInstalled:        "Complemento instalado",
	MsgPluginUninstalled:      "Complemento desinstalado",
	MsgPluginUpdated:          "Complemento actualizado",
	// Access policies
	ErrRBACPolicyCreateFailed:      "No se pudo crear la política",
	ErrRBACPolicyDeleteFailed:      "No se pudo eliminar la política",
	ErrRBACPolicyExpressionInvalid: "Expresión de política no válida",
	ErrRBACPolicyExpressionTimeout: "La expresión de la política agotó el tiempo de espera",
	ErrRBACPolicyUpdateFailed:      "No se pudo actualizar la política",
	ErrRBACTestFailed:              "La prueba de la política falló",
	MsgRBACPolicyCreated:           "Política creada",
	MsgRBACPolicyUpdated:           "Política actualizada",
	MsgRBACPolicyEnabled:           "Política activada",
	MsgRBACPolicyDisabled:          "Política desactivada",
	// SCIM
	ErrSCIMCreateFailed:    "No se pudo crear el punto de conexión SCIM",
	ErrSCIMDeleteFailed:    "No se pudo eliminar el punto de conexión SCIM",
	ErrSCIMNotFound:        "Recurso SCIM no encontrado",
	ErrSCIMUpdateFailed:    "No se pudo actualizar el punto de conexión SCIM",
	MsgSCIMEndpointCreated: "Punto de conexión SCIM creado",
	MsgSCIMEndpointUpdated: "Punto de conexión SCIM actualizado",
	// Settings — TLS
	// System reset
	// Users
	ErrUserPasswordSetFailed: "No se pudo establecer la contraseña",
	MsgUserPasswordAdminSet:  "Contraseña actualizada",
	MsgUserSessionsRevoked:   "Todas las sesiones revocadas",

	// Compute (core half). EN carries the real strings; the other locales
	// fall back to EN until translated.
	ErrComputeUnsupportedOS: "Compute requires a Linux host. This agent runs on a platform that cannot host virtual machines or system containers.",
	ErrConsoleUnavailable:   "This guest's console is not available.",
}

var messagesFR = map[MsgCode]string{
	// --- Step-up re-authentication ---
	ErrSudoRequired: "Confirmez votre mot de passe ou votre code d'authentification pour continuer",

	// --- Secrets vault ---
	ErrSecretDecryptFailed:    "Impossible de lire la valeur stockée du secret",
	ErrSecretRevealDenied:     "Révéler un secret nécessite une élévation approuvée pour secrets.reveal",
	MsgSecretCreated:          "Secret créé",
	MsgSecretRotated:          "Secret pivoté",
	MsgSecretUpdated:          "Secret mis à jour",
	MsgSecretRolledBack:       "Secret restauré",
	MsgSecretRevealed:         "Secret révélé",
	MsgSecretApplied:          "Rotation appliquée",
	MsgSecretReferencesPruned: "Références obsolètes supprimées",

	// Common
	ErrUnauthorized:    "Non autorisé",
	ErrForbidden:       "Interdit",
	ErrNotFound:        "Pas trouvé",
	ErrInternalServer:  "Erreur interne du serveur",
	ErrInvalidBody:     "Corps de la demande invalide",
	ErrRateLimitExceed: "Limite de débit dépassée",
	ErrPanicRecovery:   "Erreur interne du serveur",
	ErrSelfTarget:      "Impossible d'effectuer cette action sur le conteneur McHarbor à partir de sa propre interface utilisateur",
	ErrProtectedTarget: "Cette ressource McHarbor est verrouillee pour maintenir l'application en fonctionnement",
	ErrInvalidPath:     "Chemin invalide",
	ErrPathTraversal:   "Chemin invalide : parcours de chemin non autorisé",
	ErrAbsolutePathReq: "Chemin invalide : doit être absolu",

	// Auth
	ErrAuthRequired:         "Authentification requise",
	ErrAuthAccountDisabled:  "Le compte est désactivé",
	ErrAuthUsernameTaken:    "Nom d'utilisateur déjà pris",
	ErrAuthUsernameRequired: "Le nom d'utilisateur et le mot de passe sont requis",
	ErrAuthPasswordShort:    "Le mot de passe doit contenir au moins 8 caractères",
	MsgAuthLoggedOut:        "Déconnecté",

	// Containers
	ErrContainerNotFound:      "Conteneur introuvable",
	ErrContainerInspectFailed: "Échec de l'inspection du conteneur",
	ErrContainerActionFailed:  "L'action du conteneur a échoué",

	// Container Image Updates
	ErrContainerImageUpdateFailed: "Échec de la mise à jour de l'image du conteneur",

	// Images
	MsgImageRemoved:  "Image supprimée",
	MsgImageImported: "Image importée",

	// Volumes
	MsgVolumeCreated: "Volume créé",
	MsgVolumeRemoved: "Volume supprimé",

	// Networks
	MsgNetworkCreated: "Réseau créé",
	MsgNetworkRemoved: "Réseau supprimé",

	// Stacks
	ErrStackListFailed:   "Échec de la liste des piles",
	ErrStackNameRequired: "Le nom de la pile est obligatoire",
	MsgStackDeployed:     "Pile déployée",
	MsgStackAdopted:      "Pile adoptée avec succès",
	MsgStackPruned:       "Services orphelins supprimés",

	// Environments
	ErrEnvNotFound:           "Environnement introuvable",
	ErrEnvListFailed:         "Échec de la liste des environnements",
	ErrEnvCreateFailed:       "Échec de la création de l'environnement",
	ErrEnvRemoveFailed:       "Échec de la suppression de l'environnement",
	ErrEnvConnFailed:         "Échec de la connexion à l'environnement",
	MsgEnvMigrated:           "Connexion de l'environnement migrée",
	MsgEnvMigrationPending:   "En attente de l'agent ; l'environnement continue de fonctionner jusque-là",
	MsgEnvMigrationCancelled: "Migration de connexion annulée",
	MsgEnvMerged:             "Environnements fusionnés",
	MsgEnvCreated:            "Environnement créé",
	MsgEnvRemoved:            "Environnement supprimé",

	// Terminal
	ErrTerminalFailed:  "La connexion du terminal a échoué",
	ErrTerminalUpgrade: "Échec de la mise à niveau vers WebSocket",

	// Logs
	ErrLogsFailed: "Échec de la récupération des journaux",

	// Dashboard
	ErrDashboardFailed: "Échec de la récupération des données du tableau de bord",

	// Blueprints
	ErrBlueprintNotFound:        "Plan introuvable",
	ErrBlueprintListFailed:      "Échec de la liste des plans",
	ErrBlueprintCreateFailed:    "Échec de la création du plan",
	ErrBlueprintUpdateFailed:    "Échec de la mise à jour du plan",
	ErrBlueprintRemoveFailed:    "Échec de la suppression du plan",
	ErrBlueprintNameRequired:    "Le nom est requis",
	ErrBlueprintComposeRequired: "Compose YAML est requis",
	ErrBlueprintStackNameReq:    "Le nom de la pile est obligatoire",

	// Reconciler
	ErrReconcilerRemoveFailed: "Échec de la suppression de la règle de rapprochement",

	// Git
	ErrGitCloneFailed:  "Échec du clonage du référentiel",
	ErrGitRemoveFailed: "Échec de la suppression du référentiel Git",

	// GitOps
	ErrGitOpsPreviewFailed:        "Échec de la gestion de l'environnement d'aperçu RP",
	ErrGitOpsStageOrderInvalid:    "Les étapes de la pipeline doivent avoir des indices ordonnés uniques",
	ErrGitOpsTargetEnvRequired:    "Chaque étape nécessite un environnement cible",
	ErrGitOpsNoCommitDetected:     "Aucun nouveau commit détecté sur la branche surveillée",
	ErrGitOpsWebhookSecretMissing: "Webhook secret is not configured for this repository",
	ErrGitOpsPreviewQuotaReached:  "This pipeline is already running its maximum number of preview environments",

	// Webhooks
	ErrWebhookRemoveFailed: "Échec de la suppression du webhook",

	// Agent
	ErrAgentListFailed:       "Échec de la liste des agents",
	ErrAgentStatusFailed:     "Échec de l'obtention du statut d'agent",
	ErrAgentTokenFailed:      "Échec de la régénération du jeton",
	MsgAgentTokenRegenerated: "Jeton d'agent régénéré",
	MsgAgentDeployed:         "Agent déployé avec succès",

	// Settings
	ErrSettingsFailed:       "Échec de la récupération des paramètres",
	ErrSettingsUpdateFailed: "Échec de la mise à jour des paramètres",
	MsgSettingsUpdated:      "Paramètres mis à jour",
	MsgAuditLogPurged:       "Journal d'audit effacé ({{count}} entrées supprimées)",
	MsgActivityLogPurged:    "Journal d'activité effacé ({{count}} événements supprimés)",

	// Users
	ErrUserNotFound:     "Utilisateur introuvable",
	ErrUserRemoveFailed: "Échec de la suppression de l'utilisateur",

	// Activity
	ErrActivityListFailed: "Échec de la récupération de l'activité",

	// Audit
	ErrAuditListFailed: "Échec de la récupération du journal d'audit",

	// Notifications
	ErrNotificationNotFound:     "Canal de notification introuvable",
	ErrNotificationListFailed:   "Échec de la récupération des notifications",
	ErrNotificationCreateFailed: "Échec de la création du canal de notification",
	ErrNotificationUpdateFailed: "Échec de la mise à jour du canal de notification",
	ErrNotificationRemoveFailed: "Échec de la suppression du canal de notification",
	ErrNotificationNameRequired: "Le nom du canal de notification est requis",
	ErrNotificationTypeRequired: "Le type de notification est requis",
	ErrNotificationInvalidType:  "Type de notification invalide",

	// Scans
	ErrScannerInvalid:     "Scanner invalide",
	ErrScanAlreadyRunning: "Une analyse est déjà en cours pour cette image",
	MsgScanStarted:        "Analyse lancée",
	MsgScannerTested:      "Test du scanner réussi",

	// Updates
	ErrUpdateCheckFailed: "Échec de la vérification des mises à jour",

	// Plugins
	ErrPluginBuiltForMismatch: "Ce plugin a été compilé pour une autre version de McHarbor et ne peut pas être installé",
	ErrPluginNameRequired:     "Le nom du plugin est requis",
	ErrPluginSourceRequired:   "La source du plugin est requise",

	// Metrics
	ErrMetricsStatsFailed: "Échec de la récupération des statistiques des métriques",

	// Workflows
	ErrWorkflowListFailed:     "Échec de la liste des flux de travail",
	ErrWorkflowCreateFailed:   "Échec de la création du flux de travail",
	ErrWorkflowUpdateFailed:   "Échec de la mise à jour du flux de travail",
	ErrWorkflowRemoveFailed:   "Échec de la suppression du flux de travail",
	ErrWorkflowRunFailed:      "Échec de l'exécution du flux de travail",
	ErrLinkMessageFetchFailed: "Échec de la récupération du message de lien",

	// App Store
	ErrAppStoreListFailed:      "Échec de la liste des applications",
	ErrAppStoreInstallFailed:   "Échec de l'installation de l'application",
	ErrAppStoreUninstallFailed: "Échec de la désinstallation de l'application",

	// RBAC
	ErrRBACPermissionDenied: "Vous n'êtes pas autorisé à effectuer cette action",

	// System
	ErrSystemRestartNotLocal: "Le redémarrage n'est pris en charge que lorsque McHarbor s'exécute en tant que conteneur Docker local",

	// Roles
	ErrRoleNotFound: "Rôle introuvable",
	MsgRoleCreated:  "Rôle créé",
	MsgRoleUpdated:  "Rôle mis à jour",
	MsgRoleRemoved:  "Rôle supprimé",

	// Groups
	MsgGroupCreated: "Groupe créé",
	MsgGroupUpdated: "Groupe mis à jour",
	MsgGroupRemoved: "Groupe supprimé",

	// API Keys
	ErrAPIKeyGrantsRequired:     "Attribuez au moins un rôle ou une permission à la clé API",
	ErrAPIKeyGrantInvalid:       "Un ou plusieurs rôles, permissions ou environnements n'existent pas",
	ErrAPIKeyGrantExceedsCaller: "Vous ne pouvez pas accorder des rôles ou permissions que vous ne détenez pas",
	MsgAPIKeyUpdated:            "Clé API mise à jour",
	MsgAPIKeyUsageCleared:       "Historique d'utilisation des clés API effacé",
	ErrAPIKeyInvalid:            "Clé API invalide",
	ErrAPIKeyRevoked:            "La clé API a été révoquée",
	ErrAPIKeyExpired:            "La clé API a expiré",
	MsgAPIKeyCreated:            "Clé API créée",

	// User Roles
	ErrUserRoleExists: "Rôle déjà attribué à l'utilisateur",

	// Widgets
	MsgWidgetInstalled: "Widget installé",

	// Identity Providers
	ErrIdentityClientRequired:   "L'ID client est requis",
	ErrIdentitySecretRequired:   "Le secret client est requis",
	ErrIdentityTenantRequired:   "L’ID du locataire est requis pour les fournisseurs Entra ID",
	ErrIdentityIssuerRequired:   "L'URL de l'émetteur est requise pour les fournisseurs OIDC génériques",
	ErrIdentityMetadataRequired: "L'URL des métadonnées est requise pour les fournisseurs SAML 2.0",
	ErrIdentityDisabled:         "Le fournisseur d'identité est désactivé",
	ErrOIDCStateFailed:          "Échec du lancement de l'authentification",
	ErrOIDCStateInvalid:         "État d'authentification invalide ou expiré",
	ErrOIDCStateExpired:         "La session d'authentification a expiré",
	ErrOIDCExchangeFailed:       "Échec de l'authentification",
	ErrOIDCUserInfoFailed:       "Échec de la récupération des informations utilisateur",
	MsgIdentityCreated:          "Fournisseur d'identité créé",
	MsgIdentityUpdated:          "Fournisseur d'identité mis à jour",
	MsgIdentityTestSuccess:      "Connexion réussie",

	// Communication Channels
	ErrCommChannelWebhookRequired:       "L'URL du webhook est obligatoire",
	ErrCommChannelServerRequired:        "L'URL du serveur est requise",
	ErrCommChannelTokenRequired:         "Un jeton est requis",
	ErrCommChannelTopicRequired:         "Le sujet est obligatoire",
	ErrCommChannelChatIDRequired:        "L'identifiant de chat est requis",
	ErrCommChannelPhoneRequired:         "Le numéro de téléphone est requis",
	ErrCommChannelSenderRequired:        "Le numéro de l'expéditeur est requis",
	ErrCommChannelRecipientsRequired:    "Au moins un destinataire est requis",
	ErrCommChannelPriorityInvalid:       "Valeur de priorité invalide",
	ErrCommChannelTelegramAdminRequired: "Le bot Telegram doit être un administrateur du canal cible ou du chat de groupe",
	MsgCommChannelCreated:               "Canal de communication créé",
	MsgCommChannelUpdated:               "Canal de communication mis à jour",
	MsgCommChannelRemoved:               "Canal de communication supprimé",
	MsgCommChannelTestSent:              "Notification de test envoyée avec succès",

	// --- Password reset / policy ---
	ErrPasswordTooShort:      "Le mot de passe est trop court pour la politique de mots de passe actuelle",
	ErrPasswordTooWeak:       "Le mot de passe ne respecte pas la politique de mots de passe actuelle",
	ErrPasswordReused:        "Ce mot de passe a été utilisé récemment. Choisissez-en un que vous n'avez pas déjà utilisé",
	ErrPasswordNoUpper:       "Le mot de passe doit contenir au moins une lettre majuscule",
	ErrPasswordNoLower:       "Le mot de passe doit contenir au moins une lettre minuscule",
	ErrPasswordNoDigit:       "Le mot de passe doit contenir au moins un chiffre",
	ErrPasswordNoSymbol:      "Le mot de passe doit contenir au moins un symbole",
	MsgPasswordResetSent:     "Si le compte existe, un lien de réinitialisation du mot de passe a été envoyé",
	MsgPasswordResetConsumed: "Votre mot de passe a été réinitialisé. Veuillez vous reconnecter",

	// Added 2026-09-09: codes that had no message in any language map.
	// Agents
	// AI provider connections
	ErrAIDisabled: "L'assistant IA est désactivé",
	// Alerts
	MsgAlertTestSent: "Alerte de test envoyée",
	// Audit log forwarders
	MsgAuditForwarderCreated: "Transfert de journaux créé",
	// Container backups
	// Containers
	// Environments
	// Metrics
	// Two-factor authentication
	ErrMFAInvalidCode: "Code à deux facteurs invalide",
	ErrMFARequired:    "L'authentification à deux facteurs est obligatoire",
	// Permissions
	// Platform
	ErrPlatformUnsupported: "Non pris en charge sur cette plateforme",
	// Plugins
	ErrPluginInvalidTarball:   "Paquet de plugin invalide",
	ErrPluginNotInstalled:     "Le plugin n'est pas installé",
	ErrPluginUninstallBlocked: "Le plugin ne peut pas être désinstallé tant qu’il est utilisé",
	ErrPluginValuesRequired:   "Les valeurs de configuration du plugin sont obligatoires",
	MsgPluginInstalled:        "Plugin installé",
	MsgPluginUninstalled:      "Plugin désinstallé",
	MsgPluginUpdated:          "Plugin mis à jour",
	// Access policies
	ErrRBACPolicyCreateFailed:      "Échec de la création de la stratégie",
	ErrRBACPolicyDeleteFailed:      "Échec de la suppression de la stratégie",
	ErrRBACPolicyExpressionInvalid: "Expression de stratégie invalide",
	ErrRBACPolicyExpressionTimeout: "L'expression de stratégie a expiré",
	ErrRBACPolicyUpdateFailed:      "Échec de la mise à jour de la stratégie",
	ErrRBACTestFailed:              "Le test de la stratégie a échoué",
	MsgRBACPolicyCreated:           "Stratégie créée",
	MsgRBACPolicyUpdated:           "Stratégie mise à jour",
	MsgRBACPolicyEnabled:           "Stratégie activée",
	MsgRBACPolicyDisabled:          "Stratégie désactivée",
	// SCIM
	ErrSCIMCreateFailed:    "Échec de la création du point de terminaison SCIM",
	ErrSCIMDeleteFailed:    "Échec de la suppression du point de terminaison SCIM",
	ErrSCIMNotFound:        "Ressource SCIM introuvable",
	ErrSCIMUpdateFailed:    "Échec de la mise à jour du point de terminaison SCIM",
	MsgSCIMEndpointCreated: "Point de terminaison SCIM créé",
	MsgSCIMEndpointUpdated: "Point de terminaison SCIM mis à jour",
	// Settings — TLS
	// System reset
	// Users
	ErrUserPasswordSetFailed: "Échec de la définition du mot de passe",
	MsgUserPasswordAdminSet:  "Mot de passe mis à jour",
	MsgUserSessionsRevoked:   "Toutes les sessions révoquées",

	// Compute (core half). EN carries the real strings; the other locales
	// fall back to EN until translated.
	ErrComputeUnsupportedOS: "Compute requires a Linux host. This agent runs on a platform that cannot host virtual machines or system containers.",
	ErrConsoleUnavailable:   "This guest's console is not available.",
}

var messagesPT = map[MsgCode]string{
	// --- Step-up re-authentication ---
	ErrSudoRequired: "Confirme a sua palavra-passe ou código de autenticação para continuar",

	// --- Secrets vault ---
	ErrSecretDecryptFailed:    "Falha ao ler o valor armazenado do segredo",
	ErrSecretRevealDenied:     "Revelar um segredo requer uma elevação aprovada para secrets.reveal",
	MsgSecretCreated:          "Segredo criado",
	MsgSecretRotated:          "Segredo rodado",
	MsgSecretUpdated:          "Segredo atualizado",
	MsgSecretRolledBack:       "Segredo revertido",
	MsgSecretRevealed:         "Segredo revelado",
	MsgSecretApplied:          "Rotação aplicada",
	MsgSecretReferencesPruned: "Referências obsoletas removidas",

	// Common
	ErrUnauthorized:    "Não autorizado",
	ErrForbidden:       "Proibido",
	ErrNotFound:        "Não encontrado",
	ErrInternalServer:  "Erro do Servidor Interno",
	ErrInvalidBody:     "Corpo da solicitação inválido",
	ErrRateLimitExceed: "Limite de taxa excedido",
	ErrPanicRecovery:   "Erro do Servidor Interno",
	ErrSelfTarget:      "Não é possível executar esta ação no contêiner McHarbor a partir de sua própria UI",
	ErrProtectedTarget: "Este recurso do McHarbor esta bloqueado para manter o aplicativo em execucao",
	ErrInvalidPath:     "Caminho inválido",
	ErrPathTraversal:   "Caminho inválido: passagem de caminho não permitida",
	ErrAbsolutePathReq: "Caminho inválido: deve ser absoluto",

	// Auth
	ErrAuthRequired:         "Autenticação necessária",
	ErrAuthAccountDisabled:  "A conta está desativada",
	ErrAuthUsernameTaken:    "Nome de usuário já utilizado",
	ErrAuthUsernameRequired: "Nome de usuário e senha são obrigatórios",
	ErrAuthPasswordShort:    "A senha deve ter pelo menos 8 caracteres",
	MsgAuthLoggedOut:        "Desconectado",

	// Containers
	ErrContainerNotFound:      "Contêiner não encontrado",
	ErrContainerInspectFailed: "Falha ao inspecionar o contêiner",
	ErrContainerActionFailed:  "Falha na ação do contêiner",

	// Container Image Updates
	ErrContainerImageUpdateFailed: "Falha ao atualizar a imagem do contêiner",

	// Images
	MsgImageRemoved:  "Imagem removida",
	MsgImageImported: "Imagem importada",

	// Volumes
	MsgVolumeCreated: "Volume criado",
	MsgVolumeRemoved: "Volume removido",

	// Networks
	MsgNetworkCreated: "Rede criada",
	MsgNetworkRemoved: "Rede removida",

	// Stacks
	ErrStackListFailed:   "Falha ao listar pilhas",
	ErrStackNameRequired: "O nome da pilha é obrigatório",
	MsgStackDeployed:     "Pilha implantada",
	MsgStackAdopted:      "Pilha adotada com sucesso",
	MsgStackPruned:       "Serviços órfãos removidos",

	// Environments
	ErrEnvNotFound:           "Ambiente não encontrado",
	ErrEnvListFailed:         "Falha ao listar ambientes",
	ErrEnvCreateFailed:       "Falha ao criar ambiente",
	ErrEnvRemoveFailed:       "Falha ao remover ambiente",
	ErrEnvConnFailed:         "Falha ao conectar ao ambiente",
	MsgEnvMigrated:           "Ligação do ambiente migrada",
	MsgEnvMigrationPending:   "À espera de que o agente ligue; até lá o ambiente continua a funcionar",
	MsgEnvMigrationCancelled: "Migração de ligação cancelada",
	MsgEnvMerged:             "Ambientes fundidos",
	MsgEnvCreated:            "Ambiente criado",
	MsgEnvRemoved:            "Ambiente removido",

	// Terminal
	ErrTerminalFailed:  "Falha na conexão do terminal",
	ErrTerminalUpgrade: "Falha ao atualizar para WebSocket",

	// Logs
	ErrLogsFailed: "Falha ao buscar registros",

	// Dashboard
	ErrDashboardFailed: "Falha ao buscar dados do painel",

	// Blueprints
	ErrBlueprintNotFound:        "Projeto não encontrado",
	ErrBlueprintListFailed:      "Falha ao listar os projetos",
	ErrBlueprintCreateFailed:    "Falha ao criar o plano",
	ErrBlueprintUpdateFailed:    "Falha ao atualizar o plano",
	ErrBlueprintRemoveFailed:    "Falha ao remover o blueprint",
	ErrBlueprintNameRequired:    "O nome é obrigatório",
	ErrBlueprintComposeRequired: "Compose YAML é necessário",
	ErrBlueprintStackNameReq:    "O nome da pilha é obrigatório",

	// Reconciler
	ErrReconcilerRemoveFailed: "Falha ao remover a regra do reconciliador",

	// Git
	ErrGitCloneFailed:  "Falha ao clonar repositório",
	ErrGitRemoveFailed: "Falha ao remover o repositório Git",

	// GitOps
	ErrGitOpsPreviewFailed:        "Falha ao gerenciar ambiente de pré-visualização de PR",
	ErrGitOpsStageOrderInvalid:    "Os estágios da pipeline devem ter índices ordenados únicos",
	ErrGitOpsTargetEnvRequired:    "Cada estágio precisa de um ambiente de destino",
	ErrGitOpsNoCommitDetected:     "Nenhum novo commit detectado na branch monitorada",
	ErrGitOpsWebhookSecretMissing: "Webhook secret is not configured for this repository",
	ErrGitOpsPreviewQuotaReached:  "This pipeline is already running its maximum number of preview environments",

	// Webhooks
	ErrWebhookRemoveFailed: "Falha ao remover o webhook",

	// Agent
	ErrAgentListFailed:       "Falha ao listar agentes",
	ErrAgentStatusFailed:     "Falha ao obter o status do agente",
	ErrAgentTokenFailed:      "Falha ao regenerar o token",
	MsgAgentTokenRegenerated: "Token de agente regenerado",
	MsgAgentDeployed:         "Agente implantado com sucesso",

	// Settings
	ErrSettingsFailed:       "Falha ao buscar configurações",
	ErrSettingsUpdateFailed: "Falha ao atualizar as configurações",
	MsgSettingsUpdated:      "Configurações atualizadas",
	MsgAuditLogPurged:       "Registro de auditoria limpo ({{count}} entradas removidas)",
	MsgActivityLogPurged:    "Registro de atividade limpo ({{count}} eventos removidos)",

	// Users
	ErrUserNotFound:     "Usuário não encontrado",
	ErrUserRemoveFailed: "Falha ao remover usuário",

	// Activity
	ErrActivityListFailed: "Falha ao buscar atividade",

	// Audit
	ErrAuditListFailed: "Falha ao buscar o log de auditoria",

	// Notifications
	ErrNotificationNotFound:     "Canal de notificação não encontrado",
	ErrNotificationListFailed:   "Falha ao buscar notificações",
	ErrNotificationCreateFailed: "Falha ao criar canal de notificação",
	ErrNotificationUpdateFailed: "Falha ao atualizar o canal de notificação",
	ErrNotificationRemoveFailed: "Falha ao remover canal de notificação",
	ErrNotificationNameRequired: "O nome do canal de notificação é obrigatório",
	ErrNotificationTypeRequired: "O tipo de notificação é obrigatório",
	ErrNotificationInvalidType:  "Tipo de notificação inválido",

	// Scans
	ErrScannerInvalid:     "Scanner inválido",
	ErrScanAlreadyRunning: "Uma verificação já está em execução para esta imagem",
	MsgScanStarted:        "Verificação iniciada",
	MsgScannerTested:      "Teste do scanner bem-sucedido",

	// Updates
	ErrUpdateCheckFailed: "Falha ao verificar atualizações",

	// Plugins
	ErrPluginBuiltForMismatch: "Este plug-in foi criado para outra versão do McHarbor e não pode ser instalado",
	ErrPluginNameRequired:     "O nome do plug-in é obrigatório",
	ErrPluginSourceRequired:   "A fonte do plug-in é obrigatória",

	// Metrics
	ErrMetricsStatsFailed: "Falha ao buscar estatísticas de métricas",

	// Workflows
	ErrWorkflowListFailed:     "Falha ao listar fluxos de trabalho",
	ErrWorkflowCreateFailed:   "Falha ao criar fluxo de trabalho",
	ErrWorkflowUpdateFailed:   "Falha ao atualizar o fluxo de trabalho",
	ErrWorkflowRemoveFailed:   "Falha ao remover o fluxo de trabalho",
	ErrWorkflowRunFailed:      "Falha ao executar o fluxo de trabalho",
	ErrLinkMessageFetchFailed: "Falha ao buscar a mensagem do link",

	// App Store
	ErrAppStoreListFailed:      "Falha ao listar aplicativos",
	ErrAppStoreInstallFailed:   "Falha ao instalar o aplicativo",
	ErrAppStoreUninstallFailed: "Falha ao desinstalar o aplicativo",

	// RBAC
	ErrRBACPermissionDenied: "Você não tem permissão para realizar esta ação",

	// System
	ErrSystemRestartNotLocal: "O reinício só é compatível quando o McHarbor roda como contêiner Docker local",

	// Roles
	ErrRoleNotFound: "Função não encontrada",
	MsgRoleCreated:  "Função criada",
	MsgRoleUpdated:  "Função atualizada",
	MsgRoleRemoved:  "Função removida",

	// Groups
	MsgGroupCreated: "Grupo criado",
	MsgGroupUpdated: "Grupo atualizado",
	MsgGroupRemoved: "Grupo removido",

	// API Keys
	ErrAPIKeyGrantsRequired:     "Atribua pelo menos um papel ou permissão à chave API",
	ErrAPIKeyGrantInvalid:       "Um ou mais papéis, permissões ou ambientes não existem",
	ErrAPIKeyGrantExceedsCaller: "Não pode conceder papéis ou permissões que não possui",
	MsgAPIKeyUpdated:            "Chave API atualizada",
	MsgAPIKeyUsageCleared:       "Histórico de utilização das chaves API limpo",
	ErrAPIKeyInvalid:            "Chave API inválida",
	ErrAPIKeyRevoked:            "A chave API foi revogada",
	ErrAPIKeyExpired:            "A chave API expirou",
	MsgAPIKeyCreated:            "Chave API criada",

	// User Roles
	ErrUserRoleExists: "Função já atribuída ao usuário",

	// Widgets
	MsgWidgetInstalled: "Widget instalado",

	// Identity Providers
	ErrIdentityClientRequired:   "O ID do cliente é obrigatório",
	ErrIdentitySecretRequired:   "O segredo do cliente é obrigatório",
	ErrIdentityTenantRequired:   "O ID do locatário é necessário para provedores de ID Entra",
	ErrIdentityIssuerRequired:   "O URL do emissor é obrigatório para provedores OIDC genéricos",
	ErrIdentityMetadataRequired: "O URL de metadados é obrigatório para provedores SAML 2.0",
	ErrIdentityDisabled:         "O provedor de identidade está desativado",
	ErrOIDCStateFailed:          "Falha ao iniciar a autenticação",
	ErrOIDCStateInvalid:         "Estado de autenticação inválido ou expirado",
	ErrOIDCStateExpired:         "A sessão de autenticação expirou",
	ErrOIDCExchangeFailed:       "Falha ao concluir a autenticação",
	ErrOIDCUserInfoFailed:       "Falha ao recuperar informações do usuário",
	MsgIdentityCreated:          "Provedor de identidade criado",
	MsgIdentityUpdated:          "Provedor de identidade atualizado",
	MsgIdentityTestSuccess:      "Conexão bem-sucedida",

	// Communication Channels
	ErrCommChannelWebhookRequired:       "O URL do webhook é obrigatório",
	ErrCommChannelServerRequired:        "O URL do servidor é obrigatório",
	ErrCommChannelTokenRequired:         "O token é obrigatório",
	ErrCommChannelTopicRequired:         "O tópico é obrigatório",
	ErrCommChannelChatIDRequired:        "O ID do bate-papo é obrigatório",
	ErrCommChannelPhoneRequired:         "O número de telefone é obrigatório",
	ErrCommChannelSenderRequired:        "O número do remetente é obrigatório",
	ErrCommChannelRecipientsRequired:    "É necessário pelo menos um destinatário",
	ErrCommChannelPriorityInvalid:       "Valor de prioridade inválido",
	ErrCommChannelTelegramAdminRequired: "O bot Telegram deve ser um administrador no canal de destino ou chat em grupo",
	MsgCommChannelCreated:               "Canal de comunicação criado",
	MsgCommChannelUpdated:               "Canal de comunicação atualizado",
	MsgCommChannelRemoved:               "Canal de comunicação removido",
	MsgCommChannelTestSent:              "Notificação de teste enviada com sucesso",

	// --- Password reset / policy ---
	ErrPasswordTooShort:      "A senha é demasiado curta para a política de senhas atual",
	ErrPasswordTooWeak:       "A senha não cumpre a política de senhas atual",
	ErrPasswordReused:        "Esta senha foi utilizada recentemente. Escolha uma que ainda não tenha usado",
	ErrPasswordNoUpper:       "A senha deve conter pelo menos uma letra maiúscula",
	ErrPasswordNoLower:       "A senha deve conter pelo menos uma letra minúscula",
	ErrPasswordNoDigit:       "A senha deve conter pelo menos um número",
	ErrPasswordNoSymbol:      "A senha deve conter pelo menos um símbolo",
	MsgPasswordResetSent:     "Se a conta existir, foi enviado um link de redefinição de senha",
	MsgPasswordResetConsumed: "A sua senha foi redefinida. Inicie sessão novamente",

	// Added 2026-09-09: codes that had no message in any language map.
	// Agents
	// AI provider connections
	ErrAIDisabled: "O assistente de IA está desativado",
	// Alerts
	MsgAlertTestSent: "Alerta de teste enviado",
	// Audit log forwarders
	MsgAuditForwarderCreated: "Encaminhador de registos criado",
	// Container backups
	// Containers
	// Environments
	// Metrics
	// Two-factor authentication
	ErrMFAInvalidCode: "Código de dois fatores inválido",
	ErrMFARequired:    "É necessária a autenticação de dois fatores",
	// Permissions
	// Platform
	ErrPlatformUnsupported: "Não suportado nesta plataforma",
	// Plugins
	ErrPluginInvalidTarball:   "Pacote de plugin inválido",
	ErrPluginNotInstalled:     "O plugin não está instalado",
	ErrPluginUninstallBlocked: "O plugin não pode ser desinstalado enquanto estiver em utilização",
	ErrPluginValuesRequired:   "São obrigatórios valores de configuração do plugin",
	MsgPluginInstalled:        "Plugin instalado",
	MsgPluginUninstalled:      "Plugin desinstalado",
	MsgPluginUpdated:          "Plugin atualizado",
	// Access policies
	ErrRBACPolicyCreateFailed:      "Falha ao criar a política",
	ErrRBACPolicyDeleteFailed:      "Falha ao eliminar a política",
	ErrRBACPolicyExpressionInvalid: "Expressão de política inválida",
	ErrRBACPolicyExpressionTimeout: "A expressão da política excedeu o tempo limite",
	ErrRBACPolicyUpdateFailed:      "Falha ao atualizar a política",
	ErrRBACTestFailed:              "O teste da política falhou",
	MsgRBACPolicyCreated:           "Política criada",
	MsgRBACPolicyUpdated:           "Política atualizada",
	MsgRBACPolicyEnabled:           "Política ativada",
	MsgRBACPolicyDisabled:          "Política desativada",
	// SCIM
	ErrSCIMCreateFailed:    "Falha ao criar o ponto final SCIM",
	ErrSCIMDeleteFailed:    "Falha ao eliminar o ponto final SCIM",
	ErrSCIMNotFound:        "Recurso SCIM não encontrado",
	ErrSCIMUpdateFailed:    "Falha ao atualizar o ponto final SCIM",
	MsgSCIMEndpointCreated: "Ponto final SCIM criado",
	MsgSCIMEndpointUpdated: "Ponto final SCIM atualizado",
	// Settings — TLS
	// System reset
	// Users
	ErrUserPasswordSetFailed: "Falha ao definir a palavra-passe",
	MsgUserPasswordAdminSet:  "Palavra-passe atualizada",
	MsgUserSessionsRevoked:   "Todas as sessões revogadas",

	// Compute (core half). EN carries the real strings; the other locales
	// fall back to EN until translated.
	ErrComputeUnsupportedOS: "Compute requires a Linux host. This agent runs on a platform that cannot host virtual machines or system containers.",
	ErrConsoleUnavailable:   "This guest's console is not available.",
}
