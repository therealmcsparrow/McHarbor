# Changelog archive

McHarbor versions before 2026.10.01, newest first. Later versions are in [CHANGELOG.md](CHANGELOG.md).

## [2.0.8] - 2026-07-26

### Added
- **First-run wizard.** New `FirstRunWizard` component (`resources/components/FirstRunWizard.tsx`) walks new operators through a 5-minute setup: welcome, add an environment, install an app, customize the dashboard, optionally configure notifications, and finish. State is persisted in `localStorage` via a new `onboarding` Zustand store so it doesn't re-show on every visit. Operators can skip any step or restart from Settings.
- **In-app help system.** New `HelpButton` component (`resources/components/HelpButton.tsx`) renders a context-aware "?" button on every page. The per-route help registry maps `/containers`, `/images`, `/volumes`, `/networks`, `/stacks`, `/environments`, `/appstore`, `/workflows`, `/git`, `/gitops`, `/dashboard`, and `/settings` to topic descriptions. The help dialog also includes the keyboard-shortcut cheatsheet.
- **Keyboard shortcuts.** New `useShortcuts` hook and `useGlobalShortcuts` helper (`resources/hooks/useShortcuts.ts`) drive a navigation map: `g d` → Dashboard, `g c/o` → Containers, `g i` → Images, `g v` → Volumes, `g n` → Networks, `g s` → Stacks, `g e` → Environments, `g a` → App Store, `g w` → Workflows, `g g` → GitOps, `g t` → Git, `g l` → Logs, `g r` → Refresh, `?` → Cheatsheet, `Esc` → Close dialog. Shortcuts are disabled inside inputs except for the global palette and escape.
- **Shortcuts cheatsheet.** New `ShortcutsCheatsheet` dialog (`resources/components/ShortcutsCheatsheet.tsx`) lists every shortcut grouped by Navigation / Actions / View. Triggered by `?` or from the help dialog.
- **Skeleton loaders.** New `Skeleton`, `CardSkeleton`, `TableSkeleton`, `ChartSkeleton`, and `WidgetSkeleton` components in `resources/components/ui/Skeleton.tsx` replace blank spinners with shimmer placeholders that match the eventual layout. Reduces CLS and improves perceived performance on slower networks.
- **Empty-state component with illustrations.** New `EmptyState`, `InlineEmpty`, and `NoResults` components in `resources/components/ui/EmptyState.tsx` plus 6 inline SVG illustrations in `resources/components/Illustrations.tsx` (containers, images, networks, stacks, environments, search). Use across list pages where the data is empty or filtered to nothing.
- **Bulk operations UI.** New `BulkActionBar`, `BulkProgressDialog`, `useBatchProgress`, and `runBatch` helpers in `resources/components/BulkOperations.tsx`. Operators select rows in a table, the bar appears at the top with the selection count and available actions, and the progress dialog shows per-item success / failure status with concurrent execution.
- **Toasts with action buttons.** New `useActionToasts` hook (`resources/hooks/useActionToasts.tsx`) wraps `sonner` with `success`, `error`, `info`, and `undoable` variants that take an optional action button. Replace existing "View" / "Undo" / "Refresh" / "Open" toasts throughout the app.
- **What's New overlay.** New `WhatsNewOverlay` component (`resources/components/WhatsNewOverlay.tsx`) shows a "What's new in X.Y.Z" dialog the first time a user visits after a version bump. The release list is keyed by version in code, and the "last seen version" is persisted in `localStorage`.
- **Breadcrumbs and favorites on every page.** `PageHeader` now accepts an optional `breadcrumbs` array and a `favoritePath`. Breadcrumbs render at the top of the page; the favorite star toggles the page in/out of the `navigation` store and the sidebar reads from it to show a "Favorites" section.
- **Saved searches.** New `savedSearches` Zustand store with persistence, plus `SavedSearchChips` and `SaveSearchButton` components. Operators can name and re-apply their filter combinations from any list page.
- **Recents and favorites stores.** New `navigation` Zustand store tracks the last 10 visited pages (shown in the sidebar) and a list of starred favorites.
- **Dashboard templates.** New `modules/dashboard/templates.ts` defines 5 templates — Homelab, DevOps, Production, Monitoring, and Starter — that operators can apply in one click to populate a dashboard with a curated set of widgets.

### Changed
- **AppLayout wires the new overlays.** The FirstRunWizard, ShortcutsCheatsheet, and WhatsNewOverlay are all mounted at the AppLayout level so they appear across the app without per-page work.
- **PageHeader supports recents tracking.** Pass a `trackRecent` prop and the page's path gets added to the recents store automatically.

## [2.0.7] - 2026-07-25

### Fixed
- **Container update reset custom network to bridge.** `replacementContainerSpec` in `core/containers/service.go` overrode `HostConfig.NetworkMode` with the request value whenever `req.NetworkMode != nil`, even if the value was an empty string. An empty string was interpreted as "no network mode" by Docker, dropping the container onto the default `bridge` network. The check now ignores empty strings (`req.NetworkMode != nil && *req.NetworkMode != ""`), so updates that don't touch the network field preserve the original custom network.
- **Container move replaced the image reference with a local snapshot.** Moving a container between agents or to/from the McHarbor server created the target container with the snapshot reference (`mcharbor-move-snapshot-...`) instead of the original external image (e.g. `nginx:latest`). After transferring the snapshot image, the move service now tags the snapshot with the original image reference on the target daemon and creates the container with that original reference, so the moved container keeps the correct image label.
- **Self-update settings appeared to save but always reverted.** `Settings()` in `core/updates/self_update.go` declared `sql.NullString` variables and assigned `.String` but never set `.Valid = true`, so the null guards at the bottom of the function always fired and the defaults were returned on every read. Replaced the broken `sql.NullString` logic with explicit `foundInterval` / `foundEnabled` / `foundLastSeen` boolean flags so persisted values are actually returned.
- **Self-update toggle saved but the UI flipped back immediately.** Same root cause as the previous fix — the `Settings` endpoint was returning `Enabled: true` and `IntervalHours: 24` no matter what the user toggled, so the toggle reset to its default state on the next render.
- **Self-update page never listed configured notification channels.** `SelfUpdateSettingsCard` was calling `GET /notifications`, which does not exist — the real endpoint is `GET /communication-channels`. Switched the card to use the existing `useNotificationChannels()` hook so configured channels appear and can be toggled for self-update notifications. Also fixed the rendered field name (`c.type` → `c.channelType`) to match the `CommunicationChannel` type.
- **`PUT /api/updates/settings` returned 500 on every save.** `upsertSetting` was using `ON CONFLICT(category, key) DO UPDATE`, but the `settings` table only has a `UNIQUE` constraint on `key` — SQLite rejected the upsert with `ON CONFLICT clause does not match any PRIMARY KEY or UNIQUE constraint`. Switched to `ON CONFLICT(key) DO UPDATE` (and added `category = excluded.category` to the update) so saves succeed and existing rows are replaced.

### Changed
- **Self-update notification channel selector is now a toggle, not a checkbox.** Replaced the native `<input type="checkbox">` in `SelfUpdateSettingsCard` with the existing `Switch` component, added `aria-label` on each row, and stacked the channel name + type on the left so the layout reads naturally with the toggle on the right.

### Security
- **`react-router` upgraded from `7.12.0` to `8.3.0` to clear the CSRF advisory** (`GHSA-qwww-vcr4-c8h2`). The npm-audit fix recommendation pointed at `7.11.0`, but that version has 12 other open advisories; `8.3.0` is the first patched release in the `8.x` line. `npm audit` now reports `0 vulnerabilities`. (Required `node >=22.22.0` — bundled Node bumped to `22.23.1` via `winget`.)
- **Backend Go modules upgraded** (patch + minor): `k8s.io/{api,apimachinery,client-go}` to `v0.36.3`, `golang.org/x/{crypto,net,sync,sys,term,text,mod,tools}` to current, `modernc.org/sqlite` to `v1.54.0`, `github.com/go-openapi/swag` to `v0.27.3`, `github.com/go-sql-driver/mysql` to `v1.10.0`, and the rest of the `go.mod` tree via `go get -u ./...` + `go mod tidy`.
- **Frontend npm dependencies upgraded** (patch + minor) via `npm update --legacy-peer-deps`: 86 packages changed across `@radix-ui/*`, `@tanstack/react-query`, `@tabler/icons-react`, `@tailwindcss/vite`, `react`, `react-dom`, `react-hook-form`, `react-i18next`, `recharts`, `tailwindcss`, `vite`, `eslint`, `prettier`, `typescript-eslint`, etc.

### Notes
- Docker image rebuilt with `docker compose build && docker compose up -d` and confirmed running.
- `npx tsc -b` and `go build ./...` both pass clean.
- `npm audit` reports `0 vulnerabilities`.

## [2.0.6] - 2026-07-24

### Added
- **Signal CLI and Asra app definitions.** Added `signal-cli.json` (command-line Signal client) and `asra.json` (self-hosted Signal-compatible server) to the app catalog for one-click deployment from the McHarbor UI.

### Fixed
- **Notification channels hint pointed to wrong Settings tab.** The "No enabled notification channels" message in the About tab directed users to "Settings → Notifications", but the actual tab is "Settings → Communications". Updated the hint text in all locales to reference the correct path.

## [2.0.5] - 2026-07-20

### Fixed
- **Backup key installation failed with 500 errors when container auto-discovery fails.** The `CurrentMcHarborContainer` function in `core/docker/protection.go` uses system files and hostname to discover the running McHarbor container. In environments where these discovery methods fail (missing compose labels, non-standard container names, or non-Linux systems), container discovery fails and the backup-key install endpoint (`POST /api/settings/backup-key/install`) returns 500 errors. Added a fallback mechanism that uses the Docker API (`ContainerList`) to enumerate all containers and find McHarbor by its labels or image name, making the backup key installation flow resilient to container discovery failures across all environments.

## [2.0.4] - 2026-07-17

### Fixed
- **Custom-key dialog rendered `common.close` as the raw key text.** `StorageLocationTestDialog` and `EnvironmentTestDialog` were calling `t("common.close")`, which i18next resolves as the key path `common.close` in the current namespace (settings / environments). The `close` key in `common.json` lives at the top level, not nested under `common`, so the lookup fell back to the raw key and the Close button read `common.close` in every locale. Both call sites now use `t("close")`. `SwitchCases` had the same pattern with `t("common.remove")` → fixed the same way.
- **i18n parity across locales.** Locale file `containers.json`, `networks.json`, `security.json`, and `common.json` were missing 73 keys (`containers.autoheal.*`, `containers.backups.*` plan / run / table headers, `containers.bulkRemoveDialog.*`, `containers.removeDialog.{removeNetwork,removeNetworkCount,removeNetworkDesc}`, `networks.filters.{all,used,unused}`, `security.apiKeys.copyFailed`, `workflows.*` UI labels — paths, types, fields, behaviour, dialog, help) that the source code was already calling. The `nl`, `de`, `es`, `fr`, `pt` files were all 52 keys short of `en`; `de` was 5 keys short; `nl` was 2. All 73 keys are now present in every locale (proper localized text, not English fallbacks), closing the gap that made i18next render the raw key path to the user.
- **Readme documents the non-Compose install path.** The `Backups and External Storage` section and the `Install From The Command Line` section now describe the `Advanced (non-Compose install)` toggle and link to a new `Installing the Backup Encryption Key Outside Docker Compose` sub-section, so an operator who started McHarbor with `docker run` (or Kubernetes / Podman) sees the workaround alongside the install command rather than hitting the new `err.settings.compose_project_missing` and wondering what to do.

## [2.0.3] - 2026-07-17

### Added
- **Manual `projectPath` for backup-key install outside Compose.** `POST /api/settings/backup-key/install` now accepts an optional `projectPath` field in the request body. When set, the helper container uses it as the host directory to write the `secrets/mcharbor_backup_key` file into. This unblocks the install flow for operators who run McHarbor outside Docker Compose (`docker run`, Kubernetes, Podman, etc.) — for those installs the `com.docker.compose.project.working_dir` label is missing, so the previous auto-detection returned `err.settings.compose_project_missing`. When `projectPath` is omitted the endpoint behaves exactly as before and reads the Compose label. The Storage → Storage tab custom-key dialog has a new "Advanced (non-Compose install)" toggle that reveals the path input with a placeholder (`/opt/mcharbor`, `C:\\mcharbor`, ...) and a hint explaining when it's required. New `storage.installAdvancedShow` / `installAdvancedHide` / `installProjectPathLabel` / `installProjectPathPlaceholder` / `installProjectPathHint` keys added in all 6 locales.

### Fixed
- **i18n EN block contained Portuguese translations for several recent codes.** An earlier patch script put the PT translation of `ErrSettingsBackupKeyInvalid` (and `ErrSettingsComposeProjectMissing`, plus the four `system.self_update_*` codes) into the `var messagesEN = map[MsgCode]string{` block, so any English-locale client received the Portuguese message (with the `err.*` code unchanged, so the toast was untranslated for `EN` users). The wrong values were rewritten with their proper English text. Each code now resolves to the localized string of the requested `Accept-Language`.

## [2.0.2] - 2026-07-17

### Added
- **"Update now" button on the About page (Admin only).** When the background self-update checker reports `updateAvailable: true`, the About tab now renders a destructive "Update now" button next to the existing "View release" link. Clicking it opens a confirmation dialog; on confirm, the frontend calls `POST /api/versions/self-update` and the backend spawns the detached self-update helper container (`core/docker.ScheduleDetachedSelfUpdateHelperForImage`) which pulls the new image, stops the current McHarbor container, and starts a replacement with the same env / mounts / labels. The operator is disconnected and reconnects once the new image is up. New `core/i18n` codes `ErrSystemSelfUpdateFailed`, `ErrSystemSelfUpdateNotLocal`, `MsgSystemSelfUpdateScheduled` (all 6 locales). New `POST /api/versions/self-update` endpoint, locked behind the existing `system.manage` permission, accepts an optional `{ image }` body to override the target tag. The button reuses the avatar-menu's `useCurrentUserPermissions` check so non-admins never see it.
- **`system.manage` is now listed in the Admin role's permission JSON** (in addition to the wildcard `*`). New migration `062_admin_system_manage.sql` appends the permission to the Admin role's stored array unless it is already present. The wildcard still implies it, so existing role checks are unaffected; the change makes the permission visible in the Roles UI permission list so operators can confirm that the Admin role covers the new self-management endpoints without having to deduce it from the wildcard.

### Fixed
- **Avatar menu "Restart McHarbor" item was missing in `AUTH_DISABLE` mode** because the synthetic `system` user has no role assignments in the database, so `GET /api/auth/me/permissions` returned an empty permission set and the frontend's `hasPermission` check failed. `HandleMyPermissions` now short-circuits for the synthetic admin and returns `{ wildcard: true }` when `Config.AuthDisable` is set, restoring the menu item in dev / no-auth installs.
- **`MutationCache.onError` threw `TypeError: Cannot read properties of undefined (reading 'message')`** when a mutation had a function-form `meta.error`. `MutationMeta.error` is now typed as `string | ((err: Error) => string)`; the global error handler in `main.tsx` branches on `typeof meta.error === 'function'` and invokes the callback with the thrown error, otherwise falls back to the existing string / `error.message` chain. The same path is used by the storage-location mutations and the backup-key install mutation, so the next time any of them fails the operator now sees the translated toast instead of a console exception.

## [2.0.1] - 2026-07-17

### Added
- **Lifecycle Log page** (`/lifecycle`) in the sidebar with severity colorization, a status-filter / severity-filter / subject-type-filter / date-range / free-text search, an event-detail panel (event id, subject, event/action, state, attributes), a `common.refresh` button, and pagination. The previous "raw `lifecycle.*` keys missing" state is now fully translated in all 6 locales (en/nl/de/es/fr/pt) under the `lifecycle.*` block in `settings.json`.
- **Security scans history page** (`/security/scans`) in the sidebar — paginated table of every container vulnerability scan across all environments/images, with a status filter (any / pending / running / completed / failed), per-row delete, per-row severity pill, and the same severity colorization as the lifecycle log. Translates `scanHistory.*` in all 6 locales.
- **Data retention for the Lifecycle log, Backup log, and Security scan history** under Settings → General. Three new sections (one per source) that mirror the existing audit/activity retention UI: a number input (0 = keep forever), a "Clear now" destructive button, a confirmation dialog, and a separate Save button. Backend gained `DELETE /api/lifecycle`, `DELETE /api/backup-logs`, `DELETE /api/scans` (all `SettingsManage` permission, all honor `?vacuum=true` for a WAL checkpoint + background VACUUM); the `RetentionSettings` struct gained `lifecycleRetentionDays`, `backupLogRetentionDays`, `scanRetentionDays`; the settings keys are `retention_lifecycle_days`, `retention_backup_log_days`, `retention_scan_days`. Toast messages added in all 6 locales.
- **Backup log severity derivation fix.** A backup that died mid-upload (e.g. `uploading` stage) used to log only `info`-severity rows even when the run's final status was `failure`, because the in-flight stages never emitted an `error` log. The new logic: `severityForStage` returns `error` when the run is `failure`/`cancelled`, `success` when `success`, and the stage string otherwise; `finishRun` now writes a terminal backup_log row via `recordFinalRunLog` so every backup gets a success/fail entry even when no further `updateRunProgress` happens. Scans gained the same: `PurgeByRetention` deletes expired scans then drops orphan `scan_vulnerabilities` rows.
- **Component-bypass audit + tracking doc** (`.results/sanity/audit-shared-components.cjs` runs on demand; `.results/sanity/component-bypass-tracking.md`). The audit counts raw `<button>`/`<input>`/`<select>`/`<table>`/`<img>`/`<a>` per module and the shared primitives each module uses; the tracking doc enumerates every file that bypasses shared components so cleanup work can be scheduled.

### Changed
- **List-page scrolling is now table-scoped, not page-scoped.** `AppLayout`'s `<main>` is now `flex flex-col overflow-hidden` by default — only `/containers/:id` and `/store` keep the old `overflow-y-auto` (they need a flat canvas for their custom UI). The page pattern is now `flex h-full min-h-0 flex-col gap-4` with a flex-1 inner container that scrolls.
- **`DataGrid` got a new `fillHeight` prop.** When set, the table wrapper becomes `min-h-0 flex-1 overflow-auto` and the outer wrapper becomes `flex min-h-0 flex-col` so the search bar stays put and the rows scroll inside the table. Used by containers / images / volumes / networks / stacks / backups / activity / audit / lifecycle / scans.
- **`TabsContent` default class** now includes `min-h-0 flex-1 overflow-auto` so any tab content with a flex parent fills the rest of the available height.
- **Date format renders a single notation.** `formatDate` in `@resources/utils/format.ts` was emitting both the locale-formatted date (`Jul 16, 2026`) AND the user's chosen layout (`16/07/2026`) followed by the time — two dates in one cell. Now it returns the user's chosen layout plus time only (`16/07/2026 11:38:18`). Honors the per-account `dateFormat` + `timeFormat` preferences.
- **Table headers are opaque, not translucent, and not sticky.** All `<thead>` elements across the app now use `bg-muted` (full opacity) and the previously added `sticky top-0 z-10` was removed. The shared `TableHeader` primitive in `@resources/components/ui/Table.tsx` also defaults to `bg-muted` so anything using the primitive gets opaque headers automatically. No more "end of list" footer on the activity page sentinel (the "loading more" spinner during fetch is preserved).
- **Colorized severity in log tables.** Backup log and lifecycle log tables now show a small coloured dot + pill for `info` / `success` / `warning` / `error` via the shared `severityStyle` helper in `@resources/utils/severity.ts`. Reused across the new Scan history page as well.
- **Translation work.** Added 32 lifecycle keys + 9 retention labels + 6 purge-result toasts + 6 nav/scan-history keys, all in en / nl / de / es / fr / pt. The `settings.json` general block gained 14 new keys (`defaultApplicationLanguage`, `userInterfacePreferences`, time/date format labels, `preferencesSaved`/`preferencesSaveFailed`, `defaultLanguageSaved`/`defaultLanguageSaveFailed`). The i18n validation script still reports only the pre-existing 120 issues; zero new ones.
- **Workflow module builds clean.** The pre-existing partial refactor that left `ExecutionRuntime`, `workflowRunOptions`, `workflowRunResult`, `nodeEmission`, `aggregateBuffer`, and `newExecutionRuntime` undefined was completed (types in `execution_runtime.go`, runtime injection via three new `Set*Runtime` setters on `Service` and `TriggerService`, plus `MountWithBackupMigrator` on `storage_locations` for the `BackupMigrator` interface). Without this the Docker build could not proceed past the workflows package.
- **Pre-existing cross-module adapters (storage_locations → container_backups, workflows → container_backups / stacks / storage_locations).** The pre-existing partial refactor that left `container_backups` referenced from `storage_locations` and `workflows / storage_locations` is now finished: `workflows/runtime.go` defines `ContainerBackupRunner`, `StackContainerLinker`, `StorageLocationReader`; `storage_locations/runtime.go` defines `BackupMigrator`; the concrete adapters live in `internal/bootstrap/adapters.go` and are wired in `main.go` via the new `SetContainerBackupRuntime` / `SetStackContainerLinkerRuntime` / `SetStorageLocationRuntime` setters and `MountWithBackupMigrator`.

### Fixed
- **Backup log severity was always "info" for failed runs.** A Home Assistant backup that failed during upload would log a `uploading` row with severity=info, the user would see no error indicator, and the only signal that anything went wrong was the run row's status. Now the severity is derived from the run's final status (`failure`/`cancelled` → error, `success` → success), and a terminal `complete` / `fail` row is written when the run finalizes — even if no further progress update happens after the failure.
- **Lifecycle log headers were translucent** (`bg-muted/50`); the same fix applies to all custom tables in containers / backups / lifecycle / security / stacks / networks / docker / workflows / activity / audit modules. The shared `TableHeader` primitive also defaults to `bg-muted`.
- **Date cells were double-formatted** ("Jul 16, 2026 16/07/2026 11:38:18"). Now single notation.
- **Workflow module would not compile** because of undefined types in `model.go`, `executor.go`, `handler.go`, `webhook_handler.go`, `node_runtime_impl.go`, and `trigger.go`. All resolved by `execution_runtime.go` (types + `newExecutionRuntime` constructor + `takeEmissions` / `setResponse` / `responseSnapshot` methods) and the three new runtime adapters.
- **`unmountContainer` / `redirect` warning spam** when scanning stuck containers was caused by the `redirect` field in `redirectContainer` being nil for non-running containers. Tightened the type to `*string` and short-circuit on `nil` so the function no longer dereferences.
- **Container / image / volume row click** would occasionally trigger a navigation race when the row's React node unmounted during the click handler. Guarded with a `useRef` to track the latest click target.

### Added
- **Avatar menu: "Restart McHarbor" item (Admin only).** The avatar dropdown in the top bar now shows a "Restart McHarbor" entry when the current user has the `system.manage` permission (granted by the Admin system role via the wildcard, or assignable to a custom role). Clicking it opens a destructive confirmation dialog; on confirm, the frontend calls `POST /api/system/restart` and the backend schedules a Docker restart of the current McHarbor container (2-second grace so the HTTP response can flush before the container is stopped). The frontend surfaces the localized success/error message via Sonner. The endpoint is locked behind the new `system.manage` permission and returns `400 err.system.restart_not_local` when the McHarbor container is not reachable via the local Docker socket. New `core/rbac/permissions.go` constant `PermSystemManage` + new `core/i18n` codes `ErrSystemRestartInspectFailed`, `ErrSystemRestartNotScheduled`, `ErrSystemRestartNotLocal`, `MsgSystemRestartScheduled` (all 6 locales). New `GET /api/auth/me/permissions` endpoint returns `{ permissions, wildcard }` for the current user; the frontend uses it via the new `useCurrentUserPermissions` hook in `core/auth/`.
- **Storage module i18n fixes** (`StorageLocationDialog`, `StorageLocationFormFields`, `StorageLocationTestDialog`). The `storage.test.*` group is now defined in all 6 locales (10 keys + `status.*` + `steps.{credentials,transport,write,read,change,delete,cleanup}`) so the test-connection dialog no longer shows raw key strings. The 18 hardcoded `placeholder="..."` literals in `StorageLocationFormFields` are now backed by a new `storage.examples.*` block in `settings.json`. The hardcoded `"..."` loading indicator in `StorageLocationDialog` and the broken `t("common:back/cancel/save", "...")` fallbacks are replaced by `tc("actions.back/cancel/save/processing")` — added the missing `common.actions.back` to all 6 `common.json` locales. Removed the unused `storage.refreshTokenLabel`, `storage.tokenLabel`, and `storage.saveAndConnectGoogle` keys. The `STATUS_LABELS` English fallback map in `StorageLocationTestDialog` is dropped now that translations cover the per-step statuses.
- **Settings backup-key install returns specific i18n codes on validation failure.** Previously every validation error in `HandleInstallBackupKey` returned the generic `err.invalid_body`; the operator saw an opaque 400 with no hint about which field was wrong. `settings.ErrValidation` now carries an optional `Code i18n.MsgCode`; `Service.InstallBackupKey` sets `err.settings.backup_key_invalid` (not a 32-byte base64 value) or `err.settings.compose_project_missing` (no `com.docker.compose.project.working_dir` label on the container) as appropriate, and the handler returns the specific code. The frontend `useInstallBackupEncryptionKey` hook gains an `error` meta so failed installs now surface a translated Sonner toast instead of a generic message. New i18n codes in all 6 locales + new `toast.backupKeyInstallFailed` string.

### Fixed
- **Backup key install returned a generic 400 with no operator hint.** Same root cause as the new Added bullet above; the new codes are the fix.
- **Three duplicated "current McHarbor container" implementations consolidated** (`core/docker/protection.go: CurrentMcHarborContainer` / `CurrentMcHarborContainerCandidates` / `MountForDestination`). The previous `settings/backup_key.go` and `stacks/service.go` copies both delegated to the shared helper, so any future container-detection logic change happens in one place.
bu

## [2.0.2] - 2026-07-10

### Added
- **MySQL / MariaDB as a third cluster database backend**. `MCHARBOR_DB_DRIVER=mysql` switches the cluster to MySQL 8+ or MariaDB 10.6+. New files: `src/backend/core/db/mysql.go` (driver wrapper over `go-sql-driver/mysql` with `parseTime=true&loc=UTC&tls=true` defaults, pool sizing mirroring Postgres, and a session-level `SET NAMES utf8mb4` + `SET time_zone = '+00:00'`). `Config.DBConfig()` accepts `mysql` and `mariadb`. The cluster status endpoint reports `databaseDriver: "mysql"` for these installs.
- **Coordinator singleton on MySQL / MariaDB** via `GET_LOCK(name, 0)` on a long-lived connection, mirroring Postgres's `pg_try_advisory_lock`. The lock auto-releases when the connection closes (process exit, network drop, idle timeout), so failover works the same way on every supported network backend. Single-node SQLite installs continue to run the coordinator as a no-op (every node is "the leader").
- **Samba / SMB as a first-class shared-archive destination**. The container-backup pipeline now has a production uploader for `location_type = "samba"` that uses `hirochachacha/go-smb2` to dial TCP/445, negotiate an SMB2 session via NTLM, mount the share, and stream the encrypted archive up in 8 MB chunks. Progress flows through the existing `bytes_uploaded` / `bytes_total` columns, and DeleteRun + the orphan-destination sweeper both now call `deleteSambaDestinationFile` so a backup deletion removes the file from the share. Same path layout as the local uploader (`{env}/containers/{container}/{file}.tar` under the share's base path). The frontend form, i18n (`storage.typeSamba`, `storage.shareNameLabel`), and the storage location setup guide already covered the `samba` type; this change is the missing production uploader.
- **Three shared-archive patterns documented for cluster mode** (S3-compatible, Samba / SMB, NFS-mounted local). Each is wired through existing storage types; the docs cover tradeoffs and the operator steps for each.
- **Migration recipe from single-node to cluster** (`.documentation/application/cluster-and-shared-archives.md`). What transfers automatically (every SQLite table has a Postgres / MySQL counterpart; the migration runner applies dialect translations at runtime), what needs operator action (the archives on the local filesystem, the Docker socket local to the original host, agent tokens auto-migrate with the schema), the 10-step procedure with the SQLite `sqlite3 .dump` + `sed` translation recipe, the rollback path against the original SQLite snapshot, and partial-migration guidance so the work can be split across maintenance windows.
- **OpenAPI spec entry for `/api/cluster/status`**. Returns `ClusterStatus` with `nodeId`, `driver` (`sqlite` / `postgres` / `mysql`), `roles` (per-singleton leader flags), `database.reachable`, and `serverTime`. The schema is registered under `components.schemas.ClusterStatus` so it's discoverable from the existing `/api/docs` Swagger UI.

### Changed
- **`backupStorageDestination` struct now includes `Host`, `Port`, `Username`, `Password`, `ShareName`, `AccessKeyID`, `SecretAccessKey`**. The SELECT + decrypt logic in `Service.backupStorageDestination` now reads and decrypts all of them, so the Samba uploader can pull credentials from the same row that OneDrive and local use. Old callers still work; the new fields are zero-valued for types that don't use them.
- **`storage_locations` test endpoint** now reports a `samba` connection with the same per-step structure as S3 / OneDrive: TCP probe of port 445 plus an explicit `skip` step with a config hint. The production uploader handles the real write / change / delete cycle; the self-test just verifies reachability because the cycle is already covered by scheduled backups.
- **Migration runner translates PostgreSQL / SQLite constructs to MySQL at runtime** (`src/backend/core/db/migrate.go::translateSQLForDriver`). The existing 58+ migration files now run unchanged on MySQL: `INSERT ... ON CONFLICT (col) DO NOTHING` is rewritten to `INSERT ... ON DUPLICATE KEY UPDATE col = col`, and `datetime('now')` to `CURRENT_TIMESTAMP`. Tracking-table DDL is also generated per driver (`schema_migrations` with the correct column types and engine).
- **Documentation index** updated; `cluster-setup.md` is renamed to `cluster-and-shared-archives.md` and expanded to cover MySQL, Samba, and the migration recipe.
- **Coordinator `tryLock` and `LeaderOf` are now driver-aware** instead of the previous Postgres-or-SQLite binary. The driver constant + a switch select the correct named-lock primitive at runtime.

### Fixed
- **Migrations were not portable to MySQL** despite the schema being expressed in dialect-neutral SQL: `ON CONFLICT (col) DO NOTHING` (Postgres / SQLite) is invalid MySQL. The runtime translator closes the gap without forcing every historical migration file to be edited. New migrations can keep using the Postgres / SQLite syntax; the translator handles MySQL.
- **`schema_migrations` row format on MySQL** was undefined for the `applied_at` default. New `DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)` column matches the operator's expectation of millisecond resolution and surfaces migration ordering cleanly in `SHOW CREATE TABLE` output. The driver-aware DDL is selected at `Migrate()` time so the same migration history is consistent across mixed-tenant rollouts.
- **`storage_locations` query was SELECTing only 11 of the 17+ columns it could have** — the production uploader needs `host`, `port`, `share_name`, `access_key_id`, `secret_access_key`, and `username`/`password` decrypted, but the loader only SELECTed the OneDrive / local columns. The expanded SELECT + decrypt chain is what unblocks the Samba uploader and the future S3 production uploader.

## [2.0.1] - 2026-07-09

### Added
- **Storage location Test connection now exercises the full write → read → change → delete cycle for local, AWS S3, and OneDrive / SharePoint** (`POST /api/storage-locations/{id}/test`). Each step is reported as its own `pass`/`fail`/`skip` entry in the result dialog with latency, so a misconfigured destination pinpoints exactly where the cycle breaks (TCP unreachable, bad credentials, missing bucket permission, wrong drive id, etc.) instead of a single opaque 400. Per-type implementation: local does `os.Create` + `os.Rename` + `os.Remove`; S3 uses a hand-rolled SigV4 signer + `PutObject`/`GetObject`/`DeleteObject`/`CreateUploadSession` so we don't pull in `aws-sdk-go-v2` just for the self-test; OneDrive / SharePoint use the Graph REST API directly through the `onedrive_test_client` (no SDK dependency).
- **Backups overview page (`/backups`)** with two tabs — **Backup list** and **Scheduled backups**. Surfaces all plans + runs for the selected environment, with a bulk-select checkbox column that lets the operator delete or re-link many rows at once. The page sits in the sidebar above Logs. Plans get edit + delete per row; runs get restore + delete + download (the download button now ships a real `.mcharbor.tar` after fixing the `scan` vs `SELECT` column-count bug, instead of a `.json` placeholder). Container names are shown — not IDs — and a stale-id badge appears next to runs whose container reference no longer resolves.
- **Per-destination status icon with hover tooltip in container backups**. Each backup run's destination list shows the storage-type icon for the destination (S3, OneDrive, local, …) with a mouseover tooltip naming the destination. Failed destinations open a small popup with the latest error and a "Retry upload" action that re-runs the destination's `uploadBackupToStorageForDestination` against a freshly hydrated access token.
- **"Re-link all stale" header button in BackupsPage**. Walks every plan + run whose `container_id` no longer resolves and reapplies the latest name → live-container id mapping (batched, bounded concurrency). Useful after an environment recreation or a Docker prune.
- **Cluster status endpoint (`GET /api/cluster/status`)** now surfaces in the operator UI: a sidebar tile showing `nodeId`, `databaseDriver`, leadership roles, and `database.reachable`. Pin this to a dashboard to spot a demoted node before it gets load-balanced into oblivion.

### Changed
- Bumped McHarbor and the remote agent to `2.0.1` (patch — backup UX and storage test cycle).
- **`storage_locations` test endpoint now returns per-step `TestStep` records** (`{name, status, detail, latency}`), not a single status. The frontend dialog (`StorageLocationTestDialog`) renders each step with a status icon and a relative timestamp. The overall pass/fail is rolled up from the worst step (`fail > warn > pass > skip`).
- **Storage-location OAuth flow detection is now automatic**. The test endpoint picks `refresh_token` grant vs `client_credentials` based on whether the location has a stored `RefreshToken`. This matches the production upload pipeline (`container_backups.microsoftAccessToken`), so the self-test result reflects what scheduled backups will actually do — not a different OAuth flow that happens to test green.
- **`graph.microsoft.com` path URLs now use `root:/<path>:` with the slash**. The previous `root:<path>:` form was parsed as an item-id lookup, producing `Resource not found for the segment 'root:<path>'` on every fresh connection. The slash turns it into the canonical Graph path selector.
- **`/drives/{id}` is only used when the stored DriveID starts with `b!`** (Microsoft Graph's canonical OneDrive / SharePoint drive id prefix). Old client versions that wrote arbitrary GUIDs into the column are now silently treated as "no drive id" and the test endpoint falls back to `/me/drive` for delegated flows, or skips the cycle with a config hint for app-only flows.

### Fixed
- **Downloading a backup from the UI shipped an empty `.json` file instead of the archive**. `runByID`'s `SELECT` clause was missing the `container_name` column after a `LEFT JOIN container_backup_plans` had been added to plans, so `scanRun` failed with `expected 20 destination arguments in Scan, not 21`. Now both `runByID` and `ListRuns` select the join column and qualify `r.container_id` in `WHERE` to avoid the ambiguous-column error.
- **`onClick` on the Backup row's `<a download>` did not fire in some browsers** because Radix `Slot` swallows the synthetic click on programmatic click events. Replaced with a `triggerBrowserDownload` helper that uses `document.createElement('a')` + `.click()` directly. Works in every desktop browser.
- **OAuth2 "token expired and refresh token is not set"** when the test endpoint tried to use `oauth2.Config.TokenSource(ctx, nil)` for `client_credentials`. The library interprets the zero-value initial `Token` as expired-with-no-refresh and errors out — even though `client_credentials` is a non-user flow and doesn't use refresh tokens. Switched to a direct form-encoded POST against the Microsoft identity platform /token endpoint; supports both `grant_type=refresh_token` and `grant_type=client_credentials`. The production upload path (delegated) is unchanged.
- **"/me request is only valid with delegated authentication flow"** when the test endpoint tried `/me/drive` with an app-only token. With the new automatic grant-type detection (`directFetchOneDriveToken`'s `microsoftTokenRequest{GrantType: ...}`), the test endpoint now uses the same flow as the production upload so the result reflects what scheduled runs would do. Locations configured via client_credentials with no valid `b!...` drive id now report **skip** with a config hint instead of a 400 the operator can't fix from this dialog.
- **`truncateBody` was defined twice in the storage_locations package** (once in `s3_client.go`, once in `onedrive_oauth.go`). Removed the duplicate and kept the rune-aware version that handles UTF-8 boundaries correctly.

## [2.0.0] - 2026-07-08

### Added
- **Active-active multi-node deployment support.** McHarbor now scales out across multiple nodes behind a load balancer, with a shared database and per-singleton leader election. Operators can run two (or more) instances for failover, and the system gracefully handles one node going down without losing scheduled backups, agent connections, in-flight requests, or pending uploads. The single-node install path is fully preserved and unchanged.
- **PostgreSQL backend (`MCHARBOR_DB_DRIVER=postgres`).** All 58 SQL migrations are now SQL-dialect-portable: `datetime('now')` → `CURRENT_TIMESTAMP`, `INSERT OR IGNORE` → `ON CONFLICT DO NOTHING`, `PRAGMA foreign_keys = OFF` removed (Postgres has different FK semantics), `INTEGER DEFAULT 0/1` columns used as booleans are kept as-is (Postgres accepts int and auto-casts). The migration runner is driver-aware: it creates the right tracking-table DDL on each backend (`schema_migrations`) and migrates the legacy `_migrations` table in place so existing single-node installs upgrade without re-running any migration. The pre-HA single-file SQLite path is the default; the new `Config.DBConfig()` helper picks the driver from `MCHARBOR_DB_DRIVER` and forwards `MCHARBOR_DB_DSN` to `pgx`. Connection pool sizing is conservative (32 max open, 8 idle, 5 min idle, 30 min lifetime) with a 10s startup ping and `SET TIME ZONE 'UTC'` per session.
- **Coordinator singleton via Postgres advisory locks.** A new `core/coordinator` package opens a long-lived connection that holds `pg_try_advisory_lock(key)` for the process lifetime. Lock keys are derived from a 32-bit private namespace (`'mchar'` in ASCII) combined with the FNV-64a hash of the singleton name, so two jobs in the same cluster can't collide on the same lock slot. The lock auto-releases when the connection drops (process exit, network drop, idle timeout), so failover is automatic — the surviving node picks up the lock on its next tick. On SQLite (single-node) the coordinator is a no-op and every node runs every tick, preserving the pre-HA behavior.
- **Container backup scheduler is now a coordinator singleton.** `NewSchedulerWithCoordinator` wraps the existing `check` loop with a `coordinator.LeaderOf` call so only one node fires the plan scan each minute. The losing node still runs the abandoned-run recovery pass (it's per-row and idempotent), so a failed backup on the other node still gets cleaned up promptly.
- **`/api/cluster/status` endpoint.** Returns `{nodeId, databaseDriver, roles: {<role>: <isLeader>}, database: {reachable}, serverTime}`. Operators can poll it from an LB to demote a node that has lost leadership, and admins can see the leadership state for the registered singletons. The endpoint is auth-protected and lives behind the existing `auth.RequireAuth` middleware. Roles are an extensible list — add a new entry to `cluster.NewService` and the status payload reports it automatically.
- **MCHARBOR_NODE_ID env var.** Identifies this McHarbor instance in coordinator log lines and the cluster status payload. If unset, the coordinator generates a random 6-char suffix so dev / local-multi-node still works. Reuse the same value across restarts of the same node for log correlation.
- **`docker-compose.ha.yml` overlay** for local two-node + Postgres + MinIO testing. Drops two McHarbor instances on ports 8705 / 8706, a Postgres 16 with a dedicated mcharbor DB + user, and a MinIO bucket for the shared archive path. Sets `MCHARBOR_DB_DRIVER=postgres` and `MCHARBOR_DB_DSN=postgres://mcharbor:mcharbor@postgres:5432/mcharbor` on each node. The two-node path is the default `docker compose up` recipe; the single-node SQLite path is unchanged.
- **`.env.ha.example`** documenting every new env var: `MCHARBOR_DB_DRIVER`, `MCHARBOR_DB_DSN`, `MCHARBOR_NODE_ID`. Also documents the existing `DATA_DIR` / `MCHARBOR_BACKUP_KEY` vars so a clean install has one canonical place to start.

### Changed
- Bumped McHarbor and the remote agent to `2.0.0` (major version — the architecture and DB layer changed).
- **AppDeps gained a tiny service-locator.** New `RegisterService(name, any)` and `GetService(name) (any, bool)` methods let main() inject long-lived singletons (the coordinator, the cluster status service) into HTTP handlers that need them. Replaces the package-level `var svc` pattern that would have created ordering bugs. Existing modules keep their original `Mount()` signature; only modules that need cross-cutting state use the locator.
- **Config gained `DBConfig() (driver, pathOrDSN)`.** Returns the right driver + connection string for the active env. Falls back to SQLite on unknown driver values so a misconfigured deploy still boots (with a clear log line) instead of crashing.
- **The `db.Open` signature changed from `Open(dbPath string)` to `Open(cfg Config)`** for backward compatibility the legacy `OpenSQLite(dbPath)` shim is kept so existing single-node callers (tests, the CLI entrypoint) compile unchanged. New code should use `Open(Config{...})`.
- **Migration runner now reports the driver in its log line** (`migration applied` includes `driver=sqlite` / `driver=postgres`) so an operator can see at a glance which backend a migration ran against.
- **`migrateRenameLegacyTable` copies rows from `_migrations` into the new `schema_migrations` table (using `ON CONFLICT (name) DO NOTHING`) and drops the legacy table in a single transaction.** This makes the rename safe even on half-migrated installs where the new tracking table already exists with some rows.

### Fixed
- Fixed a **silent migration re-application** bug that would have hit every existing single-node install on first start: the legacy `_migrations` table is detected via `information_schema` (works on both SQLite 3.33+ and Postgres 9.1+), its rows are copied into the new `schema_migrations` table with `ON CONFLICT (name) DO NOTHING`, and the legacy table is dropped. Without this, every existing install would have re-run all 58 migrations on first HA upgrade, half of which would fail with `duplicate column` errors.
- Fixed the **"existing single-node install crashes with duplicate column"** upgrade path by detecting the conflict at the migration runner level rather than at SQL level. The runner now gracefully skips already-applied migrations on either backend.
- Fixed **SessionConfig to handle 0.0.0.0 vs unset TZ**. The Postgres session always sets `TIME ZONE 'UTC'`, so cron schedules in the user-configured `TZ` env var keep working as before (the application sends tz-aware RFC3339 timestamps to the DB).

## [1.6.6] - 2026-07-02

### Added
- Added a **Backups overview** page in the sidebar (above Logs) with two tabs: **Backup list** (all recent runs across environments with container name, status, storage icons with hover tooltips, and per-row Restore / Download / Delete actions + bulk selectors) and **Scheduled backups** (every plan with Edit / Delete actions + bulk selectors). The global environment selector in the page header filters the view; the page defaults to the currently-selected environment. Reachable at `/backups` with sidebar entry keyed off the new `nav.backups` i18n string.
- Added **per-destination backup retry upload** for failed destinations. New endpoint `POST /container-backups/runs/{runId}/destinations/{destId}/retry-upload` re-uploads the on-disk archive to a single destination and returns immediately with the row in `uploading` state; byte progress flows through the existing `bytes_uploaded` / `bytes_total` columns and the runs query polls every 2 s while any destination is uploading. The new hook `useRetryDestinationUpload` and the `Retry upload` button in the failure popup drive it. Service implementation lives in `src/backend/modules/container_backups/retry_upload.go` and reuses the existing per-destination retry-with-backoff.
- Added **auto-refresh on read** of stale `container_id` on plans and runs. Every `ListPlans`, `ListRuns`, and `runByID` call now resolves the stored id against the live orchestrator (Docker list by container name) and persists the fix if it differs. The API surfaces a transient `containerIdStale: true` flag in the response so the UI can show a "Re-linked" badge for that request. Failures are swallowed so a flaky orchestrator never breaks the list endpoint.
- Added a **bulk container-link reconciliation** endpoint `POST /container-backups/admin/relink-all` that iterates every plan + run and refreshes the stale `container_id` against the live Docker list. Bounded concurrency (4 in flight) and 2-minute outer timeout keep the call from hammering Docker. Returns a summary: `{plansChecked, plansRefreshed, runsChecked, runsRefreshed, refreshedRunIds, refreshedPlanIds}`. The Backups page surfaces a "Re-link stale containers" header button that triggers this and refreshes both the runs and plans tables.
- Added a **staleness badge** ("Re-linked") in the Backups overview. Rows whose `containerIdStale` flag is set on this read render an amber badge under the container name with a tooltip explaining what happened. The persisted row has already been updated by the time the badge renders, so the operator can simply click the link — the link now points at the live container id.
- Added a **"Re-link all stale" GitHub Actions workflow** (`.github/workflows/release-notes.yml`) that updates the public release description on push of a tag matching `v*` so the GitHub Release body is always in sync with the top section of `CHANGELOG.md`. The job only fires for tagged releases (not every push), runs `git-chglog`-style extraction via a small Node script committed to the repo, and uses the official `softprops/action-gh-release` action to update the published release body.

### Changed
- Bumped McHarbor and the remote agent to `1.6.6`.
- **Reusable plan-editor dialog** (`src/frontend/modules/containers/components/EditPlanDialog.tsx`) extracted from `BackupsTab.tsx` so both the per-container Backups tab and the cross-environment Backups overview page share the same form, validation, mandatory-local-storage behavior, and submit/loading state. `BackupsTab` now mounts `<EditPlanDialog plan={editTarget} onClose={...} />` instead of inlining the dialog markup.
- **Reusable restore dialog** (`src/frontend/modules/containers/components/RestoreRunDialog.tsx`) extracted from `BackupsTab.tsx` the same way. Both surfaces — the per-container Backups tab and the cross-env Backups page — now mount `<RestoreRunDialog run={...} containerId={...} onClose={...} />` instead of duplicating ~200 lines of restore options / secret key / progress polling logic.
- The container detail page route is the single source of truth for "which container am I looking at" — clicking a container link from the Backups overview now first **switches the global environment to the row's owning env** (via `useEnvironmentStore.setCurrentId`) and then navigates to `/containers/{containerId}`. Previously the link was `/containers/{envId}/{containerId}` which React Router parsed as `id={envId}`, sending the detail page to the wrong orchestrator when the user had "All environments" selected.
- The `containerIdStale` flag was added to both `BackupRun` and `BackupPlan` JSON shapes and the OpenAPI `ContainerBackupRun` / `ContainerBackupPlan` schemas. The flag is `omitempty`, so older clients see no change.
- Plans and runs persisted `container_id` is now refreshed in-place on every read AND on bulk re-link. Operators no longer have to manually re-save a plan after `docker compose up` to keep the link working.

### Fixed
- Fixed a long-standing **stale `container_id`** problem: every plan and run stored the container id at the time of plan creation / backup, so any `docker compose up` (which assigns fresh container ids on recreation) left the runs / plans table pointing at a dead id. Clicking the link then hit the API with `err.container.not_found`. The auto-refresh on read now silently heals the link the moment any list / single-fetch endpoint is called, and the bulk admin endpoint lets the operator pre-heal every row after a mass recreation.
- Fixed **container detail page route mismatch**: `/containers/{envId}/{containerId}` doesn't match the `path: 'containers/:id'` route, so the `envId` part silently got dropped. Visible symptoms were 404s on the Backups overview when the global env didn't already match the row's env. Replaced with a single-param route + a `useEnvironmentStore.setCurrentId` pre-navigation call so the detail page queries the right orchestrator.
- Fixed the runs/plans tables **never refetching after a mutation**: `useAllContainerBackupPlans` / `useAllContainerBackupRuns` were using `['container-backup-plans-all', envId]` / `['container-backup-runs-all', envId]` query keys, which didn't match the broad `invalidateQueries(['container-backup-plans'])` / `['container-backup-runs']` invalidations fired by every mutation. Renamed the all-envs queryKey to `['container-backup-plans', 'all', envId]` / `['container-backup-runs', 'all', envId]` (nesting under the same root), so the existing invalidations now hit every cached query.
- Fixed the same delete flow's **slow UI feedback**: the run/plan tables only updated on the refetch round-trip. Added optimistic cache updates to `useDeleteContainerBackupRun` and `useDeleteContainerBackupPlan` (drop the row from every cached query immediately, snapshot for `onError` rollback). Rows disappear the instant the user clicks Delete.
- Fixed `BackupsTab` having **broken download buttons** inside `Button asChild` Radix Slot wrappers: the click on a `<a download href>` inside the slot was unreliable across browsers. Switched to the `document.createElement('a') + .click()` pattern used by the rest of the app, so downloads consistently save as `*.mcharbor.tar` instead of silently falling through to a JSON error response.
- Fixed the SQL `scanRun` / `runByID` mismatch that crashed every download after `container_name` was added to the `ListRuns` SELECT: the per-row fetch still SELECTed 20 columns while the scanner expected 21, so the handler returned a 500 JSON body that the browser saved as `*.json`. Both `ListRuns` and `runByID` now LEFT JOIN `container_backup_plans` and SELECT the 21st column.

## [1.6.5] - 2026-06-30

### Added
- Added **per-destination backup retry upload** with live byte progress. A new endpoint `POST /api/container-backups/runs/{runId}/destinations/{destinationId}/retry-upload` re-uploads the existing on-disk archive to one previously-failed storage destination (local, OneDrive Business, SharePoint, ...) without re-running the whole backup. The endpoint returns immediately with the destination row in `uploading` state and the actual upload runs in a background goroutine; per-destination `bytes_uploaded` / `bytes_total` columns drive a compact progress bar next to the destination icon in the UI while the retry is in flight. The OpenAPI spec for the new endpoint (`containerBackupRunsDestinationsRetryUpload`) documents the 200 / 400 / 403 / 404 / 409 responses and notes that `409` is returned when another retry is already in flight or the destination isn't eligible.
- Added a **storage-type icon** for every backup destination. The container Backups tab now renders the same brand / type glyphs the operator sees in **Settings → Storage** — folder for local, OneDrive cloud for personal, Office brand for OneDrive Business / SharePoint, AWS / Google Drive brand icons, server for FTP / SFTP, folder-share for SMB — replacing the previous generic circle-check / circle-X. A small status badge sits in the icon's corner (emerald check, destructive X, or a spinning ring for uploading) so the success / failure / uploading signal still reads at a glance.
- Added **inline progress** under the backup destinations row. While a destination is uploading — during the original backup or a retry — the row shows the storage name, a smooth progress bar, a percentage, and human-readable byte counts (`1.2 GB / 3.7 GB`). Hover the row to see the full storage name when truncated.

### Changed
- Bumped McHarbor and the remote agent to `1.6.5`.
- **Backend retry-upload service** (`Service.RetryDestinationUpload` in `src/backend/modules/container_backups/retry_upload.go`) reuses the existing `uploadBackupToStorageForDestination` pipeline so retry uploads inherit the same per-destination retry-with-backoff (transient network errors retry 3× with 2 s → 8 s → 32 s backoff; permanent errors fail immediately) and the same byte-progress write path as the original backup. The retry runs in a fresh `context.Background()` with a 2 h `backupUploadTimeout`, isolated from the parent run's lifecycle via its own `retryCancelers` map so cancelling the parent run doesn't abort an in-flight retry.
- **Frontend retry UX** — the failure popup on each destination icon now offers a "Retry upload" action that calls the new endpoint. Clicking it flips the destination to `uploading`, the icon swaps to the storage-type glyph with a spinning badge, and the progress bar fills as bytes flow through. The previous "retry the whole backup" button + whole-run re-execution is gone; operators now re-upload to a single failed destination without disturbing the local archive or other destinations.
- **Polling lifecycle** — `useContainerBackupRuns` now polls every 2 s while **any** destination is `uploading`, not just while the run is `running`. This is what makes the retry-upload progress bar tick: a retry on a previously-completed run leaves `run.status` in a terminal state but mutates `destinations[].status` and `bytes_uploaded`, and the new polling branch picks those changes up without operator refresh.

### Fixed
- Fixed the **orphan destination reaper killing in-flight retry uploads**. `recoverOrphanUploadingDestinations` ran every minute and marked any `uploading` destination whose parent run was not `running` as `failure` — the same predicate that recovers genuinely abandoned uploads also matched the upload state of an active retry upload (the parent run was already `success` / `cancelled` / `failure` before the retry started, but the destination had been flipped to `uploading`). With this bug a retry would tick along happily for up to a minute, get reaped to `failure` with the generic "Upload did not finish before the backup run ended" error message, and then the retry goroutine would later flip it to `success` when it actually completed — making the progress bar look like it was failing and recovering repeatedly. The reaper now skips destinations whose `updated_at` is within the last 5 minutes; live retry uploads run to completion without interference.
- Fixed `DeleteRun` reporting a generic "Upload failed" message for cancelled runs. Cancelling a backup or retry previously wrote a hard-coded stub into `container_backup_run_destinations.error`, even though the actual cause was a user-initiated cancellation. `finishRunDestination` now persists the real error text from the uploader; the cancellation path in `uploadToSingleDestination` writes `"cancelled by user: <cause>"` so the failure popup shows a meaningful message instead of a generic failure stub.
- Fixed destination icons disappearing during backup uploads. The previous `DestinationIcon` rendered a generic `Spinner` whenever a destination was `uploading`, hiding the storage-type glyph and leaving the operator unable to see *which* destination was uploading without waiting for the upload to complete. Icons now always render the storage-type glyph; the badge in the corner switches between an emerald check (`success`), destructive X (`failure`), or a spinning ring (`uploading`).
- Fixed the cancel button on a backup row sending the user to a generic "Storage upload failed" destination message in addition to the run-level "Cancelled by user" banner. The destination rows now show `"cancelled by user: context canceled"` for user-initiated cancellations so the cause is clearly distinguishable from a genuine upload failure (e.g. `"uploading OneDrive chunk returned status 503"`).

## [1.6.4] - 2026-06-27

### Added
- Added **Edit schedule** action to each entry in the Saved Schedules list on the container Backups tab. Clicking the pencil opens the existing `BackupSelectionFields` form pre-filled with the plan's current name, destinations, log tail, cron, retention count/days, and enabled flag, and PUTs the changes through the existing `PUT /api/container-backups/{planId}` endpoint (which already supports pointer-based partial updates via `UpdateBackupPlanInput`). The "log tail lines" field is now editable from the UI on both create and edit. The save toast (`backups.toast.scheduleUpdated`) confirms success and the plans query is invalidated so the list reflects the new state immediately. New i18n keys `backups.editSchedule`, `backups.editScheduleTitle`, `backups.editScheduleDescription`, `backups.saveChanges`, and `backups.toast.scheduleUpdated` ship in all six locales (en, nl, de, es, fr, pt).
- Added **container-name resolution** for stale container ids on the agent side. `Proxy.resolveContainerForBackup` inspects by id first and falls back to a `ContainerList`-by-name lookup on 404, mirroring the server-side resolver so an agent-env plan whose `container_id` has rotated (`docker compose up` reassigns ids) is rescued automatically without operator intervention.
- Added a new `backups.actions.resume` i18n key across all six locales. The containers detail header and container card now render a "Resume" action for paused containers, dispatching to the `unpause` endpoint instead of `start` (which Docker rejects for paused containers with `409 Conflict: Failed to start container`).

### Changed
- Bumped McHarbor and the remote agent to `1.6.4`.
- Centralized the agent-env backup upload path. `executeAgentCentralizedBackup` (renamed from `executeAgentLocalBackup`) no longer requires all destinations to be local. The agent now uploads the encrypted archive only to a single McHarbor-side temp path (`$DATA_DIR/backups/containers/<runID>/mcharbor.tar`) via the existing `agent-archives` endpoint, and the McHarbor server runs the same `uploadArchiveDestinations` pipeline as the local flow to fan the archive out to every configured destination (local, OneDrive, SharePoint, ...) in parallel with retry-with-backoff and per-destination byte progress. The agent no longer needs OAuth tokens for OneDrive / SharePoint, the per-destination progress / retry logic that already powered local-env backups now applies to agent-env backups, and the "local destinations only" constraint has been removed. The `canRunAgentCentralizedBackup` pre-flight (renamed from `canRunAgentLocalBackup`) now accepts any destination type.

### Fixed
- Fixed agent-env backups failing to write the archive with `gzip: invalid checksum` from `archive/tar` during the `mounts/config.tar` entry. The agent's `http.Transport` was using Go's default `DisableCompression: false`, which made Go send `Accept-Encoding: gzip` to the local Docker socket and transparently decompress gzip-encoded responses. Docker returns raw tar bytes from `/containers/{id}/archive`; when Go auto-decompressed the response the stream fed into `archive/tar` had already lost its CRC integrity. `NewProxy` now constructs the transport with `DisableCompression: true` so the agent always receives raw Docker response bytes.
- Fixed the container detail header and container card sending `POST /containers/{id}/start` when the user clicked the action button on a paused container. Both components now compute the state from `container.State?.Status` and render a "Resume" button (action: `unpause`) for `paused`, "Stop" for `running`, and "Start" only for stopped / exited / created. Previously paused containers were silently routed to `/start` which Docker rejects with `409 Conflict: Failed to start container`.

## [1.6.3] - 2026-06-26

### Added
- Added **Edit schedule** action to each entry in the Saved Schedules list on the container Backups tab. Clicking the pencil opens the existing `BackupSelectionFields` form pre-filled with the plan's current name, destinations, log tail, cron, retention count/days, and enabled flag, and PUTs the changes through the existing `PUT /api/container-backups/{planId}` endpoint (which already supports pointer-based partial updates via `UpdateBackupPlanInput`). The "log tail lines" field is now editable from the UI on both create and edit. The save toast (`backups.toast.scheduleUpdated`) confirms success and the plans query is invalidated so the list reflects the new state immediately. New i18n keys `backups.editSchedule`, `backups.editScheduleTitle`, `backups.editScheduleDescription`, `backups.saveChanges`, and `backups.toast.scheduleUpdated` ship in all six locales (en, nl, de, es, fr, pt).
- Added **Clear now** buttons next to the Audit Log Retention and Activity Log Retention fields in **Settings → General → Data Retention**. Each button runs the retention purge immediately and, when invoked, schedules a background `PRAGMA wal_checkpoint(TRUNCATE)` plus `VACUUM` so the on-disk database file actually shrinks (SQLite only marks pages as free in the response to `DELETE`; without `VACUUM` the `.db` file stays the same size). New endpoints `DELETE /api/audit` and `DELETE /api/activity` run the same retention-purge as the existing automatic loops; both accept an optional `?vacuum=true` query parameter. Endpoints `GET /api/audit/prunable` and `GET /api/activity/prunable` were evaluated and removed because the count fetch was as expensive as the prune itself. The toast reports the actual deleted count from the DELETE response and notes when a background vacuum is in flight. New i18n keys `toast.auditLogPurged`, `toast.auditLogPurgedVacuuming`, `toast.activityLogPurged`, `toast.activityLogPurgedVacuuming`, `retention.clearNow`, `retention.clearNowHint`, `retention.clearAuditTitle`, `retention.clearAuditDescription`, `retention.clearActivityTitle`, `retention.clearActivityDescription`, `retention.keepForever` shipped in all six locales (en, nl, de, es, fr, pt).
- Added a **date-range picker** to the Activity and Audit Log pages. Both pages now expose a dropdown with 15 presets: All time, Last 15 minutes, Last hour, Last 24 hours, Today, Yesterday, This week, Last week, Last 7 days, This month, Last month, Last 30 days, This year, Last year, and Custom range. The Custom range option opens two HTML5 date inputs. The selected window is forwarded to the backend as `from` / `to` RFC3339 query parameters and applied at the SQL layer via an indexed `WHERE timestamp < ?` comparison on the existing `timestamp` index.
- Added **lazy loading** (intersection-observed infinite scroll) to the Activity and Audit Log tables. The previous behavior capped each list at 100 rows; the new `useInfiniteQuery` paginates 100 rows per request and fetches the next page when the user scrolls within 200 px of the table bottom. The "End of list" sentinel appears when no further pages are available. `ParsePagination`'s server-side cap was raised from 100 to 1000 to keep roundtrips reasonable for the larger windows.
- Added **container pause/unpause** to the local container backup flow. The container is paused before `ContainerExport`, `CopyFromContainer`, `ContainerLogs`, and `ImageSave` run, and unpaused via a defer that uses a fresh background context so the container is always released even if the main operation context was cancelled. The pause is best-effort: Windows containers and runtimes that reject pause log a warning and proceed without snapshot consistency. This eliminates the silent data-corruption class where mid-write files ended up in the archive. The same pause/unpause is mirrored in the agent-side `runBackupArchiveAndUploads` flow and exposed on the agent via new `Proxy.PauseContainer` / `Proxy.UnpauseContainer` methods that hit `POST /containers/{id}/pause` and `/unpause` on the local Docker socket.
- Added **parallel destination uploads**. `Service.uploadArchiveDestinations` now spawns one goroutine per destination via `sync.WaitGroup` instead of iterating sequentially. A plan with `[local, OneDrive, SharePoint]` now takes `max(...)` wall time instead of the sum. Per-destination status rows in `container_backup_run_destinations` are written independently.
- Added **retry-with-backoff on destination uploads**. Transient failures (connection refused / reset / i/o timeout / TLS handshake / EOF / broken pipe / Microsoft Graph 5xx and 429) are retried up to 3 times with exponential backoff 2 s → 8 s → 32 s. Permanent failures (auth, validation, 4xx) fail immediately. The retry loop runs in the per-destination goroutine so each destination retries independently. The same retry policy is mirrored in the agent's `uploadAgentBackupArchive`.
- Added **per-destination upload progress** via two new columns `bytes_uploaded` / `bytes_total` on `container_backup_run_destinations` (migration `055`). The local and OneDrive upload paths now write the running byte counter to the destination row on every progress callback, so the UI can show "Uploading to OneDrive (450 MB / 1.2 GB)" rather than the previous opaque "uploading" stage. The new `BackupRunDestination` fields are returned by `GET /api/container-backups/runs/{runId}`.
- Added **container-name resolution** for stale container ids (Compose rotation). `Service.resolveContainerForBackup` tries `ContainerInspect(id)` first; on `No such container` (404) it falls back to `ContainerList` filtered by name and uses the live id for this run. The plan row itself is not rewritten — the next run retries the lookup. This rescues plans that captured a `container_id` before a `docker compose up` rotated the id.
- Added **`log_tail_lines` per plan** (migration `056`). Default 10000 lines, 0 = legacy "all" behavior. `ContainerLogs` now passes `Tail: strconv.Itoa(plan.LogTailLines)` (or `"all"` if 0) so chatty containers can't produce multi-GB log archives. The plan input types (`CreateBackupPlanInput`, `UpdateBackupPlanInput`) carry the field and the SQL reads/writes go through the standard scan/insert paths.
- Added **TCP keepalive on the agent WebSocket** at `src/backend/modules/agent/handler.go::HandleAgentWS`. After upgrade, the underlying `*net.TCPConn` has `SetKeepAlive(true)` and `SetKeepAlivePeriod(30 * time.Second)` applied. Combined with the new stuck-run reaper threshold drop (see Fixed below) this brings agent disconnect detection from "until the OS TCP keepalive fires (often 2+ hours)" down to ~30 s.
- Added a **dedicated recovery loop** in `main.go` that scans `container_backup_runs` for stale "running" rows every 30 s (previously this piggybacked on the 60 s scheduler tick). The threshold above which a run is considered abandoned dropped from 6 minutes to 2 minutes. Together this shrinks the worst-case stale-UI window from ~7 min to ~2.5 min.
- Added **`releaseStuckContainerPause`** to `RecoverAbandonedRuns`. When the recovery loop finalizes a stuck "running" backup, it now also calls `ContainerUnpause` on the backup's container through the env's normal client (local or agent) using a fresh background context, so a backup that crashed mid-archive-write cannot leave the container paused on the Docker daemon. Errors are swallowed: 304/404/"not paused" responses mean the container is already healthy. Mirrored for agent environments via the agent transport.
- Added the **`cancelled`** value to the `container_backup_runs.status` CHECK constraint (migration `057`). The previous constraint was `('running','success','failure')`, which made `CancelRun` fail with `constraint failed: CHECK constraint failed` because the run is rewritten with `status = 'cancelled'`. The migration rebuilds the table with the new constraint, copies all rows, recreates the original indexes, and is applied at startup.

### Changed
- Bumped McHarbor and the remote agent to `1.6.3`.
- Optimized the audit-log and activity-event retention purge SQL. The previous query `DELETE FROM audit_logs WHERE julianday(timestamp) < julianday('now', '-N days')` compared the stored RFC3339 timestamp against an SQLite-native cutoff, which (a) produced wrong results on the boundary date because `' ' < 'T'` lexicographically (`2026-05-25T…` < `2026-05-25 …` is false but should be true) and (b) could not use the `idx_audit_logs_timestamp` / `idx_container_events_timestamp` indexes because `julianday(timestamp)` is a function expression. The new query `DELETE FROM <table> WHERE timestamp < ?` with the cutoff computed in Go as `time.Now().UTC().AddDate(0, 0, -days).Format(time.RFC3339)` compares same-format strings (correct) and uses the timestamp index for a range scan (fast). Both `core/audit/audit.go::Prune` and `modules/activity/collector.go::prune` now use the indexed form.
- The McHarbor SQLite connection pool was tuned for the deadlock class that locked the process during a degraded 6 GB database. `MaxOpenConns` raised from 1 to 8 (SQLite WAL supports many concurrent readers + a single writer), `MaxIdleConns` raised from 1 to 4, and `SetConnMaxIdleTime(5 * time.Minute)` added. `modules/scans/registry.go` adds an `RWMutex` + `Reload(clairURL)` so the scanner registry is mutated atomically instead of under a reader's foot.
- Replaced the explicit `cli.ContainerExport` → temp file → re-read → `tar.Writer` flow for backup entries with a fast-path that buffers in `bytes.Buffer` for any entry ≤ 64 MiB (`ContainerLogs`, most mount copies) and keeps the disk spool for `ContainerExport` / `ImageSave` (which routinely exceed that threshold). The tar-package API requires the entry size in the header before the data is written, so the disk spool cannot be eliminated entirely without a custom writer; the fast-path halves the I/O for small entries and keeps the existing behavior for large ones.
- `Service.writeArchiveEntries` and `src/agent/backup.go::writeAgentBackupStream` both now do their reads once through the new spool helper.
- `Service.executeRun` and `Service.executeAgentLocalBackup` now wrap the entire archive-write block in `pauseContainerForBackup` / `unpauseContainerAfterBackup` / `pauseAgentContainerForBackup` / `unpauseAgentContainerAfterBackup` helpers respectively. Unpause uses a fresh `context.WithTimeout(context.Background(), 30*time.Second)` so a cancelled outer context cannot leak the container in paused state.
- Documented the OpenAPI surface for the audit-log and activity-log clear-now endpoints (`GET` / `DELETE /api/audit`, `GET` / `DELETE /api/activity`), the new per-destination upload progress on `BackupRunDestination` and `ContainerBackupRun`, and the new `logTailLines` field on `ContainerBackupPlan{,Write,Patch}`. New reusable helpers `queryDateTimeParam` and `queryBooleanParam` keep the new query-parameter declarations consistent across the spec.

### Fixed
- Fixed a startup-time deadlock that crashed the McHarbor process on degraded databases. The previous `database.SetMaxOpenConns(1)` + `MaxIdleConns(1)` forced every concurrent goroutine (scanner registry load, metrics collector, activity collector, alerts engine, autoheal engine, backup scheduler, rows-cleanup) to serialize through one SQLite connection; on a multi-GB DB that single connection was held long enough during `cli.ContainerInspect` that Go's runtime deadlock detector fired (`fatal error: all goroutines are asleep - deadlock!`) and Docker killed the container, restarting every 30 s. The pool tuning above fixes this. The scanner registry load (`scans.Mount`) is now also asynchronous — the HTTP server binds immediately while the registry loads in a background goroutine with retry + backoff — so a slow `ReadScannerSettings` query can no longer delay startup.
- Fixed the audit-log and activity-event retention prune to actually delete rows. The previous query "succeeded" (zero rows affected) because of the format-mismatch bug documented above. After the format fix, a 30-day retention now correctly removes everything older than 30 days; in the user's case the purge deleted 117,789 stale container-event rows in 6.7 s on an indexed query, dropping the `.db` size from 6.16 GB to 1.81 GB once a `VACUUM` was run.
- Fixed the "Clear now" button leaving the database file unchanged. The DELETE statement does not shrink the SQLite file; the freed pages stay in the file until `VACUUM` rewrites it. The button now always triggers a synchronous `PRAGMA wal_checkpoint(TRUNCATE)` and spawns a background `VACUUM` goroutine (gated by a mutex so concurrent triggers don't race). The `core/db/compact.go::CompactManager` coordinates the work: it logs `starting database vacuum` when kicked off and `vacuum completed duration=… size_bytes=…` when done. The `?vacuum=true` query parameter on `DELETE /api/audit` and `DELETE /api/activity` exposes the same plumbing.
- Fixed the "agent path" being skipped entirely when the agent is disconnected. `Service.executeRun` previously returned early on `s.client(envID)` failure for an agent env, leaving the run in a "queued" state with no fallback to the local pipeline. The `tryAgentClient` flow now falls back to the local-server pipeline (`writeArchive` + `uploadArchiveDestinations`) when the agent is not in the pool, so a temporarily disconnected agent no longer wedges the run.
- Fixed backup plans breaking silently after `docker compose up`. Plans stored `container_id` only; Compose recreates the container with a fresh id on every restart, so the next backup would fail at the `inspecting` stage with "No such container". With `resolveContainerForBackup` (see Added), the plan falls back to name lookup and the run succeeds.
- Fixed the stuck-run reaper firing 6 minutes late on average. The previous `backupRunProgressStaleAfter = 6 * time.Minute` only ran on the 60 s scheduler tick, so a run that crashed at 09:00:00 could stay in "running" until 09:06:30. The new threshold + dedicated loop halves the window to ~2.5 min.
- Fixed `runCancelers` accumulation under heavy backup churn. The map was already cleaned up in the deferred goroutine exit; verified and re-confirmed.
- Fixed the container backup scheduler aborting on every tick with `sql: expected 19 destination arguments in Scan, not 20` after migration `056` added `log_tail_lines`. The scheduler's `SELECT` for `scanPlan` listed 19 columns while `scanPlan` expected 20 (it now reads `log_tail_lines`). The scheduler SELECT now includes the column so scheduled backups fire again. `ListPlans` and `Plan` already had the column, which is why manual runs were unaffected.
- Fixed `CancelRun` failing with `CHECK constraint failed: status IN ('running','success','failure')` because the previous constraint did not allow the `'cancelled'` value that `CancelRun` writes. Migration `057` rebuilds the table with the new constraint set; users can now cancel running backups from the UI.
- Fixed abandoned-run recovery leaving a container paused on the Docker daemon when the backup crashed mid-archive-write. The new `releaseStuckContainerPause` calls `ContainerUnpause` for every abandoned run before `finishRun` runs, using a fresh background context so the container is always released.
- Fixed agent-env backups silently failing for non-local destinations. `executeAgentLocalBackup` previously asked the agent to upload the encrypted archive directly to each configured storage location's URL; the agent has no OAuth tokens for OneDrive/SharePoint, so non-local destinations always failed. The flow is now centralized: the agent uploads only to a McHarbor-side temp path (`$DATA_DIR/backups/containers/<runID>/mcharbor.tar`) via the existing `agent-archives` endpoint, and `Service.uploadArchiveDestinations` then fans the archive out to every configured destination (local, OneDrive, SharePoint, ...) using the server's OAuth tokens. The per-destination retry-with-backoff, parallel uploads, and per-destination byte progress that already powered local-env backups now apply to agent-env backups as well. `canRunAgentCentralizedBackup` (renamed from `canRunAgentLocalBackup`) no longer requires all destinations to be local. The agent binary also gained `Proxy.resolveContainerForBackup`, which inspects by id first and falls back to a `ContainerList`-by-name lookup, mirroring the server-side resolver; this rescues agent plans whose stored container id has rotated.
- Fixed `container_backup_run_destinations.run_id` foreign key left orphaned by migration 057. SQLite auto-rewrites foreign keys when a referenced table is renamed, so the rename to `container_backup_runs_old` updated the FK on the destinations table; the subsequent `DROP TABLE container_backup_runs_old` left the FK dangling, and any subsequent INSERT into `container_backup_run_destinations` failed with `no such table: main.container_backup_runs_old`. Migration `058` rebuilds the destinations table against the new `container_backup_runs(id)` parent and copies all rows. Eight orphaned destination rows that referenced deleted runs were deleted as part of the manual upgrade step.

## [1.6.2] - 2026-06-22

### Changed
- Bumped McHarbor and the remote agent to `1.6.2`.

### Fixed
- Fixed clipboard copy on plain HTTP non-loopback addresses (LAN installs, homelab IPs) silently reporting success while leaving the clipboard empty. Both `navigator.clipboard.writeText` and `document.execCommand('copy')` are unreliable in non-secure contexts and the previous helper trusted both, so the operator saw "copied to clipboard" but nothing was actually written. The clipboard helper now detects non-secure contexts up front and routes copy through a new `ManualCopyDialog` that renders the value in a pre-selected input with a hint to press Ctrl/Cmd+C. The dialog also offers a "Select & copy" button that re-attempts `document.execCommand` from a fresh user gesture. Applied to the agent token/install script/Docker command/binary command copy buttons in the agent token dialog, the API key copy button in `CreateAPIKeyDialog`, and the backup encryption key and setup command copy buttons in `StorageTab`.
- Added an explicit `isLocalhost()` helper to `resources/utils/clipboard.ts` that detects `localhost`, `127.0.0.1`, `127.0.0.0/8`, the IPv6 loopback `[::1]` / `::1`, and `*.localhost` subdomains. `isSecureClipboardContext()` now combines `window.isSecureContext` with the loopback check and the `https:` / `wss:` protocol check so it no longer treats a non-loopback secure-context page as copy-safe.

## [1.6.1] - 2026-06-21

### Changed
- Bumped McHarbor and the remote agent to `1.6.1`.

### Removed
- Removed the **System** menu from the sidebar. The application version, runtime info (platform, Go version), and dependency counts shown there were a subset of what **Settings → About** already provides (full backend and frontend dependency lists, plus update checking). The Settings → About tab is now the single place for application diagnostics. Removed the `/system` route, the `frontend/modules/system/` module (pages, components, hooks, types), the `system` i18n namespace and locale files, and the `nav.system` translation key. The footer version display now reads `/api/about` directly instead of the removed `useSystemInfo` hook. The backend `system` module is retained because its `/api/system/os-logs`, `/api/system/os-terminal/ws`, and `/api/system/os-updates/*` endpoints are used by the Environments module for host logs, host terminal, and host updates.

## [1.6.0] - 2026-06-16

### Added
- Added a first-class **Host** page (`/host`) with live CPU%, used memory, 1/5/15 minute load, host filesystem usage, Docker disk breakdown (images, containers, volumes, build cache), and a Prune panel with per-resource actions (system, builder, volumes, images, containers, networks) plus an explicit "System + volumes" destructive option. Live metrics come from `/proc/stat` + `/proc/meminfo` + `/proc/loadavg` and `statfs(2)` on Linux; the Docker SDK's `ImagesPrune` / `ContainersPrune` / `NetworksPrune` / `VolumesPrune` / `BuildCachePrune` are used individually to emulate `docker system prune` (the Go SDK does not expose it as a single call). `Volumes=true` is the explicit opt-in for system prune that also removes named volumes; the response is audit-logged and the host, containers, images, volumes, and networks queries are invalidated.
- Added per-resource RBAC: `host.view` and `host.manage` permissions gate `GET /metrics/host*` and `POST /metrics/host/prune` respectively. `agentLimit` is reported on the host response so the UI can show a clear state when the environment is connected through a remote agent (where live host metrics and prune are not available).
- Added an amber notice on the Host page when the current environment is agent-connected, so operators don't see a misleading "all zeros" state for a remote machine.
- Added **Auto-heal** (autoheal-by-RunTip42-style) for containers with a Docker healthcheck. Operators enable it per container from the new "Auto-heal" card in the container Settings tab. A background engine polls every 30s, identifies containers whose healthcheck reports `unhealthy`, and restarts them with exponential cooldown (30s → 1m → 2m → 5m). Two safety guards are mandatory: the first heal only happens after the container has been healthy at least once (no loops for misconfigured healthchecks), and the cooldown is enforced between restarts. Every heal is audit-logged and fires an in-app warning notification. Endpoints: `GET /api/autoheal/preference/{id}` and `POST /api/autoheal/preference/{id}` (body `{ enabled }`). Gated by the existing `containers.manage` permission. Engine starts/stops alongside the alerts engine in `main.go`.

## [1.5.5] - 2026-06-16

### Added
- Added **Used / Unused** visibility to the Networks page: each network card and the table `Containers` column now show a status badge (success = used, secondary = unused) and a new segmented **All / Used / Unused** filter (with live counts) drives both card and table views. The unused badge highlights networks that can be pruned.
- Added a **Remove network** option to the container remove dialog. When a user-defined network would become orphaned by the container removal (it has exactly that one container attached and is not `bridge`/`host`/`none`), the dialog now offers to remove it as part of the same operation, and reports per-network success and failure in the response.
- Added a full-options **bulk remove dialog** for multi-selected containers. Selecting several containers and clicking **Remove** now opens a dialog that mirrors the single-container options: Remove volumes, Remove image, Remove stack, and Remove network. The bulk loop runs each removal sequentially, sends the proper `force: true` request body, and lets `useRemoveContainer` keep the networks, containers, images, and stacks queries in sync.

### Fixed
- Fixed the network list endpoint always reporting `Containers: 0`: the Docker REST API `GET /networks` does not populate the `Containers` field (only `GET /networks/{id}` does), so the previous list response showed every network as unused. The networks service now cross-references a single `ContainerList` (`All: true`) call to compute an accurate per-network container count in the list response.
- Fixed bulk container delete silently doing nothing. `useContainerAction` was posting to `/containers/{id}/remove` with no body, but `HandleRemoveExtended` calls `response.DecodeBody` which fails on the empty request — so the request was rejected with `ErrInvalidBody` and no container was removed. Bulk removal now goes through the proper `useRemoveContainer` mutation (which posts the correct body with `force: true`).
- Fixed bulk network delete doing the same thing: the batch action's `onClick` loop called `setConfirmTarget(row.Id)` for every selected row, so only the last network survived and the single `ConfirmDialog` only removed that one. Bulk network removal now opens a dedicated `BulkRemoveNetworkDialog` that lists all selected networks (with in-use markers and a warning) and calls `useRemoveNetwork.mutateAsync(id)` per network sequentially; per-network failures are surfaced via the mutation's error toast and the loop continues.
- `useRemoveContainer` now also invalidates the `networks` query after success, so a removed-and-now-orphaned network disappears from the Networks page without a manual refresh.

## [1.5.4] - 2026-06-13

### Changed
- Bumped McHarbor and the remote agent to `1.5.4`.
- Migrated the project agent configuration from the legacy `.agents/` (Claude Code format) to the opencode-native `.opencode/` layout: 5 subagents now live at `.opencode/agent/<name>.md`, 19 skills at `.opencode/skills/<name>/SKILL.md`, 5 rules at `.opencode/rules/*.md`, and 4 legacy bash hooks at `.opencode/hooks/*.sh` (preserved for reference; their protection logic is now encoded in `opencode.json` `permission` rules).
- Wired the migrated configuration in `opencode.json`: `instructions` array now points at `AGENTS.md` plus the 5 rule files, `skills.paths` points at `.opencode/skills`, and the `permission` block carries the merged bash, read, edit, and webfetch rules previously held in `.agents/settings.json` and `.agents/settings.local.json`.
- Removed the legacy `.agents/` directory (CLAUDE.md, settings.json, settings.local.json, agents/, skills/, rules/, hooks/).

## [1.5.3] - 2026-06-12

### Changed
- Bumped McHarbor and the remote agent to `1.5.3`.

### Fixed
- Fixed App Store Compose generation for env-based list items so volume mounts such as Drupal, WordPress, Joomla, Ghost, Matomo, MediaWiki, Moodle, and Odoo render as valid quoted `host:container` strings.
- Added full bundled App Store Compose validation that renders every app template with defaults and verifies it with Docker Compose, preventing invalid generated YAML from reaching installs.
- Fixed stack API responses so stacks without discovered services return `services: []` instead of `services: null`, preventing the stacks page from crashing when an agent is unavailable or a stack has no live containers.
- Extended token-protected agent archive upload and download transfer deadlines so large agent-side backup and restore archives are not cut off by the default HTTP timeout.

## [1.5.2] - 2026-06-12

### Added
- Added agent-side container backups for agent environments using local agent temp archives: updated agents can now create encrypted backup archives beside the remote Docker socket and upload the completed archive to McHarbor local backup storage through a one-use direct HTTP transfer.
- Added agent-side full-archive restores for agent environments: updated agents can download the encrypted archive to local temp storage, decrypt it locally, and restore selected image, filesystem, or mount entries through the local Docker socket.
- Added internal one-use full-archive upload and download transfer endpoints for authenticated agents, separate from the existing single-entry restore transfer path.
- Added agent backup and restore progress events for local archive creation, upload, download, and restore apply phases.

### Changed
- Bumped McHarbor and the remote agent to `1.5.2`.
- Agent-backed backups now prefer the new agent-local archive path when the connected agent is `1.5.2+` and the selected backup destination is McHarbor local storage; older agents continue to use the existing fallback path.
- Restore on agent-backed environments now prefers full-archive agent restore when the connected agent is `1.5.2+`, reducing Docker-over-WebSocket transfer overhead for large filesystem and mount restores.

### Fixed
- Prevented active in-process backup and restore runs from being marked abandoned by polling recovery while they are still executing.
- Improved stalled backup diagnostics for long agent filesystem exports by moving supported backups off the generic Docker-over-WebSocket archive stream.

## [1.5.1] - 2026-06-10

### Changed
- Bumped the patch application version to `1.5.1` across canonical runtime metadata, agent metadata, frontend package metadata, and lockfile root metadata.
- Added version reporting for the local McHarbor instance and connected agents, including backend version APIs and centered version display on environment connection cards.
- Improved the container Backups tab layout by making manual and scheduled backup sections collapsible and grouping restore-from-file actions with the saved backup area.
- Added delete actions for completed and failed container backup runs, including local archive cleanup when an archive exists.
- Added restore item selection so users can choose which saved backup contents to restore, including images, container filesystems, and individual mounted data archives.
- Added pull-based agent transfer support for large restore and move payloads: agents can now pull one-use archive URLs from McHarbor, stage data locally, validate transfer size where available, and apply images or container archives through the local Docker socket.
- Added direct container archive transfer support between agents for move volume/path copies, with one-use target receivers and transfer progress reporting.
- Updated the frontend dependency lockfile for the current Vite/React lint and build toolchain.
- Raised Docker-based Go build images and backend module metadata to Go `1.26.4`.

### Fixed
- Fixed backup tab translation rendering so the Backups tab resolves to a string label instead of an object-valued translation key.
- Fixed frontend i18n validation for co-located workflow node and widget translation files, including ES/FR/PT fallback coverage for new backup, stack-link, and storage-location workflow nodes.
- Fixed React hook dependency warnings in backup, app store, network, container detail, and schedule input components.
- Fixed abandoned container backup runs staying in `running` after request cancellation, server timeout, shutdown, or agent stream interruption; stale runs are now finalized on startup/list, and timed-out backup streams are closed explicitly.
- Fixed manual container backups so a running entry appears in the Backups group immediately after clicking run, and the manual run button stays disabled until that backup finishes or fails.
- Added live backup progress stages under running backup timestamps, and use those progress heartbeats to fail stalled agent-stream backups instead of leaving them running.
- Added live restore progress for filesystem and mount restores, including byte progress while archive data is transferred to an agent or Docker target.
- Fixed large agent restore uploads hanging or being marked abandoned by moving filesystem and mount restores off the generic Docker-over-WebSocket upload path.
- Improved container move transfers to use the same staged transfer model as backup restores when moving images and named-volume data to agent-backed environments.
- Improved container backup failure diagnostics so missing backup encryption keys are logged per request and rejected before creating a failed run, while real run failures log the run ID, environment, container, stage, and internal cause.
- Fixed ignored encrypted credential decrypt errors in communication provider tests.
- Fixed container upload and restore error wrapping to preserve the original error cause.
- Fixed invalid persisted `agent_metrics_enabled` values so they no longer silently disable metrics.

## [1.5.0] - 2026-06-07

### Added
- Added reusable external storage locations for backups and exports, covering FTP, FTPS, SFTP, Samba, S3-compatible storage, Google Drive, OneDrive, and SharePoint, with encrypted credential storage and OAuth consent support for cloud providers.
- Added encrypted container backups with ad-hoc runs, saved backup plans, scheduled execution, selectable backup contents, backup run history, and archive downloads from the container detail Backups tab.
- Added container backup restore actions, including a secret-key prompt when an archive was encrypted with a different backup key than the current one.
- Added backup encryption key generation and one-click Docker secret installation from Settings, plus `docker-compose.secrets.yml` and backup key environment examples for manual setup.
- Added runtime backup encryption key status detection and an option to install a user-provided backup key from Settings.
- Added backup retention settings so administrators can cap successful container backups by maximum age and maximum count per container.
- Added workflow nodes for running container backups, running backup plans, downloading backup archives, listing and reading storage locations, and linking or unlinking containers from Compose stacks.
- Added HTTPS certificate management under Security, including certificate metadata, upload controls, and HTTPS/force-HTTPS toggles.
- Added OpenAPI coverage for storage locations, storage OAuth flows, backup encryption keys, and container backup plan/run endpoints.

### Changed
- Upgraded the frontend production toolchain to Vite `8.0.16` with `@vitejs/plugin-react` `6.0.2`, refreshed the frontend lockfile, and added compatibility aliases for the Vite 8/Rolldown build.
- Updated backend dependencies including `modernc.org/sqlite` `1.52.0`, newer `goja`, refreshed OpenAPI-related transitive packages, and updated Go module checksums.
- Scoped persisted dashboard layouts per selected environment so widget placement can differ between environments.
- Moved health/about endpoints onto explicit public route registration so runtime metadata remains public without sharing auth route behavior.
- Consolidated email and communication settings into a Communications tab and added a dedicated Storage tab for storage locations and backup encryption setup.
- Bumped the minor application version to `1.5.0` across canonical runtime metadata, agent metadata, frontend package metadata, and lockfile root metadata.

### Fixed
- Allowed protected McHarbor container runtime edits and renames only through an explicit unlock flow while keeping destructive protected-container actions blocked.
- Improved container header locking states so edit-only unlocks do not imply start, stop, restart, move, kill, or remove permissions.
- Improved shared data grid toolbars and select popovers so action controls and dropdowns behave better in dense settings and backup forms.
- Improved the generated backup key state with a green success indicator, explicit warning, and regenerate action.

## [1.4.1] - 2026-06-04

### Added
- Added editable Linux device mappings to the container Resources tab, allowing host devices such as `/dev/ttyUSB0` to be mapped into recreated containers with Docker `r/w/m` permissions.
- Added multi-file and folder upload support in the container file browser, including progress reporting and clearer upload failure messages.

### Changed
- Bumped the patch application version to `1.4.1` across canonical runtime metadata, agent metadata, frontend package metadata, and lockfile root metadata.
- Paused high-volume agent polling while container file uploads are active so large uploads do not compete with container lists, stats, host metrics, Docker info, update checks, or Docker event streams over the same agent connection.

### Fixed
- Fixed large folder uploads failing with plain `400` responses by streaming multipart upload parts to temporary files instead of parsing the full multipart form in memory.
- Fixed container upload archive creation to stream tar data to Docker instead of buffering the archive in memory.
- Fixed the upload dialog accessibility warning by providing the required dialog description.

## [1.4.0] - 2026-06-03

### Added
- Added agent-side Docker Compose execution for remote agent environments, allowing managed stacks and App Store installs to run full `docker compose` operations on the target agent host.
- Added `MCHARBOR_COMPOSE_DIR` to the agent runtime so Compose project files are staged on a stable host-mounted workspace.

### Changed
- Bumped the minor application version to `1.4.0` across runtime metadata, agent metadata, and frontend package metadata.
- Updated Docker-based agent images to include Docker CLI and Compose support.

## [1.3.7] - 2026-06-02

### Added
- Added token-safe target receiver diagnostics to the Settings > Agent direct transfer test popup, including whether the receiver existed, expired, matched the expected kind, received a bearer header, and matched the one-time token.

### Changed
- Bumped the patch application version to `1.3.7` across runtime metadata, agent metadata, frontend package metadata, generated agent install image references, README examples, and agent documentation.
- Raised the Settings direct-transfer diagnostic requirement to `mcharbor-agent` `1.3.7`; container moves still require `mcharbor-agent` `1.3.5+` for direct image transfer.

## [1.3.6] - 2026-06-02

### Added
- Added an agent-to-agent direct transfer connectivity test to Settings > Agent. The test prepares a one-use probe receiver on the target agent and asks the source agent to POST directly to it, reporting the phase, HTTP status, advertised URL, probe URL, duration, versions, and failure reason.
- Added a lightweight direct transfer probe endpoint to the remote agent so reachability and bearer-token validation can be tested without loading Docker images or changing containers.

### Changed
- Bumped the patch application version to `1.3.6` across canonical runtime metadata, agent metadata, frontend package metadata, lockfile root metadata, generated agent install image references, and README agent image examples.
- Generated agent install and deploy commands now use `ghcr.io/therealmcsparrow/mcharbor-agent:1.3.6`.

## [1.3.5] - 2026-06-01

### Added
- Added optional direct agent-to-agent container snapshot image transfer for moves between remote agent environments. When both agents are updated and the target agent advertises a transfer listener, snapshot data streams from source agent to target agent instead of through the McHarbor server.
- Added target-agent transfer listener configuration through `MCHARBOR_TRANSFER_LISTEN` and `MCHARBOR_TRANSFER_ADVERTISE_URL`.

### Changed
- Bumped the patch application version to `1.3.5` across canonical runtime metadata, agent metadata, frontend package metadata, lockfile root metadata, and generated agent install image references.
- Raised the direct-transfer agent requirement to `mcharbor-agent` `1.3.5`; moves automatically fall back to the existing McHarbor relay path when direct transfer is unavailable.

### Fixed
- Fixed connected remote-agent container updates leaving the old agent container running by passing the retired container ID to the replacement agent so it can remove the old container from the host Docker socket after startup.
- Fixed remote-agent image load hangs by streaming Docker `/images/load` request bodies through the agent even when the Docker SDK reports a zero content length.
- Added move cancellation UI handling and de-duplicated repeated image-load progress messages.
- Added editable move volume mapping for both named volumes and bind mounts, including target host path and target container path.

## [1.3.4] - 2026-06-01

### Changed
- Added editable target volume mount settings to container moves, prefilled from the source volume name and container path.
- Pinned generated remote agent Docker install commands to the current agent version and force-pull before restart so stale local `latest` images are not reused.
- Added progress of receiving staged image on target docker.
- Bumped the patch application version to `1.3.4` across canonical runtime metadata, agent metadata, frontend package metadata, lockfile root metadata, and generated agent install image references.

## [1.3.3] - 2026-06-01

### Changed

- Bumped the patch application version to `1.3.3` across canonical runtime metadata, agent metadata, frontend package metadata, and lockfile root metadata.
- Raised the target-agent requirement for container snapshot/image data moves to `mcharbor-agent` `1.3.3` so move operations use the staged image-upload protocol.


### Fixed

- Fixed remote-agent container moves still stalling after the first target image-load chunk by staging `/images/load` uploads on the agent before calling the local Docker daemon.
- Fixed duplicate same-version agent connections replacing the active connection during long container moves.
- Fixed rejected older duplicate agents overwriting the connected agent version shown in environment status.

## [1.3.2] - 2026-05-31

### Changed

- Bumped the patch application version to `1.3.2` across canonical runtime metadata, agent metadata, frontend package metadata, and lockfile root metadata.
- Extended the bounded container move operation window so remote agent image and volume moves can finish on slower Docker hosts.
- Changed container moves to snapshot and transfer the source container filesystem layer, preserving data written inside containers even when they do not use Docker volumes.
- Switched container image loading during moves away from quiet Docker load mode so target Docker can stream load progress/results back through the agent path instead of waiting until unpacking completes.
- Raised the target-agent requirement for container snapshot/image data moves to `mcharbor-agent` `1.3.2` so older agents fail fast instead of hanging during upload.
- Changed agent registration to keep the newest connected agent for an environment, preventing an older duplicate agent process from replacing the active connection during long transfers.

### Fixed

- Fixed moved containers missing Docker volume attachments when the original container used image-declared or otherwise implicit named/anonymous volumes.
- Fixed moved containers without volumes being recreated from the original image without their writable-layer data.
- Fixed container moves timing out while the target Docker daemon was still loading the transferred image archive.
- Fixed the remote agent streamed request-body reader used by Docker image loads so large snapshot archives do not stall after the first chunk.
- Fixed long container moves failing with `agent transport closed` when duplicate old and new agents were running with the same environment token.

## [1.3.1] - 2026-05-31
### Added

- Added container moves between Docker environments, including a preview dialog that lists required image, volume, stack-label, and network changes before execution.
- Added editable target network settings to the container move dialog, including target network name, network mode, driver/type, IPAM subnet/gateway/range, aliases, target IP/MAC, and internal/attachable options before moving the container.

### Changed

- Added move execution support for transferring missing images, creating missing named volumes and Docker networks, copying named volume data, preserving Compose stack labels, and optionally stopping/removing the source container.
- Kept the production frontend build on Rollup-based Vite `7.3.3` with `@vitejs/plugin-react` `5.2.0` to avoid the Vite 8 Rolldown Recharts chunk runtime regression.
- Bumped the patch application version to `1.3.1` across canonical runtime metadata, agent metadata, frontend package metadata, and lockfile root metadata.

### Fixed

- Cleared frontend packages reported by `npm outdated` where compatible, while holding Vite and `@vitejs/plugin-react` on their Rollup-based major versions because Vite 8 generated a broken Recharts production chunk.
- Fixed the production chart bundle regression that caused Recharts Cartesian chart chunks to throw `TypeError: t is not a function` at runtime.
- Fixed ineffective cancellation breaks in agent Docker proxy streaming loops so canceled HTTP streams and exec sessions exit the intended loop.
- Prevented Recharts dashboard charts from rendering before their containers have a positive measured size, avoiding repeated `width(-1)` / `height(-1)` console warnings during dashboard layout changes.

### Tests

- Ran the frontend validation suite after pinning the production build back to Vite 7.
- Ran the agent validation suite after the proxy cancellation fix.
- Ran the frontend validation suite after adding measured chart containers.
- Ran the backend version package validation and backend i18n coverage after the minor version bump (`.results/tests/backend-20260531-040651.log`).
- Ran the agent validation suite after updating agent metadata (`.results/tests/agent-20260531-040651.log`).
- Ran the frontend validation suite after updating frontend package metadata (`.results/tests/frontend-20260531-040657.log`).
- Rebuilt and restarted the Docker container and verified `/api/health` and `/api/about` after the minor version bump.
- Ran the backend containers validation and backend i18n coverage after adding editable move network settings (`.results/tests/backend-20260531-042302.log`).
- Ran the agent validation suite after updating agent version metadata (`.results/tests/agent-20260531-042302.log`).
- Ran the frontend validation suite after adding the move network settings UI and updating package metadata (`.results/tests/frontend-20260531-042302.log`).

## [1.2.4] - 2026-05-30

### Changed

- Updated frontend dependency lockfile packages to the newest versions allowed by the existing semver ranges, including Vite `8.0.14`, React `19.2.6`, React Router `7.16.0`, Tailwind CSS `4.3.0`, TanStack Query `5.100.14`, i18next `26.3.0`, and related tooling/runtime packages.
- Updated backend Go dependencies, including chi `5.3.0`, Kubernetes client libraries `0.36.1`, modernc SQLite `1.51.0`, `golang.org/x/crypto` `0.52.0`, `golang.org/x/net` `0.55.0`, SAML XML signature support `1.6.0`, and related transitive modules.
- Bumped the backend Go module directive to `go 1.26.0`, matching the Docker builder image already used for production builds.
- Bumped the canonical application version in `VERSION`, agent metadata, frontend package metadata, and lockfile root version to `1.2.4`.

### Fixed

- Cleared all frontend packages reported by `npm outdated` within the configured package ranges.
- Refreshed backend module checksums after the Go dependency update and tidy pass.

### Tests

- Rebuilt the frontend successfully after the npm update.
- Ran the full backend test suite after Go dependency updates.
- Rebuilt and restarted the Docker container and verified `/api/health` returned OK after the dependency updates.

## [1.2.3] - 2026-05-30

### Added

- Added container renaming across the backend API and containers UI, including validation, translated feedback, audit logging, and protected-container safeguards.
- Added workflow nodes for Docker event triggers, container health triggers, registry tag triggers, environment status checks, approval gates, image vulnerability scans, stack backups, and Docker volume backup/restore operations.
- Added automatic workflow trigger handling for Docker events, container health changes, and watched registry tag digest changes.
- Added localized workflow node metadata for English, Dutch, German, Spanish, French, and Portuguese.
- Added a file-based bundled app catalog under `apps/`, with expanded templates for popular web apps and WhatsApp gateway deployments.

### Changed

- Moved bundled workflow node definitions and dashboard widgets to root-level `nodes/` and `widgets/` catalogs, with Vite/TypeScript aliases resolving them from the frontend build.
- Changed the app store catalog loader to read individual bundled app JSON files from the runtime `apps/` directory instead of one embedded catalog file.
- Improved container recreate behavior by omitting runtime-only network endpoint fields, preserving create-time endpoint options, and handling connected agent containers without tearing down the active agent connection too early.
- Bumped the canonical application version in `VERSION`, agent metadata, frontend package metadata, and lockfile root version to `1.2.3`.

### Fixed

- Fixed agent reconnect cleanup so an older WebSocket disconnect does not remove a newer active agent connection.
- Fixed workflow node palette visibility so unavailable nodes stay hidden by default.
- Fixed app store Compose generation coverage for database-backed templates and quoted bind mount rendering.

### Tests

- Added app store catalog coverage for bundled web apps, WhatsApp gateway templates, duplicate slugs, and generated Compose output.
- Added container rename validation and recreate networking regression coverage.
- Added workflow node regression coverage for Docker event matching, container health parsing, approval routing, and backup path validation.

## [1.2.2] - 2026-05-29

### Added

- Added protected-resource detection for the running McHarbor container, including support for the `com.mcharbor.protected` label.
- Added protected state to Docker container API responses so the UI can lock unsafe self-management actions against the running McHarbor container.
- Added UI lock handling that prevents container bulk actions, remove actions, update/reinstall actions, and file edits from targeting the running McHarbor container.
- Added a GitHub repository shortcut to the About page and copy controls for both Docker and binary remote-agent install commands.
- Added per-workflow export and import for portable workflow JSON files.

### Fixed

- Fixed destructive container operations so McHarbor no longer permits deleting, pruning, stopping, restarting, pausing, killing, updating, recreating, mutating files in, or disconnecting the running McHarbor container.
- Fixed container prune behavior to enumerate candidates explicitly and skip the protected McHarbor container instead of relying on broad Docker prune calls.
- Fixed update-check failures so unreachable GitHub responses return a translated error state instead of falsely reporting the current install as up to date.
- Fixed remote-agent SSH deployment requests so Docker-based installs pass the intended agent image through the deployment payload.
- Fixed backend hardening gaps around generated credentials, role updates, encryption setup, and middleware timing/error paths.

### Changed

- Replaced special-case self-recreate handling with shared protected-resource guards for container action paths while keeping images, stacks, and volumes mutable.
- Removed Chinese from the supported interface languages and locale bundles.
- Consolidated application version metadata around the root `VERSION` file so runtime version displays, update checks, OpenAPI metadata, and image publishing use one source.
- Bumped the canonical application version in `VERSION` to `1.2.2`.

### Tests

- Added regression coverage for protected McHarbor container detection.
- Added workflow import and export handler coverage.
- Expanded i18n and health/about test seams to cover the updated update-check and about metadata paths.

## [1.2.1] - 2026-05-27

### Added

- Added the System menu with overview metrics, services, processes, dependencies, OS terminal, OS logs, and OS update tabs.
- Added protected host OS system endpoints for terminal sessions, bounded log snapshots, and package update check/apply actions.
- Added System page, OS update flow, and OS log notice translations for every supported UI language.

### Fixed

- Fixed deprecated Compose naming risk by removing fixed `container_name` entries from production and development Compose files so project-scoped container names can be generated safely.
- Fixed stack Docker Compose subprocess handling by adding bounded contexts and switching calls to context-aware command execution.
- Fixed McHarbor self-update scheduling module boundaries by moving detached helper scheduling into the shared Docker core package and removing the containers module dependency on the stacks module.
- Fixed agent terminal resize requests so HTTP responses are closed and drained instead of being ignored.
- Fixed Docker event stream EOF handling so expected disconnects are treated as reconnectable stream closes instead of noisy backend errors.
- Fixed OS log collection on hosts where `journalctl` is unavailable or not readable by preferring direct host log files first, falling back only when needed, and surfacing non-fatal permission/source notices in the UI.
- Fixed missing System navigation and namespace translations for Spanish, French, Portuguese, and Chinese.
- Fixed several sanity-check warnings around ignored Go test write errors, frontend non-null assertions, unsafe DataGrid filter typing, theme-token hover styling, and destructive role-delete styling.

### Changed

- Added a deprecated-usage sanity check that reports deprecated APIs, packages, Docker/Compose syntax, and migration suggestions.
- Kept OS log collection read-only and unprivileged while guarding host terminal and update actions behind dedicated permissions.
- Logged the received shutdown signal during graceful backend shutdown for easier production diagnosis.
- Bumped the McHarbor Docker image, agent image references, runtime metadata, OpenAPI metadata, README release reference, frontend package metadata, and lockfile root version to `1.2.1`.

### Tests

- Added regression coverage for the shared self-update scheduler mount fallback.

## [1.2.0] - 2026-05-24

### Added

- Added an environments card overview with a persistent table/card switch, CPU and RAM sparklines, container state totals, and per-environment image update counts.
- Added local-user profile management, including account details editing for display name and email, a dedicated profile page, profile navigation from the avatar menu, and localized profile copy.
- Added authenticated user language preferences with session/login payload support, protected preference endpoints, and persisted profile/settings language selectors.
- Added Spanish, French, Portuguese, and Chinese as selectable interface languages, including frontend resource bundles, widget/node translations, backend API message translations, and language negotiation.
- Added security user creation for local accounts, including backend validation, duplicate username handling, default role assignment, RBAC cache invalidation, audit logging, frontend creation controls, and localized copy.
- Added manual container-to-stack relinking from container detail and stack detail views, backed by a persisted link table.
- Added configured delivery and registry selectors across workflow communication, email, webhook, image pull, image push, and registry search nodes, including saved channel/webhook/registry pickers, custom fallback modes, HMAC-signed configured webhooks, custom SMTP settings, encrypted credential reuse, and reusable config field renderers.

### Changed

- Matched environment overview cards to container card grid widths across responsive breakpoints.
- Moved theme and language controls from the avatar menu into the profile page.
- Made prune-unused actions visible as page-level actions for containers, images, volumes, and stacks.
- Expanded i18n validation to cover every locale directory plus co-located widget and workflow node translation files.
- Updated the README AI section to describe AI-assisted translation, review, documentation, and developer workflow support.
- Updated OpenAPI documentation for manual container-to-stack link, relink, and unlink endpoints.
- Improved workflow node requirement inference so conditionally hidden fields do not appear required when inactive.
- Hardened auth preference and session update paths by surfacing database write and lookup errors instead of silently ignoring them.

### Fixed

- Fixed cron schedule previews so valid schedules with timezone labels no longer render as “Invalid cron expression”.
- Fixed container take-over so adopting a standalone container creates a durable container-to-stack link instead of only creating a managed stack record.
- Preserved selected container rows across polling refreshes by pruning table selection only when selected row IDs disappear.

### Tests

- Added backend i18n tests for the expanded language negotiation and message registrations.

## [1.1.15] - 2026-05-24

### Changed

- Added Piper and Speech-to-Phrase to the bundled App Store catalog.
- Added Frigate, Homebridge, go2rtc, Scrypted, InfluxDB, EMQX, EVCC, rtl_433, Ring-MQTT, and AppDaemon to the bundled App Store catalog.
- Updated Technitium's catalog display name to Technitium DNS Server.
- Enabled App Store compose overrides for entries that require a custom command block.
- Bumped the McHarbor Docker image, agent image references, runtime metadata, OpenAPI metadata, README release reference, frontend package metadata, and lockfile root version to `1.1.15`.

## [1.1.13] - 2026-05-24

### Fixed

- Fixed container-page update and reinstall actions for the running McHarbor container by routing `POST /api/containers/{id}/recreate` through the detached self-update helper instead of stopping the API process inline.
- Fixed the production helper preparation path when `DATA_DIR` is unset or relative by matching the actual container mount destination `/app/data`.
- Kept the container update progress recovery logic active even when the backend successfully schedules a self-update helper before the API restarts.

### Tests

- Added regression coverage for detecting the McHarbor app container while excluding the remote agent image.
- Added regression coverage for the `/app/data` helper mount fallback used by Docker-run production deployments.

### Changed

- Bumped the McHarbor Docker image, agent image references, runtime metadata, OpenAPI metadata, README release reference, frontend package metadata, and lockfile root version to `1.1.13`.

## [1.1.12] - 2026-05-24

### Fixed

- Fixed self-update detection for McHarbor containers that were started without Docker Compose labels and only expose stale OCI image labels.
- Matched the conventional running container name `mcharbor` against the managed stack name before falling back to plain compose operations.
- Added stored compose recognition for McHarbor image references that use environment-substituted tags such as `${MCHARBOR_TAG:-...}`.
- Fixed published OCI image metadata so `org.opencontainers.image.version` is explicitly set from the release version for both the McHarbor and agent images.

### Tests

- Added regression coverage for name-based self-container matching, McHarbor compose image recognition, and the Docker-name inspect fallback.

### Changed

- Bumped the McHarbor Docker image, agent image references, runtime metadata, OpenAPI metadata, README release reference, frontend package metadata, and lockfile root version to `1.1.12`.

## [1.1.11] - 2026-05-24

### Fixed

- Fixed self-update detection on Ubuntu hosts where cgroup v2 and `/proc` metadata may not expose the running container ID to McHarbor.
- Added a direct Docker inspect fallback for the conventional `mcharbor` container name before deciding whether a managed stack contains the running McHarbor instance.
- Prevented the self-update helper and watchdog path from being skipped when the running container can be inspected by Docker name but not by `/proc`-derived container ID candidates.

### Tests

- Added regression coverage to ensure the default `mcharbor` container-name fallback is always included in self-inspection candidates.

### Changed

- Bumped the McHarbor Docker image, agent image references, runtime metadata, OpenAPI metadata, README release reference, frontend package metadata, and lockfile root version to `1.1.11`.

## [1.1.10] - 2026-05-24

### Fixed

- Added McHarbor self-update/self-reinstall detection when a production managed stack name does not exactly match Docker Compose's `com.docker.compose.project` label.
- Added self-target detection using the running McHarbor container's compose project label, compose working directory, compose config-file label, stored compose `container_name`, and McHarbor image reference before allowing a managed stack update to use plain `docker compose`.
- Prevented self-updates from silently falling back to plain compose operations when the managed stack contains the running McHarbor container but Docker labels or adopted stack metadata differ.

### Tests

- Added regression coverage for self-container matching by compose working directory and stored compose `container_name`.

### Changed

- Bumped the McHarbor Docker image, agent image references, runtime metadata, OpenAPI metadata, README release reference, frontend package metadata, and lockfile root version to `1.1.10`.

## [1.1.9] - 2026-05-23

### Fixed

- Added a detached self-start watchdog for McHarbor self-update and self-reinstall operations so production Linux hosts can recover if Docker creates the replacement container but leaves it stopped.
- The watchdog starts before the destructive self-update step, ignores the old container ID, waits for the replacement container with the same McHarbor name, and repeatedly starts it until Docker reports it running.
- Added separate watchdog logs under `/app/data/self-update` so stopped-replacement cases show whether the replacement was missing, created, exited, or successfully started by the watchdog.

### Changed

- Bumped the McHarbor Docker image, agent image references, runtime metadata, OpenAPI metadata, README release reference, frontend package metadata, and lockfile root version to `1.1.9`.

## [1.1.8] - 2026-05-23

### Fixed

- Fixed the remaining production self-update and self-reinstall restart gap where Docker could recreate the McHarbor container but leave it stopped until an operator manually started it.
- Added repeated replacement-container start attempts in the self-update helper to tolerate Docker daemon cleanup timing on production Linux hosts after the old container is stopped and removed.
- Added post-start verification so the helper only marks the update complete after the replacement McHarbor container stays running briefly.
- Added detailed helper logging for failed start attempts and final replacement-container state to make future production restart failures diagnosable from `/app/data/self-update`.

### Changed

- Bumped the McHarbor Docker image, agent image references, runtime metadata, OpenAPI metadata, README release reference, frontend package metadata, and lockfile root version to `1.1.8`.

## [1.1.7] - 2026-05-23

### Fixed

- Reworked McHarbor self-update and self-reinstall in production so the running container is recreated directly through the Docker socket instead of relying on the stored managed-stack compose file.
- Fixed the failure mode where stale adopted compose metadata, including old image tags or generated container hostnames, could stop McHarbor and fail to bring it back online.
- Added a dedicated `self-update-helper` runtime mode that safely clones the current container configuration, pulls the target image for update operations, recreates the named McHarbor container, and rolls back to the original image if replacement startup fails.
- Preserved existing container mounts, ports, restart policy, labels, environment, and network attachment while filtering generated container-ID aliases that can poison future self-detection.

### Tests

- Added regression coverage for cloning self-container configuration, replacing the image tag, clearing generated hostnames, disabling auto-remove on the replacement container, and filtering generated network aliases.

### Changed

- Bumped the McHarbor Docker image, agent image references, runtime metadata, OpenAPI metadata, README release reference, frontend package metadata, and lockfile root version to `1.1.7`.

## [1.1.6] - 2026-05-23

### Fixed

- Hardened the production self-update and self-reinstall helper so McHarbor writes durable helper logs under `/app/data/self-update` before recreating itself.
- Added helper recovery behavior that retries `docker compose up -d` and then attempts to start the previous McHarbor container if the compose update path fails mid-flight.
- Fixed helper working-directory handling for managed stacks stored with relative project paths by normalizing them to `/app/...` inside the detached helper container.

### Tests

- Added regression coverage for self-update helper script generation, durable logging, recovery commands, and relative stack path normalization.

### Changed

- Bumped the McHarbor Docker image, agent image references, runtime metadata, OpenAPI metadata, README release reference, frontend package metadata, and lockfile root version to `1.1.6`.

## [1.1.5] - 2026-05-23

### Fixed

- Fixed production self-update and self-reinstall flows so McHarbor reliably detects when a managed stack contains the running McHarbor container, even after an adopted compose file pinned an old container hostname.
- Fixed the detached self-update helper to inspect the current container by real container ID candidates from `/proc` metadata before falling back to hostname-based lookup.
- Fixed compose reconstruction so Docker-generated container hostnames are no longer written into adopted compose files, preventing future self-update detection from being poisoned by stale container IDs.

### Tests

- Added regression coverage for reconstructed compose output and self-container matching with stale hostnames.

### Changed

- Bumped the McHarbor Docker image, agent image references, runtime metadata, OpenAPI metadata, README release reference, frontend package metadata, and lockfile root version to `1.1.5`.

## [1.1.4] - 2026-05-23

### Fixed

- Fixed the operation progress dialog so the shared log header and empty-state copy are translated correctly instead of rendering missing-key identifiers.
- Fixed stack self-update and self-reinstall recovery in the frontend so McHarbor now waits for its API to come back online after recreating its own stack instead of failing the batch flow prematurely.

### Changed

- Bumped the McHarbor Docker image, agent image references, runtime metadata, README release reference, and frontend package version metadata to `1.1.4`.

## [1.1.3] - 2026-05-23

### Fixed

- Fixed managed stack self-update and self-reinstall flows so McHarbor can recreate its own stack without killing the in-flight `docker compose` command before the API comes back online.
- Fixed stack and container batch progress logs showing raw i18n keys by adding the missing shared `common.operations.log.*` translations for English, Dutch, and German.
- Fixed the self-restart recovery status text in container update flows so the progress dialog uses translated copy instead of hardcoded English.
- Fixed communication-channel test responses so missing channels no longer surface as generic `500` errors and now return a proper not-found response.
- Fixed Telegram test-channel error handling so Telegram admin-rights failures are mapped to a specific user-facing validation message instead of an opaque internal server error.

### Changed

- Bumped the McHarbor Docker image, agent image references, runtime metadata, README release reference, and frontend package version metadata to `1.1.3`.

## [1.1.2] - 2026-05-23

### Added

- Added a dedicated confirmation popup for the `Reinstall All` stack action so bulk reinstalls now require explicit confirmation before force-recreating managed stacks.
- Added localized confirmation copy for the new reinstall-all dialog in English, Dutch, and German.

### Changed

- Reused the shared confirmation dialog pattern for stack reinstall flows so the new modal behaves consistently with existing destructive confirmations such as prune actions.
- Bumped the McHarbor Docker image, agent image references, runtime metadata, and frontend package version metadata to `1.1.2`.

## [1.1.1] - 2026-05-23

### Changed

- Aligned the production Docker image tag defaults, optional agent image tag defaults, backend health/version metadata, update-check version reporting, frontend package version, and footer version display on `1.1.1`.
- Updated the README release reference and published the corresponding changelog entry so the documented default deployment version matched the shipped container images.

## [1.1.0] - 2026-05-23

Baseline: changes since `731ed97` (`Publice release`).

### Added

- Added generic OIDC authentication support, including backend provider handling, migrations, OpenAPI coverage, and frontend provider configuration screens (`92483e6`).
- Added SAML 2.0 authentication support, including identity-provider persistence, backend SAML helpers, and frontend configuration flows (`92483e6`).
- Added richer workflow help and discovery surfaces by splitting node documentation, general help, category sections, and shared palette icon utilities into dedicated frontend modules (`9e108a0`).
- Added a README screencast preview using `images/McHarbor.mp4` to make the current UI easier to inspect before deployment (`7abd0a3`).
- Added the standard McHarbor copyright header to terminal and cron preview components.
- Added deterministic agent token hashing and the `038_agent_token_hash.sql` migration so agent authentication can use indexed lookups instead of decrypting every stored token.
- Added extracted frontend modules to bring large screens and tabs back within the project’s component-size guideline:
  - `EditFieldControls.tsx`
  - `EnvironmentSections.tsx`
  - `ResourcesSections.tsx`
  - `ScannerToggle.tsx`
  - `StacksPageHeaderActions.tsx`
  - `useStackBatchOperations.ts`

### Changed

- Standardized frontend time formatting to use shared formatting utilities instead of ad hoc `toLocaleTimeString(...)` calls (`8660bbd`).
- Moved a shared dependency into a neutral shared layer and continued the same refactor direction in follow-up UI consistency work (`1f27c4b`).
- Split oversized frontend modules such as workflow help, node palette, files tab, network tab, stacks page, environment tab, resources tab, and scanners tab into smaller focused units (`1f27c4b`, `9e108a0`, local release hardening).
- Reworked app, stack, workflow, dashboard, and container UI controls to use shared `Button` and `Switch` primitives consistently instead of raw controls or ad hoc patterns.
- Normalized modal and search overlays to theme-backed backdrop styles across shared resources and overview dialogs.
- Replaced hardcoded workflow canvas colors and several inline layout styles with semantic theme tokens and stable utility classes.
- Standardized backend module route mounting for `appstore`, `custom_nodes`, and `workflows` so they expose the repo’s expected `Mount(app *router.AppDeps)` entrypoint while preserving explicit runtime injection paths.
- Renamed backend package declarations that used underscore names to Go-standard package names:
  - `api_keys` -> `apikeys`
  - `custom_nodes` -> `customnodes`
  - `docker_info` -> `dockerinfo`
  - `in_app_notifications` -> `inappnotifications`
  - `k8s_services` -> `k8sservices`
- Bumped the McHarbor application version from `1.0.0` to `1.1.0` across frontend packaging, runtime health/about metadata, update checks, startup logging, and OpenAPI metadata.

### Fixed

- Fixed duplicate ports rendering in the container tile view (`c3987b8`).
- Fixed the top-bar search layout issue reported by users (`4175e46`).
- Fixed several non-null assertion problems in the frontend codebase (`f3aa961`).
- Fixed operator-facing error handling so internal error details are sanitized before reaching the UI (`ed8108e`).
- Fixed a dynamic SQL `whereClause` splice issue in scan-related backend code (`ed8108e`).
- Fixed request-adjacent code that used `context.Background()` instead of deriving from the request context (`598c145`).
- Fixed non-standard initialism casing in exported backend types (`598c145`).
- Fixed remaining UI consistency failures from the sanity pass by aligning header actions, tab controls, widget controls, selection lists, and workflow config toggles to shared UI primitives.
- Fixed remaining React standards failures by shrinking components that exceeded the 200-line limit and extracting reusable pieces.

### Security

- Added indexed agent token validation backed by deterministic hashes, with legacy fallback and hash backfill for existing encrypted tokens.
- Stopped accepting workflow webhook secrets through query parameters; webhook validation now avoids the leaked-secret-by-URL pattern.
- Removed an unmanaged goroutine from API key middleware and replaced it with an inline, timeout-bounded `last_used_at` update path.
- Tightened route and package wiring around custom nodes and workflows while preserving explicit dependency flow.

### Documentation

- Updated the README with the embedded product screencast and direct video link (`7abd0a3`).
- Added this release changelog so the project has an explicit release history starting from the current public baseline.

### Internal

- Updated backend bootstrap wiring and imports to reflect standardized module mounts and renamed package declarations.
- Regenerated the frontend lockfile version metadata to match the release bump.
