// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package i18n holds the message codes and translations that let the backend return codes instead of raw error text.
package i18n

// MsgCode is a machine-readable message identifier returned in API responses.
type MsgCode string

// --- Common ---
const (
	ErrUnauthorized    MsgCode = "err.unauthorized"
	ErrForbidden       MsgCode = "err.forbidden"
	ErrNotFound        MsgCode = "err.not_found"
	ErrInternalServer  MsgCode = "err.internal_server"
	ErrInvalidBody     MsgCode = "err.invalid_body"
	ErrRateLimitExceed MsgCode = "err.rate_limit_exceeded"
	ErrPanicRecovery   MsgCode = "err.panic_recovery"
	ErrSelfTarget      MsgCode = "err.self_target"
	ErrProtectedTarget MsgCode = "err.protected_target"
	ErrInvalidPath     MsgCode = "err.invalid_path"
	ErrPathTraversal   MsgCode = "err.path_traversal"
	ErrAbsolutePathReq MsgCode = "err.absolute_path_required"
)

// --- Auth ---
const (
	ErrAuthRequired         MsgCode = "err.auth.required"
	ErrAuthAccountDisabled  MsgCode = "err.auth.account_disabled"
	ErrAuthUsernameTaken    MsgCode = "err.auth.username_taken"
	ErrAuthUsernameRequired MsgCode = "err.auth.username_required"
	ErrAuthPasswordShort    MsgCode = "err.auth.password_short"
	MsgAuthLoggedOut        MsgCode = "msg.auth.logged_out"
)

// --- Containers ---
const (
	ErrContainerNotFound      MsgCode = "err.container.not_found"
	ErrContainerInspectFailed MsgCode = "err.container.inspect_failed"
	ErrContainerActionFailed  MsgCode = "err.container.action_failed"
)

// --- Container Image Updates ---
const (
	ErrContainerImageUpdateFailed MsgCode = "err.container.image_update_failed"
)

// --- Images ---
const (
	MsgImageRemoved  MsgCode = "msg.image.removed"
	MsgImageImported MsgCode = "msg.image.imported"
)

// --- Volumes ---
const (
	MsgVolumeCreated MsgCode = "msg.volume.created"
	MsgVolumeRemoved MsgCode = "msg.volume.removed"
)

// --- Networks ---
const (
	MsgNetworkCreated MsgCode = "msg.network.created"
	MsgNetworkRemoved MsgCode = "msg.network.removed"
)

// --- Stacks ---
const (
	ErrStackListFailed   MsgCode = "err.stack.list_failed"
	ErrStackNameRequired MsgCode = "err.stack.name_required"
	MsgStackDeployed     MsgCode = "msg.stack.deployed"
	MsgStackAdopted      MsgCode = "msg.stack.adopted"
	MsgStackPruned       MsgCode = "msg.stack.pruned"
)

// --- Step-up re-authentication ---
const (
	ErrSudoRequired MsgCode = "err.auth.sudo_required"
)

// --- Secrets vault ---
const (
	ErrSecretDecryptFailed    MsgCode = "err.secret.decrypt_failed"
	ErrSecretRevealDenied     MsgCode = "err.secret.reveal_denied"
	MsgSecretCreated          MsgCode = "msg.secret.created"
	MsgSecretRotated          MsgCode = "msg.secret.rotated"
	MsgSecretUpdated          MsgCode = "msg.secret.updated"
	MsgSecretRolledBack       MsgCode = "msg.secret.rolled_back"
	MsgSecretRevealed         MsgCode = "msg.secret.revealed"
	MsgSecretApplied          MsgCode = "msg.secret.applied"
	MsgSecretReferencesPruned MsgCode = "msg.secret.references_pruned"
)

// --- Environments ---
const (
	ErrEnvNotFound     MsgCode = "err.env.not_found"
	ErrEnvListFailed   MsgCode = "err.env.list_failed"
	ErrEnvCreateFailed MsgCode = "err.env.create_failed"
	ErrEnvRemoveFailed MsgCode = "err.env.remove_failed"
	ErrEnvConnFailed   MsgCode = "err.env.connection_failed"

	MsgEnvCreated            MsgCode = "msg.env.created"
	MsgEnvRemoved            MsgCode = "msg.env.removed"
	MsgEnvMigrated           MsgCode = "msg.env.migrated"
	MsgEnvMigrationPending   MsgCode = "msg.env.migration_pending"
	MsgEnvMigrationCancelled MsgCode = "msg.env.migration_cancelled"
	MsgEnvMerged             MsgCode = "msg.env.merged"
)

// --- Terminal ---
const (
	ErrTerminalFailed  MsgCode = "err.terminal.failed"
	ErrTerminalUpgrade MsgCode = "err.terminal.upgrade_failed"
)

// --- Logs ---
const (
	ErrLogsFailed MsgCode = "err.logs.failed"
)

// --- Dashboard ---
const (
	ErrDashboardFailed MsgCode = "err.dashboard.failed"
)

// --- Blueprints ---
const (
	ErrBlueprintNotFound        MsgCode = "err.blueprint.not_found"
	ErrBlueprintListFailed      MsgCode = "err.blueprint.list_failed"
	ErrBlueprintCreateFailed    MsgCode = "err.blueprint.create_failed"
	ErrBlueprintUpdateFailed    MsgCode = "err.blueprint.update_failed"
	ErrBlueprintRemoveFailed    MsgCode = "err.blueprint.remove_failed"
	ErrBlueprintNameRequired    MsgCode = "err.blueprint.name_required"
	ErrBlueprintComposeRequired MsgCode = "err.blueprint.compose_required"
	ErrBlueprintStackNameReq    MsgCode = "err.blueprint.stack_name_required"
)

// --- Reconciler ---
const (
	ErrReconcilerRemoveFailed MsgCode = "err.reconciler.remove_failed"
)

// --- Git ---
const (
	ErrGitCloneFailed  MsgCode = "err.git.clone_failed"
	ErrGitRemoveFailed MsgCode = "err.git.remove_failed"
)

// --- GitOps ---
const (
	ErrGitOpsPreviewFailed        MsgCode = "err.gitops.preview_failed"
	ErrGitOpsStageOrderInvalid    MsgCode = "err.gitops.stage_order_invalid"
	ErrGitOpsTargetEnvRequired    MsgCode = "err.gitops.target_env_required"
	ErrGitOpsNoCommitDetected     MsgCode = "err.gitops.no_commit_detected"
	ErrGitOpsWebhookSecretMissing MsgCode = "err.gitops.webhook_secret_missing"
	ErrGitOpsPreviewQuotaReached  MsgCode = "err.gitops.preview_quota_reached"
)

// --- Webhooks ---
const (
	ErrWebhookRemoveFailed MsgCode = "err.webhook.remove_failed"
)

// --- Agent ---
const (
	ErrAgentListFailed       MsgCode = "err.agent.list_failed"
	ErrAgentStatusFailed     MsgCode = "err.agent.status_failed"
	ErrAgentTokenFailed      MsgCode = "err.agent.token_failed"
	MsgAgentTokenRegenerated MsgCode = "msg.agent.token_regenerated"
	MsgAgentDeployed         MsgCode = "msg.agent.deployed"
)

// --- Settings ---
const (
	ErrSettingsFailed       MsgCode = "err.settings.failed"
	ErrSettingsUpdateFailed MsgCode = "err.settings.update_failed"
	MsgSettingsUpdated      MsgCode = "msg.settings.updated"
	MsgAuditLogPurged       MsgCode = "msg.audit_log.purged"
	MsgActivityLogPurged    MsgCode = "msg.activity_log.purged"
)

// --- Users ---
const (
	ErrUserNotFound     MsgCode = "err.user.not_found"
	ErrUserRemoveFailed MsgCode = "err.user.remove_failed"
)

// --- Activity ---
const (
	ErrActivityListFailed MsgCode = "err.activity.list_failed"
)

// --- Audit ---
const (
	ErrAuditListFailed       MsgCode = "err.audit.list_failed"
	MsgAuditForwarderCreated MsgCode = "msg.audit.forwarder_created"
)

// --- Notifications ---
const (
	ErrNotificationNotFound     MsgCode = "err.notification.not_found"
	ErrNotificationListFailed   MsgCode = "err.notification.list_failed"
	ErrNotificationCreateFailed MsgCode = "err.notification.create_failed"
	ErrNotificationUpdateFailed MsgCode = "err.notification.update_failed"
	ErrNotificationRemoveFailed MsgCode = "err.notification.remove_failed"
	ErrNotificationNameRequired MsgCode = "err.notification.name_required"
	ErrNotificationTypeRequired MsgCode = "err.notification.type_required"
	ErrNotificationInvalidType  MsgCode = "err.notification.invalid_type"
)

// --- Scans ---
const (
	ErrScannerInvalid     MsgCode = "err.scan.scanner_invalid"
	ErrScanAlreadyRunning MsgCode = "err.scan.already_running"
	MsgScanStarted        MsgCode = "msg.scan.started"

	MsgScannerTested MsgCode = "msg.scanner.tested"
)

// --- Updates ---
const (
	ErrUpdateCheckFailed MsgCode = "err.update.check_failed"
)

// --- Update channels (prerelease) ---
const (
	ErrUpdateDowngradeRefused        MsgCode = "err.update.downgrade_refused"
	ErrUpdateMigrationBlocksStable   MsgCode = "err.update.migration_blocks_stable"
	ErrUpdateReturnOnPrereleaseHost  MsgCode = "err.update.return_on_prerelease_host"
	ErrAgentNoStableRelease          MsgCode = "err.agent.no_stable_release"
	ErrPluginNoStableRelease         MsgCode = "err.plugin.no_stable_release"
	ErrAgentNotConnected             MsgCode = "err.agent.not_connected"
	ErrImageDigestPinnedNoPrerelease MsgCode = "err.image.digest_pinned_no_prerelease"
	ErrUpdatePrereleaseOff           MsgCode = "err.update.prerelease_off"
)

// --- Plugins ---
const (
	ErrPluginBuiltForMismatch MsgCode = "err.plugin.built_for_mismatch"
	ErrPluginNameRequired     MsgCode = "err.plugin.name_required"
	ErrPluginSourceRequired   MsgCode = "err.plugin.source_required"
)

// --- Alerts ---
const (
	MsgAlertTestSent MsgCode = "msg.alert.test_sent"
)

// --- Metrics ---
const (
	ErrMetricsStatsFailed MsgCode = "err.metrics.stats_failed"
)

// --- Workflows ---
const (
	ErrWorkflowListFailed     MsgCode = "err.workflow.list_failed"
	ErrWorkflowCreateFailed   MsgCode = "err.workflow.create_failed"
	ErrWorkflowUpdateFailed   MsgCode = "err.workflow.update_failed"
	ErrWorkflowRemoveFailed   MsgCode = "err.workflow.remove_failed"
	ErrWorkflowRunFailed      MsgCode = "err.workflow.run_failed"
	ErrLinkMessageFetchFailed MsgCode = "err.workflow.link_message_fetch_failed"
)

// --- App Store ---
const (
	ErrAppStoreListFailed      MsgCode = "err.appstore.list_failed"
	ErrAppStoreInstallFailed   MsgCode = "err.appstore.install_failed"
	ErrAppStoreUninstallFailed MsgCode = "err.appstore.uninstall_failed"
)

// --- RBAC ---
const (
	ErrRBACPermissionDenied MsgCode = "err.rbac.permission_denied"
)

// --- System ---
// Codes for self-management actions on the McHarbor application
// (restart, future install / uninstall hooks). The endpoint that
// schedules a restart lives in modules/system.
const (
	ErrSystemRestartNotLocal MsgCode = "err.system.restart_not_local"
)

// --- Roles ---
const (
	ErrRoleNotFound MsgCode = "err.role.not_found"
	MsgRoleCreated  MsgCode = "msg.role.created"
	MsgRoleUpdated  MsgCode = "msg.role.updated"
	MsgRoleRemoved  MsgCode = "msg.role.removed"
)

// --- Groups ---
const (
	MsgGroupCreated MsgCode = "msg.group.created"
	MsgGroupUpdated MsgCode = "msg.group.updated"
	MsgGroupRemoved MsgCode = "msg.group.removed"
)

// --- API Keys ---
const (
	ErrAPIKeyInvalid MsgCode = "err.api_key.invalid"
	ErrAPIKeyRevoked MsgCode = "err.api_key.revoked"
	ErrAPIKeyExpired MsgCode = "err.api_key.expired"
	MsgAPIKeyCreated MsgCode = "msg.api_key.created"

	ErrAPIKeyGrantsRequired     MsgCode = "err.api_key.grants_required"
	ErrAPIKeyGrantInvalid       MsgCode = "err.api_key.grant_invalid"
	ErrAPIKeyGrantExceedsCaller MsgCode = "err.api_key.grant_exceeds_caller"
	MsgAPIKeyUpdated            MsgCode = "msg.api_key.updated"

	MsgAPIKeyUsageCleared MsgCode = "msg.api_key.usage_cleared"
)

// --- User Roles ---
const (
	ErrUserRoleExists MsgCode = "err.user_role.exists"
)

// --- Widgets ---
const (
	MsgWidgetInstalled MsgCode = "msg.widget.installed"
)

// --- Identity Providers ---
const (
	ErrIdentityClientRequired   MsgCode = "err.identity.client_id_required"
	ErrIdentitySecretRequired   MsgCode = "err.identity.client_secret_required"
	ErrIdentityTenantRequired   MsgCode = "err.identity.tenant_id_required"
	ErrIdentityIssuerRequired   MsgCode = "err.identity.issuer_url_required"
	ErrIdentityMetadataRequired MsgCode = "err.identity.metadata_url_required"
	ErrIdentityDisabled         MsgCode = "err.identity.disabled"
	ErrOIDCStateFailed          MsgCode = "err.oidc.state_failed"
	ErrOIDCStateInvalid         MsgCode = "err.oidc.state_invalid"
	ErrOIDCStateExpired         MsgCode = "err.oidc.state_expired"
	ErrOIDCExchangeFailed       MsgCode = "err.oidc.exchange_failed"
	ErrOIDCUserInfoFailed       MsgCode = "err.oidc.userinfo_failed"
	MsgIdentityCreated          MsgCode = "msg.identity.created"
	MsgIdentityUpdated          MsgCode = "msg.identity.updated"
	MsgIdentityTestSuccess      MsgCode = "msg.identity.test_success"
)

// --- Communication Channels ---
const (
	ErrCommChannelWebhookRequired       MsgCode = "err.comm_channel.webhook_required"
	ErrCommChannelServerRequired        MsgCode = "err.comm_channel.server_required"
	ErrCommChannelTokenRequired         MsgCode = "err.comm_channel.token_required"
	ErrCommChannelTopicRequired         MsgCode = "err.comm_channel.topic_required"
	ErrCommChannelChatIDRequired        MsgCode = "err.comm_channel.chat_id_required"
	ErrCommChannelPhoneRequired         MsgCode = "err.comm_channel.phone_required"
	ErrCommChannelSenderRequired        MsgCode = "err.comm_channel.sender_required"
	ErrCommChannelRecipientsRequired    MsgCode = "err.comm_channel.recipients_required"
	ErrCommChannelPriorityInvalid       MsgCode = "err.comm_channel.priority_invalid"
	ErrCommChannelTelegramAdminRequired MsgCode = "err.comm_channel.telegram_admin_required"
	MsgCommChannelCreated               MsgCode = "msg.comm_channel.created"
	MsgCommChannelUpdated               MsgCode = "msg.comm_channel.updated"
	MsgCommChannelRemoved               MsgCode = "msg.comm_channel.removed"
	MsgCommChannelTestSent              MsgCode = "msg.comm_channel.test_sent"
)

// --- Password reset / policy ---
const (
	ErrPasswordTooShort      MsgCode = "err.password.too_short"
	ErrPasswordTooWeak       MsgCode = "err.password.too_weak"
	ErrPasswordReused        MsgCode = "err.password.reused"
	ErrPasswordNoUpper       MsgCode = "err.password.no_upper"
	ErrPasswordNoLower       MsgCode = "err.password.no_lower"
	ErrPasswordNoDigit       MsgCode = "err.password.no_digit"
	ErrPasswordNoSymbol      MsgCode = "err.password.no_symbol"
	MsgPasswordResetSent     MsgCode = "msg.password_reset.sent"
	MsgPasswordResetConsumed MsgCode = "msg.password_reset.consumed"
)

// --- SCIM ---
const (
	ErrSCIMNotFound        MsgCode = "err.scim.not_found"
	ErrSCIMCreateFailed    MsgCode = "err.scim.create_failed"
	ErrSCIMUpdateFailed    MsgCode = "err.scim.update_failed"
	ErrSCIMDeleteFailed    MsgCode = "err.scim.delete_failed"
	MsgSCIMEndpointCreated MsgCode = "msg.scim.endpoint_created"
	MsgSCIMEndpointUpdated MsgCode = "msg.scim.endpoint_updated"
)

// --- Plugin install / update ---
const (
	ErrPluginInvalidTarball MsgCode = "err.plugin.invalid_tarball"
	ErrPluginNotInstalled   MsgCode = "err.plugin.not_installed"
	MsgPluginInstalled      MsgCode = "msg.plugin.installed"
	MsgPluginUpdated        MsgCode = "msg.plugin.updated"
	MsgPluginUninstalled    MsgCode = "msg.plugin.uninstalled"
)

// --- Plugin install flow (additional) ---
const (
	ErrPluginValuesRequired   MsgCode = "err.plugin.values_required"
	ErrPluginUninstallBlocked MsgCode = "err.plugin.uninstall_blocked"
	ErrPlatformUnsupported    MsgCode = "err.platform.unsupported"
)

// --- User account lifecycle ---
const (
	ErrUserPasswordSetFailed MsgCode = "err.user.password_set_failed"
	MsgUserPasswordAdminSet  MsgCode = "msg.user.password_admin_set"
	MsgUserSessionsRevoked   MsgCode = "msg.user.sessions_revoked"
)

// --- RBAC policies ---
const (
	ErrRBACPolicyCreateFailed      MsgCode = "err.rbac.policy_create_failed"
	ErrRBACPolicyUpdateFailed      MsgCode = "err.rbac.policy_update_failed"
	ErrRBACPolicyDeleteFailed      MsgCode = "err.rbac.policy_delete_failed"
	ErrRBACPolicyExpressionInvalid MsgCode = "err.rbac.policy_expression_invalid"
	ErrRBACPolicyExpressionTimeout MsgCode = "err.rbac.policy_expression_timeout"
	ErrRBACTestFailed              MsgCode = "err.rbac.test_failed"
	MsgRBACPolicyCreated           MsgCode = "msg.rbac.policy_created"
	MsgRBACPolicyUpdated           MsgCode = "msg.rbac.policy_updated"
	MsgRBACPolicyEnabled           MsgCode = "msg.rbac.policy_enabled"
	MsgRBACPolicyDisabled          MsgCode = "msg.rbac.policy_disabled"

	ErrAIDisabled MsgCode = "err.ai.disabled"
)

// --- MFA ---
const (
	ErrMFAInvalidCode MsgCode = "err.mfa.invalid_code"
	ErrMFARequired    MsgCode = "err.mfa.required"
)

// --- License ---
const (
	ErrComputeUnsupportedOS MsgCode = "err.compute.unsupported_os"
	ErrConsoleUnavailable   MsgCode = "err.compute.console_unavailable"
)
