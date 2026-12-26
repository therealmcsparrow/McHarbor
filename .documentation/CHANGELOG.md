# Documentation Changelog

Changes to the documentation set in `.documentation/`. Pages carry no date stamps — what
changed, and which McHarbor version it was verified against, is recorded here.

Entries are reverse-chronological, and group their lines under **Added**, **Changed** and
**Removed** — omitting a group that is empty.

Every entry is stamped with the **date and the local 24-hour time** it was written, so two
changes made on one day stay distinguishable and in order. Entries written before this
convention carry a date only.

## 2026-12-26 11:17 — McHarbor 2026.12.04 — Release 2026.12.04

### Changed

- `getting-started/changelog/README.md` — 2026.12.04 is the current release. SLA targets, ARM64 plugins and the scanners
  leaving the image moved there from 2026.12.03, whose published build does not have them.
- `comparison/README.md` — names 2026.12.04.

## 2026-12-26 02:51 — McHarbor 2026.12.03 — SLA targets

### Added

- `observability/availability/README.md` — "SLA targets": defaults, the allowance, `availability.manage` and four routes.
- `cli/README.md`, `cli/reference/` — `availability sla list`, `set` and `clear`.

### Changed

- `observability/availability/README.md` — the two figures are now named Uptime and Availability.
- `status-pages/README.md` — the new layout, a service's 30 days, and **Show SLA targets**.
- `reporting/reports/README.md` — the SLA targets section and the `int_sla` source.
- `getting-started/changelog/README.md` — SLA targets under 2026.12.03.

## 2026-12-24 05:38 — McHarbor 2026.12.03 — Plugins on ARM64, scanners out of the image

### Added

- `how-to/plugin/packaging.md` — "Two processors": building the ARM64 build of a plugin, the `platform` and
  `platforms` fields of a catalog row, and what a host does without a build for its processor.

### Changed

- `plugins/scanners/README.md` — "Where Trivy and Grype come from" replaces "On a native install": the image no
  longer carries them, so every install downloads them; how to provide them without internet access. The Trivy and
  Grype pages and their troubleshooting point there.
- `getting-started/installation/README.md`, `getting-started/prerequisites/README.md` — the scanners left the image
  list; scanning needs `github.com` once; plugins need a build for the processor.
- `getting-started/changelog/README.md` — both changes under 2026.12.03, with the upgrade step.

## 2026-12-23 23:55 — McHarbor 2026.12.03 — Setup guides for external secret managers

### Added

- `plugins/secret-managers/README.md` — where the setup guide of each manager plugin is and what it covers.

### Changed

- `plugins/catalog.md`, `plugins/compatibility.md` — the five `secrets-*` plugins are at `2026.12.01`.

## 2026-12-23 21:32 — McHarbor 2026.12.03 — Changelog page

### Changed

- `getting-started/changelog/README.md` — 2026.12.03 has its release date, all its main changes and the steps
  an upgrade asks for; it named three features and said there was nothing to do. Versions before
  2026.10.01 are now in `CHANGELOG-archive.md`.

## 2026-12-23 20:08 — McHarbor 2026.12.03 — Changing the master key

### Changed

- `settings/system/encryption/README.md` — the master key can be changed on the Encryption page while
  the vault seal is off; what happens per key source, with several servers, and after an interruption.

## 2026-12-23 19:32 — McHarbor 2026.12.03 — Scanner downloads

### Changed

- `plugins/scanners/README.md` — the scanner plugins download McHarbor's own Trivy and Grype builds.
- `settings/system/vault-seal/README.md`, `getting-started/deployment/docker-secrets/README.md`,
  `getting-started/installation/native-linux.md`, `cli/README.md` — point to changing the master key on
  the Encryption page.

## 2026-12-23 18:43 — McHarbor 2026.12.03 — Release process

### Changed

- `plugins/catalog-trust/README.md` — the catalog timestamp is signed before the index is published.
- `how-to/plugin/packaging.md` — building many plugins on several GitHub machines.
- `plugins/catalog.md` — all 83 plugins with their released versions; it listed 78 with old ones.
- `plugins/compatibility.md`, `development/plugins/**`, `development/add-ons/**` — versions and host
  ranges of the released manifests.
- `getting-started/deployment/compatibility.md` — the current release, and active/active as it works
  now: possible once the readiness gates pass.

## 2026-12-23 18:15 — McHarbor 2026.12.03 — When audit rows are sealed

### Changed
- `compliance/evidence-integrity/README.md`, `compliance/soc2/README.md`, `screens/audit/integrity.md` — audit rows are sealed with a generated secret when `MCHARBOR_SECRET` is unset. They are unsealed only while `audit.hash_chain.enabled` is off.

## 2026-12-23 17:19 — McHarbor 2026.12.03 — Checked against the release

### Changed
- `plugins/**` — every plugin page names the version and host range of its released manifest; a test keeps them equal.
- `screens/security/https.md`, `screens/security/install-root-ca.md`, `getting-started/first-run/README.md`, `getting-started/deployment/security-posture/README.md`, `agents/configuration/README.md`, `oncall/install.md` — HTTPS is under Security → HTTPS, not under Settings.
- `virtual-machines/backups.md` — where the backup encryption key is set.

## 2026-12-23 15:22 — McHarbor 2026.12.03 — Where an imported disk waits

### Changed
- `virtual-machines/README.md` — an upload waits on the disk with the most room, and what space an import needs.

## 2026-12-23 13:01 — McHarbor 2026.12.03 — The encryption switch after a restart

### Changed
- `settings/system/encryption/README.md` — the status page keeps the switch's result for a week and says when a restart cut it off.

## 2026-12-23 12:31 — McHarbor 2026.12.03 — Security role

### Changed
- `settings/system/encryption/README.md`, `screens/security/governance/role-templates.md` — the new built-in role Security may rotate the encryption keys, and old keys are kept for good.

## 2026-12-23 12:00 — McHarbor 2026.12.03 — Encryption and passkeys on the Security page

### Changed
- `screens/security/README.md`, `settings/system/README.md`, `settings/system/encryption/README.md`, `settings/system/vault-seal/README.md`, `screens/security/passkeys/README.md` and the pages that link there — Settings → Security is now Security → Management → Encryption, passkeys are under Security → Authentication, and Authentication is the new name of the Password tab.

## 2026-12-23 11:26 — McHarbor 2026.12.03 — Features marked as beta

### Changed
- `settings/system/vault-seal/README.md`, `secrets/README.md`, `plugins/snapshots/synology/README.md`, `plugins/snapshots/truenas/README.md` — the seal with several servers, the TPM-protected folder and both snapshot plugins are beta until they are tested on real hardware.

## 2026-12-23 03:13 — McHarbor 2026.12.03 — VM snapshots with memory, on ZFS and on LVM

### Changed
- `virtual-machines/README.md` — continuing from a snapshot's memory, and what each storage keeps.

## 2026-12-23 02:00 — McHarbor 2026.12.03 — Compute images, VM snapshots, snapshot plugins

### Changed
- `compute-foundation/image-catalog.md` — checksum formats the agent reads, and the question for an image without a valid checksum.
- `settings/integrations/snapshots/README.md` — the plugin's own form and setup guide in the dialog.

## 2026-12-22 20:26 — McHarbor 2026.12.03 — Passkeys

### Added
- `screens/security/passkeys/README.md` — turning passkeys on, using them, what is checked, routes and permissions.

### Changed
- `screens/security/README.md`, `screens/security/mfa-enforcement/README.md`, `api/endpoints/auth.md`, `cli/README.md` — link to it; `user passkeys`.

## 2026-12-22 19:58 — McHarbor 2026.12.03 — Agent token rotation

### Changed
- `agents/token/README.md`, `agents/README.md`, `agents/operations/README.md`, `api/endpoints/environments.md` — rotating the token of a connected agent from McHarbor.
- `cli/reference/mcharbor_agent_rotate-token.md` — new command.

## 2026-12-22 19:48 — McHarbor 2026.12.03 — Single categories from a sealed export

### Changed
- `settings/system/vault-seal/README.md` — Backups: restoring single categories from a sealed export asks for a credential of that time, instead of being refused; the CLI flags.
- `cli/reference/mcharbor_restore.md` — `--seal-passphrase-file`, `--seal-recovery-key-file`, `--seal-shares-file`.

## 2026-12-22 01:30 — McHarbor 2026.12.03 — API key edits need a step-up; Terraform and MCP clients sign

### Added
- `cli/reference/mcharbor_mcp_proxy.md` — the loopback signing proxy for MCP clients.

### Changed
- `how-to/signed-requests/README.md` — "Who may change it" now has the step-up rule for every edit and the key-caller rules; new Terraform and MCP clients sections; the caveat that the Terraform provider and MCP clients cannot sign is gone; `api-key update --require-signed` removed.
- `api/endpoints/api-keys.md` — "Every edit needs a step-up" (scope `api_keys.edit`, `err.auth.sudo_required`).
- `terraform/README.md` — `signing_secret` / `MCHARBOR_SIGNING_SECRET`.
- `cli/README.md` — `mcp proxy`, `mcp config` with a signing secret, and `api-key update` without `--require-signed`.
- `cli/reference/` — `mcharbor_api-key.md`, `mcharbor_api-key_update.md`, `mcharbor_mcp.md` regenerated.

## 2026-12-22 00:30 — McHarbor 2026.12.03 — Signed API requests: security review changes

### Changed
- `how-to/signed-requests/README.md` — the canonical string gains the key line (first 12 characters of the key) and signs the always-sent `X-McHarbor-Content-SHA256`; the query sorts by key only, keeping a repeated key's values in order; `UNSIGNED-PAYLOAD` is limited to `multipart/form-data` and `application/octet-stream` uploads; an exchanged child has a signing secret of its own and shares its parent's nonce ledger; new "Who may change it" table; new worked-example signature; curl, Go and Python examples updated.
- `api/endpoints/api-keys.md` — the signing paragraph names the new headers, the per-child secret and the API-key caller rules.
- `cli/reference/mcharbor_token_exchange.md` — regenerated for `--signing-secret-file`.
- `how-to/ci-tokens/README.md` — a signed parent's child has a signing secret of its own; `--signing-secret-file`.

## 2026-12-21 23:40 — McHarbor 2026.12.03 — Signed API requests

### Added
- `how-to/signed-requests/README.md` — API keys that require signed requests: getting the signing secret, the canonical string and headers, a worked example vector, the `UNSIGNED-PAYLOAD` rule for bodies over 8 MiB, curl/openssl, Go, Python and CLI examples, the refusal codes and the limits.

### Changed
- `how-to/README.md` — guide row for Signed API requests.
- `api/endpoints/api-keys.md` — "A key can require signed requests" paragraph; `requireSignedRequests` in the create and edit bodies and `signingSecret` in their responses.
- `cli/README.md` — `MCHARBOR_SIGNING_SECRET` in the settings table; `api-key create|update --require-signed` and the `SIGNED` list column in the API keys row.
- `cli/reference/` — `mcharbor_api-key.md`, `mcharbor_api-key_create.md`, `mcharbor_api-key_update.md` regenerated with `mcharbor docs markdown`.
## 2026-12-22 13:00 — McHarbor 2026.12.03 — Prereleases never install by themselves

### Changed
- `settings/updates/prerelease-channels/README.md`, `settings/updates/mcharbor/reference.md`, `settings/updates/agents/reference.md`, `cli/README.md` — prereleases are for testing only; the two automatic options are gone.
## 2026-12-22 09:40 — McHarbor 2026.12.03 — Azure Blob Storage: managed identity and workload identity

### Added
- `plugins/storage/azure-blob/configuration.md` — "Granting access to an identity" (the **Storage Blob Data Contributor** role assignment in the portal and with `az`) and "Workload identity in AKS"; the `managed_identity` and `workload_identity` values of `auth_method`.
- `plugins/storage/azure-blob/troubleshooting.md` — rows for a missing managed identity, a rejected federated token, missing `AZURE_*` variables and an http endpoint.

### Changed
- `plugins/storage/azure-blob/README.md` — five sign-in methods, how each identity method obtains and caches its token, and no longer lists managed identity as unsupported; `plugins/storage/README.md` and `plugins/catalog.md` descriptions follow.
- `development/plugins/storage/azure-blob.md` — the two identity credentials, their cache, the 20-second bound and the identity test fakes.
- `tenant_id` and `client_id` rows of the field table now say what each means per method.
## 2026-12-22 18:35 — McHarbor 2026.12.03 — Vault seal

### Added
- `settings/system/vault-seal/README.md` — turning the seal on, what works while sealed, unsealing (browser, command line, file), clusters, backups, `seal-reset`.
- `cli/README.md` — row for `unseal` and `seal status`; `getting-started/configuration/README.md` — `MCHARBOR_UNSEAL_FILE`.

### Changed
- `settings/system/README.md`, `settings/system/encryption/README.md` — link the new page.

## 2026-12-22 03:37 — McHarbor 2026.12.03 — Encrypted plugin columns

### Added
- `development/contracts/capabilities.md` — the `encrypted-columns` capability kind: its fields, validation (own table prefix, plain identifiers, JSON path grammar and limits), how the key ring sweeps, censuses and retires with it, disabled plugins, and the older-host caveat ("Encrypted columns"); a row in the kinds table, a validation bullet, the Go accessor and its tests.
- `how-to/plugin/backend.md` — keep sealed values as whole cells, or declare JSON-embedded ones with `encrypted-columns`.

### Changed
- `settings/system/encryption/README.md` — "Limits": a value embedded in a JSON cell is re-encrypted when the plugin declares it; undeclared or disabled-plugin values are still counted and still hold a retiring key.
## 2026-12-21 23:10 — McHarbor 2026.12.03 — Sealed secret mounts: TPM file clean-up and host requirement

### Changed
- `secrets/README.md` — TPM mode deletes a removed volume's folder, and while the folder is mounted removes sealed volumes unmounted for an hour and the folders no volume binds; a stack left down longer gets its volume back at its next deploy through McHarbor. Agent setup needs systemd 252 or later.

## 2026-12-21 21:30 — McHarbor 2026.12.03 — Sealed secret mounts: one sealed root per host

### Changed
- `secrets/README.md` — the TPM folder is only `/var/lib/mcharbor-sealed` (mode change, setup and verify), because the setup names its unlock and mount lines for one sealed root per host; setup shows the folder instead of asking for it.
- `api/endpoints/secrets.md` — setup and the mode change accept only `/var/lib/mcharbor-sealed` as the root.
- `cli/reference/mcharbor_secrets_sealed-storage.md`, `mcharbor_secrets_sealed-storage_setup.md` — `--root` accepts only `/var/lib/mcharbor-sealed`.

## 2026-12-21 19:50 — McHarbor 2026.12.03 — Sealed secret mounts: review fixes

### Added
- `secrets/README.md` — "Moving to another environment" (sealed volumes are never copied; a standalone container with one is not moved) and "What sealing does not cover" (deploy rights are close to host root; host root and the Docker socket are out of scope).
- `secrets/README.md` — dataset-wide storage snapshots carry sealed volumes unencrypted in plain mode; the TPM folder is confined to `/var/lib/mcharbor-sealed` or one folder below it for the mode change too, and a folder set up elsewhere has to be moved; the TPM clear step runs the pinned helper image.
- `environments/migrate/README.md` — sealed volumes in the stack and not-moved lists, and the new warning row.

### Changed
- `secrets/README.md` — restoring with the stored backup key needs `secrets.mount.view` and a step-up window; the audit row names the unlock path and a refusal is `backup.restore_sealed_denied`.
- `api/endpoints/backups.md` — the run restore and the upload restore name the sealed fields and the stored-key check; `api/endpoints/secrets.md` — the sealed-storage `PUT` root confinement.

## 2026-12-21 19:10 — McHarbor 2026.12.03 — Sealed storage: TPM setup through the agent

### Added
- `secrets/README.md` — "Setting up TPM encryption through the agent": the button, what setup does and refuses, Verify and its three states.
- `api/endpoints/secrets.md` — `POST /api/secrets/sealed-storage/{env}/setup` and `/verify`.
- `cli/README.md` and `cli/reference/` — `secrets sealed-storage setup` and `verify`.

### Changed
- `secrets/README.md` no longer says the setup and the verified state are not built.

## 2026-12-21 18:40 — McHarbor 2026.12.03 — Sealed secret mounts: pages, API, CLI and report

### Added
- `secrets/README.md` — new page: what sealed means, viewing the files, the unprivileged shell, encrypted backups and the backup passphrase, the TPM-protected folder, the three permission keys, the CLI commands and the report section. Linked from the documentation index.
- `api/endpoints/secrets.md` — six endpoints (sealed files and content, backup key read and set, sealed storage read and set), the three keys `secrets.mount.view`, `secrets.backup_key.manage` and `secrets.sealed_storage.manage`, and the two request bodies.
- `cli/README.md` — a row for `secrets mount`, `secrets backup-key` and `secrets sealed-storage`, saying which of them an API key is refused.
- `reporting/reports/README.md` — the Secrets Hygiene report's "Sealed volumes per environment" section and the two reads behind it.
- `cli/reference/` — pages for `secrets mount`, `secrets backup-key` and `secrets sealed-storage`, and the `secrets` index, generated with `mcharbor docs markdown`.

### Changed
- `secrets/README.md` states what is not built yet: setting up the TPM folder from the panel and showing the agent's verified state.
## 2026-12-22 09:52 — McHarbor 2026.12.03 — Native master-key file, Compose and Kubernetes examples on secret files

### Added
- `getting-started/deployment/docker-secrets/README.md` — "Native installs" section; the Kubernetes section says the chart mounts the files.
- `getting-started/upgrading/README.md` — "Native installs: the master key moves to a file", with pointers for the Compose and Kubernetes examples.

### Changed
- `getting-started/installation/native-linux.md` — filesystem layout lists `/etc/mcharbor/master.key` and the new content of `encryption-key.env`; Configuration describes the key file, its owner and mode, and the upgrade move (backup copy, the way back, idempotence, refusal on a different key).
- `getting-started/deployment/compose.md` — the single-node preparation creates `secrets/mcharbor_secret` and `secrets/mcharbor_master_key`; the `.env` table no longer lists `MCHARBOR_SECRET` or `ENCRYPTION_KEY`; "Secrets on disk" rewritten, with the steps for moving an existing deployment; the external-database move mentions the two new files.
- `getting-started/deployment/kubernetes.md` — the key-name rows say where each key is mounted; a paragraph on the projected `/run/secrets` volume and what an upgrade from an older chart does.

## 2026-12-22 03:26 — McHarbor 2026.12.03 — HA template master-key rename, backup-key variable dropped

### Changed
- `settings/system/high-availability/README.md` — the template mounts the master key as `secrets/mcharbor_master_key` (read from `/run/secrets/mcharbor_master_key`, no `ENCRYPTION_KEY_FILE`); the create and move commands use the new name; `MCHARBOR_MASTER_KEY_HOST_FILE` replaces `MCHARBOR_ENCRYPTION_KEY_HOST_FILE`; new paragraph with the rename steps for a cluster already on the template.
- `getting-started/deployment/compose.md`, `getting-started/upgrading/README.md` — `secrets/mcharbor_master_key` instead of `secrets/mcharbor_encryption_key`; the upgrade page gives the rename.
- `getting-started/configuration/README.md` — the `MCHARBOR_BACKUP_KEY` row is removed and no other row names it; the backup key has only its file form. `ENCRYPTION_KEY_FILE` no longer suggests `/run/secrets/mcharbor_encryption_key`.
- `getting-started/deployment/docker-secrets/README.md` — the backup key has no variable (a leftover one is ignored with a warning); a key file under an older name keeps working; why the HTTPS certificate needs no change; Docker client certificates as Docker secrets with `DOCKER_CERT_PATH=/run/secrets`.

## 2026-12-21 23:16 — McHarbor 2026.12.03 — Root secrets as Docker secrets

### Added
- `getting-started/deployment/docker-secrets/README.md` — new page: where the master key, session secret, database connection string and backup key are read from (Docker secret file, then `_FILE`, then the deprecated variable), the master-key file formats, when McHarbor refuses to start, the deprecation warning line, moving an existing install off variables, Kubernetes and Swarm, and the limits (plain Compose keeps a host file; TLS, Docker client certificates and the agent token are unchanged).
- `getting-started/configuration/README.md` — `MCHARBOR_MASTER_KEY_FILE` row, and a paragraph pointing at the new page.

### Changed
- `getting-started/configuration/README.md` — `ENCRYPTION_KEY`, `MCHARBOR_SECRET` and `MCHARBOR_DB_DSN` are marked deprecated as variables (a warning at every start); the `_FILE` rows say the `/run/secrets/` file is read first; `MCHARBOR_BACKUP_KEY` is now described as not read, which is what the code has always done.
- `getting-started/deployment/README.md` — the three-secrets section says to mount them as Docker secrets and links the new page; Related lists it.
- `settings/system/encryption/README.md` — the master-key sources in order, the panel's "key file" source covers the Docker secret and `MCHARBOR_MASTER_KEY_FILE`, and the key file warning's steps name the Docker secret.
- `screens/containers/fields.md` — the file browser's key files include `mcharbor_master_key` and the `MCHARBOR_MASTER_KEY_FILE` path.
## 2026-12-22 10:50 — McHarbor 2026.12.03 — On-behalf approval keys: security review fixes

### Changed
- `screens/security/service-principals/README.md` — allowing or creating on-behalf keys also needs `approvals.decide`; such a key cannot be edited, rotated or exchanged; allowing again never revives an older key; the audit rows.
- `screens/security/governance/approvals.md` — the requester may not have issued the key (`on_behalf_key_issuer`); a key's environment limit applies to reading requests too.
- `screens/security/governance/approvals.md`, `api/endpoints/governance.md` — the **One approval per service account** rule setting, on by default.
- `api/endpoints/api-keys.md` — permissions of the on-behalf routes; the 409 on editing or rotating a service principal's key.

## 2026-12-22 09:55 — McHarbor 2026.12.03 — On-behalf approval keys for flagged service principals

### Added
- `screens/security/service-principals/README.md` — "On-behalf approval keys": the flag, its permissions, session and step-up, the approvals-only key, the routes, and that stopping revokes at once; "How a service principal acts" now lists three ways.
- `screens/security/governance/approvals.md` — the Home Assistant on-behalf flow needs an allowed principal and an on-behalf approval key.
- `api/endpoints/api-keys.md` — the three `/api/users/{id}/api-keys/on-behalf` routes; `POST /api/users/{id}/api-keys` reopened for allowed principals.

### Changed
- `getting-started/changelog/README.md` — the 2026.12.03 summary names on-behalf approval keys.

## 2026-12-22 03:25 — McHarbor 2026.12.03 — Service principals act only through runbooks and workload keys; per-policy token age

### Changed
- `screens/security/service-principals/README.md` — "API keys" becomes "How a service principal acts": runbook automation and workload identity keys only; `POST /api/users/{id}/api-keys` answers `410 err.api_key.principal_keys_retired`, the **Create API key** button is gone, list and revoke stay for older keys; the permissions and comparison tables no longer claim a key is a principal's way to authenticate.
- `api/endpoints/api-keys.md` — the principal key create route is documented as retired; `maxTokenAgeMinutes` in the policy body.
- `how-to/ci-tokens/README.md` — the **Maximum token age** field (60 minutes by default, 360 at most) with the long GitLab job case, and the expired-token refusal names it.
- `getting-started/changelog/README.md` — the 2026.12.03 summary and table row describe workload identity instead of hand-made principal keys.

## 2026-12-22 00:21 — McHarbor 2026.12.03 — OIDC workload identity: security review fixes

### Changed
- `how-to/ci-tokens/README.md` — the preset is derived from GitHub's and gitlab.com's issuers; the audience defaults to the instance address (CLI and GitLab sample follow it); the owner-pinning rule for `sub` and custom issuers, with numeric ids recommended; policy changes need a browser session and a step-up; a policy edit refuses an exchange that matched before it; the JWKS outage and throttling behaviour; an unknown issuer answers like a bad signature; `apikey.workload_exchange_refused`.
- `api/endpoints/api-keys.md` — session and step-up on the policy routes, `defaultAudience`, the refused-exchange audit action, workload keys refused by `/api/api-keys/exchange`.
- `screens/security/service-principals/README.md` — the workload principal's `workload` provider and the three places that refuse it.
- `cli/reference/mcharbor_token_exchange.md` — regenerated for the new `--audience` default.

## 2026-12-21 23:38 — McHarbor 2026.12.03 — OIDC workload identity for CI

### Added
- `how-to/ci-tokens/README.md` — section "OIDC workload identity: no stored secret at all": the trust policy fields and the rule that pins the owner, what the server checks on `POST /api/auth/workload/exchange`, the JWKS fetch limits, GitHub Actions (`permissions: id-token: write`) and GitLab (`id_tokens:`) samples, a `curl` sample and the refusal codes; a row for the feature in the opening table.
- `api/endpoints/api-keys.md` — the five `/api/api-keys/workload-policies` routes and `POST /api/auth/workload/exchange`, their bodies, and a "Workload identity" paragraph.
- `api/conventions/permissions.md` — `api_keys.workload.manage` (global).
- `screens/security/service-principals/README.md` — "Workload identity principals": the `workload-<policy id>` account each policy creates, and that only a key a policy minted authenticates as a service principal.

### Changed
- `cli/README.md` — the short-lived keys row covers `--oidc-from-env`, `--oidc-token-file`, `--policy` and `--audience`.
- `cli/reference/mcharbor_token.md`, `cli/reference/mcharbor_token_exchange.md` — regenerated with `mcharbor docs markdown`.

### Removed
- `how-to/ci-tokens/README.md` — the "Planned: OIDC workload identity" section, replaced by the one above.
## 2026-12-22 19:16 — McHarbor 2026.12.03 — Agent token: header, install commands, Windows

### Changed
- `agents/token/README.md` — the **Add environment** commands no longer pass the token as a variable; Windows seals with data protection (`dpapi`).
- `api/conventions/authentication.md`, `api/conventions/streaming.md`, `api/endpoints/environments.md` — an agent sends its token in the `Authorization` header; `?token=` is for older agents.

## 2026-12-22 04:25 — McHarbor 2026.12.03 — Agent token storage: review fixes

### Changed
- `agents/token/README.md` — Windows never seals (use `MCHARBOR_AGENT_TOKEN_FILE`); a stale `MCHARBOR_AGENT_TOKEN` the seal replaced loses to it (the supersedes list); the container install path seals through the image into the data directory and verifies it instead of writing a host secret file; the SSH deploy sends its script on stdin; the unit is created 0600 and `systemctl show` exposes any `Environment=` token; `--tpm2-pcrs=`; the salt lives inside the seal; data-directory and symlink checks; machine ids that are not 32 hex are not bound, and the machine id is not a secret; child processes never inherit the token variables.
- `agents/operations/README.md` — Tokens: a container install keeps a seal, not a secret file.

## 2026-12-22 03:50 — McHarbor 2026.12.03 — Agent token storage and the seal

### Added
- `agents/token/README.md` — where the agent reads its token from (`MCHARBOR_AGENT_TOKEN_FILE`, the `mcharbor_agent_token` secret and systemd credential, the seal, `MCHARBOR_AGENT_TOKEN`), moving an install off the variable, what each install path does, a Compose secret example, the seal's two schemes and what it does and does not protect, the `mcharbor-agent token` command, and rotation.

### Changed
- `agents/README.md` — index rows for Token storage.
- `agents/configuration/README.md` — `MCHARBOR_AGENT_TOKEN` is no longer required and is deprecated as the token's home; `MCHARBOR_AGENT_TOKEN_FILE` added; the unit paragraph says the install script's unit reads a credential.
- `agents/installation/README.md` — the hand-written unit uses `LoadCredential=` with a root-only token file, and names the encrypted and older-systemd alternatives.
- `agents/operations/README.md` — Tokens: where an install keeps the token now.
- `how-to/agent/README.md`, `getting-started/configuration/README.md` — the same token facts.

## 2026-12-21 01:55 — McHarbor 2026.12.03 — CLI: log queries, top-level tls, availability list, dangling secret references

### Added
- `cli/README.md` — rows for `loki query` (and the other `loki` commands), `secrets source dangling` and the rest of `secrets source`, and `availability list`; the availability row names the plugin subject types and their id shapes.
- `plugins/logging/loki/README.md` — "CLI" section; `plugins/secret-managers/README.md` — "References to a removed source"; `api/endpoints/secrets.md` — `GET /api/secrets/sources/dangling`; `reporting/reports/README.md` — the Secrets Hygiene report's new section and its two reads.
- `cli/reference/` — regenerated with `mcharbor docs markdown`: it was missing `availability list`, `secrets move-review`, `secrets source dangling`, the `tls` and `settings tls` trees, and carried older help text for `env data-root`, `import apply` and `secrets list`.

### Changed
- `cli/README.md` — the TLS row now leads with `tls` and says `settings tls` is the same tree; the "not reserved" caveat is gone.
- `plugins/logging/loki/README.md` — known limits no longer say there are no CLI commands, and note that `loki query` checks `loki.query` only.

## 2026-12-21 01:48 — McHarbor 2026.12.03 — Per-user denies: approval gate, background work, stack lists

### Changed
- `screens/security/governance/approvals.md` — a deny scoped to one resource (a stack or a container by resource ID) is now refused by the approval gate at once with 403; nothing is queued. It no longer says such a request is queued and refused at replay.
- `api/conventions/permissions.md` — "Per-user deny overrides": background work acting as a user (scheduled drains, data-root moves, build registry logins and redeploys, push delivery, pull-request previews, unattended `Authorize`) honours a deny and break-glass never sets it aside; the approval gate resolves the resource first; stack checks read a deny written for the stack resource; the stack list and update check leave out a denied stack; `TestModuleChecksHonourPerUserDenies`; the stack-scoped deny limit now names what still counts the stack (the dashboard figure).

## 2026-12-20 23:59 — McHarbor 2026.12.03 — Host nits: module grants on every database, per-channel digest cap, per-row unlink

### Added
- `screens/security/secrets.md` — the Policy tab's per-row **Unlink** for credential links, its audit action and `DELETE /api/secrets/{id}/references/{refId}`.

### Changed
- `screens/security/scan-digests.md` — the digest body is cut per channel type instead of one 1,900-character cap.
- `status-pages/README.md` — plugin services now show their incidents; matching rules.
- `settings/system/database/reference.md` — the module role grants are run on every supported engine; repair migrations for MySQL and MariaDB.

## 2026-12-20 23:58 — McHarbor 2026.12.03 — Plugin nits: wake tokens, shipper environment, Helm reveal

### Changed
- `ingress/README.md` — the Caddyfile references each wake token by file instead of containing it; version 2026.12.05.
- `plugins/logging/loki/README.md` — the socket proxy removes `Config.Env` from container inspect, so that known limit is gone.
- `kubernetes/gitops.md`, `kubernetes/README.md` — **Reveal Helm values**, its route, permission, audit action and CLI command; route count 39; version 2026.12.03.
- `plugins/storage/azure-blob/README.md` — version 2026.12.02.

## 2026-12-20 23:36 — McHarbor 2026.12.03 — Importer: Portainer Swarm and Kubernetes stacks, stopped

### Added
- `development/contracts/capabilities.md` — the `stack-import` capability kind: its fields, validation, the importer's in-process call and the "store, never deploy" contract ("Stack import").
- `kubernetes/README.md` — "Imported stacks": record, apply and discard, the `kubernetes.stacks.manage` key, migration `0005_stack_imports.sql`, four routes, the sidebar entry.
- `docker-swarm/README.md`, `docker-swarm/configuration.md` — "Imported, not deployed": stack drafts, variable substitution on deploy, the four routes and migration `0001_stack_drafts.sql`.

### Changed
- `importers/README.md` — Swarm and Kubernetes stacks are imported through a plugin chosen in the review (with cluster and namespace for Kubernetes) instead of skipped; apply and permissions rows updated.
- `docker-swarm/README.md` — no longer says the plugin stores nothing; version 2026.12.04. `kubernetes/README.md` version 2026.12.02.

## 2026-12-20 23:35 — McHarbor 2026.12.03 — Stack deploys: live output and cancel

### Added
- `screens/stacks/actions.md` — **Cancel deploy** and the "Deploy output" section: live output, resume, the 256 KiB and 15-minute bounds, older agents.
- `api/endpoints/stacks.md` — `GET /api/stacks/{name}/deploys/{deployId}/output`, its `/output/stream` SSE form, and `POST .../cancel`.
- `agents/protocol/README.md` — `compose_output`, and what `compose_cancel` now does to the process group.
- `cli/reference/` — `mcharbor_stack_cancel-deploy.md`; `mcharbor_stack.md`, `mcharbor_stack_up.md` and `mcharbor_stack_restart.md` regenerated for `--follow`.

### Changed
- `cli/README.md` — the deploy-hooks row covers `--follow` and `stack cancel-deploy`.

## 2026-12-20 23:09 — McHarbor 2026.12.03 — Nits batch 4: vault names, import link option, SARIF links

### Changed
- `screens/stacks/env-import.md` — the review step offers "Keep the secret's value if it differs from the file" on a linked row.
- A stack deploy or a workflow node refused for an expired vault secret names the secret only to someone who may view it in the vault; anyone else is told a secret has expired. The solo-reveal notice to administrators is written in the language of the administrator who moved the switch.
- SARIF export drops a reference link with credentials, an IP address, a single-label or private-network host. A GitOps promotion and the workflow stack-deploy node show a deploy-hook refusal in the reader's language, with its code.

## 2026-12-20 23:08 — McHarbor 2026.12.03 — Key-ring leftovers: plugin values always sealed, VM move backstop

### Changed
- `plugins/overview.md` — every value a plugin hands the host encryption service is sealed, one that already looks sealed (`enc:...`) included.
- `kubernetes/configuration.md` — a cluster credential that starts with `enc:` is encrypted again like any text and used as typed.
- `compute-foundation/host-detail.md` — when a host declines a move of the virtual machine location: any VM with a live QEMU process, known to McHarbor or not; stopped and crashed ones do not block it.

## 2026-12-20 20:15 — McHarbor 2026.12.03 — Kubernetes: deploy from a template, per-cluster data root

### Added
- `kubernetes/deploy.md` — the **Deploy** page: the single-container Deployment template with its volume claim, where the data lives with and without a data root, the per-cluster data root and the node-pinned check Pod that validates it, the new keys `kubernetes.deploy` and `kubernetes.data_root.manage`, the `mcharbor k8s data-root` and `k8s deploy` commands, and the error codes.

### Changed
- `kubernetes/README.md` — version 2026.12.02, route, sidebar and permission counts, migration `0004_data_root.sql`, and a link to the new page.
- `environments/data-root/README.md` — says Kubernetes is outside the environment data root and points to its own.

## 2026-12-20 20:09 — McHarbor 2026.12.03 — Approval settings: parked request expiry

### Added
- `screens/security/governance/approvals.md` — "Approval settings": **Parked request expiry (minutes)**, default 60, 15 to 4320, its permissions, audit row and CLI.
- `api/endpoints/governance.md` — `GET` and `PUT /api/approvals/settings`.
- `cli/reference/` — `mcharbor_approvals_settings.md`, `_get.md`, `_set.md`; the `approvals`, `approvals execute`, `move start` and `move delete-now` pages regenerated.

### Changed
- `environments/data-root/move.md`, `cli/README.md` — a parked call's expiry is the configurable setting, not a fixed hour; `--wait-for` now defaults to waiting until the request expires.

## 2026-12-20 20:02 — McHarbor 2026.12.03 — Break-glass deny override audited once per request

### Changed
- `api/conventions/permissions.md`, `screens/security/governance/break-glass.md`, `api/endpoints/governance.md` — `break_glass.deny_overridden` is written once per HTTP request per permission (and deny row), not once per check; a call with no request behind it still writes one row per call.

## 2026-12-20 15:34 — McHarbor 2026.12.03 — Data root move from an API key: parked for approval

### Added
- `environments/data-root/move.md` — "From an API key: parked for approval": the 202 `err.data_root.step_up_parked` answer and its data, who may approve (`approvals.decide`, `data_root.move` and the approver's own step-up), running it once through the same key, the one-time replay token, the audit rows, and the new code.
- `screens/security/governance/approvals.md` — "Calls parked from an API key".
- `api/endpoints/governance.md` — a parked call's `stepUpScope` and the same-key execute rule.
- `cli/reference/` — `mcharbor_approvals_get.md`, `mcharbor_approvals_execute.md`, `mcharbor_env_data-root_move_start.md` and `mcharbor_env_data-root_move_delete-now.md`, generated with `mcharbor docs markdown`; `mcharbor_approvals.md` and `mcharbor_env_data-root_move.md` regenerated. The rest of the reference set was not regenerated.

### Changed
- `environments/data-root/move.md`, `cli/README.md` — `move start` and `move delete-now` from an API key now wait for the approval and run it (`--no-wait`, `--wait-for`) instead of being refused; `approvals get` and `approvals execute [--wait]` added to the CLI commands table.

## 2026-12-20 15:30 — McHarbor 2026.12.03 — ITSM plugin CLI and the Comms ChannelConfig handle

### Added
- `development/contracts/host-services.md` — **Comms: ChannelConfig**: the asserted method a comm plugin uses to read one of its own channels' settings, the order of the host's checks, the refusal codes (a channel of another plugin's type answers `not_found`, so the id is never revealed), that disabled channels are returned, and the audit event.
- `plugins/cli-commands/README.md` — **Commands that need a channel's settings**: how a comm plugin gates a `?channel=` route and reads the channel through the handle.
- `plugins/communication/jira-service-management/README.md`, `servicenow/README.md`, `topdesk/README.md` — a **Command line** section each (`jsm`, `servicenow`, `topdesk`).

### Changed
- `cli/README.md` — Plugin commands: rows for the `jsm`, `servicenow` and `topdesk` roots; the table no longer claims to list every plugin root.

## 2026-12-20 15:28 — McHarbor 2026.12.03 — Denies: break-glass overrides them, any listed key closes an any-of gate

### Changed
- `api/conventions/permissions.md` — Per-user deny overrides: an any-of gate refuses on a deny on any listed key; `HasAnyPermissionUnlessDenied` for handler any-of checks; break-glass sets a per-user deny aside and each use is audited as `break_glass.deny_overridden` (API keys and ABAC deny policies unaffected); the denial metric names the key(s) that decided.
- `screens/security/governance/break-glass.md` — an open session sets per-user denies aside, with the `break_glass.deny_overridden` audit row; the audit list gains it.
- `screens/security/governance/simulator.md` — the per-key decision applies a live deny first, and a deny on any key closes an any-of gate.
- `api/endpoints/governance.md` — the explanation's `overrideDenied` and `denyWaived` fields; break-glass and denies.
- `screens/security/access-review/README.md` — the any-of and break-glass rules in "Reading the table".
- `screens/security/governance/approvals.md` — on a route that accepts several keys, a deny on any one refuses at the approval gate.

## 2026-12-20 13:25 — McHarbor 2026.12.03 — Environment TLS vault links and secret versions

### Changed
- `screens/environments/fields.md` — the TLS fields have link controls in **Edit environment** (**TLS certificates**).
- `screens/security/secrets.md` — environment TLS fields in the linkable list, environment secrets allowed there, the link audit actions, and the detail view's **Versions** tab.
- `api/endpoints/environments.md` — `PUT /api/environments/{id}` takes `tlsCaSecretId`, `tlsCertSecretId`, `tlsKeySecretId` and the `*Unlink` flags.
- `plugins/communication/microsoft-teams/README.md`, `configuration.md` — version 2026.12.01; `webhook_url` is a secret field with a vault link control.

## 2026-12-20 13:20 — McHarbor 2026.12.03 — Importer: GitOps source for Git stacks, upstream checks

### Added
- `importers/README.md` — the **GitOps source** choice for a Git-backed Portainer stack (repository, vault login and stack Git source, its keys and its failure code `err.importer.gitops_failed`), and the "Checked against upstream" section.

### Changed
- `importers/README.md` — Portainer backups: the current compose file is the flat `compose/<id>/` one, and a Git source of Portainer 2.43 and later is read from the `workflows` and `sources` records; Dockge's `global.env` exists only on its unreleased master.

## 2026-12-20 12:45 — McHarbor 2026.12.03 — Data root: compute move follow-ups

### Changed
- `environments/data-root/move.md` — Compute following the root: a move shuts down system containers as well as virtual machines and waits for each to run from the new location; a guest you stop or delete during the health window no longer rolls the move back, only a crash or a disk error does; the purge repoints linked clones at the base's copy first; the old copies list names each row's kind; `participant_forbidden` now says which permission is missing and what to do.

## 2026-12-20 12:25 — McHarbor 2026.12.03 — Leak alert past 1000 findings

### Changed

- The "Secret leak found" alert condition now reads every open leak finding, not only the first 1000, so it fires and resolves correctly on installations with more.

## 2026-12-20 11:30 — McHarbor 2026.12.03 — Plugin CLI: quadlets, data-root, firewall

### Added
- `podman/quadlets/README.md` — the quadlet command table.
- `ingress/README.md` — the `waf` commands.
- `environments/data-root/README.md` — the read-only plugin data-root commands.

### Changed
- `podman/pods/README.md` — CLI line lists quadlets and data-root, and the `--kube-yaml`, `--remove-containers` and `--remove-volumes` flags.
- `ingress/README.md` — `controller upgrade` takes `--confirm-recreate`.

## 2026-12-20 10:30 — McHarbor 2026.12.03 — CLI: TLS certificate, data-root move start, vault move review

### Added
- `cli/README.md` — `settings tls status|upload|import|chain fix|ca download`, `env data-root move start|delete-now` and `secrets move-review get|done`, each with its permission key.

### Changed
- `cli/README.md` — starting a move and deleting a copy early are no longer UI-only: the CLI sends the request and explains the server's step-up refusal.
- `importers/README.md` — the 10-minute single-copy limit and the offline helper image under Limits.

## 2026-12-19 20:20 — McHarbor 2026.12.03 — Vault access lock on server databases

### Changed
- `screens/security/secrets.md` — on Postgres, MySQL and SQL Server, moves, renames and grant changes serialize on one lock row.

## 2026-12-19 19:59 — McHarbor 2026.12.03 — Vault secret moves cannot widen access

### Changed
- `screens/security/secrets.md` — moving one secret that would give anyone more access needs `secrets.manage_global` (`secret_move_widened`), checked inside the move's transaction.
- `api/endpoints/secrets.md` — bulk skip reason `widens`, the `widened` result, and the same rule on `PATCH /api/secrets/{id}`.

## 2026-12-19 19:48 — McHarbor 2026.12.03 — Vault folder rename widening, expired name withheld

### Changed
- `screens/security/secrets.md` — a folder rename that would give anyone more access needs `secrets.manage_global` and is audited as `secret_folder_rename_widened`; the expired secret is named only to someone who may view it.
- `api/endpoints/secrets.md` — the rename's `widened` result and `err.secret.folder_rename_widens`; `DELETE …/move-review?movedAt=` and `err.secret.move_review_stale`.

## 2026-12-19 18:55 — McHarbor 2026.12.03 — Vault folders and secret policy follow-ups

### Changed
- `screens/security/secrets.md` — *Block new use* lists the per-caller codes that name an expired linked secret; a folder rename needs manage on the folder and the new parent, with each secret checked against the access as it reads afterwards; the **Review links** flag and **Mark reviewed** on the Used by tab; the two move-review routes.
- `api/endpoints/secrets.md` — the folder rename rule and `GET`/`DELETE /api/secrets/{id}/move-review`.
- `screens/security/governance/approvals.md` — a cancelled request names who cancelled it, including an administrator who replaced a held policy change.

## 2026-12-19 18:50 — McHarbor 2026.12.03 — Leak scan: log viewer link

### Changed
- `screens/security/leak-scan/README.md` — **Open in the log viewer** opens the two minutes around the hit with the line marked, not the last 500 lines.

## 2026-12-19 15:45 — McHarbor 2026.12.03 — Kubernetes policy packs and workload status services

### Added
- `status-pages/README.md` — the Kubernetes plugin's pod, deployment and statefulset kinds, how ready against desired replicas maps to up, degraded and down, and that a kind that fails to list reads unknown on its own.

### Changed
- `kubernetes/policies.md` — the rollback runs on a fresh context, a failed re-apply keeps the last good record with the attempt beside it, the table shows **Applying** and **Apply failed** instead of drift, drift and the alert measure applied records only, and a revert deletes the default-deny objects first.
## 2026-12-19 16:10 — McHarbor 2026.12.03 — approvals.run in role templates; approval gate honours per-user denies

### Changed
- `api/conventions/permissions.md` — every built-in role template holding `account.self.manage` also carries `approvals.run`; roles already created from a template are unchanged.
- `screens/security/governance/approvals.md` — a user whose own deny override would refuse the route is refused at once with 403: nothing is queued and no approver is notified. A deny scoped to one resource is still queued and refused at replay.

## 2026-12-19 14:30 — McHarbor 2026.12.03 — approvals.run, and per-user denies refuse routes and handler checks

### Added
- `api/conventions/permissions.md` — catalog row for `approvals.run` (scope `account`); the Self-service routes section says the two approvals routes accept `approvals.run` or `account.self.manage`, that a key holding only `approvals.run` stays out of the other self-service routes, and that a deny refuses an API key on those two routes only (a session is never refused by a deny on a self-service route).
- `api/conventions/permissions.md` — new "Per-user deny overrides" section: route gates and handler checks refuse a live deny; `HasPermission` ignores denies; on an "any of" gate a deny on one key is bypassed by holding another; a stack-scoped deny does not match an environment-wide gate; grants never open a route; the system principals are never denied.
- `screens/security/governance/README.md`, `screens/security/README.md` — `approvals.run` in the permission tables.

### Changed
- `api/endpoints/governance.md`, `screens/security/governance/approvals.md` — execute and cancel gates read "API key needs `approvals.run` or `account.self.manage`"; a deny refuses a key, not a session.
- `api/endpoints/api-keys.md` — approval execution and cancellation no longer listed as needing `account.self.manage`.
- `screens/security/access-review/README.md` — route gates and handler checks read per-user deny overrides (a live deny refuses); grants are still read only by the policy engine, so the two columns can still differ; names the any-of and stack-scope limits.

## 2026-12-19 13:30 — McHarbor 2026.12.03 — Status pages: service dropdowns and plugin services

### Added
- `status-pages/README.md` — a **Plugin services** section: plugin kinds from `availability-source` declarations, their history from the availability store, the two permissions needed, the uninstalled-plugin behaviour and that incidents match stacks and containers only; the two `sources` routes in the Routes table.

### Changed
- `status-pages/README.md` — the Services row and the paragraph after it describe the environment, kind, service, name order, the dropdown, **Enter manually** and the cleared service on a change; the intro and the `invalid_item` row name plugin kinds.
## 2026-12-19 12:55 — McHarbor 2026.12.03 — Leak scan: second review fixes

### Changed
- `screens/security/leak-scan/README.md` — a stored-log window over the 100,000-line cap is finished over the next runs.

## 2026-12-19 12:20 — McHarbor 2026.12.03 — Leak scan: review fixes

### Changed
- `screens/security/leak-scan/README.md` — seven encodings; external copies fingerprinted at sync and gated by the source's environment; values that do not open are listed as *Not scanned yet* and retried (never weak); cache and live references listed as not scannable; delivered matched by reference under any variable name and never alerting or notifying; Run now queues for the elected node and never overlaps; Rotate opens the secret's rotation dialog; Open in the log viewer; container logs and stored logs resume from what was actually read; disabled environments' findings stay as they were; notice severity.

## 2026-12-19 11:45 — McHarbor 2026.12.03 — Leak scan

### Added
- `screens/security/leak-scan/README.md` — the leak scan: how a value is fingerprinted and matched with nothing stored, what it does not detect, weak values, the findings table and its classes, resolve and acknowledge rules, actions with their keys, sources with defaults and bounds (container logs over agents and stored logs opt-in), schedule and run budget, the alert condition and the in-app notice, permissions, routes, CLI, reports and troubleshooting.

### Changed
- `screens/security/README.md` — the `/security/leaks` route, the `leakscan.view` / `leakscan.manage` row and the index entry.
- `screens/security/secrets.md` — the detail view's new **Leaks** tab, and that every value is fingerprinted on create, rotate and rollback.
- `cli/README.md` — a row for `leakscan run`, `runs`, `findings` and `ack`.
- `reporting/reports/README.md` — Secrets Hygiene also reads the open leak findings, with `leakscan.view`.

## 2026-12-19 12:05 — McHarbor 2026.12.03 — Per-secret policy: review fixes

### Changed
- `screens/security/secrets.md` — *Block new use* covers linked credentials and plugin or channel settings, and names `err.stack.secret_expired`; the reveal dialog's cancel for approved and lapsed requests; a held loosening applies only the exact change, refused with `err.secret.policy_changed` when the policy moved.
- `screens/security/governance/approvals.md` — API-key decisions refused, the step-up must be on the approver's own session; open requests are reused only while pending and for the same change.
- `api/endpoints/secrets.md` — `409 err.secret.policy_changed` on apply.

## 2026-12-19 11:30 — McHarbor 2026.12.03 — Per-secret policy and two-person reveal

### Changed
- `screens/security/secrets.md` — new *Per-secret policy* section (reveal mode, approvals needed, who may reveal, who may link, on expiry; grandfathered references; the four steps of a two-person reveal; held loosenings and the lock-out check; failing closed without the approvals module; audit actions); the permissions table gains `secrets.manage_policy` and `secrets.approve_reveal`; the route list gains the policy and reveal-request routes.
- `api/endpoints/secrets.md` — the two keys, the `policy`, `policy/apply` and `reveal-requests` endpoints, and the reveal body's `approvalId` with its refusals.
- `screens/security/governance/approvals.md` — new *Secret requests* subsection: the `secret.reveal` and `secret.policy` categories, no replay, the approver key, the step-up and the principal check.
- `cli/README.md` — a row for `secrets policy get|set|apply` and `secrets reveal request|cancel`.
- `reporting/reports/README.md` — the Secrets Hygiene report's *Protected secrets* table.

## 2026-12-19 10:40 — McHarbor 2026.12.03 — Alert acknowledge honours a later deny on alerts.manage; plugin matrix regenerated

### Changed
- `settings/monitoring/alerts/README.md` — acknowledging is refused when `alerts.manage` is explicitly denied (deny override or matching deny policy), including for a user holding only `alerts.acknowledge`; no migration copy is needed for a deny written after the upgrade.
- `api/endpoints/monitoring.md` — the acknowledge route's 403 on a deny of `alerts.manage`.
- `plugins/compatibility.md` — regenerated with `node scripts/reference/generate-plugin-compatibility.mjs`: current `VERSION` 2026.12.03, previous release 2026.12.02, 83 plugins.
## 2026-12-19 02:55 — McHarbor 2026.12.03 — Vault folders: second review

### Changed
- `screens/security/secrets.md` — one folder per case-folded path (a second casing is refused); a rename checks and moves secrets filed while it runs, and refuses a folder holding an application credential.

## 2026-12-19 02:32 — McHarbor 2026.12.03 — Vault folders: review fixes

### Changed
- `screens/security/secrets.md` — rename checks each secret at its own scope; a move never widens access (every restricted action on source and target); `secrets.manage_global` is bound by folder grants; folder paths compare case-insensitively with literal `_` and `%`; alerts summarise secrets in restricted folders.
- `api/endpoints/environments.md` — `PUT /api/agents/{envId}/access` needs `secrets.use` on a newly chosen secret; `GET` and the secrets picker hide secrets in folders the caller may not view.

## 2026-12-19 01:58 — McHarbor 2026.12.03 — Vault folders, access, expiry, rotation reminders and tags

### Changed
- `screens/security/secrets.md` — *Groups* replaced by *Folders* (path rules, the tree, rename or move, delete only when empty), new *Folder access* (view, use, manage and reveal grants, intersection along the path, inheritance, where it applies and what it does not re-check) and *Expiry, rotation reminders and tags* (fields, badges, filters, banner, alert conditions, the in-app notice, bulk edits, the wider search); the permissions note and the route list gain the folder, grant and bulk routes.
- `api/endpoints/secrets.md` — list parameters and lifecycle fields, the folder, grant and bulk endpoints, and the new create and patch fields.
- `cli/README.md` — a row for `secrets list`, `secrets set` and `secrets folder ...`.

## 2026-12-19 03:10 — McHarbor 2026.12.02 — Move to another host: cancel rollback under the lock

### Changed
- `environments/migrate/README.md` — the cancel's rollback takes the operation lock per item, so a manual rollback meanwhile answers `err.envmigrate.op_busy`.

## 2026-12-19 02:40 — McHarbor 2026.12.02 — Move to another host: lock ownership and data-root moves

### Changed
- `environments/migrate/README.md` — the operation lock judged by the database clock, every lock-guarded write checked against the holder's own token, a step that lost its lock stopping before its next removal or start (`err.envmigrate.lock_lost`); a running data-root move of a covered workload blocks the plan and the start (`data_root_move_running`, `err.envmigrate.data_root_move`).

## 2026-12-19 01:30 — McHarbor 2026.12.02 — Move to another host: third review fixes

### Changed
- `environments/migrate/README.md` — removals marked the moment they succeed; the operation lock's heartbeat, takeover and start-up release; a group stopped and rolled back when a container still runs after the stop; restart refused when the record cannot be read; data-root moves of a held stack refused; link chains followed up to eight hops on both hosts.

## 2026-12-19 00:55 — McHarbor 2026.12.02 — Move to another host: second review fixes

### Changed
- `environments/migrate/README.md` — the hold is also in the database for peer-mode clusters and covers restarts; `err.stack.record_elsewhere` for restarting the stale copy; rollback confirms the old copy first (`err.envmigrate.source_gone`); the operation lock and *Old copy removed* after a partial commit (`err.envmigrate.op_busy`, `err.envmigrate.source_removed`); `/run`, `/var/run`, `/var` and `/var/lib` refused and top-level links resolved.

## 2026-12-19 00:20 — McHarbor 2026.12.02 — Move to another host: review fixes

### Changed
- `environments/migrate/README.md` — the group hold (`err.stack.migrating` for deploys, pushes, schedules, autoscaler, sleep and wake), source restart policies set to `no` and restored on rollback, "both hosts at risk" when the new copy cannot be stopped, rollback discarding writes made on the new host, cancel of an ended run, verified commit steps with per-row leftovers and audit of every attempt, the retire check and its blockers, size-scaled step deadlines and the timeout warning, grouping by shared copied folder, the added refused paths and symlink refusal, the Docker-socket finding, `envmigrate.secret_copied`, `retire-check` route.

## 2026-12-18 23:40 — McHarbor 2026.12.02 — Move an environment to another host

### Added
- `environments/migrate/README.md` — the new "Move to another host" flow: permissions (`environments.migrate` at both environments, per-item keys, the `environment.migrate` approvals category), the target options, the dry-run plan with every finding and its severity, what is not moved, secret handling, host-folder opt-in and the refused system paths, the throughput probe and downtime estimate, the per-stack run (images, stop, copy with the migration label, count and checksum verification, rehome, up, health), rollback, pause, cancel and restart recovery, the three commit steps and retiring through the existing merge, audit actions, CLI and API.

### Changed
- `README.md` — index row for the new page.
- `cli/README.md` — the `env migrate` commands with their confirmations and permissions.
## 2026-12-19 01:17 — McHarbor 2026.12.03 — Core version bump

### Changed
- `getting-started/changelog/README.md` — a 2026.12.03 entry (the alerts.acknowledge permission, API keys for service principals, approvals on behalf of a person, and what the upgrade migrations do) and a row in the release history.
- `comparison/README.md` — the McHarbor column now names 2026.12.03.
- `settings/system/license/README.md` — the example `version` is 2026.12.03.

## 2026-12-18 19:18 — McHarbor 2026.12.03 — M0: acknowledge permission, service-principal keys, approvals on behalf

### Added
- `screens/security/service-principals/README.md` — an API keys section (the three `/api/users/{id}/api-keys` routes, the two global permissions, the **Create API key** button) and a pointer to deciding approvals for a person.
- `screens/security/governance/approvals.md` — a Deciding on behalf of a person section: `onBehalfOf`, the checks, the 403 and 409 reasons, `on_behalf_rejected`, the audit reasons.

### Changed
- `settings/monitoring/alerts/README.md`, `api/endpoints/monitoring.md`, `api/conventions/permissions.md`, `cli/README.md` — `alerts.acknowledge` beside `alerts.manage` for acknowledging an alert, and what the upgrade migration copied.
- `api/endpoints/api-keys.md` — the three service-principal key routes.
- `api/endpoints/auth.md` — `kind` and `features` on `GET /api/auth/me/permissions`.
- `screens/security/service-principals/README.md` — the API keys row no longer says a principal's key would not authenticate.
- `screens/security/governance/approvals.md` — the decide route row and the audit section.

## 2026-12-19 00:05 — McHarbor 2026.12.02 — Vault UX: review fixes

### Changed
- `screens/security/secrets.md` — link refusal on a differing value and `acceptDifferent`; the usage route's per-stack check and global-only match for references without an environment; `broken=` read inside the delete and `forced=` only when honoured.
- `cli/README.md` — `stack env vault --accept-different`, names sent as typed.

## 2026-12-18 23:40 — McHarbor 2026.12.02 — Vault UX

### Added
- `screens/security/secrets.md` — *Solo reveal*; *Used by, and unused secrets* (the detail view, the unused badge and filter, the resource-side usage panel and route); *Moving a value into the vault* (the env-tab hint, what is flagged, *Not a secret*, the create-form hint, `stack env vault`).
- `cli/README.md` — rows for `secrets settings get|set` and `stack env vault`, and `secrets used-by --resource`.

### Changed
- `screens/security/secrets.md` — *Deleting* rewritten for the live-reference rule (link / live / gone, `secrets.manage_global` to force, the warning audit with `broken=` and `pruned=`, the changed `force` API behaviour); *Rotating* describes the three-step dialog; the permissions note and the route list gain the new routes and the reveal and delete conditions.
## 2026-12-18 23:46 — McHarbor 2026.12.02 — Ingress firewall: tied prefixes and body limits per route

### Changed
- `ingress/README.md` — routes whose prefixes differ only in case or a trailing slash are refused (`ingress.route_prefix_taken`), existing ones are flagged and get the strictest mode of the tie; the 413 for an oversized body now comes from an `INBOUND_DATA_ERROR` rule that follows each route's mode, so detect routes only log it.

## 2026-12-18 23:18 — McHarbor 2026.12.02 — Ingress web application firewall: route matching and body limits

### Changed
- `ingress/README.md` — route selection mirrors Caddy's path matcher (case-insensitive, dot segments and doubled slashes resolved) and an ambiguous path gets the hostname's strictest mode; request body limit setting with 413 on block sites and no response buffering; the first enable also needs `ingress.manage` (`ingress.waf.switch_needs_manage`); loosening settings is audited at warning. addon-ingress is now 2026.12.03.

## 2026-12-18 22:58 — McHarbor 2026.12.02 — Ingress web application firewall

### Changed
- `ingress/README.md` — new **Web application firewall** section: the McHarbor Caddy+Coraza image and when an environment switches to it, what is written into the Caddyfile and in which order, paranoia level and threshold, per-route modes, structured exclusions, events (truncated client networks, no query strings, 30 days / 100,000 rows, cursor lease). Permissions (`ingress.waf.view`, `ingress.waf.manage`), routes, error codes, the exposure report's firewall mode and blocked count, and the upgrade path for a controller on the firewall image.
## 2026-12-19 00:40 — McHarbor 2026.12.02 — Kubernetes policy packs: review fixes

### Changed
- `kubernetes/policies.md` — applies are bound to their preview by a token; default-deny packs need the typed namespace and show what they cut, the affected pods and the network plugin caveat; past the pod bound an enforce needs the acknowledgement; the record is written as applying first, allow objects go before deny objects, a failed apply is rolled back and left revertable; revert selects only the objects the record renders; an unparseable `enforce` label is Restricted; API-server exemptions and NodeLocal DNSCache.

## 2026-12-18 23:10 — McHarbor 2026.12.02 — Kubernetes: policy packs

### Added
- `kubernetes/policies.md` — the Policies view in addon-kubernetes 2026.12.01: per-namespace Pod Security level (upstream evaluator), violating pods now and at a target level, ingress and egress default-deny coverage and the always-shown network plugin caveat; the three Pod Security packs and four network-policy packs; preview by server-side dry run, apply with the `resourceVersion` precondition and the typed-namespace confirm for enforcing over violations, refusal on system and `mcharbor-*` namespaces, revert, drift and the `namespace_policy_drift` alert, the exposure facet rows and the `k8s.policy.check` runbook step; the `kubernetes.policy.manage` key, audit actions, the extra cluster verbs and the API.

### Changed
- `kubernetes/README.md` — 30 routes, 9 sidebar entries, migration `0003_policy_packs.sql`, the `kubernetes.policy.manage` key, the drift alert condition and a link to the new page.
## 2026-12-18 22:10 — McHarbor 2026.12.02 — Scale-to-zero and secret-reference nits

### Changed
- `screens/security/secrets.md` — NULL or non-JSON workflow canvases and corrupt build definitions are skipped and audited; a backup restored before the recording finishes; recording status is visible in the audit log only.
- `gitops/vault-allow-list/README.md` — an allowed name resolves at push time to whichever secret of that name is found then; `source_updated_by` is whoever last saved the Git source.
- `ingress/README.md` — a non-internal `mcharbor-wake` network is recreated as internal or refused; addon-ingress version 2026.12.02.
- `plugins/catalog.md`, `plugins/compatibility.md` — addon-ingress 2026.12.02.

## 2026-12-18 20:30 — McHarbor 2026.12.02 — Secret-reference checks on save: upgrade recording

### Changed
- `screens/security/secrets.md` — unreadable resources are skipped and audited (`*.secret_references_seed_skipped`) so the upgrade recording always finishes; resources saved after the upgrade are checked at once; no link is created while the recording is open; `*.secret_references_seed_incomplete` after five tries.

## 2026-12-18 18:30 — McHarbor 2026.12.02 — Secret-reference checks on save: review fixes

### Changed
- `screens/security/secrets.md` — workflow nodes with no environment, GitOps pushes recording allow-listed references (`gitops.push.secrets_linked`), resolution relaxed until the upgrade recording has finished and its background retries, and the Shift + right-click picker greying out unusable secrets.
- `gitops/push-redeploy/README.md` — a pushed `.env` reference whose secrets are all on the allow-list is now stored and recorded.
- `workflows/editor/README.md` — saving a node with no environment, and the reserved `_` flow variables.

## 2026-12-18 16:45 — McHarbor 2026.12.02 — Secret-reference checks on save

### Changed
- `screens/security/secrets.md` — new section *Saving a reference needs `secrets.use`*: the save paths it covers (stack variables, App Store installs, workflow nodes, build definitions), the recorded link and its audit detail, the single refusal for missing, host-managed and denied secrets, resolve-only-recorded at deploy/run/build time, the one-time upgrade recording and the "save once" case; the `secrets.use` row of the permissions table.
- `api/endpoints/stacks.md` — vault references in `envVars` and `err.stack.secret_reference_denied`.
- `builds/README.md` — `secrets.use` for a new reference, the recorded fields and `err.build.secret_reference_denied`.
- `workflows/editor/README.md` — node references need `secrets.use` on save and import; `err.workflow.secret_reference_denied`.

## 2026-12-18 18:08 — McHarbor 2026.12.02 — Importers: third review

### Changed
- `importers/README.md` — the database check chooses the page size and meta pages the way bbolt does; it is described as a filter, with the child process as the safety net.

## 2026-12-18 17:50 — McHarbor 2026.12.02 — Importers: second review

### Changed
- `importers/README.md` — the database check covers both meta pages, a work budget and branch keys; at most two readers run at once (`err.importer.busy`).

## 2026-12-18 17:11 — McHarbor 2026.12.02 — Importers: review fixes

### Changed
- `importers/README.md` — the Portainer database is read in an isolated child process; sessions are pinned to the environment they were read from; every folder scan is audited with its paths; redirects may not change scheme; nested copied binds get their parent folders; the CLI takes `--env` for session commands.

## 2026-12-18 16:22 — McHarbor 2026.12.02 — Importers

### Added
- `importers/README.md` — importing from Portainer (API and backup), Dockge and Arcane: sources and versions, the review (mounts, Git source, vault, registries), apply and deploy, permission keys, routes, audit actions, limits, encrypted backups and error codes.

### Changed
- `README.md` — index row for Importers.
- `cli/README.md` — the `mcharbor import` command row with its permission keys.
## 2026-12-18 17:52 — McHarbor 2026.12.02 — Loki log store: shared tenants

### Changed
- `plugins/logging/loki/README.md` — a single-tenant connected store needs an acknowledgement before a second environment ships to it, and the Stored view marks it as shared; the Kubernetes applier also drops every capability, refuses profile annotations and role aggregation, and runs only `grafana/alloy` by digest.

## 2026-12-18 17:07 — McHarbor 2026.12.02 — Loki log store: review fixes

### Changed
- `plugins/logging/loki/README.md` — the gateway runs in both modes, over TLS with a pinned self-signed certificate (https addresses only; connected Loki http only to a private IP); a connected credential stays in the gateway and McHarbor; the socket proxy is a GET path allow-list; the store is managed from its own environment with `containers.manage`; the list shows only viewable environments; the Kubernetes applier's allow-list; the Stored toggle needs `loki.query`.
- `development/contracts/capabilities.md` — `routePermissions` resolved from the manifest and checked by the host before any plugin call.

## 2026-12-18 16:18 — McHarbor 2026.12.02 — Loki log store

### Added
- `plugins/logging/loki/README.md` — the `logging-loki` plugin: deploy or connect, shippers on Docker and Kubernetes, tenants and tokens, retention, Stored search, permissions, audit events and known limits (socket-proxy reads, tokens in the gateway file, connect credential in every shipper).
- `development/contracts/capabilities.md` — the `log-store` and `kubernetes-apply` kinds: fields, validation rules, the host routes that call them and their request and response shapes.

### Changed
- `plugins/catalog.md` — a Log stores section listing `logging-loki`.
- `plugins/logging/README.md` — points at the log store as the plugin for workload logs.
## 2026-12-18 16:20 — McHarbor 2026.12.02 — Vault links: review nits

### Changed
- `screens/security/secrets.md` — a channel saved while its plugin is not loaded stores a typed `${secret:NAME}` as literal text and does not link it.
- `cli/README.md` — `secrets used-by` shows the environment's name in its ENVIRONMENT column in a table or TSV; JSON and YAML keep `environmentId`.

## 2026-12-18 16:28 — McHarbor 2026.12.02 — Kubernetes GitOps: review fixes

### Changed
- `kubernetes/gitops.md` — a host change of the Argo CD connection removes the stored token unless a new one is saved with it; Helm values are redacted in the field diff; multi-source applications sync with `revisions`; Argo CD's own refusal text is shown only to `kubernetes.clusters.manage` holders.

## 2026-12-18 16:06 — McHarbor 2026.12.02 — Kubernetes: Argo CD and Flux view

### Added
- `kubernetes/gitops.md` — the GitOps view in addon-kubernetes 2026.12.01: Argo CD applications and Flux Kustomizations and HelmReleases with sync state, health and drift; sync (through Argo CD's API or the Kubernetes API, chosen per sync), refresh, reconcile, suspend and resume; the optional sealed Argo CD API token per cluster (local-account or project-role token) and the field diff it enables; the minimal ClusterRole and Argo CD role; permissions, audit actions, API and known limits.

### Changed
- `kubernetes/README.md` — version 2026.12.01, 25 routes, 8 sidebar entries, migration `0002_argocd.sql`, the `kubernetes.gitops.manage` key, and a link to the new page.
## 2026-12-18 15:40 — McHarbor 2026.12.02 — Image cleanup and sign-in history nits

### Changed
- No documentation page changes: the fixes (tags restored on a refused prune, one prune toast, leap-day cleanup schedules, first-run setup recorded as a sign-in, `login.marker_failed` audit action) change behaviour the pages already describe.
## 2026-12-18 15:00 — McHarbor 2026.12.02 — Scale-to-zero: the wake guard from live data

### Changed
- `screens/stacks/sleep.md` — the wake guard is re-armed from the wake network's current members and this process's current addresses, never from a stored address; the network is internal with IPv6 off; a stack on the wake network is refused; only a missing `nc` means no probe; `claimedClientIp` in the audit detail.
- `ingress/README.md`, `development/contracts/capabilities.md` — the `members` action, `unsupported` on a probe, `ingress.wake_network_joined`.
- `api/endpoints/stacks.md` — `err.stacksleep.wake_network`.

## 2026-12-18 14:37 — McHarbor 2026.12.02 — Scale-to-zero: readiness and the wake network

### Changed
- `screens/stacks/sleep.md` — a wake waits for healthchecks and a TCP probe of every route target; the 500-request hold cap; the `mcharbor-wake` network and the guard that answers only the wake route there; the audit details; redacted errors; a warning to keep Docker ranges out of `MCHARBOR_TRUSTED_PROXY_CIDRS`.
- `ingress/README.md`, `development/contracts/capabilities.md` — the `probe` action, the `wake` endpoints of a park, and the wake host joined to `mcharbor-wake` instead of `mcharbor-ingress`.
- `getting-started/configuration/README.md` — `MCHARBOR_WAKE_URL` resolves over `mcharbor-wake`.

## 2026-12-18 14:07 — McHarbor 2026.12.02 — Scale-to-zero

### Added
- `screens/stacks/sleep.md` — the Sleep tab: the policy, what a visitor sees, the wake address, how idleness is decided, history and audit, the interplay with autoscaling and the security of the public wake route.

### Changed
- `screens/stacks/README.md`, `screens/stacks/actions.md` — the Sleep tab and its Save sleep policy and Wake now actions.
- `screens/stacks/autoscaling.md` — a sleeping stack pauses its policies and wakes at the minimum.
- `api/endpoints/stacks.md`, `api/conventions/permissions.md` — the three `/api/stack-sleep/stacks/{name}` routes, the public `/api/stack-wake` route and the `stacks.sleep.manage` key.
- `cli/README.md` — `stack sleep get|set|wake`.
- `development/contracts/capabilities.md` — the new `ingress-sleep` kind, and `projects` on an `ingress-metrics` host.
- `ingress/README.md` — Sleeping stacks: the `POST /api/ingress/sleep` route, its audit actions and errors, and `projects` in the metrics answer.
- `getting-started/configuration/README.md` — `MCHARBOR_WAKE_URL`.

## 2026-12-18 15:10 — McHarbor 2026.12.02 — Allowed vault secrets: document limit

### Changed
- `gitops/vault-allow-list/README.md` — a Compose file with more than 64 YAML documents is refused (`err.gitops.compose_too_many_documents`) rather than checked in part.

## 2026-12-18 14:30 — McHarbor 2026.12.02 — Allowed vault secrets: re-review fixes

### Changed
- `gitops/vault-allow-list/README.md` — container create needs `secrets.use` per referenced secret; a variable with no recorded reference recovers for a caller with `secrets.use`; the editor names the refused variable; every YAML document counts; `ext://<source>/<path>[#field]` can be listed and linked with the global `secrets.use` grant.

## 2026-12-18 13:30 — McHarbor 2026.12.02 — Allowed vault secrets: review fixes

### Changed
- `gitops/vault-allow-list/README.md` — the Compose file is read as Compose reads it (YAML escapes, `$$`, defaults); an escaped reference now counts; env values equal to the stored one are skipped; another repository empties the list; only vault names are seeded; new section on container recreates, secret refresh and the reconciler (`err.container.secret_ref_unlinked`, `secret_reference`).

## 2026-12-18 11:40 — McHarbor 2026.12.02 — GitOps: allowed vault secrets

### Added
- `gitops/vault-allow-list/README.md` — the per-stack list of vault secrets a repository's files may reference: what a push, promotion or preview checks, the refusal, who may change the list, the one-time seed on upgrade, audit, CLI and API.

### Changed
- `gitops/README.md` — the new page in the index; `stacks.manage` and `secrets.use` for the list.
- `gitops/push-redeploy/README.md` — a pushed Compose or env file that references a vault secret off the list fails the redeploy before anything is saved; `stack git --allow-secret`.
- `gitops/promotions/README.md` — a promoted Compose file is checked against the stack's allowed vault secrets before the deploy.
- `cli/README.md` — `stack git --allow-secret` and `--clear-allowed-secrets`.
## 2026-12-18 13:05 — McHarbor 2026.12.02 — Compose autoscaling: controller upgrade

### Added
- `ingress/README.md` — Upgrading the controller: the action, its rollback, the new route, CLI command and audit action; `upgradeAvailable` and `upgradeRequired`.

### Changed
- `screens/stacks/autoscaling.md` — the "Request-rate metrics need a controller upgrade" warning on the card.

## 2026-12-18 11:45 — McHarbor 2026.12.02 — Compose autoscaling

### Added
- `screens/stacks/autoscaling.md` — the Autoscaling tab: the policy, how the loop decides, which services are refused, why a scale is not a deploy, and load balancing through the ingress proxy.

### Changed
- `screens/stacks/autoscaling.md`, `ingress/README.md` — review fixes: re-attachment of the shared name after a deploy, release when a policy is turned off, scale and deploy never overlapping, a pinned Caddy image, requests counted once, a tolerance band, readings after the last scale, and proxy sync errors on the card.
- `screens/stacks/README.md`, `screens/stacks/actions.md` — the Autoscaling tab and its Save policy action.
- `api/endpoints/stacks.md`, `api/conventions/permissions.md` — the three `/api/autoscaler/stacks/{name}` routes and the `stacks.autoscale.manage` key.
- `cli/README.md` — `stack autoscale get|set`.
- `ingress/README.md` — the `ingress-metrics` routes, per-host metrics and the service alias.
- `development/contracts/capabilities.md` — the `ingress-metrics` kind.
## 2026-12-18 21:00 — McHarbor 2026.12.02 — Buildpacks: plan variables and reserved arguments

### Changed
- `builds/README.md` — Nixpacks plan variables are `ARG` defaults (reserved and unsafe ones dropped); buildx routes refuse reserved build-argument names; why user arguments use the process environment.
- `builds/troubleshooting.md` — rows for Railpack without buildx and for a reserved argument name.

## 2026-12-18 19:10 — McHarbor 2026.12.02 — Buildpacks: smoke-test corrections

### Changed
- `builds/README.md` — Railpack builds through docker buildx (push on, local-socket builder, one platform), the **Allow network during planning** switch and why Railpack needs it, Nixpacks plan variables as build arguments, the volume janitor, and `--plan-network`.
- `builds/troubleshooting.md` — rows for the new refusals, Railpack's exit 75 and a stopped shared buildx builder.

## 2026-12-18 16:40 — McHarbor 2026.12.02 — Buildpacks (Railpack and Nixpacks)

### Added
- `builds/README.md` — a Buildpacks section (how a run stages, plans and builds; pinned versions and digests; network needs; offline loading), a **Build with** row in the field table, and `--builder` in the CLI table.

### Changed
- `builds/README.md` — the Dockerfile path row now says it applies to Dockerfile builds only.
## 2026-12-18 11:40 — McHarbor 2026.12.02 — Tunnels plugin

### Added
- `tunnels/README.md` — the `addon-tunnel` plugin: Cloudflare Tunnel and Tailscale connectors, per environment or per stack, tokens from the vault, publishing hostnames, removal and orphan clean-up, the hostname-provider contract for PR previews, the `mcharbor tunnel` commands and the three permissions.

### Changed
- `plugins/addons.md` — a row for Tunnels in the add-on table.
## 2026-12-18 11:38 — McHarbor 2026.12.02 — PR previews: routing through a hostname provider

### Added
- `gitops/previews/README.md` — "Routing a preview through a hostname provider": the `preview.route*` fields, provision and release, a release the provider cannot make being retried by the reaper, and the informational fallback with a warning; two rows in "What goes wrong".
- `cli/reference/mcharbor_gitops_preview_providers.md` and `cli/reference/mcharbor_gitops_preview_route.md`.

### Changed
- `gitops/previews/README.md` — who may publish a route (the saver becomes the owner, administrators may name another, the owner is re-checked at request time), orphaned leases, pipeline delete refused while hostnames are held, reopened previews and the state refresh.
- `api/endpoints/gitops.md` — `GET /api/gitops/hostname-providers` and the route fields on previews and pipelines.
- `cli/README.md` — the GitOps previews row lists `preview providers` and `preview route`.
- `cli/reference/mcharbor_gitops_preview.md` — the two new subcommands.
## 2026-12-18 12:05 — McHarbor 2026.12.02 — Uptime and health history: correct environment and untracked time

### Changed
- `observability/availability/README.md` — `healthy` and `starting` details on up spans; untracked time (dashed **Not tracked yet** buckets, **Tracking since**, coverage line, figures of observed time); compose recreate renames ignored; first span from `State.StartedAt` as plain running, current health from now; `observedSeconds`, `untrackedSeconds`, `trackedSince` (unknown spans count as tracked) on `GET /api/availability/uptime`.
- `api/endpoints/containers.md` — `GET /api/containers/{id}/health/history` reads by stable identity across a recreate; without `?env=` reads the default (else oldest) environment's series; an inactive environment's socket is not sampled; rows written before any environment existed move to the first socket environment.

## 2026-12-18 14:50 — McHarbor 2026.12.02 — External secret managers: GitOps allow-list reconciled

### Changed
- `plugins/secret-managers/README.md`: listing an `ext://` reference on a stack's allowed vault secrets is that stack's per-source approval; push-delivered values pass only with it; one `ext://` grammar shared by the allow-list, link checks and resolver; McHarbor's own container parks and claims its approvals across a self-recreate.
- `gitops/vault-allow-list/README.md`: an `ext://` reference is listed through its source's per-source approval instead of the global `secrets.use` grant, removing it revokes that approval, a list change is all or nothing, and containers defer external references to that approval.

## 2026-12-18 13:50 — McHarbor 2026.12.02 — External secret managers: approvals bound to one resource

### Changed
- `plugins/secret-managers/README.md`: approvals are bound to one resource in one environment, a container's approval follows its Docker id rather than its name, approvals are deleted with their resource, and a resource with no environment reaches installation-wide sources only. Also: testing a source checks its own scope, the list is filtered per environment, a build fetches each value once, and the copy mode is renamed "Keep a sealed copy".
- `api/endpoints/secrets.md`: the source list is filtered by `secrets.view` where each source lives, and the test is checked in the source's own scope.
- `screens/security/secrets.md`: the `secrets.use` description now covers external sources.

## 2026-12-18 13:30 — McHarbor 2026.12.02 — External secret managers: approval at save time

### Changed
- `plugins/secret-managers/README.md` — environment-scoped sources, approval at save time and refusal of unapproved references at deploy, copies sealed outside the vault, sync on `secrets.manage_global`, the plain-HTTP and loopback opt-ins, build-log masking, what cannot be approved yet, and 1Password client reuse.
- `api/endpoints/secrets.md` — `environmentId` on a source, sync on `secrets.manage_global` answering `{ref}`, copies and approvals removed with a source.

## 2026-12-18 12:30 — McHarbor 2026.12.02 — External secret managers

### Added
- `plugins/secret-managers/README.md` — the `secrets-*` plugin family: `${secret:ext://...}` references, sources, the three modes, audit, the 10-second fetch bound, who a fetch runs as, the vault picker's External tab, the CLI, and why LastPass is not offered.

### Changed
- `plugins/README.md`, `plugins/catalog.md` — the Secret managers family and its five plugins.
- `development/contracts/capabilities.md` — the `secret-source` capability: fields, validation and the in-process call.
- `api/endpoints/secrets.md` — the six `/api/secrets/sources` routes and their keys.

## 2026-12-18 06:05 — McHarbor 2026.12.02 — Redeploy on push: failed dispatch

### Changed
- `gitops/push-redeploy/README.md` — a delivery whose matching or queueing breaks is marked failed with the reason, its queued results are failed, and a failed delivery does not count as a replay.

## 2026-12-18 05:20 — McHarbor 2026.12.02 — Redeploy on push: review fixes, round 2

### Changed
- `gitops/push-redeploy/README.md` — a vault reference in the repository's env file is never stored; unlinking asks for `stacks.manage` when the source cannot be read; a unique index settles simultaneous identical deliveries.

## 2026-12-18 04:10 — McHarbor 2026.12.02 — Redeploy on push: review fixes

### Changed
- `gitops/push-redeploy/README.md` — `202` for accepted deliveries and the diff after the answer; a repeated ref and commit refused under any delivery id; a stack already at the commit, or one the push is older than, skipped; the env file read back with vault links kept; a refused hook leaves the stack unchanged; Last push redeploy on the Git tab; self-target refusal; `stacks.manage` on every source edit of an opted-in stack and on secret changes.

## 2026-12-18 03:00 — McHarbor 2026.12.02 — Stack names stay unique across environments
## 2026-12-18 09:07 — McHarbor 2026.12.02 — Volume file browser: offline image on the containerd store

### Changed
- `screens/volumes/files/README.md`:
  - the image IDs `docker load` produces on the containerd image store (the platform manifest
    digests);
  - `docker save --platform` in the offline instructions;
  - verified against Docker Desktop 29.5.

## 2026-12-18 08:51 — McHarbor 2026.12.02 — Volume file browser: uploads past 8 MiB, transfer deadlines

### Changed
- `screens/volumes/files/README.md`:
  - the upload route lifts the 8 MiB `/api` body cap;
  - transfers extend the server deadlines to 30 minutes;
  - an aborted download is logged and traced;
  - a rename onto a name taken during the move is a conflict;
  - mode `0000` survives a replace.

## 2026-12-18 08:32 — McHarbor 2026.12.02 — Volume file browser review fixes

### Changed
- `screens/volumes/files/README.md`:
  - the pinned image IDs, so an image loaded with `docker load` is used without a pull, and new
    step-by-step offline loading instructions;
  - over-cap downloads: `413` up front when the size is known, an aborted connection otherwise,
    and the CLI deleting a partial tar;
  - the 120-per-minute listing limit;
  - `mv -n -T`;
  - the 30-minute helper lifetime;
  - C1 control characters and bidirectional marks refused;
  - an upload that replaces a file keeps its owner and mode.
- `api/endpoints/volumes.md` — the listing limit and the over-cap download behaviour.

## 2026-12-18 01:03 — McHarbor 2026.12.02 — Volume file browser

### Added
- `screens/volumes/files/README.md` — the Files tab: `volumes.browse` and `volumes.write`, the pinned `busybox` helper container (never started for reads, read-only mount, cleanup and the label janitor), path rules and symbolic links, the limits (1,000 entries, 128 MiB listing scan, 512 MiB downloads and uploads, 1 MiB editor, 60 downloads per user per minute), ownership on write, the volumes it refuses, the three audit actions, the routes, the CLI and an offline host.

### Changed
- `screens/stacks/deploy-hooks.md`, `workflows/nodes/actions/README.md` — the Stack Manage node refuses a name that lives in another environment, naming it; the earlier "side by side" wording is gone.
- `cli/README.md` — `stack rm` is an alias of `stack remove`.

## 2026-12-18 01:30 — McHarbor 2026.12.02 — Stack deploy hooks: review fixes, round 2

### Changed
- `screens/stacks/deploy-hooks.md` — the Stack Manage node finds a stack by name and environment (operator-managed stack refused in its own environment, same name elsewhere deployed beside it), and the loop cap fails closed with `err.stack.deploy_loop_check_failed`.
- `workflows/nodes/actions/README.md` — the same for the `deploy` action.

## 2026-12-18 01:05 — McHarbor 2026.12.02 — Redeploy on push

### Added
- `gitops/push-redeploy/README.md` — the signed push webhook for GitHub, GitLab and Gitea, how changed paths are found (payload, diff, every opted-in stack), which stacks match, the once-per-push and queued redeploy, the delivery history, the sample webhook setup, the permission keys, the audit action and the CLI.

### Changed
- `gitops/README.md` — a row for Redeploy on push, and `stacks.manage` among the section's keys.
- `gitops/webhook-secret/README.md` — the same secret signs the push webhook.
- `gitops/writeback/README.md` — the Redeploy on push field of the Git source.
- `cli/README.md` — `gitops push-deliveries` and `stack git`.

## 2026-12-18 00:10 — McHarbor 2026.12.02 — Stack deploy hooks: review fixes

### Changed
- `screens/stacks/deploy-hooks.md` — setting a hook also needs `workflows.run` and the grant migration needs both `stacks.manage` and `workflows.run`; a stack with a before-deploy hook deploys in the background (202, history row, banner); the timeout is typed in minutes; the in-progress refusal, the cap on deploys by hook and deploy-event workflows, and the Stack Manage node going through the stacks module.
- `screens/stacks/actions.md`, `screens/stacks/troubleshooting.md`, `api/endpoints/stacks.md` — the extra permission and four new troubleshooting rows.
- `cli/README.md`, `cli/reference/mcharbor_stack_up.md`, `mcharbor_stack_restart.md` — `--no-wait` and following a background deploy.

## 2026-12-17 22:40 — McHarbor 2026.12.02 — Stack deploy hooks
- `screens/volumes/README.md` — the two new keys, the Files tab and its page in the index.
- `screens/volumes/actions.md` — download, upload, new folder, edit, rename and delete inside a volume.
- `screens/volumes/troubleshooting.md` — the helper image on an offline host, and the refused volumes.
- `api/endpoints/volumes.md` — the eight `/api/volumes/{name}/files` routes, their keys and bodies.
- `cli/README.md` — `volume files ls|get|put|rm` and their permission keys.
## 2026-12-18 01:02 — McHarbor 2026.12.02 — API-key IP allow-lists and short-lived CI keys

### Added
- `how-to/ci-tokens/README.md` — a stored, IP-limited parent key exchanged for a short-lived child per job: allow-list rules and trusted proxies, the narrowing rules of `token exchange`, GitHub Actions and GitLab CI samples, a plain `curl` call, and the error codes.
- `cli/reference/mcharbor_api-key_update.md`, `cli/reference/mcharbor_token.md`, `cli/reference/mcharbor_token_exchange.md` — the new commands.

### Changed
- `api/endpoints/api-keys.md` — `POST /api/api-keys/exchange`, the `allowedCidrs` field on create and update, the IP check and its `ip_denied` outcome, and the exchange rules.
- `cli/README.md` — `api-key create|update --allow-cidr`, `--clear-allow-cidrs`, and `token exchange`.
- `cli/reference/mcharbor.md`, `cli/reference/mcharbor_api-key.md`, `cli/reference/mcharbor_api-key_create.md` — the new commands and the `--allow-cidr` flag.
- `how-to/README.md` — the new guide in the index.
- `how-to/ci-tokens/README.md`, `api/endpoints/api-keys.md` — device sign-in keys may exchange, the 50-child cap and its code, the `0.0.0.0/0` / `::/0` warning, the audited effective lifetime, short-lived keys left out of the API-key alerts, and OIDC named as planned.

## 2026-12-17 23:29 — McHarbor 2026.12.02 — Availability history: removed clusters, paging, stale spans

### Changed
- `observability/availability/README.md` — pods listed page by page; deleted, unlinked and relinked clusters' pods closed; the 10-minute `stale` sweep; `ReconcileAvailabilityScopes`; whole-second rows ordered by time.
- `reporting/integrations/README.md` — a failed page and the environment cap are stated, not shown as the subject cap.
- `kubernetes/README.md` — removed clusters and paging.

## 2026-12-17 22:35 — McHarbor 2026.12.02 — Availability history review fixes

### Changed
- `observability/availability/README.md` — nanosecond span boundaries and how out-of-order and equal-instant reports are handled; a non-fatal `kill`; the cluster behaviour (one lease holder reconciles, agents held by another node are read through the agent lease, plugin reports only on the lease holder); pod ids `<cluster id>/<pod uid>` and per-cluster reconcile; `cluster_unreachable`, `cluster_inactive` and `source_unavailable`; the four-method recorder interface with `scope`; `availability types`.
- `cli/README.md` — `availability types`, and plugin types read from the server rather than named.
- `reporting/integrations/README.md` — the source reads every page, up to 5 000 subjects per environment, and says when it stopped.
- `kubernetes/README.md` — unreachable and switched-off clusters, and leader-only polling.

## 2026-12-17 21:50 — McHarbor 2026.12.02 — Availability history
## 2026-12-18 01:05 — McHarbor 2026.12.02 — Importing a .env file into a stack

### Added
- `screens/stacks/env-import.md` — the Environment tab's Import .env: permissions, preview, merge or replace, vault rows and linking, all-or-nothing rollback, what the parser accepts, the hidden-value placeholder and `${secret:}` reference rules, how the `.env` file is written, the `stack.env_import` audit entry.
- `cli/reference/mcharbor_stack_env_import.md` — the new command.

### Changed
- `screens/stacks/README.md` — links the import page.
- `api/endpoints/stacks.md` — the two import routes and their request body.
- `cli/README.md`, `cli/reference/mcharbor_stack_env.md` — `stack env import`.
## 2026-12-18 03:00 — McHarbor 2026.12.02 — Stack names stay unique across environments

### Added
- `gitops/promotions/README.md` — "Moving a stack to another environment": a stage whose target environment was edited is refused until the stack is removed from the old environment.

### Changed
- `screens/stacks/deploy-hooks.md`, `workflows/nodes/actions/README.md` — the Stack Manage node refuses a name that lives in another environment, naming it; the earlier "side by side" wording is gone.
- `cli/README.md` — `stack rm` is an alias of `stack remove`.

## 2026-12-18 01:30 — McHarbor 2026.12.02 — Stack deploy hooks: review fixes, round 2

### Changed
- `screens/stacks/deploy-hooks.md` — the Stack Manage node finds a stack by name and environment (operator-managed stack refused in its own environment, same name elsewhere deployed beside it), and the loop cap fails closed with `err.stack.deploy_loop_check_failed`.
- `workflows/nodes/actions/README.md` — the same for the `deploy` action.

## 2026-12-18 09:40 — McHarbor 2026.12.02 — Pre-switch backup copy after the ring

### Changed
- `settings/system/encryption/README.md` — the off-site copy runs after the key ring is created, as its own step ("copying"); it is audited as `encryption.switch_backup_copy` (new row in the audit action table); storage errors are stored redacted; `encryption status` shows the copies.
- `cli/README.md` — the `encryption status` row names the `BACKUP COPIES` column.

## 2026-12-18 08:45 — McHarbor 2026.12.02 — Pre-switch backup off-site

### Changed
- `settings/system/encryption/README.md` — new "Where the pre-switch backup is": the local copy, the copy to the sealing schedule's storage locations (or the oldest enabled schedule's for a passphrase), what a failed copy does, and that retention never deletes it.

## 2026-12-18 00:35 — McHarbor 2026.12.02 — Encryption key ring fixes

### Changed
- `settings/system/encryption/README.md` — a wrong master key refuses to start only once a ring exists (an install waiting for the switch logs the key check and starts); a pending node loads the ring when a token does not match; stop the other nodes before a full restore, which is refused while another node is alive; a restore pauses the re-encryption run and the ring reload.
- `settings/system/instance-backup/restore.md` — a full restore of a pre-key-ring backup keeps this instance's ring when the master key is the same and waits for the switch only when it differs; the cluster restore requirement.

## 2026-12-18 00:10 — McHarbor 2026.12.02 — Stack deploy hooks: review fixes

### Changed
- `screens/stacks/deploy-hooks.md` — setting a hook also needs `workflows.run` and the grant migration needs both `stacks.manage` and `workflows.run`; a stack with a before-deploy hook deploys in the background (202, history row, banner); the timeout is typed in minutes; the in-progress refusal, the cap on deploys by hook and deploy-event workflows, and the Stack Manage node going through the stacks module.
- `screens/stacks/actions.md`, `screens/stacks/troubleshooting.md`, `api/endpoints/stacks.md` — the extra permission and four new troubleshooting rows.
- `cli/README.md`, `cli/reference/mcharbor_stack_up.md`, `mcharbor_stack_restart.md` — `--no-wait` and following a background deploy.

## 2026-12-17 23:30 — McHarbor 2026.12.02 — Scan digest review fixes

### Changed
- `screens/security/scan-digests.md` — the 1,900 character message cap and its closing line, the seven-day interval check, a failed run keeping its window, reading the list and channel picker needing `scans.digests.manage`, and the `scans.view` rule for the environments a digest covers.
- `api/endpoints/security.md` — `GET /api/scans/digests` now needs `scans.digests.manage`; the new `GET /api/scans/digests/channels`; the `403` scope refusal; the GitHub-shaped SARIF (repository location, `%SRCROOT%`, fingerprints, the 25,000 result cap).
- `cli/README.md` — `scan digest list` needs `scans.digests.manage`; the seven-day interval check.

## 2026-12-17 23:29 — McHarbor 2026.12.02 — Availability history: removed clusters, paging, stale spans

### Changed
- `observability/availability/README.md` — pods listed page by page; deleted, unlinked and relinked clusters' pods closed; the 10-minute `stale` sweep; `ReconcileAvailabilityScopes`; whole-second rows ordered by time.
- `reporting/integrations/README.md` — a failed page and the environment cap are stated, not shown as the subject cap.
- `kubernetes/README.md` — removed clusters and paging.

## 2026-12-17 23:10 — McHarbor 2026.12.02 — Scheduled image cleanup

### Added
- `cli/reference/mcharbor_image_prune.md`, `mcharbor_image_cleanup-schedule.md` and its `get`, `set` and `delete` pages — the new `image prune` and `image cleanup-schedule` commands.

### Changed
- `screens/images/actions.md` — the prune filters and Preview, a new "Cleanup schedule" section (runner, audit actions, CLI).
- `screens/images/fields.md` — the age, keep-label, dangling and schedule fields.
- `screens/images/README.md` — `images.manage` also covers the schedule; the cleanup schedule in "What it shows".
- `screens/images/troubleshooting.md` — two rows for a schedule that did not run and one that reports errors.
- `api/endpoints/images.md` — the prune body and answer, and the three `/api/images/cleanup-schedule` routes.
- `cli/README.md` — row for `image prune` and `image cleanup-schedule`.
- `cli/reference/mcharbor_image.md` — the two new subcommands in the list.
## 2026-12-17 22:40 — McHarbor 2026.12.02 — Encryption key ring

### Added
- `settings/system/encryption/README.md` — the key ring (master key, data keys, fingerprint key), the switch for an existing install and the way back, rotation and its 409 refusals, changing the master key with `ENCRYPTION_KEY_PREVIOUS(_FILE)`, the all-nodes-together cluster upgrade, the plugin coverage limit, the key-file warning, audit actions, the `encryption.rotate` permission, routes and CLI.

### Changed
- `settings/system/README.md` — index row for Encryption.
- `cli/README.md` — row for `mcharbor encryption status|rotate|reencrypt|switch`.
- `settings/system/instance-backup/restore.md` — how a restore treats the key ring.

## 2026-12-17 22:40 — McHarbor 2026.12.02 — Stack deploy hooks

### Added
- `screens/stacks/deploy-hooks.md` — the Deploy hooks tab: which actions count as a deploy, the before-deploy hook (timeout, refuse or warn), the after-deploy hook, what the workflow receives, the recursion refusal, the deploy history, permissions and audit entries.
- `cli/reference/mcharbor_stack_hooks.md`, `mcharbor_stack_hooks_get.md`, `mcharbor_stack_hooks_set.md` — the `stack hooks` commands.

### Changed
- `screens/stacks/README.md` — the Deploy hooks tab and the new page in the folder table.
- `screens/stacks/actions.md` — Save deploy hooks and its two permissions.
- `screens/stacks/troubleshooting.md` — a refused deploy, the recursion refusal and unavailable hooks.
- `api/endpoints/stacks.md` — `GET` and `PUT /stacks/{name}/hooks`, `GET /stacks/{name}/deploys` and the `stacks.hooks.manage` key.
- `workflows/nodes/triggers/README.md` — the Stack Deploy trigger node.
- `cli/README.md` and `cli/reference/mcharbor_stack.md` — `stack hooks get|set`.

## 2026-12-17 22:35 — McHarbor 2026.12.02 — Availability history review fixes

### Changed
- `observability/availability/README.md` — nanosecond span boundaries and how out-of-order and equal-instant reports are handled; a non-fatal `kill`; the cluster behaviour (one lease holder reconciles, agents held by another node are read through the agent lease, plugin reports only on the lease holder); pod ids `<cluster id>/<pod uid>` and per-cluster reconcile; `cluster_unreachable`, `cluster_inactive` and `source_unavailable`; the four-method recorder interface with `scope`; `availability types`.
- `cli/README.md` — `availability types`, and plugin types read from the server rather than named.
- `reporting/integrations/README.md` — the source reads every page, up to 5 000 subjects per environment, and says when it stopped.
- `kubernetes/README.md` — unreachable and switched-off clusters, and leader-only polling.

## 2026-12-17 22:00 — McHarbor 2026.12.02 — Scan exports, fix filter and scan digests

### Added
- `screens/security/scan-digests.md` — the Scan digests page: fields, schedule rules, what "new" means, how a digest is sent, permissions.

### Changed
- `api/endpoints/security.md` — `GET /api/scans/{id}/sarif`, the `fixable` filter on the scan list, summary and vulnerability list, the four `/api/scans/digests` routes and their request body, and `scans.digests.manage`.
- `api/conventions/permissions.md` — the `scans.digests.manage` row.
- `cli/README.md` — the "Scans and digests" row: `scan`, `scan sarif`, `scan digest list|set|delete`.
- `screens/security/actions.md` and `screens/security/README.md` — Download SARIF, scan digests, and a link to the new page.

## 2026-12-17 21:50 — McHarbor 2026.12.02 — Availability history

### Added
- `observability/availability/README.md` — the four statuses per subject type and their detail words, how the available and healthy figures and the strip buckets are computed, the three feeds (container events, the leader-only reconcile, plugins), the gap handling, `availability.view` and the retention (90 days, 7 to 730), the `/api/availability/*` routes, the `availability-source` capability with the recorder interface, and what goes wrong.

### Changed
- `observability/README.md` — index row for availability history.
- `cli/README.md` — the `availability uptime` and `availability timeline` row.
- `development/contracts/capabilities.md` — the `availability-source` kind and its validation.
- `reporting/integrations/README.md` — the `int_availability` source, its **Measured availability** section and its route key.
- `kubernetes/README.md` — pods reported to the availability history.

## 2026-12-17 21:15 — McHarbor 2026.12.02 — Azure Blob Storage plugin

### Added
- `plugins/storage/azure-blob/README.md`, `configuration.md` and `troubleshooting.md` — the new Azure Blob Storage destination: sign-in methods, every field, prefix, block upload, listing, delete and snapshots, endpoint override and the failures the test tells apart.
- `development/plugins/storage/azure-blob.md` — the adapter, source layout, authentication, tests against Azurite, dependency rule and build steps.

### Changed
- `plugins/README.md`, `plugins/catalog.md`, `plugins/compatibility.md`, `plugins/storage/README.md` — the new plugin row and the plugin and storage counts.

## 2026-12-17 20:15 — McHarbor 2026.12.02 — Sign-in history review

### Changed
- `screens/security/sign-in-history/README.md` — OIDC, SAML and plugin-minted sessions are recorded (plugin sessions without an address); "first sign-in" no longer depends on the pruned history; the prune runs soon after a node takes the role; the administrator view needs `sessions.view`.
- `api/endpoints/users.md`, `cli/README.md` — `GET /api/users/{id}/sign-ins` and `user sign-ins` need `sessions.view`.

## 2026-12-17 19:51 — McHarbor 2026.12.02 — Restore and token fingerprints

### Changed
- `settings/system/instance-backup/restore.md` — a selective restore recomputes agent token and SCIM bearer fingerprints with this instance's key; the `fingerprints_reissue` plan warning and what to do about it.
## 2026-12-17 19:20 — McHarbor 2026.12.02 — Sign-in history

### Added
- `screens/security/sign-in-history/README.md` — the sign-in history (own and per user), what each column and failure reason means, session address and browser, the new-location notice and when it is not sent, `security.signin_history_days` and the daily prune, routes and keys, `mcharbor user sign-ins`, and what goes wrong.

### Changed
- `screens/security/README.md` — index row for the sign-in history page.
- `api/endpoints/auth.md` — `GET /api/auth/sign-ins`.
- `api/endpoints/users.md` — `GET /api/users/{id}/sign-ins` under `sessions.view`.
- `api/settings/reference.md` — `security.signin_history_days`.
- `cli/README.md` — `user sign-ins` in the Users row.
## 2026-12-17 17:15 — McHarbor 2026.12.02 — Rolled-back hold follows the rollback setting

### Changed
- `settings/updates/containers/README.md` — the rolled-back hold applies only while rollback is on, and what happens when it is turned back on.

## 2026-12-17 16:30 — McHarbor 2026.12.02 — Update auto-rollback review fixes

### Changed
- `settings/updates/containers/README.md` — only running containers are waited on; a cancelled wait; the healthcheck start period extends the wait; a rolled-back digest is not retried (new reason) and Apply anyway still installs it; the override survives its request going away; a warning that volume data a new image migrated is not rolled back.
- `settings/updates/containers/reference.md` — troubleshooting rows for the held digest and for migrated volume data.
- `cli/README.md` — the `rolled_back_previously` reason.

## 2026-12-17 15:45 — McHarbor 2026.12.02 — Updates waiting alert

### Changed
- `settings/monitoring/alerts/reference.md` — rows for the Updates waiting condition and its "Waiting for at least (hours)" field, and its `{{ctx.*}}` keys.
- `settings/monitoring/alerts/README.md` — "What it governs" names updates an update policy is not applying.

## 2026-12-17 15:30 — McHarbor 2026.12.02 — Comparison page

### Added
- `comparison/README.md` — McHarbor against Arcane, Portainer and Dockhand (competitor cells dated to the 2026-12-16 scan, unconfirmed points marked "not verified") and the licence FAQ.

### Changed
- `README.md` — index row for the comparison page.

## 2026-12-17 15:00 — McHarbor 2026.12.02 — Update auto-rollback

### Changed
- `settings/updates/containers/README.md` — new section "Rollback on an unhealthy update" (when the new container is kept or rolled back, the three settings and their defaults, the agent transport, what it does not cover); step 4 of "What a run does"; the `health_failed` history reason; Apply anyway is health-gated and answers 409 on a rollback; `container_update.rolled_back` and `container_update.rollback_failed` in the audit table; the new `set` flags and `list` columns.
- `settings/updates/containers/reference.md` — `rollbackOnUnhealthy`, `healthTimeoutSeconds`, `settleSeconds` with defaults and ranges, their validation messages, and two troubleshooting rows.
- `cli/README.md` — `container updates set --rollback/--health-timeout/--settle` and the `health_failed` reason.
- `config-as-code/README.md` — the three fields in the UpdatePolicy example and their defaults when left out.
## 2026-12-16 21:00 — McHarbor 2026.12.02 — Vault links

### Changed
- `screens/security/secrets.md` — new section "Link a secret to a credential field" (which fields, From vault, New secret, Shift + right-click for plugin settings, what is not linkable yet), the delete dialog's usage list and link block, `mcharbor secrets used-by`, and `secrets.use` in the permission table.

## 2026-12-14 19:45 — McHarbor 2026.12.02 — Install ping

### Added
- `settings/system/license/README.md` — what an install without a licence key sends (four fields, build included), when, what the licence server keeps and never keeps, and how to turn it off.

### Changed
- `settings/system/license/reference.md`, `getting-started/configuration/README.md` — `MCHARBOR_INSTALL_PING`.
- `api/settings/reference.md` — `license.install_ping`, `license.install_ping_id`, `license.install_ping_next`.

## 2026-12-10 12:08 — McHarbor 2026.12.02 — Health checks and stopped helpers

### Added
- `screens/containers/health-checks/README.md` — adding and testing a health check, commands that work per app (Music Assistant included), how to find the port an app listens on, and why a check added in the editor is lost on a stack deploy.

### Changed
- `screens/containers/README.md` — index row for the new page.
- `screens/containers/actions.md` — a stopped McHarbor helper can be removed; correction: removing a container deletes its bind-mounted host folders.
- `screens/containers/troubleshooting.md` — the same correction, and rows for a deleted host folder, a stuck helper and a container without health.
- `screens/containers/self-protection/README.md`, `api/endpoints/containers.md` — the stopped-helper exception.

## 2026-12-08 20:58 — McHarbor 2026.12.02 — HTTPS certificate chain

### Added
- `screens/security/https.md` — importing a certificate file (formats, PFX password, 1 MiB limit, encrypted keys refused), how the chain is stitched (leaf by key, issuer order, AIA download, roots dropped, foreign intermediates refused), the three chain-status badges and **Fix chain**.

### Changed
- `screens/security/https.md` — "Uploading your own certificate" now describes three fields instead of two.
- `screens/security/actions.md` — **Upload certificate** row; **Import from file** and **Fix chain** rows.
- `screens/security/troubleshooting.md` — an uploaded, valid certificate that shows Not secure.
- `api/endpoints/settings.md` — `POST /api/settings/tls/convert` and `POST /api/settings/tls/chain/complete`; the `chain` field on `PUT /api/settings/tls`.
- `api/settings/reference.md` — TLS: the `chain` field, `chainStatus`, the two routes and their error codes.

## 2026-12-06 10:32 — McHarbor 2026.12.01 — Data root plugin participants

### Added
- `development/contracts/capabilities.md` — the `data-root-participant` kind: modes, route set and methods, the wire format of each route, example manifest, every validation message; and the `environment.data_root_changed` hook event with its payload and the replay.
- `environments/data-root/move.md` — Plugin workloads: unavailable participants (`participant_forbidden`, `participant_unavailable`), Podman pods and quadlets (`pod_spec_unknown`), Compute following the root (tier order, not applied while guests run, delegated move, guests to start by hand, purge after the gates, rollback) and the codes `delegate_failed`, `participant_forbidden`, `participant_unavailable`.

### Changed
- `environments/data-root/README.md` — how plugins use the root.
- `development/contracts/capabilities.md` — the kind table and validation list, the hook event list, and the "fourteen kinds" count replaced by a pointer to the table.

## 2026-12-06 07:58 — McHarbor 2026.12.01 — Data root move

The time is the newest heading plus one minute: no clock was available when this was written.

### Added
- `environments/data-root/move.md` — moving existing workloads to a new data root: the plan (sizes, downtime, the 1.2 times free-space check, warnings, every not-movable reason), starting a move (`data_root.move`, global `environments.manage`, step-up), the per-workload phases, rollback and the lost writes in the health window, the delete gates G1 to G7, grace, keep and delete-now, the old copies list, what the copy strips, what is not moved, limits, the CLI commands, the routes as mounted, the audit actions and every error code moves add.

### Changed
- `environments/data-root/README.md` — links to the move page; grace hours and `moveRunning` now take effect; `err.data_root.move_running` and the codes that were reserved for moves are described as raised.

## 2026-12-05 19:12 — McHarbor 2026.12.01 — Data root CLI

### Added
- `cli/README.md` — the `env data-root get|validate|set` row: the acknowledgement flow for warnings, the exit codes and the permission keys `environments.view` and `environments.manage` (global).

### Changed
- `environments/data-root/README.md` — a Command line section (`get`, `validate`, `set`, `--grace-hours`, `--acknowledge-warnings`, `--yes`, exit codes 1 and 2, clearing with an empty path); a pinned stack's whole folder (compose files, `.env`, build context) lives at `<root>/<stack>`; the root is a default and existing stacks stay where they are.

## 2026-12-05 19:11 — McHarbor 2026.12.01 — Data root (Storage defaults)

### Added
- `environments/data-root/README.md` — the per-environment data root: fields, routes, the permission keys `environments.view` and `environments.manage` (global), validation refusals and warnings, the NAS suggestion per platform, how stacks, App Store apps and containers use it, what a change does not move, limits and every `err.data_root.*` code.

## 2026-12-04 18:53 — McHarbor 2026.12.01 — Prerelease policy and SPDX report columns

### Added
- `settings/updates/prerelease-channels/README.md` — a *Policy* section: prereleases are opt-in, have no lifetime limit, and the policy is not enforced in code.

### Changed
- `settings/updates/prerelease-channels/README.md` — a plugin override can only add a plugin, and installing a prerelease plugin build with its setting off is refused.
- `reporting/integrations/README.md` — the build-run source lists `spdx_id` and `spdx_status` (written by the reporting track; named here so the entry is complete).

## 2026-12-04 18:52 — McHarbor 2026.12.01 — Quadlet unit-name shadowing and pod join

### Changed
- `podman/quadlets/README.md` — new "Shadowing a host unit" section (agent-side check, `podman.quadlet_shadows_host_unit`), the critical-name list (`podman.quadlet_reserved_name`), the `Pod=` guard on the joined pod (`podman.quadlet_pod_unusable`), three troubleshooting rows; both risks leave "Accepted risk".

## 2026-12-04 18:40 — McHarbor 2026.12.01 — Build-context relay over the generic stream hop

### Changed
- `settings/system/high-availability/active-active.md` — the hop row is now `GET /api/internal/node/stream/{hop}/{key}` (module-registered stream hops, `build-context` the one user); the rate-limit row names the stream hop budget (`120` for `build-context`); *Multi-platform build contexts* says the relay goes only to the node the token was spent on, has a 15-second reply-head deadline, and that a relay failing partway fails the run.
- `builds/README.md` — the active/active bullet says a relay failing partway fails the run.

## 2026-12-04 18:37 — McHarbor 2026.12.01 — Podman on agent environments, and quadlets

### Added
- `podman/quadlets/README.md` — the Quadlets tab: keys (`podman.pods.view`, `podman.quadlets.manage`, `host_self.manage`), agent requirements (build floor only, no Podman socket needed, a native agent on a systemd host), everything the host-access guard refuses, the accepted risk of root agent messages with no user identity, routes and audit actions (the read is audited at warning).

### Changed
- `podman/pods/README.md` — agent environments are supported (`podman_socket` and the build floor, the four agent refusal codes); an *Accepted risk on an agent environment* section; version 2026.12.02; agent rows in the troubleshooting table; quadlets no longer listed as missing.
- `podman/README.md` — links the quadlets page instead of saying quadlets are not supported.

## 2026-12-04 18:10 — McHarbor 2026.12.01 — Multi-platform build contexts across an active/active cluster

### Added
- `settings/system/high-availability/active-active.md` — *Multi-platform build contexts* section and the `GET /api/internal/node/build-context/{transferId}` hop row.

### Changed
- `settings/system/high-availability/active-active.md` — "What is still per node" no longer lists build contexts.
- `builds/README.md` — the active/active line describes the shared token and the relay hop instead of the per-node limit.

## 2026-12-04 16:51 — McHarbor 2026.12.01 — Multi-platform builds and stored registry logins for system containers

Time is the previous entry plus one minute: no clock was available when this was written.

### Added
- `builds/README.md` — *Multi-platform builds*: up to eight platforms, push required, builder requirements (host buildx, agent 2026.12.01 build 202612041711 or later), the context transfer route, base-image logins tied to the creator's `registry.view`, reserved build-argument names, and the active/active limit.
- `system-containers/oci-images/README.md` — *Stored registry logins*: `oci.registryId`, `registry.view` instead of `secrets.reveal`, the `err.ct.oci_registry_*` refusals, the `registry.credentials.use` audit row, and **New container from this image**.

### Changed
- `builds/README.md`, `builds/troubleshooting.md` — the platform field and its refusal text, and the CLI row (`build set --platforms`, PLATFORMS column).
- `cli/README.md` — the image builds row names `--platforms`.
- `settings/system/high-availability/active-active.md` — "What is still per node" lists multi-platform build contexts.
- Not edited: `plugins/communication/*` pages for Jira Service Management, ServiceNow and TOPdesk, and `podman/README.md` (written by the plugin tracks).

## 2026-12-04 16:50 — McHarbor 2026.12.01 — Policy evaluation order and unattended runs

### Changed
- `screens/security/policies/README.md` — the evaluation order (priority, then deny before allow at equal priority, then name) and a new Unattended runs section: runbook automation, scheduled GitOps backups, build redeploys and config apply obey deny policies and fail closed on policies that read `request`.

## 2026-12-04 16:30 — McHarbor 2026.12.01 — OpenText Service Management channel plugin

### Added
- `plugins/communication/opentext-service-management/README.md` — the `comm-opentext-sm` plugin: Case Exchange REST with an integration user, session-token login and single re-login, `ExternalId` lookback dedup, the severity and status tables, the Integration Studio webhook with its static secret header, and a what-goes-wrong table.

### Changed
- `plugins/communication/README.md`, `plugins/catalog.md`, `plugins/compatibility.md` — list OpenText Service Management.

## 2026-12-04 15:50 — McHarbor 2026.12.01 — Freshservice channel plugin

### Added
- `plugins/communication/freshservice/README.md`, `configuration.md`, `troubleshooting.md` — the `comm-freshservice` plugin: API v2 with API-key Basic auth, tag or custom-field correlation, the Workflow Automator webhook recipe, the shared rate-limit behaviour and `channels.use_comm_freshservice`.

### Changed
- `plugins/communication/README.md`, `plugins/catalog.md`, `plugins/compatibility.md` — list Freshservice.

## 2026-12-04 14:13 — McHarbor 2026.12.01 — SPDX per build; policy editor grant rule; unattended request attributes

### Added
- `screens/security/policies/README.md` — *You cannot grant what you do not hold*: the editor refuses a save, enable or delete with 403 `err.rbac.policy_grant_not_held` naming the missing key.

### Changed
- `builds/README.md` — each push also stores an SPDX 2.3 SBOM made by the digest-pinned Syft image on the builder (offline, no capabilities, no mounts); `spdxSbomId` / `spdxSbomError`, the history's download links and the CLI's SPDX column.
- `config-as-code/git-source.md` — an automatic apply treats request attributes as unknown: a deny that reads `request` applies, an allow that reads it never grants.
- `config-as-code/abac-policies.md` — the widening rule now names the policy editor as applying it too.

## 2026-12-04 14:09 — McHarbor 2026.12.01 — Status-page changes reach every cluster node

### Changed
- `status-pages/README.md` — the hostname table and rendered pages are now dropped on every node of an active/active cluster at once, over `POST /api/internal/node/cluster-event`; a node that misses it catches up after its own 15 seconds.
- `settings/system/high-availability/active-active.md` — the hop table lists `POST /api/internal/node/cluster-event`.

## 2026-12-04 12:31 — McHarbor 2026.12.01 — Wave 3: plugin approvals, agent moves, environment-aware gates

Time is the previous entry plus one minute: no clock was available when this was written.

### Changed
- `screens/security/governance/approvals.md` — new "Plugin actions" section: `plugin:<permission key>` categories, how the rule builder labels them, the `unknown_plugin_permission` refusal and the `mcharbor approvals` commands.
- `settings/system/high-availability/active-active.md` — guest consoles (VNC, serial, SPICE) and agent log follow now recover from a move; new "Limits on relay links" section (10-minute idle close, 256 links held, 1,024 relays served, shared agent update attempts, migration 166).
- `gitops/stack-git-backup/README.md` — the plan actions follow the plan's environment, read from the `environments` map of `GET /api/auth/me/permissions`.
- `cli/README.md` — already lists `approvals categories` and `approvals rules`; not edited here.

## 2026-12-04 12:30 — McHarbor 2026.12.01 — Catalog trust: checks before signing

### Changed
- `plugins/catalog-trust/README.md` — publisher tasks: the publish guard that runs before the index is signed (trust anchor, seeded snapshot, unbuilt entries, rebuilt rows), `--rebuilt`, `--root-pubkey`, `--first-signed-publish`, the first pin, the Release workflow's `allow_unpinned`, and the refresh after Prod and Prerelease runs.

## 2026-12-04 10:08 — McHarbor 2026.12.01 — Plugin SBOMs and catalog trust

### Added
- `plugins/sbom/README.md` — the SPDX SBOM published beside each plugin release: the files and index fields, how the package hash is bound inside it, how the build writes and signs it, the five `sbom_state` values the Store shows, and `mcharbor plugin sbom`.
- `plugins/catalog-trust/README.md` — how a host verifies the catalog index against signed root, snapshot and timestamp metadata: the keys, the checks, the six refusal reasons and their messages, the rollout table, and the publisher commands.

### Changed
- `cli/README.md` — the Plugins and apps row adds `plugin sbom <slug> [--version V] [--verify]` and `plugin catalog trust`.
- `plugins/README.md` — index entries for the two new pages.
- `how-to/plugin/packaging.md` — the output folder listing names the SBOM and its signature.

## 2026-12-03 22:44 — McHarbor 2026.12.01 — Host modules: how one is built, and the scaffolder

### Added
- `development/modules/README.md` — building a host module: `mcharbor module dev new`, the backend files, registration and boot order, contracts and the event bus, module-owned permissions, codes and migrations, the frontend `module.ts`, and the checks.

### Changed
- `development/README.md` — index entry for the module page.
- `cli/README.md` — the Modules row adds `module dev new <name>` (local, no permission key) and the host-supplied keys that `module list` prints (`--supplied`).

## 2026-12-03 22:30 — McHarbor 2026.12.01 — Plugin hook subscription

### Added
- `development/contracts/capabilities.md` — the `hook-subscriber` kind: the `SubscribeHooks` interface, the six bus events and their JSON keys, and the delivery bounds.

## 2026-12-03 21:45 — McHarbor 2026.12.01 — Open-work wave A: webhook contract, scoped plans, mounts, Git proxy, build outcomes

### Added
- `settings/updates/containers/README.md` — **Scoping a webhook** (policies and environments, `PUT /api/updates/webhooks/{webhookId}/scope`, `container_update.webhook_scope`) and the delivery freshness window.
- `gitops/stack-git-backup/README.md` — **Plans for one environment**: gating on that environment, immutable scope, the owner re-check on scheduled runs.
- `observability/capacity/README.md` — the `mount` subject, the same-disk rule and the 24-hour stale rule.
- `terraform/resources.md` — `mcharbor_vm_balancing_group`.

### Changed
- `settings/updates/containers/README.md`, `reference.md` — **breaking for `generic` senders:** `X-Mcharbor-Timestamp` is required and signed as `<timestamp>.<body>`; `X-Delivery-Id` is ignored; a delivery older than 12 hours is refused with 400.
- `builds/README.md` — Git fetch through a proxy (resolve once, tunnel to the checked IP, proxy address checked), the `creator_unavailable` redeploy outcome and the history dialog.
- `reporting/integrations/README.md` — `int_build_runs` gains `sbom_id`, `sbom_status` and `redeploys`.
- `agents/releases/README.md` — `build-agent.sh --image` / `AGENT_IMAGE_REF`, the `agent_image_digest` input of `catalog.yml`, and the fallback warning.

## 2026-12-03 17:52 — McHarbor 2026.12.01 — Environment public host for service links

### Added
- `screens/environments/fields.md` — the Public host field of the edit dialog: format, error, route and permission.

### Changed
- `service-links/README.md` — `{{host}}` resolves to the environment's Public host before the browser host; the CLI reads it too.
- `cli/README.md` — `links list` falls back to the environment's Public host when `--host` is not given.

## 2026-12-03 16:40 — McHarbor 2026.12.01 — Open-work roadmap: builds, GitOps, config as code, updates, SBOM, CLI

### Added
- `config-as-code/git-source.md` — reading the bundle from a Git repository folder, propose/apply modes, the owner, pinned commits, what always waits for review.
- `config-as-code/abac-policies.md` — the ABAC policy kind: widening acceptance, keys the importer must hold, deny policies never pruned, plugin policies.
- `config-as-code/workflows.md` — the workflow kind and `${secret:…}` references.

### Changed
- `builds/README.md` — webhook replay refusal, the pushed commit, SBOM per run, redeploying stacks that use the image (`stacks.manage` re-check).
- `gitops/ssh-keys/README.md`, `gitops/writeback/README.md` — API token and key passphrase for SSH-key repositories; forge calls follow the Git egress rules; pipeline-owned stacks are not auto-linked.
- `gitops/stack-git-backup/README.md` — run history; plans span every environment.
- `config-as-code/README.md` — the Git source and the two new kinds.
- `settings/updates/containers/README.md`, `reference.md` — registry webhooks, pull-triggered checks, replay window, `inbound webhook:` exemption.
- `compliance/cis-docker-benchmark/README.md` — control 6.3 (SBOM stored for every running image); 39 controls, 32 mechanical.
- `sbom/README.md` — retention, the compliance control and the Generate SBOM node.
- `workflows/README.md`, `workflows/nodes/README.md`, `workflows/nodes/actions/README.md` — the `generate-sbom` node.
- `incidents/behaviour.md` — the capacity detector reads the metrics retention window, not 14 days.
- `development/contracts/capabilities.md`, `ingress/README.md` — the `service-link-source` capability and ingress launcher links.
- `cli/README.md` — `host service --self`, `host reboot`, `support diagnostics` leftovers, `build set --redeploy-stacks`, `container updates webhook`, `config git`, `gitops repo` token/passphrase flags, `backup stack-git runs`, `links list` plugin sources.

## 2026-12-03 16:24 — McHarbor 2026.12.01 — LXC OCI source, detected init and CPU imbalance row

### Changed
- `system-containers/oci-images/README.md` — the `su` fallback for a non-root image user, the create warnings panel, and the new Source image and Image digest facts.
- `system-containers/README.md` — the Detected init fact on the overview.
- `virtual-machines/balancing/README.md` — the Capacity facet now carries `imbalance_cpu` beside `imbalance`; Terraform and a dedicated report type are stated as not built.

## 2026-12-03 16:05 — McHarbor 2026.12.01 — Per-mount disk stats and the agent pool registry

### Added
- `settings/monitoring/alerts/reference.md` — the **One subject per mount** section: which mounts `host_fs_percent` reports, the mount subject's context fields, and what "used" means per filesystem type.
- `agents/protocol/README.md` — `mounts[]` on `host_stats_response`, and **The pool registry** section: `pool_register_request`, the persisted registry, `pool_unknown` and the agent floor.

### Changed
- `development/contracts/agent-rpc/README.md` — the ceiling counts (74 sendable, 6 observable), the host-raised `agent_connected` frame, and guest replies returned beside the error.
- `cli/README.md` — the Capacity row lists `capacity mounts`.

## 2026-12-03 15:30 — McHarbor 2026.12.01 — Reporting operations sources and export integrity

### Added
- `reporting/configuration.md` — the **Export integrity marker** section: the SHA-256 content digest in PDF and Word exports and how to verify it.
- `reporting/integrations/README.md` — the **Operations sources** section: `int_debug_leftovers`, `int_update_history`, `int_previews`, `int_promotions`, the `trigger` field of `runbook_runs`, and the update-posture and SBOM facet rows.

### Changed
- `reporting/facets/README.md` — inventory rows carry packages and detail; the host-feature platforms (`update-posture`, `sbom`) are listed.
- `compliance/evidence-integrity/README.md` — notes that report exports carry a keyless content digest.

## 2026-12-03 10:01 — McHarbor 2026.12.01 — SSH-key Git repositories

### Added
- `gitops/ssh-keys/README.md` — deploy-key authentication, pinned host keys and their accepted format, Fetch host key (`POST /api/git/fetch-host-key`, `git.manage`), the SSH network rules, the `err.git.ssh_*` refusals, write-back limits, CLI.

### Changed
- `gitops/README.md` — links the new page.
- `gitops/writeback/README.md` — SSH-key repositories now push over SSH; what pull-request mode does without a token.
- `cli/README.md` — Commands table row for `gitops repo list|create|update|fetch-host-key`, with permission keys.

## 2026-12-03 09:43 — McHarbor 2026.12.01 — Backup archive format v2

### Changed
- `settings/integrations/storage/README.md` — new *Archive format* section: the v2 envelope, what v1 and v2 each detect, agent compatibility, and the `err.backup_archive.tampered` / `err.backup_archive.truncated` refusals.

## 2026-12-03 09:05 — McHarbor 2026.12.01 — In-app notification items

### Added
- `settings/general/notifications/items/README.md` — the per-item policy (On, Users may change), how a user's choice combines with it, and that hiding is applied on read.

### Changed
- `settings/general/notifications/README.md` — links the new page in the folder table.
- `screens/notifications/README.md` — says the list is filtered by the policy and the account's own choices.
- `screens/profile/README.md` — the Notifications tab holds per-item switches for your own bell.
- `cli/README.md` — Commands table row for `settings notifications policy|prefs`, with permission keys.

## 2026-12-03 07:40 — McHarbor 2026.12.01 — Ingress CLI commands

### Changed
- `ingress/README.md` — the Command line section lists `ingress route list|add|rm`, `cert list` and `controller status|reload` with their permission keys.

## 2026-12-03 06:20 — McHarbor 2026.12.01 — Config-as-code plan warnings and env-scoped callers

### Changed
- `config-as-code/README.md` — kind visibility is decided per environment by RBAC, and the plan warns about secret references no vault secret answers.

## 2026-12-03 06:05 — McHarbor 2026.12.01 — Alert rule CLI commands

### Changed
- `cli/README.md` — Commands table rows for `alert list|get|set-threshold|enable|disable|delete|test|history`, with their permission keys.

## 2026-12-03 05:40 — McHarbor 2026.12.01 — Merge the write-back pull request

### Changed
- `gitops/writeback/README.md` — the merge route, its refusal codes and audit action, the Git tab button, `mcharbor stack pr merge`, and a note that SSH-key repositories stay refused.
- `cli/README.md` — `stack pr merge` in the Stack Git writeback row.

## 2026-12-02 23:15 — McHarbor 2026.12.01 — Podman follow-ups

### Changed
- `podman/README.md` — runtime selector in the dialogs, agent runtime detection on connect, explicit `auto` on update, the compose preflight and its code, the report inventory, and the Podman 6.2.1 verification.

## 2026-12-02 23:05 — McHarbor 2026.12.01 — MCP approvals are browser-only

### Changed
- `mcp-server/README.md` — the session-only routes refuse every API key, `login --device` keys included; the CLI
  section now lists only `mcp config` and `mcp status`, and says `on`, `off`, `actions`, `approve` and `deny` exit 4
  with a pointer to Settings → AI → MCP server.
- `cli/README.md` — the MCP endpoint row matches: `status` and `config` only, the hidden subcommands explained.

## 2026-12-02 23:02 — McHarbor 2026.12.01 — documentation fact-check

### Changed
- `builds/README.md` — the Dockerfile path is relative to the context path, and a missing file's message is named.
- `incidents/explain/README.md` — evidence labels match the panel (Container state, Recent changes, Open incident).
- `gitops/writeback/README.md` — the withheld-credentials and pushed-but-no-pull-request messages are toasts, not tab text; GitHub detection also covers subdomains of github.com.
- `gitops/stack-git-backup/README.md` — the missing-repository refusal (`err.gitops.writeback.repo_not_found`) joins the error table.
- `system-containers/oci-images/README.md` — the `err.ct.vault_secret_not_found` message is quoted as shipped, and the `err.ct.vault_denied` message is added.
- `reporting/integrations/README.md` — configuration-as-code runs are read from `GET /api/config-sync/runs` under `config_sync.view`, not from the audit trail under `audit.view`; applied is created plus changed plus deleted; the field list gains `created`, `changed`, `deleted`.
- `config-as-code/README.md` — `GET /api/config-sync/runs` added to the routes table.
- `status-pages/README.md` — the "uptime report is not built" note is replaced by the Status page uptime section of the Availability report.

## 2026-12-02 23:00 — McHarbor 2026.12.01 — Status page domain follow-ups

### Changed
- `status-pages/README.md` — the **Check DNS** action and `GET /api/status-pages/hostname-check`, and the 15-second hostname table delay across cluster nodes.
- `ingress/README.md` — the `managedBy` ownership marker: a hostname release removes only routes the hostname provider created.
- `plugins/catalog.md`, `plugins/README.md` — Ingress and TLS added to the add-on table, plugin count 62.
- `plugins/addons.md`, `README.md` — the add-on sections are no longer counted as six.

## 2026-12-02 22:11 — McHarbor 2026.12.01 — Full documentation set for the release

### Added
- `builds/README.md`, `builds/troubleshooting.md` — image builds from Git.
- `sbom/README.md` — SBOM per image and fleet search.
- `config-as-code/README.md` — export, plan and apply of the instance configuration.
- `mcp-server/README.md` — the MCP endpoint, held actions and approvals.
- `incidents/explain/README.md` — Explain with AI.
- `screens/containers/convert-to-compose/README.md` — converting a running container to Compose.
- `service-links/README.md` — service link labels, Open buttons, Apps group, My apps widget.
- `ingress/README.md` — the Ingress and TLS plugin and its hostname provider.
- `gitops/writeback/README.md` — two-way GitOps write-back.
- `gitops/stack-git-backup/README.md` — stack configuration backup to Git, including its network policy
  (the backup and restore clones use the Git egress guard).
- `virtual-machines/balancing/README.md` — VM load balancing.
- `system-containers/oci-images/README.md` — system containers from OCI images.
- `reporting/integrations/README.md` — the report sources added for the new areas.

### Changed
- `README.md` — index entries for Builds, SBOM, Configuration as code, MCP server, Service links, Ingress and TLS.
- `settings/updates/containers/README.md`, `reference.md` — the update runner, gates, history; strategy table corrected.
- `maintenance/README.md` — history, window drain, restore, errors, CLI.
- `status-pages/README.md` — environment access, publish audit, caching and rate limit, routes and errors.
- `podman/README.md` — socket search order, detection, capability notes; connection-test description corrected.
- `gitops/README.md`, `backup/README.md`, `settings/README.md`, `settings/system/README.md`, `settings/integrations/ai/README.md`, `incidents/README.md`, `screens/containers/README.md`, `virtual-machines/README.md`, `system-containers/README.md`, `plugins/addons.md`, `reporting/README.md`, `reporting/reports/README.md`, `reporting/troubleshooting.md` — links and short additions for the pages above.
- `screens/dashboard/README.md`, `screens/environments/README.md`, `screens/environments/fields.md`, `api/endpoints/environments.md`, `api/endpoints/monitoring.md` — Site map and My apps widgets, environment location, acknowledge route.
- `oncall/README.md`, `oncall/install.md`, `oncall/push.md` — install guide, saved instances, Acknowledge action.

## 2026-12-02 22:10 — McHarbor 2026.12.01 — Status page custom domain

### Added
- `status-pages/README.md` — Custom domain section: the dialog, what a custom hostname serves, routes and permissions.
- `development/contracts/capabilities.md` — the `hostname-provider` kind and its three routes.

### Changed
- `status-pages/README.md` — permission table, CLI line, and the not-built list.
- `cli/README.md` — `status-page domain set` and `domain clear`.

## 2026-12-02 21:50 — McHarbor 2026.12.01 — Podman compatibility

### Added
- `podman/README.md` — Podman environments: sockets, runtime detection, disabled features, compose caveats.

### Changed
- `cli/README.md` — `env list/get` show the runtime.

## 2026-12-02 20:30 — McHarbor 2026.12.01 — Maintenance drain restore

### Changed
- `maintenance/README.md` — the `maintenance-drain` capability takes an optional `restore` route called when maintenance ends; the Swarm node is set back to active only when McHarbor drained it.

## 2026-12-02 20:30 — McHarbor 2026.12.01 — Maintenance mode per environment

### Added
- `maintenance/README.md` — what maintenance mode pauses, timed and scheduled windows, the drain and the `maintenance-drain` plugin capability, the ITSM change ticket, `environments.maintenance`, routes and audit actions.

### Changed
- `cli/README.md` — the Maintenance mode row for `env maintenance on|off|show|list|plan`.

## 2026-12-02 20:15 — McHarbor 2026.12.01 — Status pages

### Added
- `status-pages/README.md` — public status pages: fields, what visitors see, the public route and its limits, permissions.
- `cli/README.md` — `status-page list|publish|unpublish` row.
- `README.md` — index entry for Status pages.

## 2026-11-27 10:31 — McHarbor 2026.11.03 — Plugin packaging keeps the host's module graph

### Changed
- `how-to/plugin/abi-and-libc.md` — the packager rule covers every module in the host's module graph, transitive ones included, with the `addon-kubernetes` `golang.org/x/term` case that broke it; held modules are recorded at the host's version, and a plugin-only dependency that raises a host-linked module needs a host upgrade.

## 2026-11-27 02:05 — McHarbor 2026.11.03 — Kept backup archives under the temp location

### Changed
- `backup/screen/fields.md` — **Keep a copy on this server** says it was switched off once on older plans; the "server copy folder" is `<temp root>/mcharbor-archives/<run>/` when a temp location is set and `<DATA_DIR>/backups/containers/<run>/` otherwise, uploads land there too, and older copies stay readable where they are.
- `getting-started/configuration/README.md` — "Backup temporary files" says kept archives live under the temp location once one is set, that a retired root stays listed while it holds kept archives, that the sweep never removes `mcharbor-archives`, and that a fetched copy is read only from a 0700 folder McHarbor owns.
- `settings/system/support/state-inventory.md` — the container backups row names `mcharbor-archives` under the temp root.

## 2026-11-26 17:06 — McHarbor 2026.11.03 — Fetched-back backup archive staging

### Changed
- `getting-started/configuration/README.md` — the Cleanup paragraph lists the `mcharbor-fetch-` prefix, and a new "Fetched-back archives" paragraph says where a fetched archive is staged, when it is reused, when the sweep removes it and that it is left alone while in use.

## 2026-11-19 19:39 — McHarbor 2026.11.03 — Backup archives off the system disk

### Changed
- `backup/screen/fields.md` — **Keep a copy on this server** is off by default for a new plan; the section under the table now says the archive is built in the run's temp folder and where it ends up (nowhere on the server, the managed path, or deleted), that one-off runs follow the off default, that a failed run's archive is removed after seven days, and what the hourly sweep clears from `backups/containers`.
- `getting-started/configuration/README.md` — "Backup temporary files" says the archive is built in the run folder, so the temp root needs room for a whole archive; the Cleanup paragraph adds the server-copy sweep.
- `settings/system/support/state-inventory.md` — the `backups/containers/` row names what clears it besides retention.
- `screens/environments/troubleshooting.md` — leftover agent backup partials are removed after an hour, at startup and hourly, not after ten minutes.
- `getting-started/changelog/README.md` — the 2026.11.03 summary covers the system-disk fix and the new default.

## 2026-11-11 22:55 — McHarbor 2026.11.03 — Large upload on agent environments

### Changed
- `getting-started/changelog/README.md` — the 2026.11.03 summary notes that uploads over 8 MiB into a container on a remote-agent environment no longer fail with HTTP 500, that a failed upload shows the server's reason, and that every plugin is rebuilt again.

## 2026-11-09 12:39 — McHarbor 2026.11.03 — Containers page re-login fix

### Changed
- `getting-started/changelog/README.md` — the 2026.11.03 summary notes that the Containers page no longer fails with "Too many re-renders" after logging in again or when the container list cannot be loaded.

## 2026-11-09 03:13 — McHarbor 2026.11.03 — Release 2026.11.03

### Changed
- `getting-started/changelog/README.md` — 2026.11.03 is the current release (backup temp location and cleanup, every plugin rebuilt for 2026.11.03), with its release-history row.
- `getting-started/deployment/compatibility.md` — current release and bundled agent version are 2026.11.03.

## 2026-11-09 01:50 — McHarbor 2026.11.02 — Backup temp cleanup wording

### Changed
- `getting-started/configuration/README.md` — the Cleanup paragraph now gives the one-hour age rule for the hourly sweep only, states what manual cleanup removes with and without a running backup, and advises an access-restricted or encrypted volume for the temp folder.

## 2026-11-09 01:10 — McHarbor 2026.11.02 — Backup temp location

### Added
- `getting-started/configuration/README.md` — a "Backup temporary files" section: `MCHARBOR_BACKUP_TEMP_DIR`, the resolution order, validation, cleanup scope, the `backups.manage` global grant and the sandbox pointer.

### Changed
- `getting-started/installation/native-linux.md` — section 8 item 3 covers a backup temp location outside `/var/lib/mcharbor`, with the `backup-temp.conf` drop-in.

## 2026-11-07 19:50 — McHarbor 2026.11.02 — Release 2026.11.02

### Changed
- `getting-started/changelog/README.md` — the 2026.11.02 section, what its upgrade asks of an operator, and its row in the release history.
- `getting-started/deployment/compatibility.md` — the current release and the bundled agent version are 2026.11.02.
- `settings/updates/prerelease-channels/README.md`, `how-to/plugin/packaging.md`, `cli/README.md` — the example prerelease is now `2026.11.03-rc.1`, because 2026.11.02 is final.

## 2026-11-07 07:10 — McHarbor 2026.11.01 — Prerelease channels

### Added
- `settings/updates/prerelease-channels/README.md` — the five switches and the per-plugin override with their keys,
  what a prerelease host does, returning a plugin or an agent to stable, pins, the CLI commands and what fails.

### Changed
- `settings/updates/README.md` — a row and a pointer for the new page.
- `settings/updates/mcharbor/reference.md` — the two McHarbor prerelease options and the explicit-version rule.
- `settings/updates/agents/reference.md` — the two agent options, the return and pin routes with both keys, and a pinned-agent row.
- `how-to/plugin/packaging.md` — the floor grammar with a `-` suffix and catalog format v2.

## 2026-11-07 03:40 — McHarbor 2026.11.01 — Prerelease channels, review fixes

### Changed
- `settings/updates/prerelease-channels/README.md` — the **Offer plugin prereleases** key is `updates.manage`, **Release pin** is named where it is, a started agent return is read from the inventory, `agent pins` is listed, and the catalog sentence follows `prerelease_versions[]`.
- `settings/updates/README.md` — the intro no longer counts sections, and a short section says a plain-http proxy that rewrites `Host`, or a UI on a sibling host, needs its origin in `ALLOWED_ORIGINS`.
- `settings/updates/mcharbor/reference.md` — a stable native host names the offered prerelease version too.
- `cli/README.md` — `agent pins`, and the started wording of `agent return`.
- `how-to/plugin/packaging.md` — `prerelease_versions[]` replaces the two-entry `versions[]`, and the tree-version floor rule is gone.

## 2026-11-06 20:53 — McHarbor 2026.11.01 — Plugin minimum version

### Changed

- `how-to/plugin/abi-and-libc.md` — `built_for` replaced by `min_mcharbor`: what the floor checks,
  what still forces a rebuild, when to raise the floor, and what a boot now reinstalls.
- `how-to/plugin/packaging.md` — pointer renamed to `min_mcharbor`.

## 2026-11-06 07:18 — McHarbor 2026.11.01 — Agent image repository

### Changed
- `settings/updates/agents/reference.md` — **Image repository** takes a Docker repository, not a URL, and says what happens to a URL.

## 2026-11-05 03:27 — McHarbor 2026.11.01 — Native installs update themselves

### Changed
- `settings/updates/mcharbor/README.md` — a native install's **Update now** and automatic install: the package
  per kind, the `SHA256SUMS` check, the `mcharbor-native-update-*` unit, where the log is, and when it is not offered.
- `settings/updates/mcharbor/reference.md` — the native confirm text and two troubleshooting rows.
- `getting-started/installation/native-linux.md` — Upgrading starts with **Update now**.

## 2026-11-05 02:51 — McHarbor 2026.11.01 — Container backups without a server copy

### Changed
- `backup/screen/fields.md` — the **Keep a copy on this server** plan field, where McHarbor keeps its own
  archive copy, what happens when it is off, and how restore, download and migration fetch it back.
- `getting-started/changelog/README.md` — the 2026.11.01 summary and history row mention the option.
- `api/endpoints/backups.md` — `keepLocalCopy` on plan create and update.

## 2026-11-05 01:04 — McHarbor 2026.11.01 — Catalogs on GitHub, agent backup temp

### Changed
- `getting-started/changelog/README.md` — 2026.11.01 is the current release, with what an upgrade asks
  (outbound HTTPS to `raw.githubusercontent.com`, agent update, room for backup temp) and a history row.
- `getting-started/deployment/compatibility.md` — current release and bundled agent version 2026.11.01.
- `agents/releases/README.md`, `agents/releases/mirror-contract.md`, `settings/updates/agents/reference.md` —
  the default agent source is the McHarbor-Catalog repository's `Agents/index.json`; development builds are
  published by committing `agents/catalog/` to its `Agents/` folder.
- `settings/integrations/catalogs/README.md` — the built-in app and plugin catalog URLs.
- `compute-foundation/image-catalog.md` — the official VM image catalog URL, and that `mnt/compute-catalog/`
  is committed and published by the Catalog workflow rather than uploaded.
- `how-to/apps/README.md` — publishing `apps/index.json` through the Catalog workflow.
- `how-to/plugin/packaging.md`, `how-to/plugin/abi-and-libc.md`,
  `getting-started/installation/native-linux.md` — plugin catalog and download URLs on GitHub.

## 2026-10-22 21:06 — McHarbor 2026.10.02 — Disk-full detection

### Added

- `settings/monitoring/alerts/README.md` — a **When the disk is full** section: the three default
  rules, which channels they reach, and the order in which a firing alert is delivered and saved.
- `settings/monitoring/alerts/reference.md` — a **Host disk conditions** section for
  `host_fs_percent`, `host_fs_stale`, the `docker_disk` fallback and the `capacity_days` red line,
  and troubleshooting rows for a missing disk reading.
- `api/endpoints/host.md` — `GET /api/metrics/host/fs`, gated by `host.view`.
- `agents/troubleshooting/README.md` — a **Disk** section: the agent's startup sweep of temporary
  archives.
- `screens/environments/troubleshooting.md` — rows for a disk reading that is missing and for the
  backup-archive sweep at McHarbor startup.

### Changed

- `screens/environments/README.md` — the card view's host disk status and the **Host filesystem**
  panel on the Host tab.
- `screens/dashboard/README.md` — the estate summary's host disk segments, which appear only when
  their count is not zero.

## 2026-10-22 01:58 — McHarbor 2026.10.01 — Update check compares the build

### Changed

- `settings/updates/mcharbor/README.md` — a **What counts as a new release** section: version
  then build, the release's `BUILD` file, the version-only fallback, and the
  `<version>+<build>` label the banner, notification and automatic install use.
- `settings/updates/mcharbor/reference.md` — a troubleshooting row for a rebuild that is not
  offered.
- `api/endpoints/system.md` — the cached-check paragraph names `currentBuild` and
  `latestBuild` and when `updateAvailable` is true.

## 2026-10-21 23:30 — McHarbor 2026.10.01 — Destination checks in the SMTP, LDAP, syslog and Samba plugins

### Changed

- `plugins/communication/smtp/configuration.md`, `plugins/identity/ldap/configuration.md`,
  `plugins/logging/syslog/configuration.md`, `plugins/storage/samba/configuration.md` — a
  **Destination rules** section: the refused addresses, the embedded-IPv4 forms, loopback and
  private ranges allowed, Unix sockets refused, and the error text.
- The four matching `troubleshooting.md` pages — a row for "the ... address is not an allowed
  destination".
- `plugins/identity/ldap/configuration.md` — the `url` field notes that `ldapi://` is refused.

## 2026-10-21 23:23 — McHarbor 2026.10.01 — Outbound fetch checks and SQL Query node isolation

### Changed

- `workflows/nodes/utility/README.md` — **SQL Query**: the five readable tables, what is
  refused (writes, several statements, other schemas, virtual tables, `json_each` and other
  table-valued functions), the fixed refusal messages, the 200-row and 5-second limits, and the
  keys `workflows.manage` and `workflows.run`.
- `kubernetes/configuration.md` — **Connection checks**: embedded-IPv4 forms (NAT64, 6to4,
  Teredo, ISATAP) are refused, and cluster connections ignore `HTTP_PROXY` and `HTTPS_PROXY`.
- `kubernetes/troubleshooting.md` — the metadata row names the embedded forms; a row for clusters
  that became unreachable behind a proxy.
- `compute-foundation/image-catalog.md` — **How the catalog and the downloads are fetched**:
  refused addresses, https-only redirects, no proxy, and loopback refused on the agent.
- `settings/integrations/catalogs/README.md` — **Which addresses McHarbor will fetch from**:
  what catalog fetches refuse and allow, redirects and proxies.
- `settings/integrations/catalogs/reference.md` — symptom rows for a catalog on loopback and for
  an `https` to `http` redirect.
- `plugins/communication/alertmanager-webhook/README.md`, `troubleshooting.md` — embedded-IPv4
  forms and the extra metadata addresses are refused.

## 2026-10-21 14:06 — McHarbor 2026.10.01 — Kubernetes credential rules

### Changed

- `kubernetes/configuration.md` — **Cluster credentials**: the kubeconfig fields refused on save
  and when stored, the connection checks (`/version`, refused link-local and metadata
  addresses, the five-minute check), and how to convert a kubeconfig to inline data.
- `kubernetes/troubleshooting.md` — symptom rows for a refused save, `credentials_refused`,
  `api_unverified` and a metadata address; a **Reason codes** table with the dashboard titles.
- `kubernetes/README.md` — the refusal in **How it works**; the plugin version and host range
  now read `2026.10.01` and `>=2026.10.01`, matching `plugin.yaml`.

## 2026-10-16 15:29 — McHarbor 2026.10.01 — Frontend lint and format on Vite+

### Added

- `development/frontend/tooling.md` — the Vite+ lint and format setup: the commands, where the
  Oxlint and oxfmt configuration lives, the rule set, exceptions and their directive form, the
  out-of-tree trees, the hooks and CI step, and what goes wrong.

### Changed

- `development/frontend/README.md` — a **Lint and format** row in the page index; the component
  size limit is 300 lines; step 10 adds `npm run format:check`.
- `development/frontend/components.md` — **What the linter enforces** names Oxlint and
  `lint/config.ts` instead of `eslint.config.js`, the 300-line limit, the React Compiler,
  `jsx-a11y` and floating-promise rules, and the `mcharbor/no-restricted-syntax` directive form.
- `development/frontend/layout.md` — module boundaries are enforced by
  `mcharbor/module-boundaries` and `no-restricted-imports`, not ESLint's `boundaries`.

## 2026-10-12 13:17 — McHarbor 2026.10.01 — Agent builds kept, backup relink on recreate, network Edit

### Changed

- `agents/releases/README.md` — **Builds**: each build is stored on its own; a download you start
  becomes the target and keeps the previous one; a failed download marks only its own row. The
  table, its actions (now naming the build), **Releases to keep**, the routes' `?build=` /
  `build` parameters, the CLI examples and three troubleshooting rows follow.
- `settings/updates/agents/README.md` — the **Agent releases** bullet: one row per build, the
  download sets the target, the agents table re-checks on a target change.
- `settings/updates/agents/reference.md` — **Releases to keep** counts builds; the target is set
  per build; a row for going back to the previous build.
- `cli/README.md` — the Agent releases row: `--build` on `target` and `delete`, and `pull` making
  the download the target.
- `api/endpoints/backups.md` — plans and runs follow a recreated container on Docker events;
  `relink-all` is the fallback for environments without **Track container events**.
- `backup/screen/troubleshooting.md` — a row for backups that lose their container after a
  recreate.
- `screens/networks/actions.md` — an **Edit** row.

## 2026-10-07 00:50 — McHarbor 2026.10.01 — Adding an app to the catalog

### Added

- `how-to/apps/README.md` — adding an app to the Store catalog: the spec fields, compose
  template placeholders (and the one-placeholder rule for list items), the generator, the index
  build and its limits, publishing to `https://www.mcharbor.eu/catalog/apps/`, with `hass-otbr`
  as the worked example.

### Changed

- `how-to/README.md` — the new guide in the Guides table.
- `screens/store/troubleshooting.md` — a row for an app with host networking or a device that
  installs but does not work, because McHarbor does not prepare the host.

## 2026-10-06 20:40 — McHarbor 2026.10.01 — Configuration restore, folder restores, healthcheck Test

### Added

- `backup/screen/actions.md` — **Restoring configuration**: the recreate, the dialog's warning,
  and the two-pass restore when the filesystem layer is restored too.
- `screens/containers/actions.md` — a **Test healthcheck** row.

### Changed

- `backup/screen/actions.md` — a ticked folder restores everything beneath it; what
  **Restored items** marks as restored; **Restore from file**'s note on configuration now points
  at the new section.
- `backup/screen/fields.md` — a restore run's size reads "—"; the name is the section's first field.
- `screens/containers/fields.md` — the healthcheck **Test** button under Detail-tab fields.
- `api/endpoints/backups.md` — the restore route's configuration and filesystem behaviour.
- `how-to/plugin/packaging.md` — when the Plugin Store offers **Update**, for local and remote
  catalogs.

## 2026-10-06 03:52 — McHarbor 2026.10.01 — Vault secrets in the VM wizard

### Added

- `development/contracts/host-services.md` — the `Secrets` host handle: `Resolve`, `Release`, the
  `SecretCode()` refusals, and the `secrets.read` token that hands it out.

### Changed

- `virtual-machines/README.md` — the wizard's password and SSH keys from the vault, the
  permission it needs, the one-time copy, and the CLI flags.
- `api/endpoints/secrets.md` — a plugin's use of a secret appears in the impact report as
  **Copied once**.

## 2026-10-06 03:29 — McHarbor 2026.10.01 — Restore from file, agent builds, cloud images

### Added

- `backup/screen/actions.md` — a **Restore from file** section: the two steps (**Read backup**,
  then the usual choices), what a wrong key does, and moving a container to another server.
- `agents/releases/README.md` — **Pinned builds**: what pins a build, what unpins it, and that
  a named build is fetched from its own folder only.
- `compute-foundation/image-catalog.md` — **Publishing the official catalog**: the
  `mnt/compute-catalog/` staging folder and `scripts/compute/build-image-index.mjs`.
- `virtual-machines/troubleshooting.md` — **Checking the cloud-init seed**, plus rows for a
  rejected wizard login and for "never opened its monitor socket".

### Changed

- `api/endpoints/backups.md` — the new `POST /api/containers/{id}/backups/upload`; `restore-upload`
  is described as the one-shot full restore it now is.
- `agents/releases/README.md` — **Check now** keeps the last five builds per version; the pull
  picker, the CLI `--build` flag and `?build=` on the pull route.
- `settings/updates/agents/reference.md` — a row for a release that does not follow a newer build.
- `compute-foundation/image-catalog.md` — the two image sources, with the official one at
  `https://www.mcharbor.eu/catalog/images/index.json`.
- `compute-foundation/host-requirements.md`, `virtual-machines/spice-console/README.md` — SPICE
  is detected by starting QEMU with it; `qemu-system-modules-spice` on Debian and Ubuntu.
- `virtual-machines/README.md` — how the cloud-init seed is delivered, and the `adm`-only account.

## 2026-10-05 20:06 — McHarbor 2026.10.01 — Go crashes on AVX-512 CPUs

### Changed
- `getting-started/installation/native-linux.md` — Troubleshooting item 4: heap-corruption crashes
  on AVX-512 CPUs, the `GODEBUG` setting McHarbor and the agent now start with, the Docker and
  containerd drop-ins, and how to verify them.
- `agents/troubleshooting/README.md` — **Crashes on AVX-512 CPUs** section.

## 2026-10-05 10:01 — McHarbor 2026.10.01 — Install compute packages from the capability panel

### Added
- `compute-foundation/host-requirements.md` — **Installing from the capability panel**: which rows get
  an Install button, the package each means per distribution, the permission, audit, route, CLI
  and agent floor.

### Changed
- `compute-foundation/host-detail.md` — the capability panel points at the Install button.

## 2026-10-05 09:36 — McHarbor 2026.10.01 — Host log order and live refresh

### Changed
- `screens/environments/README.md` — the Console tab's host log names its order toggle and **Live** refresh.

## 2026-10-05 08:46 — McHarbor 2026.10.01 — Native runs as root by default

### Changed
- `getting-started/installation/native-linux.md` — the service runs as root by default; section
  7 is rewritten around it, **Running as the mcharbor account** replaces **Running as root, if
  you choose to**, and Troubleshooting item 3 applies to `--no-run-as-root` installs.
- `getting-started/prerequisites/README.md` — the native paragraph describes both accounts.
- `settings/integrations/storage/reference.md` — the read-only row applies to
  `--no-run-as-root` installs.

## 2026-10-05 08:18 — McHarbor 2026.10.01 — Scanner binaries and running as root

### Added
- `getting-started/installation/native-linux.md` — **Running as root, if you choose to**:
  `--run-as-root` / `MCHARBOR_RUN_AS_ROOT`, the drop-in it writes, and what it changes.

### Changed
- `plugins/scanners/README.md` — **On a native install**: the plugin downloads a pinned,
  checksum-verified binary into its own folder and removes it with the plugin; the manual
  install commands are gone.
- `plugins/scanners/trivy/*`, `plugins/scanners/grype/*` — the **Binary missing** row and the
  README describe the plugin's own download.
- `getting-started/installation/native-linux.md` — Troubleshooting item 3 notes that a root
  install needs no drop-in.

## 2026-10-05 07:41 — McHarbor 2026.10.01 — Native installs: time zone and self-update

### Changed
- `settings/general/general/README.md` — on a native install the time zone follows the host;
  the picker is disabled and a save is refused with reason `native_timezone`.
- `settings/general/general/reference.md` — the native time zone row.
- `settings/updates/mcharbor/README.md` — a native install does not update itself; **Update
  now** is not offered.
- `getting-started/installation/native-linux.md` — Upgrading says what **Settings → Updates →
  McHarbor** does on a native install.

## 2026-10-05 02:54 — McHarbor 2026.10.01 — Native storage paths, agent release builds, editor mounts

### Added
- `getting-started/installation/native-linux.md` — Troubleshooting item 3: a local storage
  location failing with `read-only file system` needs a `ReadWritePaths=` systemd drop-in and
  write access for the `mcharbor` user, with three checks.
- `agents/releases/README.md` — **Builds**: a newer build of a stored version is pulled and
  replaces it while the stored one keeps being served.
- `screens/networks/fields.md` — **IPAM values**, with the refusal each field gives.
- `settings/integrations/catalogs/README.md` — **Adding a catalog** (a duplicate URL is refused)
  and **Plugin icons from a remote catalog**.
- `screens/containers/actions.md` — **Mounts** and **Exposed ports** in the configuration editor.
- `plugins/scanners/README.md` — **On a native install** (installing `trivy` and `grype`) and
  **A fresh install's scanner list**.

### Changed
- `settings/integrations/storage/reference.md` — the native read-only row.
- `agents/releases/README.md`, `settings/updates/agents/reference.md` — a failed check retries
  after 15 minutes and at start-up; notifications are per version and build; the Download action
  names the build; the default source is the mcharbor.eu mirror.
- `settings/updates/agents/README.md` — **Update agents now** needs `environments.manage` and
  reports the queued count; per-agent statuses are listed.
- `screens/networks/fields.md`, `screens/networks/troubleshooting.md` — a native McHarbor lists
  its own host's interfaces; an agent that does not answer is named.
- `settings/integrations/catalogs/README.md` — the built-in catalogs are the two mcharbor.eu
  rows, and the app catalog moved to `/catalog/apps/index.json`.
- `screens/store/troubleshooting.md`, `settings/integrations/catalogs/reference.md` — duplicate
  catalog and remote icon rows.
- `screens/containers/self-protection/README.md` — what counts as McHarbor's own on a native
  install.
- `plugins/scanners/trivy/*`, `plugins/scanners/grype/*` — install-neutral wording, a
  **Binary missing** row, and the native log command.

### Removed
- `settings/updates/agents/reference.md` — the claim that an agent without a data volume claims
  a fresh licence seat; agents claim none.

## 2026-10-04 22:41 — McHarbor 2026.10.01 — Agent builds land in `agents/`

### Changed
- `agents/installation/README.md`, `agents/releases/README.md`,
  `agents/releases/mirror-contract.md`, `cli/README.md`, `development/workflow/README.md` — the
  repository folder that holds built agent binaries and the agent catalog is `agents/` (was
  `agent/`), including `agents/catalog/`.

## 2026-10-04 16:44 — McHarbor 2026.10.01 — Native installs pin the data encryption key

### Changed
- `getting-started/installation/native-linux.md` — the filesystem table lists
  `/etc/mcharbor/encryption-key.env`, and Configuration explains that the installer pins
  `ENCRYPTION_KEY` there (the existing key on an upgrade, a new one on a fresh install).

## 2026-10-04 16:03 — McHarbor 2026.10.01 — A licence seat is an environment

### Changed
- `settings/system/license/README.md` — **Seats** now says a seat is an active environment,
  agent or direct; agents claim no seat and ignore `MCHARBOR_LICENSE_KEY`. The instance-id and
  machine-fingerprint deduplication text is gone with the agent check-in.
- `settings/system/license/reference.md` — the "seats higher than expected" row.
- `agents/prerequisites/README.md`, `agents/operations/README.md` — the licence-seat sections.
- `agents/configuration/README.md`, `getting-started/configuration/README.md` —
  `MCHARBOR_LICENSE_KEY` is documented as ignored on an agent.
- `agents/troubleshooting/README.md`, `how-to/agent/README.md` — the seat-related rows.

### Removed
- `MCHARBOR_LICENSE_SERVER` from the agent variable tables.

## 2026-10-04 10:49 — McHarbor 2026.10.01 — Setup token on a native install

### Changed
- `getting-started/first-run/README.md` — the setup token is read with `docker logs mcharbor`
  (container) or `journalctl -u mcharbor` (native), and the native installers print it when
  they finish; no token printed means an account already exists.
- `getting-started/first-run/troubleshooting.md` — the stale-token fix and the recommended
  order name the native command too.
- `getting-started/installation/native-linux.md` — section 2 shows the `Setup token: …` line
  the installers print and how to read it again after a restart; the "1.1 GB, 61 bundled
  plugins" size claim is replaced, since native artifacts carry no plugins.
- `getting-started/README.md`, `api/conventions/authentication.md` — the token's location
  names the native journal alongside the container log.

## 2026-10-02 12:47 — McHarbor 2026.10.01 — Release changelog

### Changed
- The root `CHANGELOG.md` section `[2026.10.01]` is now the release summary against 2.0.8 —
  Added, Changed (Breaking entries first), Fixed and Security — replacing the per-change record
  that accumulated under that heading.
- `getting-started/changelog/README.md` — the current release is 2026.10.01 (was 3.0.0), with
  its breaking-changes table rebuilt from the root entry and the 3.0.0 history row replaced;
  the Versioning section describes calendar versions, `BUILD`, and the agent sharing the
  app's version; the intro no longer calls the root file function-level detail.
- Every entry stamped `McHarbor 2026.09.01` now reads `McHarbor 2026.10.01`: 2026.09.01 was
  never released, and that work ships as 2026.10.01. Entry bodies are unchanged.

## 2026-10-02 02:34 — McHarbor 2026.10.01 — Credentials at rest, plugin mount guard, i18n authoring

### Changed
- `settings/integrations/snapshots/reference.md` — secret driver fields are encrypted, shown as "Stored - leave empty to keep", and a save for a driver whose plugin is not loaded is refused with `err.plugin.not_installed`.
- `api/endpoints/backups.md` — snapshot-config secrets: `secretsSet` in responses, a blank secret keeps the stored value, the not-installed refusal, and the boot-time encryption of existing rows.
- `backup/screen/troubleshooting.md` — a row for the not-installed refusal.
- `plugins/snapshots/synology/configuration.md`, `plugins/snapshots/truenas/configuration.md` — the secret-field paragraph names `secretsSet` and the edit-form label.
- `api/settings/README.md`, `api/settings/reference.md`, `api/endpoints/settings.md` — `tls_cert`, `tls_key` and `webpush_vapid_private` are refused by the generic write routes (`400 err.protected_target`), with the TLS and push routes named, and the audit diff stores `[redacted]`.
- `api/endpoints/gitops.md` — desired-state `config` and `spec` are encrypted at rest, credential-looking values are masked in responses, and sending the mask back keeps the stored value.
- `getting-started/upgrading/README.md` — a section on the first-start encryption of legacy plaintext credentials: idempotent, skipped without an encryption key, writes refused instead of stored in plaintext.
- `getting-started/configuration/README.md` — the `ENCRYPTION_KEY` row links to that section.
- `api/endpoints/identity.md` — a configuration change is refused with `err.identity.invalid_type` while the provider's plugin is not loaded.
- `development/contracts/search/README.md` — the palette's "search source is unavailable" line, and the plugin-view failure message with Retry, in the failure table.
- `settings/system/about/README.md`, `screens/containers/fields.md` — the About tab and the exec history panel show the server's error with Retry.
- `how-to/plugin/frontend.md`, `development/plugins/developing.md`, `development/plugins/authoring-cli/README.md` — every plugin root is created through `guardedRoot(el)` from `mountGuard.tsx`, and `plugin dev new` scaffolds it.
- `how-to/plugin/isolation-and-families.md` — D-1 notes that each frontend carries its own `mountGuard.tsx`.
- `development/frontend/components.md`, `development/frontend/data-and-state.md`, `development/frontend/README.md` — `PluginMountBoundary`, per-module `queryKeys.ts` factories, and the i18n rule that new keys are translated when authored (no `sync-locales.mjs --write`; `i18n/untranslated` and `i18n/key-unused` findings).

## 2026-10-01 23:08 — McHarbor 2026.10.01 — Search sources fan out per object

### Changed
- `development/contracts/search/README.md` — `fan_out` (one request per item of another list, with the item id as a query parameter and a field on every row), `{field}` placeholders in a link's query, two new failure rows, and the tests that cover it.
- `development/contracts/capabilities.md` — the validation summary names `fan_out` and its exclusivity with `env_scoped`.

## 2026-10-01 22:55 — McHarbor 2026.10.01 — CLI: host OS updates

### Added
- `cli/README.md` — the Commands table gains a Host updates row for `host updates check`, `status`, `apply` and `schedule`, with `--env` or `--self` and the permission keys each route needs.

## 2026-10-01 20:20 — McHarbor 2026.10.01 — KVM VNC console for native clients

### Changed
- `cli/README.md` — the `kvm` row names `vm console <id> --console vnc [--listen …]`, which serves a VM's VNC console on a local port for a native VNC client.

## 2026-10-01 16:40 — McHarbor 2026.10.01 — Reporting collects with API keys

### Changed
- `how-to/reporting/README.md` — the loopback collector forwards the session cookie, or the Authorization header for an API-key request.

## 2026-10-01 15:42 — McHarbor 2026.10.01 — Host metrics history source

### Changed
- `api/endpoints/host.md` — `GET /api/metrics/host/history` now says CPU and memory are the host's own reading, with container sums only as the fallback, and I/O stays a container sum.

## 2026-10-01 15:06 — McHarbor 2026.10.01 — Host updates: remove unused packages

### Added
- `screens/environments/README.md` — a *Removing unused packages* section: the option runs the manager's cleanup only after a successful upgrade, the per-manager command table, and that apk and zypper ignore it.

### Changed
- `screens/environments/README.md` — the apply confirmation now carries three options, not two.
- `settings/updates/host-os/README.md` — the **Update host** confirmation and the saved defaults name **Remove unused packages**.
- `api/endpoints/host.md` — the `os-updates/apply` and `os-updates/schedule` bodies list `removeUnused`.

## 2026-10-01 15:05 — McHarbor 2026.10.01 — Estate sources on environment cards

Written against `src/backend/core/plugincaps/{capabilities,estate}.go`, `src/frontend/modules/environments/{hooks/useEnvironmentEstate.ts,components/EnvironmentEstateRow.tsx}` and the `estate-source` declarations in `addon-kvm`, `addon-lxc` and `addon-swarm`.

### Added
- `development/contracts/capabilities.md` — a new *Estate sources* section: the optional card fields (`label_key` + `i18n_ns`, `icon`, `env_scoped`, `running_field` + `running_values`, `link`), how the host counts per environment, and that a failing or empty source is left off the card.

### Changed
- `development/contracts/capabilities.md` — the `estate-source` row of the kinds table lists the card fields, and `environment_field` is no longer required when `env_scoped` is set.

## 2026-10-01 14:00 — McHarbor 2026.10.01 — Display profiles, hot-plug, console resize, palette search

Written against `src/plugins/Plugins/addon-kvm/{plugin.yaml,backend/{display_profiles,hotplug,service,cli}.go,frontend/src/{console-resize.ts,components/Console*.tsx}}`, `src/frontend/resources/{utils/keyboardCapture.ts,hooks/useShortcuts.ts,layout/useHeaderOverlays.ts}`, the `search-source` and `search-action` declarations of addon-kvm, addon-lxc, addon-swarm, addon-kubernetes and addon-compute, `scripts/development/catalog.sh`, and `modules/appstore/plugins/upgrade.go`.

### Added
- `virtual-machines/display-profiles/README.md` — the Display profiles tab, the three built-in presets and their values, the custom profile options and the values QEMU accepts, delete with `?reassign=true`, the per-machine choice, routes with `vm.view` / `vm.manage`, audit actions, the CLI group and what goes wrong.
- `virtual-machines/hot-plug/README.md` — what can change on a running machine and with which route and key, the `hotplug` host feature, and every refusal with its `err.vm.hotplug_*` code.

### Changed
- `virtual-machines/README.md` — the Hardware paragraph no longer says hot-plug is offered for nothing, and two index rows.
- `virtual-machines/spice-console/README.md` — a *Display size and keyboard* section (resize requirements for SPICE and VNC, keyboard capture) and a link to display profiles.
- `screens/README.md` — the global search entry names the groups and actions plugins add.
- `development/workflow/README.md` — `catalog.sh build --no-cache` in the option table.
- `api/endpoints/store.md` — the update stream row describes the staged preflight and the rollback on a failed install.

## 2026-10-01 13:55 — McHarbor 2026.10.01 — CLI agent host checks and widgets

Written against `src/backend/modules/agent/routes.go`, `modules/widgets/routes.go` and `src/cli/internal/cli/cmd_agent_probe.go`, `cmd_widgets.go`.

### Added
- `cli/README.md` — Commands table rows for `agent probe`, `agent install-prereqs` and `widgets catalog/install/remove`, with their permission keys.

## 2026-10-01 13:44 — McHarbor 2026.10.01 — Frontend development section

Written against `src/frontend/resources/{layout,components,hooks,stores,theme,utils}/`, `core/router/{lazyPages,appRoutes,routeHelpers}.tsx`, `core/api/{client,env-url}.ts`, `core/auth/{usePermission,permissionKeys,RequirePermission}`, `core/i18n/i18n.ts`, `main.tsx`, `app.css`, `eslint.config.js`, `test/`, `modules/volumes` and `modules/containers/pages/ContainersPage.tsx`, and the addon-kvm `frontend/vite-plugin.config.ts` for the plugin notes.

### Added
- `development/frontend/README.md` — the section index, where shared code lives, a ten-step checklist for a new page, and what a plugin bundle shares with the host.
- `development/frontend/layout.md` — the app shell, route registration and handles, the scroll contract, page-header shapes, `TablePage`, the Volumes example, section-level layout pieces, navigation entries, plugin pages and path aliases.
- `development/frontend/components.md` — a "pick the right one" table and every primitive in `@resources/components/ui` by category, with the lint rules that enforce them.
- `development/frontend/composites.md` — tables, column meta and batch actions, row failures, editors and schedules, charts, logs, shared dialogs, the terminal, shell-mounted components, domain folders and the lazy `*Impl` pattern.
- `development/frontend/data-and-state.md` — the API client and envelope, `assertSuccess` and `refusalOf`, query and mutation patterns, the global toast, the shared hooks by area, Zustand stores, permissions, i18n, utilities and test helpers.
- `development/frontend/styling.md` — semantic tokens, status and chart colours, control heights, no inline styles and `cssVars`, class composition, themes and motion.

### Changed
- `development/README.md` — a Frontend row in the pages table.
- `development/workflow/README.md` — the toolchain row now says Node 26, matching `docker/Dockerfile`; the `resources/` row links the new section.
- `development/hooks/README.md` — the shared-hooks count is about 106, with a link to the hooks listed by area.

## 2026-10-01 13:40 — McHarbor 2026.10.01 — Symlinked bind sources on the self environment

Written against `core/docker/selfprotect_symlink.go`, `selfprotect.go` (`hostAccessOn`), `selfprotect_bind.go` (`VolumeHostAccessOn`), `selfprotect_compose.go` (`ComposeHostAccessReasonsProbe`), and the stacks and workflows compose checks.

### Changed
- `screens/containers/self-protection/README.md` — the residual symlink gap is replaced by a *Symlinks* section: the `host_bind_symlink` reason, the daemon-side helper (image choice, flags, mounts, the per-component walk), when it runs, its fail-closed cases, the native and demo behaviour, and the remaining check-to-create window with its mitigation; two new rows under *What goes wrong*.

## 2026-10-01 07:40 — McHarbor 2026.10.01 — Defect tracker pointer

### Changed
- `screens/containers/self-protection/README.md` — the residual symlink gap now points at TOFIX-03 in `.references/tofix/2026-10-01-0737-open-defects.md`.

## 2026-10-01 07:15 — McHarbor 2026.10.01 — Search palette contract for plugins

Written against `core/plugincaps/{search,capabilities}.go`, `src/cli/internal/cli/plugin_validate_search.go`, `src/contracts/plugincaps/{cases,search_icons}.yaml`, the frontend `resources/components/{useGlobalSearchPluginData,globalSearchPlugins}.ts`, `GlobalSearchPluginGroups.tsx`, `GlobalSearch.tsx`, and the `search-source` / `search-action` declarations and `?action=` handling in addon-kvm, addon-lxc, addon-compute, addon-kubernetes and addon-swarm.

### Added
- `development/contracts/search/README.md` — the `search-source` and `search-action` kinds: fields, validation, how the palette fetches, gates and links, how a plugin page receives `?action=`, the shipped declarations, and what goes wrong.

### Changed
- `development/contracts/capabilities.md` — two rows in the kinds table, fourteen kinds in *Validation* plus the search rules, and the new frontend test under *Tests*.
- `development/contracts/README.md` — the two kinds in the capability row, and a *Search palette* index entry.

## 2026-10-01 01:52 — McHarbor 2026.10.01 — Workflow self-protection, plugin lifecycle subjects, parallel catalog builds

Written against `modules/workflows/{selfguard,handler,service,executor,storage_backup_nodes}.go`, `core/i18n/codes_hostself.go`, `core/selfguard/selfguard.go`, migrations 129 and 130, `modules/lifecycle/service.go`, the `lifecycle-subject` declarations in the addon-kvm and addon-compute `plugin.yaml`, the frontend `WorkflowSelfHostNotice.tsx`, `useLifecycleSubjectTypes.ts` and en locale bundles the labels are quoted from, and `scripts/development/catalog.sh`. The root changelog and readme were updated in the same pass.

### Added
- `workflows/self-protection/README.md` — the guarded nodes, the save-time check on update and import, the `selfHostAuthorized` mark and badge, the run-time refusal and `target=unknown`, and what goes wrong.

### Changed
- `workflows/README.md`, `workflows/troubleshooting/README.md` — index row, and the two workflow refusal codes.
- `screens/containers/self-protection/README.md` — a Workflows row in the paths table, workflows as the exception under *Nobody behind it*, and a troubleshooting row.
- `screens/lifecycle/README.md`, `screens/lifecycle/fields.md`, `screens/lifecycle/troubleshooting.md` — plugin subject types come from `lifecycle-subject` declarations, the filter labels as the interface shows them, and a missing-plugin row.
- `development/workflow/README.md` — `catalog.sh build` options: `-j`/`--jobs`, `--timeout`, `--keep-going`, `--index-anyway`, `--no-cache`, and where the per-plugin logs go.

## 2026-09-30 22:35 — McHarbor 2026.10.01 — Agent RPC contract replaces the compute handle

Written against `src/backend/core/agent/pluginroutes.go`, `core/agentrpc/agentrpc.go`, `core/plugincaps/{agentrpc,console,reboot_drain}.go`, `src/contracts/plugincaps/agent_rpc_ceiling.yaml`, `src/contracts/agentwire/`, and the `agent-rpc` and `reboot-drain` declarations in the addon-kvm and addon-lxc `plugin.yaml`.

### Added
- `development/contracts/agent-rpc/README.md` — the `agent.rpc` token and `agent-rpc` capability, the local interface a plugin asserts `HostContext.AgentRPC` against, `Available`, `Call` and `Subscribe`, the five error codes, the ceiling, budgets and floors, the goldens and `wire_agent.go`, and what goes wrong.
- `development/contracts/reboot-drain/README.md` — the `reboot-drain` capability, the two routes and their answers, the shipped declarations and keys, and the reboot inventory's `guests` count.

### Changed
- `development/contracts/capabilities.md` — the `console-subject`, `agent-rpc` and `reboot-drain` kinds, a Console subjects section, and the validation rules for all three.
- `development/contracts/host-services.md`, `development/contracts/README.md`, `development/hooks/README.md`, `development/plugins/developing.md` — `AgentRPC` replaces `ComputeRPC`, and a new agent message is a reviewed addition to the ceiling rather than a `GuestCommand` field.
- `development/contracts/adapters.md` — the compute types section now points at the agent RPC page.
- `how-to/plugin/manifest.md`, `plugins/addons.md`, `compute-foundation/{README,configuration}.md`, `virtual-machines/configuration.md`, `system-containers/configuration.md`, `development/add-ons/{compute-foundation,virtual-machines,system-containers}.md` — the token is `agent.rpc`, not `compute.rpc`.
- `api/endpoints/host.md` — the reboot inventory reports one `guests` count.
- `cli/README.md` — `kvm reboot-drain` and `lxc reboot-drain`.

### Removed
- `development/contracts/adapters.md` — the `specs/compute` type list, and the `ComputeRPC` method table in `host-services.md`, with `PoolFileHandle` and `ConsoleStream`.

## 2026-09-30 19:50 — McHarbor 2026.10.01 — Cross-platform report facets, VM console and migration, self-protection, downloaded widgets

Written against `core/plugin/specs/reporting/facets.go`, `core/pluginruntime/reporting_facets.go`, the Reporting plugin's `backend/{facets,facets_docker,build_facets,adhoc_facets}.go` and `migrations/0007_facet_report_keys.sql`, each platform plugin's `reports_facets.go`, addon-kvm's `backend/{migrate,migrate_handler,spice,service}.go` and `plugin.yaml`, the agent's `compute_spice_linux.go`, `compute_vm_clone_linux.go`, `compute_vm_migrate_linux.go`, `compute_ct_snapshot_linux.go` and `compute_capability_linux.go`, `core/plugincaps/runbook.go`, `core/docker/selfprotect*.go`, `core/selfguard`, the reconciler, backups, stacks, networks, volumes and runbooks self-guard files, `core/rbac/{abac_decision,abac_attributes}.go`, `core/widgetsig`, `modules/widgets`, `cmd/pluginsigner`, `modules/agent/{prereq,escalate}.go`, `modules/appstore/catalog.go`, the comm plugins' backends and i18n bundles, and the frontend components and en locale bundles the labels are quoted from. The what's-new overlay and the root changelog and readme were updated in the same pass.

### Added
- `reporting/facets/README.md` — the six facets, who answers which, which reports print them, what a missing or failing platform looks like, and the twelve removed report types with their replacements and the migration's effect.
- `how-to/reporting/facets/README.md` — the plugin contract: `FacetDecl`, `ReportFacetContributor`, the row types, `ReportFacetHandle`, permissions, registration validation, audit, and the ABI cost.
- `virtual-machines/spice-console/README.md` — the SPICE console, the `.vv` file, the QEMU requirement, per-channel tickets, serial resize.
- `virtual-machines/clone/README.md` — full and linked copies, what the copy gets, the linked-copy rules.
- `virtual-machines/migration/README.md` — cold and live moves, the refusals, `vm.migrate` on both hosts, what must be reachable, rollback.
- `system-containers/snapshots-and-clones/README.md` — rootfs-copy snapshots, revert, and why a clone is a full copy.
- `how-to/widgets/downloaded/README.md` — catalog layout, the signed manifest, `pluginsigner -widget`, `dashboard_widgets.install`, re-verification.
- `screens/containers/self-protection/README.md` — every operation that needs `host_self.manage` on McHarbor's environment: create-time rules, the host-path denylist, namespace joins, disguised volumes, compose fields, and each module that can act on a McHarbor container.

### Changed
- `reporting/reports/README.md` — the twelve removed keys are gone, `container-inventory` is `workload-inventory`, a section on the cross-platform sections, and a note on the removals.
- `reporting/README.md`, `how-to/reporting/README.md`, `development/add-ons/reporting.md` — links and index rows for the facets, the migration count, the fourth way to add a report, and the source layout.
- `virtual-machines/README.md`, `virtual-machines/qemu-features.md`, `compute-foundation/README.md`, `compute-foundation/host-requirements.md` — the console kinds, `vm.migrate`, the five new capability keys, the optional SPICE-capable QEMU, and report counts.
- `system-containers/README.md`, `docker-swarm/README.md`, `kubernetes/README.md` — index rows and the pick lists on the workflow nodes.
- `oncall/runbooks/plugin-steps.md`, `development/contracts/capabilities.md` — attach kinds declared by plugins, *Provider not installed*, and the shipped picker sources.
- `plugins/communication/README.md`, `plugins/communication/signal/README.md`, `plugins/communication/whatsapp/README.md`, `plugins/communication/zammad/README.md`, `plugins/communication/zammad/configuration.md` — attachments and the Zammad reopen window.
- `development/contracts/types.md`, `development/plugins/developing.md` — `LabelKey` and `HelpKey`, translated setup guides.
- `api/endpoints/containers.md`, `screens/containers/actions.md`, `screens/containers/README.md`, `screens/enterprise/compliance.md` — the wider self-protection list, peer and protected-container detection, and direct grants in the compliance section.
- `screens/security/policies/README.md`, `api/endpoints/governance.md` — `env.*` at the route gate, the fail-closed rule, and the explanation sharing the evaluator.
- `api/endpoints/monitoring.md`, `api/conventions/permissions.md`, `screens/store/README.md`, `how-to/widgets/README.md` — the widget catalog routes and `dashboard_widgets.install`.
- `screens/store/fields.md` — the identity placeholders in environment values.
- `agents/prerequisites/README.md`, `agents/installation/README.md` — the SSH prerequisites panel and how privileged commands run.
- `cli/README.md` — the `kvm` row (`vm clone --linked`, `vm migrate`, `vm migration`, `vm migration-cancel`, `vm.migrate`) and the `lxc` row (`container clone --linked`).

### Removed
- `reporting/reports/README.md` — the rows for `kvm-inventory`, `kvm-protection`, `kvm-allocation`, `lxc-inventory`, `lxc-utilisation`, `lxc-protection`, `compute-inventory`, `compute-capacity`, `kubernetes-cluster-health`, `kubernetes-workload-inventory`, `swarm-cluster-health` and `swarm-service-inventory`, and the System container protection description.

## 2026-09-30 17:06 — McHarbor 2026.10.01 — Image export needs `images.manage`, plugin `audit_severity`

Written against `modules/images/routes.go`, the frontend `useImagesPageConfig.tsx` and `ImageDetailHeader.tsx`, `core/plugin/contract/manifest.go` (`RouteDecl.AuditSeverity`), `core/plugin/host/manifest_schema.go` (`KnownAuditSeverity`) and `manifest-v1.schema.json`, `core/pluginruntime/loader.go`, `core/audit/middleware.go` (`PluginFallbackMiddlewareWithSeverity`), the CLI's `plugin_validate.go`, `src/contracts/pluginroutes/audit_severity.yaml`, and the addon-swarm and addon-kvm manifests.

### Changed
- `screens/images/actions.md` — **Export** needs `images.manage` and renders disabled without it.
- `screens/images/fields.md` — Export is unmasked, which is why it takes `images.manage`.
- `api/endpoints/images.md` — export moved from the `images.view` row to `images.manage`.
- `how-to/plugin/manifest.md` — `audit_severity` row: the four values, the default, failed calls, and that reveal routes declare `warning`.
- `development/contracts/types.md` — `RouteDecl.AuditSeverity` and `host.KnownAuditSeverity`.
- `virtual-machines/README.md` — the cloud-init reveal is audited at warning severity.

## 2026-09-30 17:00 — McHarbor 2026.10.01 — `host_self.manage` guards McHarbor's own containers

Written against `core/docker/{selfprotect,selfprotect_compose,protection}.go` (`ClassifyContainer`, `ClientPool.SelfHost`, `HostConfigReasons`, `ComposeHostAccessReasons`), `core/selfguard/selfguard.go`, `core/i18n/codes_hostself.go`, `core/rbac/permissions_host_self.go`, `modules/containers/{selfprotect,handler,service,move_service}.go`, `modules/terminal/handler.go`, `modules/debugshell/{selfguard,handler,service}.go`, `modules/stacks/{selfguard,handler,service}.go`, `modules/compliance/{evaluate,service,routes}.go`, `docker/Dockerfile`, and the frontend `useHostSelfGate`, `ContainerActionsCell`, `ContainerDetailActions` and `PermissionEditor.parts`.

### Changed
- `api/endpoints/containers.md` — new *McHarbor's own containers* section: which operations need `host_self.manage` on which targets, the create-time rule on the environment McHarbor runs on, the stack and compose rules, the `403` codes and body, the `host_self.denied` audit entry, the detection rules, and that the existing lock still stands for a holder; the *Protected containers* note says the unlock flag is not a permission.
- `screens/containers/actions.md` — new *McHarbor's own containers* section: the gated buttons, the tooltip, host-access containers, and the create-time refusal; the Rename row names the key.
- `api/conventions/permissions.md` — the `host_self.manage` row now covers McHarbor's own containers.
- `screens/stacks/README.md` — permissions table: `host_self.manage` for a stack that runs McHarbor and for a compose file that reaches McHarbor's host.
- `screens/enterprise/compliance.md` — new `selfEnvAccess` section row and two *What goes wrong* rows.

## 2026-09-30 16:57 — McHarbor 2026.10.01 — Redaction review fixes

Written against `modules/containers/{protected_paths,recreate_guard,exec_history,handler,secretpath}.go`, `modules/stacks/{routes,handler,service,compose_redact}.go`, `core/envredact/{envredact,compose,registry}.go`, `core/procenv/procenv.go`, `secret_env.go`, `core/auth/{auth,sudo}.go` and migration `128_hash_session_ids.sql`, `modules/reconciler/{plan,proposals,responder,apply,handler_propose}.go`, addon-swarm's `backend/{service_env,service_services,handler_services}.go`, and the Terraform provider's `resource_stack.go`.

### Changed
- `screens/containers/fields.md` — the widened classifier (names, value shapes, flags and small numbers not masked by name); the recreate refusal when an unrevealable value is kept while the image or command changes; new *Files tab: protected paths* section (key files refused everywhere; data directory, `/run/secrets`, `_FILE` directories, data-volume mounts and `/proc` need `system.manage`; audit actions); new *Exec history* section.
- `screens/stacks/README.md` — stack routes decide on the stack's own environment; create refuses another `environmentId`; the adopt preview masks, `?reveal=true` and adopting a masked preview need `containers.manage`; the Compose tab's wider masking, McHarbor detection and the moved-value and alias refusals; the Environment tab uses the shared classifier.
- `docker-swarm/README.md` — the reveal's own warning-severity audit row, stack-deployed McHarbor detection, pinned values, and the update refusal.
- `getting-started/configuration/README.md` — all four root-of-trust variables leave the process environment; whitespace-only `MCHARBOR_SECRET` is unset; the compose child allow-list.
- `screens/reconciler/plans-and-enforcement.md` — what a stored recreate step shows and that approval rebuilds the environment.
- `terraform/resources.md` — `mcharbor_stack.compose` is sensitive, and what a refresh without `stacks.manage` does.
- `api/conventions/authentication.md` — the session id is stored as its SHA-256; the listed id is that hash.

## 2026-09-30 16:15 — McHarbor 2026.10.01 — Image env and VM user-data redaction, Kubernetes checked

Written against `modules/images/{envreveal,handler,routes}.go`, `modules/workflows/service.go` (`imageEnvForRun`), the CLI's `image get --reveal`, the frontend `ImageEnvList` and `ImageHistoryCard`, addon-kvm's `backend/{cloudinit_redact,handler,scan,cli}.go` and `plugin.yaml`, and addon-kubernetes' `backend/{service,model}.go` (read to confirm no env or Secret data is returned).

### Changed
- `screens/images/fields.md` — new *Environment values* section: masked `Config.Env` and history values, **Reveal values** under `images.manage` with the `reveal_env` audit entry, and that Export is not masked.
- `screens/images/actions.md` — **Reveal values** row; **Export** corrected to `images.view`, the key the route actually takes, and notes the archive carries the configuration.
- `api/endpoints/images.md` — inspect and history mask credentials; `?reveal=` needs `images.manage`.
- `kubernetes/README.md` — no view returns container env, Secret data or ConfigMap data, so there is no reveal route.
- `virtual-machines/README.md` — cloud-init user-data is masked on the detail; `GET /api/vms/{id}/cloud-init` and `mcharbor kvm vm cloud-init` under `vm.manage`, audited; a masked create is refused.
- `cli/README.md` — the Images row covers `image get --reveal`; the `kvm` row covers `vm cloud-init`.

## 2026-09-30 15:58 — McHarbor 2026.10.01 — `stack env` CLI, PostgreSQL password from a Docker secret

Written against the CLI's `cmd_stack_env.go`, the stack env routes in `modules/stacks/{routes,handler,envsec}.go`, `docker-compose.ha.yml` and `deploy/compose/external-database/docker-compose.yml`.

### Changed
- `cli/README.md` — new *Stack environment* row: `stack env`, `stack env set`, `stack env unset`, their permission keys, the reveal behaviour, and the risk level of each.
- `settings/system/high-availability/README.md` — *Shared keys as Docker secrets* covers `secrets/postgres_password` (`POSTGRES_PASSWORD_FILE`), states that it and the password inside `secrets/mcharbor_db_dsn` must agree, and gives the existing-cluster step.
- `getting-started/deployment/compose.md` — *External database* now creates `secrets/postgres_password` and `secrets/mcharbor_db_dsn`, explains that PostgreSQL reads its password only at first initialisation, and gives the existing-deployment step; the Active/passive section lists the fourth secret file.
- `getting-started/upgrading/README.md` — the HA section gains the operator step: write the current PostgreSQL password into `secrets/postgres_password` before recreating, and the same change for the external-database file.

## 2026-09-30 15:35 — McHarbor 2026.10.01 — VM import conversion progress

Written against `core/agent/{compute,transport}.go` (`ImportProgressSink`, the `vm_import_progress` route), `core/compute/rpc.go` (`HandleImportProgress`, `ImportProgress`, `ImportProgressSource`), addon-kvm's `backend/{import_jobs,imports}.go` (`watchImportProgress`, `advanceImportProgress`) and the agent's `compute_import_linux.go` (`sendPullProgress`, `reportConvertProgress`).

### Changed
- `virtual-machines/README.md` — the import bullet says the percentage beside **Converting** is the host's relayed qemu-img progress, spread across every disk and never moving backwards within a step, and that in an active/active cluster it appears only when the node running the import holds that host's agent.

## 2026-09-30 15:34 — McHarbor 2026.10.01 — Compose and Swarm env redaction, `MCHARBOR_DB_DSN_FILE`

Written against `core/envredact/compose.go` (`Policy.Compose`, `RestoreCompose`), `modules/stacks/{handler,service,compose_redact,routes}.go`, `core/i18n/codes_envredact.go`, `core/config/config.go` (`MCHARBOR_DB_DSN_FILE`), `docker-compose.ha.yml`, `ha.env.example`, and addon-swarm's `backend/{service_env,service_services,handler_services,cli}.go`, `plugin.yaml` and `frontend/src/components/ServiceEnvList.tsx`.

### Changed
- `screens/stacks/README.md` — the Compose tab masks credential-looking `environment:` values, **Reveal values** under `stacks.manage` with the `reveal_compose` audit entry, and what saving a masked file keeps or refuses.
- `docker-swarm/README.md` — service env is masked; **Reveal values** / `mcharbor swarm service env` under `swarm_services.manage`, audited as `plugin.swarm.service.env_revealed`; route count 46.
- `getting-started/configuration/README.md` — `MCHARBOR_DB_DSN_FILE` row; the `MCHARBOR_DB_DSN` row notes it is visible in `Config.Env`.
- `settings/system/high-availability/README.md` — *Shared keys as Docker secrets* covers the DSN file, its password, and moving an existing cluster.
- `getting-started/deployment/compose.md` — the HA template needs `secrets/mcharbor_db_dsn` as well.
- `getting-started/upgrading/README.md` — new *HA clusters on the Compose template* section with the operator action before recreating.
- `cli/README.md` — the Stacks row covers `stack compose --reveal` and its key.

## 2026-09-30 14:24 — McHarbor 2026.10.01 — Container and stack environment redaction, `_FILE` secrets

Written against `core/envredact/envredact.go`, `modules/containers/{envreveal,handler,routes,service}.go`, `modules/stacks/{handler,envsec,routes}.go`, `core/config/config.go` (`resolveSecretFiles`), `secret_env.go`, `core/docker/{protection,self_update_scheduler}.go`, `modules/reconciler/{drift,source_pr}.go`, `docker-compose.ha.yml`, `ha.env.example`, the CLI's `container get --reveal`, and the frontend `ContainerEnvList` and stack `EnvironmentVarRow`.

### Changed
- `screens/containers/fields.md` — new *Environment values* section: which values are withheld, **Reveal values** under `containers.manage` with the `reveal_env` audit entry, the values no reveal returns on a McHarbor container, the Files-tab refusal of McHarbor's key files, and that editing keeps untouched values.
- `screens/containers/actions.md` — **Reveal values** row; **Edit** notes that masked values are kept.
- `screens/stacks/README.md` — revealing masked environment values needs `stacks.manage` and is audited; values carrying McHarbor's own keys stay masked.
- `getting-started/configuration/README.md` — `MCHARBOR_SECRET_FILE` and `ENCRYPTION_KEY_FILE` rows and their refusals; the `MCHARBOR_SECRET` row no longer implies the secret leaves the container — a variable-pinned value stays in `Config.Env` and `/proc/1/environ`; a note on preferring the `_FILE` forms.
- `settings/system/high-availability/README.md` — new *Shared keys as Docker secrets* section: the template's `_FILE` variables, creating the files, and moving an existing cluster without changing its keys.
- `getting-started/deployment/compose.md` — the HA template needs the two secret files before the first `up`.
- `cli/README.md` — the Containers row covers `container get --reveal` and its key.

## 2026-09-30 14:11 — McHarbor 2026.10.01 — Node-to-node hop hardening, third pass

Written against `core/nodelink/{sign,transport,plaintext,nodelink,admission,receive,stats,stream,trigger_fire}.go`, `modules/nodelink/routes.go` and `modules/cluster/readiness.go` (`nodeLinkTransportGate`).

### Changed
- `settings/system/high-availability/active-active.md` — `MCHARBOR_NODE_LINK_CA_FILE` in the requirements note and the settings table, recommended over `MCHARBOR_NODE_LINK_SKIP_VERIFY`, whose row now states what it gives away; `MCHARBOR_NODE_LINK_ALLOW_HTTP` covers accepting plaintext calls; forward steps 3 and 4 (hop label, TLS and live-node checks); "Addressed to one node and one hop" (hop binding, trimmed values, unsignable values); new "Only live nodes"; empty-digest rule for body-less routes; the unauthenticated count described as protecting nothing and the per-node budget as no bound on a stolen secret; receiver-side TLS and the trusted-proxy rule; unknown-length bodies stream and are never signed in part; skip-verify and the http opt-in make streamed bodies and relayed sessions forgeable; `nodeLinkTransport` gate row.
- `getting-started/configuration/README.md` — `MCHARBOR_NODE_LINK_ALLOW_HTTP` row covers accepting plaintext calls; new `MCHARBOR_NODE_LINK_CA_FILE` and `MCHARBOR_NODE_LINK_SKIP_VERIFY` rows.

## 2026-09-30 13:31 — McHarbor 2026.10.01 — Send Email recipients

Written against `modules/workflows/service.go` (`executeSendConfiguredEmail`, `configuredEmailRequest`), `core/notify/dispatcher.go` (recipient override) and `nodes/send-email/index.ts`.

### Changed
- `workflows/nodes/integrations/README.md` — Send Email's **To** is optional with a configured server: empty sends to the channel's saved recipients, filled replaces them for one send; still required with custom SMTP.

## 2026-09-30 13:21 — McHarbor 2026.10.01 — Node-to-node hop hardening, second pass

Written against `core/nodelink/sign.go` (`Authenticate` / `Accept`, canonical v3 with timeout, actor name and inner-header digest, `SignReplyHead`, nonce sweep), `receive.go`, `transport.go`, `stats.go`, `stream.go`, `stream_client.go` (no proxy), `nodelink.go` (TLS required from `New`), `admission.go`, `refusal_log.go`, `modules/nodelink/routes.go` (unauthenticated and per-node budgets), `modules/cluster/readiness.go` (`nodeLinkTransport`), `main.go` and `secret_env.go` (`MCHARBOR_SECRET` unset after config load), `core/pluginslug`, the plugin installer and loader, and the CLI's `plugin dev validate`.

### Changed
- `settings/system/high-availability/active-active.md` — https is required between nodes in every multi-node mode; the signature is checked before the body is read and the nonce spent last; the signed fields now include the actor name, the timeout and every forwarded Docker header; agent and stats replies are signed; streamed bodies rest on TLS; both hops ignore `HTTP(S)_PROXY`; rate limits are charged after verification (per source for failures, per node for verified calls, 1200 for the fire route); the trigger ledger is at-most-once, not exactly-once; the `nodeLinkTransport` gate applies whenever more than one node is live.
- `getting-started/configuration/README.md` — `MCHARBOR_ADVERTISE_URL`, `MCHARBOR_NODE_LINK_ALLOW_HTTP` and `MCHARBOR_NODE_LINK_RATE_LIMIT` rows follow the new rules; `MCHARBOR_SECRET` is removed from the process environment after the configuration loads.
- `how-to/plugin/manifest.md` — the slug `host` is reserved and refused at install, at load and by `mcharbor plugin dev validate`.

## 2026-09-30 05:56 — McHarbor 2026.10.01 — Node-to-node hop hardening

Written against `core/nodelink/sign.go` (audience claim, `Precheck`, signed replies), `nodelink.go` (`CheckRedirect`), `receive.go`, `trigger_fire.go` (leader probe, signed reply, source binding, peer cache), `plaintext.go`, `refusal_log.go`, `modules/nodelink/routes.go` (per-peer rate limits), `modules/workflows/trigger_fire_ledger.go` and migration `127_workflow_trigger_fires.sql`, `trigger_fire_scope.go`, `modules/cluster/readiness.go` (`nodeLinkTransport`), and `main.go`.

### Added
- `settings/system/high-availability/active-active.md` — "How the hops are protected": the addressed node in every signature and the refusal of the older format, header-only refusal before the body is read, per-peer rate limits and the rate-limited refusal log, no redirects, no plain http between nodes, signed replies.

### Changed
- `settings/system/high-availability/active-active.md` — requirements (https advertise address, same build), settings (`MCHARBOR_NODE_LINK_ALLOW_HTTP`, `MCHARBOR_NODE_LINK_RATE_LIMIT`), the signed fields of a forwarded call, the leader probe, plugin key scoping, exactly-once through the shared `workflow_trigger_fires` table (the leader-crash duplicate window is closed), and the `nodeLinkTransport` readiness gate.
- `getting-started/configuration/README.md` — `MCHARBOR_NODE_LINK_ALLOW_HTTP` and `MCHARBOR_NODE_LINK_RATE_LIMIT`; the `MCHARBOR_ADVERTISE_URL` https rule.
- `development/workflows/plugin-nodes/README.md` — `Fire` accepts only the plugin's own keys, checked on the firing node and on the leader.

## 2026-09-30 05:38 — McHarbor 2026.10.01 — Scanner, email and comm aliases leave the workflow host

Written against `core/plugincaps/channel.go`, `picker.go` and `capabilities.go`, `core/notify/dispatcher.go` (`ChannelTypes`), `modules/workflows/channel_caps.go`, `legacy_aliases.go` and `service.go` (`executeSendConfiguredEmail`), `modules/communications/service.go` (`adapterSupportsEmail`), `modules/scans/config_service.go` (`Resolve`), the frontend `ScannerSelect.tsx` / `EmailChannelSelect.tsx` / `nodes/resolve.ts`, and the comm-* manifests.

### Added
- `development/contracts/capabilities.md` — "Channel-type aliases" and "Email channels": the `channel_type` form of `workflow-node-alias`, the `email-channel` kind, their validation against `contributes.forms`, and their consumers.

### Changed
- `development/contracts/capabilities.md` — kinds table (nine kinds), validation list, absent-plugin behaviour, browser and Go helpers, tests.
- `development/contracts/README.md` — `email-channel` in the capability list.
- `development/workflows/plugin-nodes/README.md` — channel-type aliases next to the node alias.
- `workflows/nodes/actions/README.md` — Image Vulnerability Scan's scanner field is `image-scanner-select` over `/api/scans/scanners`; stored engine names.
- `workflows/nodes/integrations/README.md` — Send Email's server list and its no-server behaviour; saved per-provider nodes under Send Message.
- `how-to/nodes/README.md` — `image-scanner-select` in the field-type list.

## 2026-09-30 05:17 — McHarbor 2026.10.01 — Plugin workflow triggers in active/active

Written against `core/nodelink/trigger_fire.go`, `modules/nodelink/routes.go`, `modules/workflows/trigger.go` (`FirePluginTrigger`) and `trigger_forward.go`, and the peer wiring in `main.go`.

### Added
- `settings/system/high-availability/active-active.md` — "Plugin workflow triggers": how a fire on a non-leader reaches the leader, the fire-id de-duplication window and its one residual duplicate case, the retry policy, and what is logged.

### Changed
- `settings/system/high-availability/active-active.md` — the hop table lists `POST /api/internal/node/workflow-trigger/fire`.
- `workflows/triggers/README.md` — "Plugin triggers" states the cluster behaviour and links the section above.
- `development/workflows/plugin-nodes/README.md` — a fire on a non-leader is forwarded rather than starting nothing; `match` runs on the firing node; the payload crosses as JSON with a 1 MiB limit.

## 2026-09-30 04:44 — McHarbor 2026.10.01 — Plugin pick lists and the VM trigger move

Written against `core/plugincaps/picker.go` and `capabilities.go`, `core/pluginruntime/loader.go` (`stampPickerSources`), `modules/workflows/service.go` and `trigger.go` (alias resolution), `src/frontend/modules/workflows/components/PluginSelect.tsx`, and the `addon-kvm` manifest and `backend/vm_trigger.go`.

### Added
- `development/contracts/capabilities.md` — "Picker sources" and "Workflow node aliases": the `picker-source` and `workflow-node-alias` kinds, how the `plugin-select` field lists and gates, and how a stored bare action resolves to a plugin node.
- `virtual-machines/README.md` — "VM trigger": fields, payload, manual runs, and how workflows saved before the move resolve.

### Changed
- `development/contracts/capabilities.md` — the kinds table, validation list, absent-provider behaviour, browser and Go helpers, and test list cover the two new kinds.
- `development/contracts/README.md` — the capability kinds list names `picker-source` and `workflow-node-alias`.
- `development/workflows/plugin-nodes/README.md` — how a plugin trigger fires, the `plugin-select` field, node aliases, the VM trigger in the shipped list, and what an aliased node does with the plugin uninstalled.
- `development/workflows/core-nodes/README.md` — a picker over a plugin's objects is never a core field type.
- `workflows/triggers/README.md` — "Plugin triggers" names the VM Trigger and the plugin it ships with.
- `virtual-machines/README.md` — five workflow nodes, and the manifest's capability declarations.

## 2026-09-30 02:25 — McHarbor 2026.10.01 — Runbook target labels and document-export routes

Written against `core/plugincaps/capabilities.go` and `runbook.go`, `modules/runbooks/targets.go` and the `addon-reporting` manifest.

### Changed
- `development/contracts/capabilities.md` — `document-export` now lists `generate_path` and `export_path`; a runbook `targets[]` entry gains `label_key`, and `i18n_ns` is required with targets as well as steps.
- `oncall/runbooks/plugin-steps.md` — the catalog answers with `targets` (kind and label) instead of `targetKinds`.

## 2026-09-29 22:08 — McHarbor 2026.10.01 — Runbook provider descriptors

Written against `core/plugincaps/runbook.go`, `modules/runbooks/descriptors.go` and the `runbook-provider` blocks in the `addon-kvm`, `addon-lxc`, `addon-compute`, `addon-swarm` and `addon-kubernetes` manifests.

### Added
- `development/contracts/capabilities.md` — "Runbook providers": the `i18n_ns`, `targets` and `steps` fields, what each placeholder and source means, and the rule that a step key is a contract with stored runbooks.

### Changed
- `development/contracts/capabilities.md` — the `runbook-provider` row of the kinds table, the validation list and the test list now cover descriptors.

## 2026-09-29 21:10 — McHarbor 2026.10.01 — Scoped grants, setup token, host keys, self-service gates, removed routes

Written against the 2026-09-29 and 2026-09-30 backend, frontend and CLI changes: `core/rbac`
(`env_scope.go`, `env_path.go`, `permissions_host_self.go`, `RequireSelfService`),
`core/firstrun`, `core/auth/sudo.go`, `src/cli/internal/cli/cmd_app_install.go` and
`cmd_plugins.go`.

### Added
- `cli/reference/mcharbor_app_install.md`, `mcharbor_app_uninstall.md` and `mcharbor_plugin_reconcile.md` — generated reference pages for the three new commands.
- `api/conventions/permissions.md` — "A role granted on one environment carries only environment-scoped keys", "Which environment a route decides on" (`PinEnvToPath`, `PinEnvToResource`, `env_param`), and "Self-service routes" (`RequireSelfService`, `account.self.manage` for API keys).
- `getting-started/first-run/README.md` — "The setup token": where it is printed, the `X-McHarbor-Setup-Token` header, that it changes on every restart, and the SQLite path rule.

### Changed
- `api/conventions/permissions.md` — catalog rows for `host_self.view`, `host_self.manage` and `host_self.reboot`; `account.self.manage` no longer listed among the keys that gate no route (six remain); first-run and self-service rows of the exempt-routes table.
- `api/conventions/authentication.md` — first-run setup token, session id format, step-up failures counting toward lockout, elevation caps and the requester-only read.
- `api/endpoints/auth.md`, `system.md`, `database.md` — setup token on `auth/setup` and `database/setup/test|apply`, the `break_glass` step-up scope and its 5-per-minute throttle, per-user licence notice dismissal.
- `api/endpoints/host.md` — `/api/system/self/...` routes moved to `host_self.*`, and the reboot routes (`os-reboot`) documented for both targets; endpoint count 32 to 39.
- `api/endpoints/users.md`, `governance.md`, `api-keys.md`, `push.md` — elevation caps and read scope, break-glass step-up and `409 already_active`, `account.self.manage` on self-service routes, the 20-device push cap.
- `api/endpoints/store.md`, `monitoring.md`, `README.md` — routes removed, counts corrected (44, 49, 39; 724 in total), the app-store stream body now lists its real fields.
- `api/settings/reference.md`, `observability/README.md`, `development/plugins/architecture.md`, `getting-started/deployment/security-posture/README.md` — the removed routes replaced by their streaming equivalents; a reconcile refusal no longer carries `data.detail`.
- `getting-started/README.md`, `installation/README.md`, `first-run/troubleshooting.md` — the setup token step and its two failure rows.
- `settings/updates/host-os/README.md`, `settings/updates/README.md`, `screens/environments/services/README.md`, `screens/environments/README.md` — McHarbor's own host is gated by `host_self.*`, and the Settings → System → Services tab.
- `screens/security/governance/break-glass.md`, `screens/security/elevations/README.md`, `screens/security/actions.md`, `terraform/resources.md`, `api/endpoints/users.md` — password step-up for break-glass, elevation caps, and scoped roles granting only environment-scoped keys.
- `screens/audit/actions.md`, `settings/general/notifications/README.md`, `settings/monitoring/data-retention/README.md`, `screens/store/actions.md`, `oncall/push.md` — the coverage **Export** button, the **Web push** card, the **Prometheus metrics** card and the plugin **Reconcile** action.
- `settings/system/instance-backup/restore.md`, `backup/screen/troubleshooting.md`, `settings/integrations/storage/reference.md`, `settings/system/license/README.md` — restore refusal reasons, the abandoned-upload failure, per-user licence dismissal.
- `cli/README.md` — `app install`, `app uninstall` and `plugin reconcile` in the Plugins and apps row, with `store_apps.manage` and `plugins.manage`.

### Removed
- `api/endpoints/monitoring.md`, `host.md`, `store.md` — the rows for `GET /api/clock/status`, `GET /api/metrics/containers`, `POST /api/widgets`, `DELETE /api/widgets/{key}`, `POST /api/app-store/install`, `DELETE /api/app-store/installations/{id}` and `POST /api/appstore/plugins/install`, and their request-body entries.

## 2026-09-29 16:20 — McHarbor 2026.10.01 — Plugin permission scope vocabulary

### Changed
- `development/plugins/authoring-cli/README.md` — a plugin's `adds_permissions` scope is `global` (default), `env` or `stack`; the host-only `environment`, `owner` and `account` are refused, and the stale claim that a scopeless key is invisible to the role editor is removed.
- `how-to/plugin/manifest.md` — the `scope` row states the default and how `env` maps to the host's `environment`.
- `development/contracts/types.md` — the `Scope` field comment names the catalog's word for `env`.

## 2026-09-29 15:23 — McHarbor 2026.10.01 — Node 26 toolchain

### Changed
- `how-to/plugin/abi-and-libc.md` — the `frontend` build stage base image is now `node:26-bookworm-slim`.

## YYYY-MM-DD HH:MM — McHarbor <version> — <topic>

### Changed
- `section/page.md` — what is now different.
```

## 2026-09-29 14:55 — McHarbor 2026.10.01 — CLI: validate checks capability declarations

Written against `src/cli/internal/cli/plugin_validate_caps.go`, `src/backend/core/plugincaps/`
and `src/contracts/plugincaps/cases.yaml`.

### Changed
- `development/plugins/authoring-cli/README.md` — the `validate` row and a new "Capability
  declarations" section cover the `contributes.capabilities` check.
- `development/contracts/capabilities.md` — describes how the CLI copy of the rules is held in step
  by the shared fixture file, and the extra step when adding a kind.
- `cli/reference/mcharbor_plugin_dev_validate.md` — synopsis names the capability check.

## 2026-09-29 13:25 — McHarbor 2026.10.01 — Contracts: capability declarations

Written against `src/backend/core/plugincaps/`, `src/backend/core/pluginruntime/loader.go`
(`recordCapabilities`, `UnloadOne`), `src/backend/modules/plugin_runtime/capabilities.go`,
`src/backend/modules/runbooks/`, `src/frontend/core/plugins/capabilities.ts` and the manifests
of `addon-kvm`, `addon-lxc`, `addon-compute`, `addon-swarm`, `addon-kubernetes`,
`addon-reporting` and `identity-ldap`.

### Added
- `development/contracts/capabilities.md` covers `contributes.capabilities`: its six kinds, their
  fields and host consumers, validation, resolution and lifecycle, the two read routes, and how
  to add a kind.

### Changed
- `development/contracts/README.md` lists capability declarations among the contracts.

## 2026-09-29 13:05 — McHarbor 2026.10.01 — Contracts: how to use them, and all of them listed

Written against `src/backend/core/plugin/{contract,services,types,specs}/`, `shim.go`,
`src/backend/core/pluginruntime/{loader,abac_resources,desired_state_sources,incident_sources,external_login,cli_reserved}.go`,
`src/backend/core/notify/incident.go`, `src/frontend/core/plugins/`, and the plugins
`comm-slack`, `addon-reporting` and `addon-compute` for the examples.

### Added
- `development/contracts/plugin.md` — `Plugin` and its lifecycle order (routes publish only
  after `Init`), `Registry` and its three bands, `MenuRegistry`, `WidgetRegistry`,
  `NodeRegistry` with an executor example, `AccessRegistry`, the optional interfaces
  (`TabProvider`, `AdapterContributor`, `CLIProvider` with every CLI type, `SCIMHandler`), and
  the loader errors.
- `development/contracts/adapters.md` — the ten adapter families (spec, capabilities, client
  methods, optional extensions), the providers found by type assertion (`abac`,
  `desiredstate`, `incidentsource`, `incident`), and the compute types.
- `development/contracts/host-services.md` — three rules for every handle, all 21
  `HostContext` fields with their methods and nil-ability, per-handle notes, `ComputeRPC` by
  group, and the extension handles reached by type assertion.
- `development/contracts/types.md` — `Manifest` field by field, `Contributes`,
  `Capabilities`, and every declaration type with its Go shape.
- `development/contracts/tests.md` — the contract tests, moved out of the section index.

### Changed
- `development/contracts/README.md` — now a seven-step guide to using the contracts, an index
  of every contract linking to the pages above, and the rules for changing one.
- `development/hooks/README.md` — plugin routes sit under `/api/`, conventionally
  `/api/<slug>/…`, not always under the slug. Links into the new pages.
- `development/README.md`, `development/plugins/README.md`, `development/workflow/README.md` —
  row description and links.

## 2026-09-29 12:53 — McHarbor 2026.10.01 — Webhook secrets: the interface and the terminal

Written against `src/backend/modules/gitops/{routes,handler,webhook_secret}.go`, `src/frontend/modules/gitops/components/WebhookSecretPanel.tsx` and `src/cli/internal/cli/cmd_gitops_webhook_secret.go`.

### Added
- `gitops/webhook-secret/README.md` — what the secret authenticates, the GitOps page section, show-once behaviour, provider setup, rotate and remove, the CLI, the three routes.
- `cli/reference/mcharbor_gitops_webhook-secret*.md` — generated reference for `show`, `rotate` and `remove`.

### Changed
- `gitops/README.md` — index row for the new page.
- `cli/README.md` — Commands table row for `gitops webhook-secret`, with `gitops.view` and `gitops.manage`.
- `api/endpoints/gitops.md` — the three `/api/gitops/repos/{repoId}/webhook-secret` rows.
- `cli/reference/mcharbor_gitops.md` — regenerated; it now also lists `gitops preview`, whose reference pages were added alongside.

## 2026-09-29 12:35 — McHarbor 2026.10.01 — Development section limited to src and scripts/development

Written against `src/backend/core/plugin/{contract,specs,services}/`,
`src/backend/core/pluginruntime/`, `src/frontend/core/plugins/`,
`src/frontend/resources/hooks/`, the contract tests under `src/`, and `scripts/development/`.

### Changed
- `development/hooks/README.md` — now the extension hook points in `src/`: the backend
  registries, optional interfaces, adapter families and `HostContext`; the frontend mount
  points, their contexts, form slots and `window.McharborHost`; and the shared React hooks.
  Notes that `SCIMHandler` is declared but not dispatched.
- `development/contracts/README.md` — now the plugin contract (files, what the host enforces,
  why changes arrive as optional interfaces, CLI declarations) and the contract tests under
  `src/`.
- `development/workflow/README.md` — now only `src/` and `scripts/development/`: toolchain,
  source layout and conventions, every build script, `catalog.sh`, dev-data helpers, testing.
- `development/README.md`, `development/plugins/README.md`, `development/plugins/developing.md`,
  `README.md` — descriptions and rule statements no longer point outside `src/` and
  `scripts/development/`.

### Removed
- `development/assistant/README.md` and `development/quality/README.md` — out of scope for
  this section.

## 2026-09-29 12:24 — McHarbor 2026.10.01 — Development section

Written against `.claude/settings.json`, `.claude/hooks/*.sh`, `scripts/hooks/*.mjs` (and
`rules/`, `lib/`), `scripts/sanity/{gate.ps1,run-all.ps1,README.md}`, `Makefile`,
`scripts/lint/ruleguard/rules.go`, `src/frontend/package.json`, `.github/workflows/test.yml`,
`tests/run.ps1`, `.mcp.json`, `.claude/{rules,skills,agents,reference}/`, and the contract
tests in `src/backend/{api,core/rbac,core/apispec,core/pluginruntime,core/agent,core/db}/` and
`src/frontend/test/`.

### Added
- `development/README.md` — the section index, a six-step quick start, and pointers to the
  internal docs that stay outside this set (`.devdocs/testing/`, `.instructions/`,
  `.claude/reference/`).
- `development/workflow/README.md` — toolchain, repository layout, running and building every
  artifact, what a rebuild does not reach, the working rules, the test runner, promotion, and
  Windows traps.
- `development/hooks/README.md` — every Claude Code hook by event, with what it catches, whether
  it blocks and its timeout. Also the rule modules, the Stop/SubagentStop hand-back gate
  (file attribution, changed-line scoping, checks, reply lines, outcomes), the manual gate and
  its exit codes, local hooks, state files, and how to change a hook.
- `development/contracts/README.md` — every contract test: permissions, route gating and the
  OpenAPI document with its three generated consumers, architecture, plugins, the agent
  transport, migrations, the frontend floor, i18n, and the prose contracts.
- `development/quality/README.md` — linters and ruleguard rules, suppressions, the sanity
  suite with parameters, verdicts and checks, exemption markers, i18n tooling, and which CI
  steps block.
- `development/assistant/README.md` — where the Claude Code configuration lives, all 26 rules
  and when each loads, skills, agents with their models, MCP servers, reference pages, and what
  a reply owes.
- `development/plugins/README.md`, `development/add-ons/README.md` — indexes for the moved
  developer pages.

### Changed
- Moved every development page already in the set into `development/` (68 pages):
  `plugins/developing.md`, `plugins/architecture.md` and `plugins/authoring-cli/` →
  `development/plugins/`; `plugins/<family>/<slug>/developer.md` (55) →
  `development/plugins/<family>/<slug>.md`; `<add-on>/developer.md` (6) →
  `development/add-ons/<add-on>.md`; `workflows/developer/**` → `development/workflows/**`.
  284 links in 148 pages were repointed. No page's content changed apart from its links.
- `README.md` — a Development row in Sections and Start here. The Plugins row and the
  folder-layout example no longer list `developer.md`.
- `plugins/README.md` — a plugin folder now holds three pages, and the developer notes are
  linked from Development.

## 2026-09-29 02:10 — McHarbor 2026.10.01 — Plugin isolation and families

Written against `.claude/rules/plugin-authoring.md`, `src/cli/internal/cli/cmd_plugin_dev.go`
(`pluginSlugPrefixes`), `scripts/sanity/plugin-isolation/check.ps1`,
`scripts/sanity/duplication/{check.ps1,detect.mjs,accepted.json}`.

### Added
- `how-to/plugin/isolation-and-families.md` — scaffold instead of copy, the family slug
  prefixes, no cross-plugin imports and no plugin SDK (and why), `addon-*` as absolute, family
  bookkeeping in `accepted.json` with decisions D-1/D-2/D-4, naming every sibling on a family
  fix, the 0.03 drift check, and the contributor checklist.

### Changed
- `how-to/plugin/README.md` — the page table, "Where plugins live" and Related link to the new
  page.

## 2026-09-28 22:27 — McHarbor 2026.10.01 — Unknown database driver refused

Written against `core/dbconfig/dbconfig.go` (`Resolve`) and `core/config/config.go` (`DBConfig`).

### Changed
- `getting-started/configuration/README.md` — `MCHARBOR_DB_DRIVER` lists `mssql`; every accepted
  spelling; the startup error an unknown value now produces; `MCHARBOR_DB_DSN` names the SQL
  Server URL form.
- `getting-started/deployment/compatibility.md` — an unknown value stops the start, replacing the
  22:02 wording that it started on SQLite.
- `settings/system/high-availability/README.md` — the SQL Server section says the same.

## 2026-09-28 22:02 — McHarbor 2026.10.01 — SQL Server active/passive validated

Written against `core/config/config.go` (`DBConfig`), `core/coordinator/coordinator.go`,
`deploy/helm/mcharbor/templates/_helpers.tpl` and a `scripts/ha/failover-check.sh` run on
SQL Server 2022 (16.0.4295): takeover 4.6 s after a kill and 4.6 s after a clean stop.

### Changed
- `getting-started/deployment/compatibility.md` — SQL Server row: active/passive validated on
  2022, active/active readiness-gated; the active/passive paragraph names `sp_getapplock` and
  four backends; the SQL Server paragraph drops "single node", adds its two database
  requirements and the `MCHARBOR_DB_DRIVER=mssql` fix; the driver-value sentence now says an
  unknown value starts on SQLite without an error, which is what the code does.
- `getting-started/deployment/README.md` — both active/passive topologies list PostgreSQL,
  MySQL/MariaDB or SQL Server.
- `getting-started/deployment/kubernetes.md` — `externalDatabase.driver` takes `mssql`, and
  `mysql` is no longer described as single-mode only; the refusal row names the four backends.
- `settings/system/high-availability/README.md` — requirements, active lock and
  `externalDatabase` gate include SQL Server; new "SQL Server" section.
- `settings/system/database/README.md` — PostgreSQL and SQL Server card texts, and the intro
  sentence that called SQL Server single-node.

## 2026-09-28 16:46 — McHarbor 2026.10.01 — Plugin toolchain guard, demo vault

Written against `core/pluginruntime/toolchain.go` and `modules/demo/seed_vault*.go`. The
Go 1.27.1 version strings in `how-to/plugin/abi-and-libc.md` were already moved by the bump
itself.

### Changed
- `how-to/plugin/abi-and-libc.md` — new "A toolchain mismatch fails one plugin, not the
  host": why `plugin.Open` can no longer be trusted to reject a stale `.so` on Go 1.27, the
  build-info check that now runs first, the exact log and loader-status message, the
  `plugin has no Go build info` case, and that the boot repair does not fire on a toolchain
  bump because `built_for` records `VERSION`.
- `plugins/architecture.md` — "When a plugin does not load" gains the toolchain-mismatch row.
- `plugins/developing.md` — Debugging gains the same row.
- `settings/system/demo-mode/README.md` — new "Secrets vault" section: the sixteen seeded
  secrets by scope, why a small estate carries fewer, the stale / unused / never-revealed
  states it demonstrates, how values are derived and that reveal is still gated; a "What
  goes wrong" row for an older `demo.db`.

## 2026-09-28 11:42 — McHarbor 2026.10.01 — Runbook export, editing a schedule

The two pages the 03:40 entry recorded as owed rather than written blind. Both features have
shipped, so both are written against the code.

### Added
- `oncall/runbooks/export.md` — the three export formats and which permission each needs; the
  JSON file format field by field with a worked example; why `position` is not renumbered; what
  the file deliberately omits (ids, environment, author, service principal) and why a principal
  in particular cannot travel; the filename rule and the punctuation-only fallback; that the PDF
  and Word document are the `runbooks` report scoped to one runbook, stay in the report library,
  and never print a step's action parameters; the `runbook.exported` audit row; and the honest
  absence of both an import route and a `runbook export` CLI command.

### Changed
- `oncall/runbooks/README.md` — the list's table/card toggle, its search, and the readable
  schedule that search and sort actually read; a new "Exporting one" section pointing at
  `export.md`; `export.md` in Related.
- `settings/automation/schedules/README.md` — new "Creating and editing one": **Add Schedule**
  and **Edit schedule** open the same dialog, the per-field create/edit table, why **Active**
  is edit-only, that **Cron Expression** is the readable builder rather than a text box, the
  `schedules.manage` gate, and that editing exists so a schedule no longer has to be recreated
  at the cost of its execution history.
- `settings/automation/schedules/reference.md` — **Description** row added; **Status** is now
  **Active** and says it is edit-only; two new "When something does not behave" rows for the
  disabled edit button and the absent Active switch.

## 2026-09-28 01:55 — McHarbor 2026.10.01 — the runbooks report

### Changed
- `reporting/reports/README.md` — the `runbooks` type joins the assurance table and the
  sources table, gains a section explaining the scoped and unscoped documents and the PDF /
  DOCX export on the Runbooks page, and a line saying what it deliberately never prints.

## 2026-09-28 01:20 — McHarbor 2026.10.01 — instance backup destinations

### Changed
- `api/endpoints/instance-backups.md` — the create body takes `locationIds`, the export
  returns `destinations[]`, and the schedule bodies take `locationIds` in place of
  `locationId`. Says what the retained single-destination fields now summarise.
- `settings/system/instance-backup/schedules-and-verification.md` — **Also copy to** takes any
  number of locations; a run fails only when no destination accepted the export; saving
  replaces the whole set.
- `settings/system/instance-backup/export.md` — documents **Also copy to** and the **Copies**
  column on the manual export, and corrects **Deleting**, which still claimed a copy at a
  storage location was left alone. It has been removed with the backup since 2026-09-28.

## 2026-09-28 03:40 — McHarbor 2026.10.01 — Runbook export, schedule editing, offsite instance backups

### Changed
- No `.documentation/**` page changed in this pass. The runbook JSON export, the Runbooks
  card/table toggle, schedule editing in Settings → Automation, the offsite option on a manual
  instance backup, the Report Studio search and the tooltip work are all recorded in the root
  `CHANGELOG.md`; none of them contradicts an existing reference page, and the pages that would
  describe them do not exist yet.

### Note
- Owed, and tracked rather than written blind: a `runbooks/` folder documenting the export file
  format and the attachment kinds, and a line in `settings/automation/` for editing a schedule.
  Both are listed in `.references/todo/2026-09-28-runbook-document-export.md` and
  `.references/todo/2026-09-28-schedule-cli.md` so they are written against the shipped behaviour
  rather than from intent.

## 2026-09-28 01:55 — McHarbor 2026.10.01 — Plugin authoring: scaffold from the CLI

### Changed
- `plugins/developing.md` — § "Start from the skeleton" is now § "Scaffold it": a plugin is created with `mcharbor plugin dev new <slug>`, which writes it from a template embedded in the CLI binary rather than from a directory in the tree. Lists the slug families the packager accepts, and states that a plugin is not started by copying a sibling.
- `plugins/catalog.md` — § "Not in this list": the new-plugin template is no longer in the tree at all.
- `plugins/compatibility.md` — regenerated. The two `_example-skeleton*` rows are gone and the plugin count is 68.
- `plugins/authoring-cli/README.md` — the `plugin dev new` row describes the embedded template and no longer documents `--from`, which is removed.
- `how-to/plugin/README.md` — § "Where plugins live" points at the command instead of "copy it, rename the folder", with the reason a sibling is the wrong starting point.
- `cli/reference/mcharbor_plugin_dev_new.md` — synopsis and options match the new help text; the `--from` option is gone.

## 2026-09-27 20:40 — McHarbor 2026.10.01 — System Containers: restoring into another id range

### Changed
- `system-containers/backups/README.md` — new "Restoring into another id range": the archive holds host ids, the host re-owns the rebuilt tree into the target's range before the swap (lchown, mode and capability re-applied, ACLs and v3 capability root ids remapped, privileged to unprivileged and back), owners outside the source range refused, where the source range comes from (runs, container, manifest `idMap`, the tree itself), `err.ct.backup_idmap_conflict` (409), and the failed run from an agent that sends no ownership acknowledgement. The manifest row now lists `idMap`; five new "What goes wrong" rows, including what to do about containers restored across ranges by addon-lxc `2026.09.11` or older.
- `system-containers/troubleshooting.md` — row for the subuid capability item's old "room for N containers"; the migration list runs to `0004_backup_idmaps.sql`.

## 2026-09-27 19:36 — McHarbor 2026.10.01 — System Containers: dir-pool incrementals, console, stats

### Changed
- `system-containers/backups/README.md` — new "Why a dir pool's live copy is never an incremental" (tar matches directories by inode; the listing origin; the four full-copy reasons); the dir-pool row no longer claims large incrementals; restoring now covers the refusal of pre-fix dir-pool chains (`err.ct.backup_chain_unrestorable`, 409) and the recreate cleanup; three new "What goes wrong" rows.
- `system-containers/README.md` — new "The console and the init system": init detected from the rootfs, the inittab set up at create from an image, job control off on the console, exec sized 80×24.
- `system-containers/troubleshooting.md` — rows for the tty1–6 getty loop, "job control turned off", the stats fields, and the `memory.low` throttle.

## 2026-09-27 23:59 — McHarbor 2026.10.01 — Device path guard, VM passthrough holders, same-backend database move

### Changed
- `screens/containers/devices/README.md` — container paths are unique per container; the free-path suggestion and the warning.
- `virtual-machines/configuration.md` — `attachedTo` on host devices and the attach-dialog warnings.
- `settings/system/database/README.md` — **Move to another &lt;backend&gt; database** and the same-target refusal.

## 2026-09-27 22:50 — McHarbor 2026.10.01 — Agent releases from the McHarbor catalog, several versions side by side

### Changed
- `agents/releases/README.md` — the default source is the mirror `https://www.mcharbor.eu/catalog/agents/index.json`; a mirror may be named by its index file.
- `agents/releases/README.md` — the version list, **Other versions** → **Pull version**.
- `agents/releases/mirror-contract.md` — the index-file form, the `versions` field, `<version>/<build>/` folders with the flat fallback, and the `agent/catalog/` tree `publish-agent-catalog.mjs` writes.

## 2026-09-27 22:30 — McHarbor 2026.10.01 — SQL Server both ways, demo Git/GitOps, restore ownership badge

### Added
- `settings/system/demo-mode/README.md` — what demo mode seeds, including Git and GitOps, and what it keeps offline.

### Changed
- `settings/system/database/README.md`, `reference.md` — SQL Server as a target and as a source, the in-use backend, catch-up batch sizing, troubleshooting rows.
- `system-containers/backups/README.md`, `compute-foundation/troubleshooting.md` — Files-tab ownership inside a container rootfs; the restore ownership badge.
- `settings/system/README.md` — demo-mode index row.

## 2026-09-27 20:45 — McHarbor 2026.10.01 — Device picker, system containers verified on a live host

### Added
- `screens/containers/devices/README.md` — the host device picker: what is listed, the stable path it saves, permissions, the `host.view` key.

### Changed
- `system-containers/backups/README.md`, `system-containers/troubleshooting.md` — full backups for running dir-pool containers and why; refused legacy chains; restoring into another id range; console, shell and busybox init; stats; the start and staging behaviour.
- `screens/containers/README.md`, `fields.md`, `troubleshooting.md` — the devices section and its permission row.

## 2026-09-27 17:00 — McHarbor 2026.10.01 — Runbook plugin steps, LDAP sign-in, System Containers fixes

### Added
- `oncall/runbooks/plugin-steps.md` — every plugin-backed runbook step with its route and permission keys.

### Changed
- `oncall/runbooks/README.md` — the editor dialog, selectors, attaching to plugin objects.
- `plugins/identity/ldap/**`, `identity/README.md`, `plugins/developing.md`, `screens/security/identity-setup/README.md` — LDAP sign-in through `POST /api/identity-ldap/auth`, host-applied lockout/MFA/session, the corrected scopes.
- `system-containers/configuration.md`, `system-containers/backups/README.md` — the `/api/system-containers` prefix; create from image, delete, and the backup error hint.

## 2026-09-27 14:35 — McHarbor 2026.10.01 — Host services, host update recovery, database fixes

### Added
- `screens/environments/services/README.md`, `screens/environments/services/troubleshooting.md` — the Services tab: fields, keys, protected units, the drop-in model, routes, the agent build it needs, and what goes wrong.
- `settings/updates/host-os/README.md` — Host OS updates for the machine McHarbor runs on, how it reaches that host, and the keys.

### Changed
- `screens/environments/README.md` — "When a package cannot be downloaded", with the per-manager table for Skip unavailable packages and the automatic retry.
- `api/endpoints/host.md`, `settings/updates/README.md` — the self-host routes and the new option.
- `settings/system/database/README.md`, `reference.md` — values above 2 GiB on PostgreSQL/MySQL, migration 119, the automatic SQLite optimize.
- `getting-started/deployment/compatibility.md`, `getting-started/deployment/README.md` — SQL Server row, active/active readiness-gated.
- `screens/environments/services/*` — the agent build floor is `202609271429`.

## 2026-09-27 13:40 — McHarbor 2026.10.01 — Agent releases, unattended runbooks, GitOps deploys, debug shell, recreate, HA streams, database validation

### Added
- `agents/releases/README.md`, `agents/releases/mirror-contract.md` — the agent release store, verification, settings, serving precedence and the mirror layout.
- `oncall/runbooks/unattended.md`, `screens/security/service-principals/README.md` — unattended runs and service principals.
- `gitops/promotions/README.md` — how a promotion checks out, deploys and records its outcome.
- `screens/containers/debug-shell/README.md` — the debug shell, BusyBox provenance and cleanup.
- `getting-started/deployment/content-security-policy/README.md`, `getting-started/deployment/security-posture/README.md`, `screens/security/mfa-enforcement/README.md` — indexed from their parents.

### Changed
- `agents/**`, `getting-started/installation/**`, `settings/**/agents` — installs and updates only from McHarbor, no GitHub fallback.
- `gitops/README.md`, `gitops/previews/README.md` — previews deploy the pull request; the forge probe.
- `oncall/runbooks/README.md` — unattended runs exist.
- `system-containers/backups/README.md` — recreating a deleted container; manifest row corrected.
- `settings/system/high-availability/active-active.md`, `high-availability/README.md` — what is relayed between nodes.
- `getting-started/deployment/compatibility.md`, `getting-started/deployment/README.md`, `deployment/kubernetes.md` — SQL Server row, MySQL/MariaDB active/passive validated, active/active readiness-gated, where `deploy/` and `packaging/` differ.
- `cli/README.md` — `agent releases`, `settings`, `runbook automate|principals`, `gitops pipeline promote --wait`, `container exec --debug`, `lxc backup recreate`.
- `screens/containers/**`, `api/endpoints/containers.md` — debug-shell routes and permission.

## 2026-09-27 12:20 — McHarbor 2026.10.01 — Dir-pool container backups without a freeze

### Changed
- `system-containers/backups/README.md` — a running dir-pool container is copied with no freeze and recorded as **Live copy**, which is not point-in-time; consistency table, dir row and the dir paragraph rewritten.

## 2026-09-27 11:55 — McHarbor 2026.10.01 — Compliance report as Word and PDF

### Changed
- `screens/enterprise/compliance.md` — **Refresh** and **Download report** are in the page header; the report format is JSON, Word (.docx) or PDF (.pdf), printable HTML removed, and what the PDF does with characters Helvetica cannot draw.

## 2026-09-27 11:45 — McHarbor 2026.10.01 — Internet-facing hardening, attestations, container-backup snapshots

### Added
- `getting-started/deployment/security-posture/README.md` — the boot-time `security posture:` warnings, each with the variable that silences it, and what an internet-facing install needs regardless of code.
- `getting-started/deployment/content-security-policy/README.md` — the default policy, its two deliberate relaxations, `CONTENT_SECURITY_POLICY` / `CONTENT_SECURITY_POLICY_REPORT_ONLY`, and the SAML POST-binding exception.
- `screens/security/mfa-enforcement/README.md` — `security.mfa_required` (off / admins / all), what a covered user sees, which routes stay reachable, and recovering a locked-out administrator.
- `compliance/attestations/README.md` — fields, the two routes, refusal reasons, `compliance.attest` versus `compliance.manage`, and what an attestation does not freeze.

### Changed
- `compliance/soc2/README.md`, `compliance/iso-27001/README.md`, `compliance/evidence-integrity/README.md` — the review-record rows move from *not covered* to *evidenced*, naming the attestation routes.
- `compliance/README.md` — index entry, permission and route rows for attestations.
- `api/settings/reference.md`, `api/conventions/authentication.md`, `api/endpoints/auth.md` — the three `security.lockout_ip_*` settings and per-address lockout.
- `system-containers/backups/README.md` — per-backend snapshot table (btrfs, ZFS, LVM thin, dir), leftover cleanup, three new failure rows.
- `cli/README.md` — `compliance attest` / `compliance attestations` rows, `--allow-unsigned` on `plugin install|update`, stale "not yet registered" note removed.
- `plugins/architecture.md`, `plugins/overview.md` — unsigned-install consent is server-enforced.
- `getting-started/deployment/README.md`, `getting-started/README.md`, `getting-started/configuration/README.md`, `screens/security/README.md` — index entries and env rows for the new pages.
- `getting-started/prerequisites/README.md`, `settings/system/database/README.md` — "active-active" corrected to multi-node active/passive, the mode that exists.

## 2026-09-27 04:45 — McHarbor 2026.10.01 — Plugin CLI commands, system-container backups, and the roadmap run

### Added
- `plugins/cli-commands/README.md` — the authoring page for the plugin→CLI contract: the optional
  interface, the seven interaction kinds and what each requires, flags and dotted body paths, root
  naming and the names a plugin cannot have (aliases count), the permission-agreement rule and why
  an undeclared route cannot satisfy it, the three risk levels and why a plugin does not choose its
  own confirmation rules, how the spec reaches an operator, and a table of what goes wrong.
- `system-containers/backups/README.md` — what an artifact contains, where it goes, the two
  permission keys, restore modes, the quiesce rule and what happens when neither mechanism is
  available.
- `getting-started/deployment/compatibility.md` — the compatibility matrix: version against
  database backends, agent floors, HA modes, plugin store modes and the Docker and Kubernetes
  versions tested against. The agent floor rows are read from the constants, so the historical
  gates are quoted rather than rewritten.
- `compliance/` — a new section with an index and four folders: `cis-docker-benchmark/`, `soc2/`,
  `iso-27001/` and `evidence-integrity/`. The last one is the important one: it states where
  McHarbor's audit evidence is weaker than it sounds, control by control.
- `oncall/runbooks/README.md` and `incidents/runbooks/README.md` — the runbook engine from the two
  sides an operator meets it from, plus `oncall/offline.md`.
- `gitops/previews/README.md` — preview environments, including the two limits stated plainly: a
  webhook now needs a secret, and promotion does not yet deploy into the environment it creates.
- `plugins/authoring-cli/README.md` — the local `plugin dev` toolchain, with a section of its own on
  why it has no permission keys.
- `cli/reference/` — seven regenerated command pages.

### Changed
- `cli/README.md` — a *Plugin commands* section replacing the claim that a plugin's capabilities are
  unreachable from `mcharbor`: the six roots with their aliases and real permission keys, the two
  scoping notes that differ from the rest of the CLI (`k8s` is cluster-scoped, and its thirteen
  commands are thirteen because the plugin registers thirteen routes), a warning that `ct` and `ctr`
  mean different things, and rows for the Support, Plugin authoring, Interactive screen, Capacity,
  Runbook, Compliance and Cluster HA groups. The *Not in this release* section was rewritten: it had
  claimed support bundles had no server endpoint, which stopped being true when `modules/support`
  landed.
- `plugins/README.md` — indexes the two new plugin pages.
- `getting-started/deployment/kubernetes.md` — the long-lived WebSocket and SSE paths enumerated by
  name, and a note that Docker Compose remains the supported default.
- `getting-started/deployment/README.md` — links to the compatibility matrix.
- `oncall/README.md` — corrected: it said the on-call view added no permission keys, which the
  runbook engine changed.
- `system-containers/README.md` — backups added to the index, permissions and migrations.

## 2026-09-27 04:26 — McHarbor 2026.10.01 — Compliance packs: evidence for a control framework

### Added
- `compliance/README.md` — the new section index: what a compliance pack is, its three parts
  (mapping, check runner, report), the three verdicts a control can carry, the verdict
  vocabulary, the permission keys, the routes as mounted, retention, and what a pack does not do.
- `compliance/cis-docker-benchmark/README.md` — the mapping for the first framework: 38 controls,
  31 checked mechanically, 2 evidenced, 5 not covered, with the evidence source named per row and
  the two thresholds the pack chose stated so a reader can disagree with them.
- `compliance/soc2/README.md` — the SOC 2 evidence mapping. No check runner; CC6.3's review
  requirement is recorded as **not covered**, because no `reviewed_at`, `reviewed_by` or
  `last_reviewed` column exists anywhere in McHarbor's schema.
- `compliance/iso-27001/README.md` — the ISO/IEC 27001 Annex A evidence mapping, with clauses 9.2
  and 9.3 recorded as not covered for the same reason.
- `compliance/evidence-integrity/README.md` — what the audit log's tamper-evidence does and does
  not prove, per configuration: the chain is a keyed HMAC and seals nothing when
  `MCHARBOR_SECRET` is unset, the export "signature" is an HMAC under the instance's own key and
  cannot be verified by an external auditor, the export is capped at 10,000 rows, write-once
  ships off with a sanctioned-delete bypass, and forwarding ships as a plugin so a plain install
  forwards nothing. Ends in a checklist to run before citing the log as evidence.

### Changed
- `README.md` — a Sections row for the new Compliance section, and a "Produce evidence for an
  audit" row in *Start here*.
- `cli/README.md` — a Commands row for `compliance packs` / `runs` / `results` / `run`, with
  `compliance.view` and `compliance.manage`, noting that the command file is not yet registered
  in `root.go`.

## 2026-09-27 02:51 — McHarbor 2026.10.01 — Reporting: sixteen new report types and the report catalog

### Added
- `reporting/reports/README.md` — the report catalog: every built-in and contributed type with
  its levels and period, what the ten governance and resilience types read and which
  permission each needs, what those reports never print, what the newer contributed types
  cover, and how option labels resolve.

### Changed
- `reporting/README.md` — where report types come from (original set, two families, contributing
  plugins); backend size; catalog added to the section index.
- `reporting/developer.md` — source layout regenerated; new "Adding a report type" section
  covering the original set, report families, and the conventions for contributed types
  (namespaced label keys, `reports.options.<key>`, accepted status words, `SourceStatus`).
- `virtual-machines/developer.md`, `system-containers/developer.md`,
  `compute-foundation/developer.md` — the new `reports_*.go` files in the source table.
- `virtual-machines/README.md`, `system-containers/README.md`, `compute-foundation/README.md`,
  `plugins/logging/siem/README.md`, `plugins/logging/syslog/README.md` — link to the report
  catalog.
- `plugins/logging/siem/configuration.md`, `plugins/logging/syslog/configuration.md` —
  `reporting.adapter.register` in the host scopes table.
- `plugins/logging/siem/developer.md`, `plugins/logging/syslog/developer.md` — the delivery
  report provider, its permission pair, and why a failed registration does not stop the plugin.

## 2026-09-27 02:09 — McHarbor 2026.10.01 — Reconciler: plugin kinds and selectors

### Added
- `plugins/desired-state/README.md` — the `desiredstate` contract, which plugins implement it
  and with which properties, the enforcement rules, and what goes wrong.

### Changed
- `screens/reconciler/README.md` — plugin kinds in **What to watch**; the form's selectors,
  **Enter manually…**, **Not managed** and **Use current values**.
- `plugins/README.md` — index row.
- `api/endpoints/gitops.md`, `api/endpoints/README.md` — the five `/api/reconciler/kinds` routes,
  the plugin fields of `POST /api/reconciler`; counts.

## 2026-09-27 01:43 — McHarbor 2026.10.01 — VM stop reasons and guest health

### Changed
- `incidents/README.md` — Virtual Machines signals: unexpected stops, guest-initiated
  shutdowns, guest frozen, disk full inside the guest, clock drift; the lifecycle actions and
  QEMU events in the evidence; the host agent requirement.
- `plugins/incident-sources/README.md` — the Virtual Machines signal list.

## 2026-09-27 01:19 — McHarbor 2026.10.01 — Notifications search and filters

### Changed
- `screens/notifications/README.md` — search, the All / Unread / Read chips and the level
  filter, all server-side.
- `api/endpoints/monitoring.md`, `api/endpoints/README.md` — the list's `q`, `mode`, `level`,
  `status` parameters and `GET /api/in-app-notifications/counts`; counts.

## 2026-09-27 01:15 — McHarbor 2026.10.01 — Audit coverage: uninstalled plugins, and a section that described the wrong screen

### Changed
- `screens/audit/README.md` — Coverage figures corrected to the four the page renders
  (`<n>% covered`, Routes requiring audit, Mapped to an action, Unmapped); removed an
  "Events" figure and a quoted sentence that come from a locale key no component reads;
  named `audit_action_route_map` as the register behind the numbers; new **Plugin activity**
  subsection on the Uninstalled marker and why a removed plugin keeps its row.
- `screens/audit/fields.md` — plugin events carry a last-event date, an event count and an
  **Uninstalled** marker.
- `screens/audit/troubleshooting.md` — "Check the Overview tab" replaced (the page has no
  Overview tab); new row for a removed plugin still listed under Coverage.

## 2026-09-27 01:09 — McHarbor 2026.10.01 — Plugin incident sources, CLI self-signed toggle

### Added
- `plugins/incident-sources/README.md` — the `incidentsource` contract: subject types, signals,
  evidence sections, recovery, and which plugins implement it.

### Changed
- `incidents/README.md` — incidents raised by the KVM, LXC, Kubernetes and Swarm plugins.
- `plugins/README.md` — index row for incident sources.
- `api/endpoints/incidents.md`, `api/endpoints/README.md` — `GET /api/incidents/sources`; counts.
- `cli/README.md` — the **Server uses a self-signed certificate** toggle.

## 2026-09-27 00:55 — McHarbor 2026.10.01 — Container stats, shared streams, table selection

### Added
- `agents/stats/README.md` — push and pull container stats: the four paths and their cost,
  the **Container stats** card and `GET /api/metrics/stats-path` (`host.view`), how push
  works (one batch in flight, the offline-buffer fallback, dedup, backpressure), the
  **Stats push interval** setting, the version gate (2026.09.01 build 202609251653), updating
  a native agent by hand, and what goes wrong.

### Changed
- `agents/README.md`, `README.md` — index entries for the new page.
- `agents/configuration/README.md`, `settings/system/agent/README.md`,
  `settings/system/agent/reference.md` — **Metrics collection** defaults to **On** (it
  said Off; `DefaultAgentSettings` turns it on); the ~2s per container
  cost applies only to agents that cannot push; new **Stats push interval** row; removed "the
  background collector skips agent environments".
- `agents/protocol/README.md` — new *Container stats* section: `stats_subscribe`,
  `stats_push`, `stats_push_ack`.
- `agents/operations/README.md`, `agents/troubleshooting/README.md`,
  `agents/use-cases/README.md`, `screens/containers/troubleshooting.md`,
  `screens/environments/troubleshooting.md` — symptoms and fixes rewritten around push
  versus pull.
- `api/conventions/streaming.md` — the agent stats constraint now names the push path, and
  `GET /api/events/stream` is documented as one shared Docker subscription per environment.
- `screens/table-views/README.md` — new *Selecting rows* (**Select all N matching**, not on
  server-paged tables) and *Rows per page* (saved with the layout and applied on open).
- `screens/README.md` — the shared *Lists* row mentions **Select all N matching**.
- `screens/environments/README.md` — the Overview tab lists the **Container stats** card.

## 2026-09-27 00:48 — McHarbor 2026.10.01 — Endpoint reference completed

### Added
- `api/endpoints/governance.md` — the approval queue and rules, break-glass accounts and
  sessions, `POST /api/governance/simulate`, `GET /api/governance/conflicts`, and the two
  access-review exports (23 routes).
- `api/endpoints/secrets.md` — the secrets vault: metadata, rotation, references, apply,
  rollback and the step-up-gated reveal (14 routes).
- `api/endpoints/settings.md` — the settings API route table, including
  `PUT /api/settings/branding` and the public `GET /api/branding` (27 routes).
- `api/endpoints/incidents.md` — incidents, findings, narration settings, ITSM channels and
  links, and the public `POST /api/incident-webhooks/{token}` (19 routes).
- `api/endpoints/instance-backups.md` — instance export, key file, schedules, verification,
  upload, plan and restore (17 routes).
- `api/endpoints/database.md` — the active database, connection test, health check and repair,
  migration and cleanup (11 routes).
- `api/endpoints/support.md` — diagnostics, the encryption-key source, the state inventory,
  the pre-upgrade check and support bundles (10 routes).

### Changed
- `api/endpoints/README.md` — the seven new pages; Incidents and Settings now point at their
  endpoint pages; every count recomputed from the tables (724 endpoints across 28 pages).
- `api/endpoints/auth.md` — `POST /api/auth/sudo` with its scopes, and the seven
  `/api/table-views/*` routes.
- `api/endpoints/environments.md` — the public agent binary download, agent probe,
  prerequisite install, redeploy, saved SSH access and health history, environment
  duplicates, merge and connection migration (13 routes).
- `api/endpoints/monitoring.md` — the audit denials and AI trails, audit retention, the log
  forwarder routes, and channel adapter capabilities (13 routes).
- `api/endpoints/system.md` — cluster readiness, startup health, failover, drain and resume,
  `GET /api/livez`, `GET /api/readyz` and `GET /api/updates/agents`; the cluster status and
  HA migration plan rows now name `cluster.view`, which the routes enforce.
- `api/endpoints/host.md` — `GET /api/metrics`, `GET /api/metrics/stats-path`, host OS info,
  and the OS update state, schedule and stream; the OS update check and apply rows now name
  `host_updates.view` and `host_updates.manage`, which the routes enforce.
- `api/endpoints/security.md` — scanner adapters and scanner instance configuration (6 routes).
- `api/endpoints/identity.md` — identity provider endpoint URLs, mapping preview and SAML
  metadata import; SCIM dry-run and token rotation.
- `api/endpoints/users.md` — bulk account actions, bulk delete and the lifecycle report.
- `api/endpoints/backups.md` — provider plans and provider runs.
- `api/endpoints/api-keys.md` — `POST /api/api-keys/{id}/rotate`.
- `api/endpoints/store.md` — `POST /api/appstore/plugins/{slug}/reconcile`.
- `api/endpoints/networks.md` — `GET /api/networks/host-interfaces`.
- `api/endpoints/ai.md`, `api/endpoints/roles.md` — the endpoint count in the opening line
  now matches the table.

## 2026-09-27 00:35 — McHarbor 2026.10.01 — Endpoint reference and proxy trust

### Changed
- `api/endpoints/users.md` — `GET` / `PUT /api/elevations/elevatable`, the `PUT` body, and
  `permissionLabel` on request rows.
- `api/endpoints/monitoring.md` — `GET /api/alerts/template-reference` and
  `POST /api/alerts/template-preview` with its body.
- `api/endpoints/roles.md` — `GET /api/rbac/policy-reference`.
- `getting-started/configuration/README.md`, `getting-started/deployment/reverse-proxy.md` —
  `MCHARBOR_TRUSTED_PROXY_CIDRS` now governs login throttling, the request log, audit rows,
  password-reset records and `request.ip`, not only API-key usage.

## 2026-09-27 00:31 — McHarbor 2026.10.01 — Alert message templates

### Changed
- `settings/monitoring/alerts/reference.md` — new *Message templates* section: every placeholder
  including the new `{{operator}}`, `{{subjectId}}`, `{{environmentId}}`, `{{alertId}}`,
  `{{time}}`, `{{date}}`, `{{timestamp}}`; per-condition `{{ctx.*}}` values; the reference panel,
  the preview and its two routes.

## 2026-09-27 00:10 — McHarbor 2026.10.01 — Policies, elevations

### Added
- `screens/security/policies/README.md` — how a policy decides at the route gate, the resource
  types from the host and the KVM, LXC and Compute plugins, the permissions picker, every
  variable and function in the expression reference, and what goes wrong.
- `screens/security/elevations/README.md` — requesting and deciding, the routes, and the rule
  for which permissions are requestable (admin choice, legacy flag, default rule).

### Changed
- `screens/security/README.md` — the policies permission row names `rbac.policies.view` /
  `rbac.policies.manage` (it named no key); `users.manage` row covers elevations; both new
  pages indexed.

## 2026-09-27 00:10 — McHarbor 2026.10.01 — Governance, identity, audit center, supportability

### Added
- `screens/security/governance/` — `README.md`, `api-key-rotation.md`, `approvals.md`, `break-glass.md`, `role-templates.md`, `simulator.md`, `user-lifecycle.md`: approval rules and
  requests, the policy simulator, role templates, user lifecycle and bulk actions, break-glass,
  API key rotation.
- `screens/security/scim/README.md`, `screens/security/identity-setup/README.md`,
  `screens/security/access-review/README.md` — SCIM dry run and sync, the provider setup wizard
  with metadata import and the role impact preview, the Effective access tab and catalog export.
- `screens/audit/rbac-denials.md`, `ai-action-trail.md`, `retention.md`, `integrity.md` — the
  denial and AI trail tabs, retention by severity with sealed tombstones, and chain verification.
- `settings/system/support/` — `README.md`, `support-bundle.md`, `diagnostics.md`,
  `state-inventory.md`, `pre-upgrade-check.md`.

### Changed
- `screens/security/README.md` — Governance group, approvals keys, the new pages indexed.
- `screens/audit/README.md`, `actions.md`, `fields.md`, `troubleshooting.md` — tabs, actor and
  severity filters, export columns.
- `plugins/identity/README.md` — links to the setup wizard.
- `settings/system/README.md` — Supportability row.

## 2026-09-27 00:10 — McHarbor 2026.10.01 — HA readiness, startup health, node identity, MySQL runtime

### Changed
- `settings/system/high-availability/README.md` — MySQL 8.4 and MariaDB 11 listed as supported
  shared databases, with a *MySQL and MariaDB* section on the driver-level translation and the
  skipped migration statements; new *Readiness checklist*, *Startup health* and *Node identity*
  sections; `MCHARBOR_HA_MODE=active-active` documented as refused; the two new routes under
  `cluster.view`; MySQL/MariaDB removed from *What is not supported*.

## 2026-09-26 23:51 — McHarbor 2026.10.01 — Enterprise packaging, compliance and environment reference

### Added
- `getting-started/deployment/` — `README.md`, `compose.md`, `kubernetes.md`, `reverse-proxy.md`: topologies, the hardened and external-database Compose files, the Helm chart and generated manifests, Caddy/Traefik/NGINX in front of one or two nodes.
- `getting-started/verifying-releases/README.md` — what the release workflow signs, `cosign verify`, `cosign verify-attestation --type spdxjson`, `cosign verify-blob` for SBOM files and `SHA256SUMS`.
- `screens/enterprise/` — `README.md` (the Enterprise sidebar section and its keys), `compliance.md` (every section, its measurements and verdicts, `GET /api/compliance/posture`, `compliance.view`, the report dialog), `environment-variables.md`.
- `plugins/compatibility.md` — generated matrix of every bundled plugin's `mcharbor:` range against the current and previous version.

### Changed
- `screens/README.md` — Enterprise routes and sidebar section; the "withdrawn" note removed.
- `getting-started/README.md`, `README.md` — Deployment and Verifying releases rows.
- `getting-started/installation/README.md` — reverse-proxy section links the worked configurations.
- `plugins/README.md` — Compatibility row.
- `api/endpoints/system.md` — `GET /api/compliance/posture` and `compliance.view`.

## 2026-09-26 23:20 — McHarbor 2026.10.01 — High availability

### Added
- `settings/system/high-availability/README.md` — active/passive on PostgreSQL: requirements, the four settings, how a node decides its role, what a standby refuses, Make active / Drain / Resume, split brain, plugin package stores, the probes, and what is not supported.

### Changed
- `settings/system/README.md` — High availability row.
- `getting-started/configuration/README.md` — `MCHARBOR_HA_MODE`, `MCHARBOR_PLUGIN_STORE`, `MCHARBOR_ADVERTISE_URL`, `MCHARBOR_RESET_KEY_CHECK`; `MCHARBOR_NODE_ID` now names the node in the topology and audit log.

## 2026-09-26 21:56 — McHarbor 2026.10.01 — ITSM tickets and ticketing plugins

### Added
- `settings/monitoring/alerts/tickets/README.md` — the ticket lifecycle, link states, the outbox and when it stops retrying, status coming back, the inbound route and its protection, routes and keys.
- `plugins/communication/{pagerduty,alertmanager-webhook,zammad,glpi,itop,otrs,request-tracker}/` — README, configuration and troubleshooting for each ticketing plugin.
- `workflows/nodes/integrations/README.md` — Open Ticket, Update Ticket, Resolve Ticket; `workflows/nodes/triggers/README.md` — Ticket Status.

### Changed
- `settings/monitoring/alerts/README.md` — Tickets section and index row.
- `settings/integrations/communications/README.md` — "Ticket status from the ITSM", reserved `_` keys, 18 plugins.
- `plugins/communication/README.md` — "Ticketing and on-call" table; permission key shape corrected to `channels.use_comm_<name>`; Test behaviour qualified.
- `plugins/catalog.md` — the seven ticketing plugins.
- `workflows/README.md`, `workflows/nodes/README.md` and the category and developer pages — 90 built-in nodes.

## 2026-09-26 20:38 — McHarbor 2026.10.01 — Incidents and narration

### Added
- `incidents/README.md` — what opens and resolves an incident, the view, the two permission keys.
- `incidents/narration.md` — opting in, what is sent and removed, the answer's shape, attribution, refusals, on-call.
- `incidents/behaviour.md` — the four detectors and their thresholds.
- `incidents/reference.md` — the twelve routes and the audit events.

### Changed
- `README.md` — Incidents section and a Start here row.
- `api/endpoints/README.md` — the reconciler count (43) and an Incidents row.
- `oncall/README.md` — the narrative on container alerts.

## 2026-09-26 20:03 — McHarbor 2026.10.01 — Drift plans, enforcement and Git sources

### Added
- `screens/reconciler/plans-and-enforcement.md` — plan steps and manual reasons, approving and its re-check, the enforcement conditions, the breaker, the audit events.
- `screens/reconciler/git-sources.md` — document format, syncing rules, Git-managed watches, accepting drift as a pull request.

### Changed
- `screens/reconciler/README.md` — kinds, responses, the three permission keys including `reconciler.enforce`.
- `screens/reconciler/actions.md`, `fields.md`, `troubleshooting.md` — rewritten for responses, plans, Git sources and settings.
- `api/endpoints/gitops.md` — 43 endpoints; *Answering drift* and *Desired state from Git*; `networks`, `capAdd`, `capDrop`, `healthcheck` config keys; the loop is no longer described as observe-only.

## 2026-09-26 19:20 — McHarbor 2026.10.01 — Terraform workflows, plugins and inventory

### Changed
- `terraform/resources.md` — new `mcharbor_workflow` and `mcharbor_plugin` sections (attributes, routes, permission keys, import); data sources `mcharbor_containers`, `mcharbor_images`, `mcharbor_app_catalog`, `mcharbor_plugin_catalog`; three troubleshooting rows.
- `terraform/README.md` — Status now covers Phase 3.

## 2026-09-26 19:01 — McHarbor 2026.10.01 — Scheduled self-updates

### Changed
- `settings/updates/mcharbor/README.md` — updates never land in the middle of work: the check and install schedules, deferral and skipped windows.
- `settings/updates/mcharbor/reference.md` — *Look for a new release*, *Install automatically in this window*, *Keep the window open for (minutes)*; *Check interval* removed; two new troubleshooting rows.

## 2026-09-26 18:25 — McHarbor 2026.10.01 — Instance backup and restore

### Added
- `settings/system/instance-backup/README.md` — what an export holds and leaves out, the four permission keys.
- `settings/system/instance-backup/export.md` — the key (passphrase or key file), the file format, download with step-up, routes.
- `settings/system/instance-backup/restore.md` — the three modes, the plan, refusals, the order of a restore, interruption, the audit anchor and its approval, `mcharbor restore --local`, routes.
- `settings/system/instance-backup/schedules-and-verification.md` — restore rehearsals, schedules, retention, storage copies, the widget, the two alerts, routes.

### Changed
- `settings/system/README.md` — Instance backup row.
- `cli/README.md` — `restore --local` moved out of *Not in this release*; `audit verify` anchors.
- `cli/reference/` — regenerated.

## 2026-09-26 15:11 — McHarbor 2026.10.01 — agent keeps the CLI link

### Changed
- `agents/installation/README.md` — a native agent creates the `mcharbor` link at start-up and after a self-update.

## 2026-09-26 15:00 — McHarbor 2026.10.01 — CLI in the agent binary

### Changed
- `agents/installation/README.md` — the install script links `mcharbor` to the agent; manual install and uninstall lines for the link.
- `cli/README.md` — install row "On an agent host".

## 2026-09-26 14:31 — McHarbor 2026.10.01 — CLI container exec

### Changed
- `cli/README.md` — `container exec` in the command table with its two permission paths.
- `cli/troubleshooting.md` — exec exit status, the terminal requirement, Git Bash path conversion, protected containers.
- `cli/reference/` — regenerated; adds `mcharbor_container_exec.md`.

## 2026-09-26 14:11 — McHarbor 2026.10.01 — CLI audit search and plugin commands

### Changed
- `cli/README.md` — `audit search` and its filters; `plugin install/update/uninstall`; *Not in this release* updated.
- `cli/reference/` — regenerated.

## 2026-09-26 14:05 — McHarbor 2026.10.01 — Drift loop Phase 2

### Changed
- `api/endpoints/gitops.md` — the drift report route and page, the *Desired state drifted* alert condition, the Drift widget.

## 2026-09-26 13:59 — McHarbor 2026.10.01 — Push notifications in each user's language

### Changed
- `oncall/push.md` — notifications follow the recipient's language, then the instance default.

## 2026-09-26 13:57 — McHarbor 2026.10.01 — Audit export key, device login browser

### Changed
- `api/endpoints/monitoring.md` — `GET /api/audit/export` needs `audit.export`.
- `cli/README.md` — `audit export` needs `audit.export`; `login --device` opens the browser, `--no-browser`.

## 2026-09-26 13:26 — McHarbor 2026.10.01 — Drift loop Phase 1

### Changed
- `api/endpoints/gitops.md` — what a desired state can watch (container, stack, environment), how compose is read, the typed `config`, drift classes and `firstSeenAt`, and the observe-only refusal on reconcile.

## 2026-09-26 13:12 — McHarbor 2026.10.01 — CLI device sign-in, CLI downloads, more command groups

### Changed
- `cli/README.md` — install from your McHarbor (*Security → API keys → Command-line client*); signing in with `login --device` and its exit codes; ten new rows in the commands table; the checksum file is `mcharbor_<version>_checksums.txt`; *Not in this release* rewritten for what remains.
- `cli/reference/` — regenerated from the binary (74 new pages).
- `api/endpoints/auth.md` — device sign-in routes (`/api/device/*`), 27 endpoints.
- `api/endpoints/system.md` — CLI download routes (`/api/cli/*`), 31 endpoints.
- `api/endpoints/README.md` — 531 endpoints; Authentication and System rows.

## 2026-09-26 12:40 — McHarbor 2026.10.01 — Pool file delete refuses open files

### Changed
- `compute-foundation/troubleshooting.md` — the in-use refusal from the pool file browser, and how to clear it.

## 2026-09-26 12:27 — McHarbor 2026.10.01 — Trusting the root on a phone

### Changed
- `oncall/install.md` — Android and iOS steps for installing McHarbor's root CA.
- `oncall/push.md` — the background-worker row names the browser's reason and links the steps.

## 2026-09-26 12:16 — McHarbor 2026.10.01 — Push troubleshooting

### Changed
- `oncall/push.md` — *What goes wrong* gains the background-worker message shown when the service worker cannot start.

## 2026-09-26 03:46 — McHarbor 2026.10.01 — On-call phone view and Web Push

### Added
- `oncall/README.md` — the on-call section: the five screens and the key each needs, reaching it, the layout choice, deep links, what stays on the desktop.
- `oncall/install.md` — the manifest, icons and service worker; the trusted-certificate requirement; Android and iOS install; updates.
- `oncall/push.md` — what a push carries and through whom, who receives what, turning it on, the device list, failure handling, the instance VAPID keys.
- `oncall/offline.md` — what is cached and how staleness is shown, what is never cached, sessions that expire in the background.
- `api/endpoints/push.md` — the manifest, icon and `/api/push` routes.

### Changed
- `README.md` — On-call row in Sections and in Start here.
- `api/endpoints/README.md` — Push and install page; 524 endpoints across 22 pages.
- `getting-started/configuration/README.md` — `MCHARBOR_PUSH_CONTACT`.

## 2026-09-26 03:20 — McHarbor 2026.10.01 — API key attribution, connection redaction, approvals

### Changed
- `cli/README.md` — Audit section: rows now name the API key and seal its id; GitOps row gains `gitops approval list/approve/reject` and `gitops.approve`.
- `screens/audit/fields.md` — the User column's "via API key <name>" line and the details' API key row.
- `api/endpoints/environments.md` — connection details are returned only to `environments.manage` holders.
- `api/endpoints/gitops.md` — approve and reject take `{note}`; the resolver is always the caller.

## 2026-09-25 23:15 — McHarbor 2026.10.01 — The mcharbor command-line client

### Added
- `cli/README.md` — new section: install (five platform archives, the CI image, the copy inside the McHarbor container), first use, contexts and where keys are stored, every flag and environment variable, the command groups with the permission keys each needs, how audit attribution works, and what is not in this release.
- `cli/scripting.md` — the frozen exit codes, output formats, the JSON error object, the reversible / disruptive / irreversible confirmation rules, following long-running operations and log streams, a CI example.
- `cli/troubleshooting.md` — certificates, 401 and 403, not found, confirmation refusals, version skew, clock, `doctor`.
- `cli/reference/` — 79 pages generated from the binary with `mcharbor docs markdown`.

### Changed
- `README.md` — Command-line client added to Sections and Start here.

## 2026-09-25 19:35 — McHarbor 2026.10.01 — Query timing, agent spans, agent RPCs, drift loop

### Changed
- `observability/README.md` — rows for `mcharbor_db_query_*`, `mcharbor_agent_rpc_*`, `mcharbor_agent_spans_relayed_total` and the four `mcharbor_reconciler_*` families; "What is not measured yet" replaced by "What is measured where".
- `observability/tracing.md` — the agent's own `agent.proxy` and `docker` spans, why they are relayed rather than exported, clock skew, sampling, the agent version needed, the bounded upload queue.
- `observability/troubleshooting.md` — reconciler lag that keeps rising, and agent spans missing from a trace.
- `api/endpoints/gitops.md` — the background drift loop (observe only, unknown-not-drifted, two-pass confirmation, audit actions) and the drift call's new error on an unreachable environment.
- `getting-started/configuration/README.md` — `MCHARBOR_RECONCILE_INTERVAL`.

## 2026-09-25 18:01 — McHarbor 2026.10.01 — Observability: Prometheus metrics and OTLP traces

### Added
- `observability/README.md` — new section: the `GET /api/metrics` endpoint, its `metrics.scrape` key (scope `global`), the no-I/O guarantee, every metric family with its type and labels, and what is not measured yet (query duration, reconciler lag, agent RPCs other than the Docker proxy).
- `observability/scrape-config.md` — creating a scrape-only API key, the Prometheus job with TLS against McHarbor's own root, the HA note that leader-only work reports from the leader, and importing `packaging/grafana/mcharbor-control-plane.json`.
- `observability/tracing.md` — the OTLP/HTTP variables, off by default, what each span covers, and how `traceparent` crosses the agent hop to the Docker daemon.
- `observability/troubleshooting.md` — the 401/403 codes a scrape can get, x509, empty panels, telling a wedged agent from a slow one, a mass plugin failure, a collector that receives nothing.

### Changed
- `README.md` — Observability added to Sections and Start here.
- `getting-started/configuration/README.md` — `OTEL_EXPORTER_OTLP_ENDPOINT` and `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` rows.

## 2026-09-25 13:55 — McHarbor 2026.10.01 — TLS versions: preferred vs minimum

### Added
- `getting-started/installation/README.md` — a **TLS versions** section: TLS 1.3 as the preferred and shipped floor, TLS 1.2 as the minimum still supported, the exact env line and restart for each direction, the two `openssl s_client` commands that prove which is in force, and the note that a terminating reverse proxy governs what clients actually negotiate.

### Changed
- `getting-started/configuration/README.md` — the `TLS_MIN_VERSION` row now labels the default as preferred, names TLS 1.2 as the minimum accepted, lists both sets of spellings, and links the new section.

## 2026-09-25 13:40 — McHarbor 2026.10.01 — TLS 1.3 is the default floor

### Changed
- `getting-started/configuration/README.md` — the `TLS_MIN_VERSION` row now reads `772` (TLS 1.3) as the default, lists the 1.3 spellings, and says when to drop to `1.2`.
- `getting-started/installation/README.md` — the TLS paragraph now states the 1.3 default and names the clients that need `1.2`: OpenSSL 1.0.2, Java 10 and earlier, TLS-inspecting middleboxes.

## 2026-09-25 13:35 — McHarbor 2026.10.01 — Testing moves to the internal docs

### Removed
- `testing/` — the Testing section (`README.md`, `running.md`, `writing-frontend.md`,
  `writing-backend.md`, `contracts.md`) is developer-only and now lives in
  `.devdocs/testing/`, unchanged.

### Changed
- `README.md` — Sections and Start here no longer list Testing.

## 2026-09-25 13:08 — McHarbor 2026.10.01 — The migration files

### Added
- `settings/system/database/reference.md` — *The migration files*: where the files live,
  how `schema_migrations` records them, and what each of `065_settings.sql` through
  `081_license.sql` adds.

### Changed
- `settings/system/database/reference.md` — the verified set is 82 files; the skipped-on-external-
  drivers table names `072_audit.sql` and `067_rbac.sql` and gains the API-key archive trigger
  in `080_api_keys.sql`.
- `api/settings/reference.md` — the scanner settings copy is attributed to `079_scanners.sql`.
- `testing/writing-backend.md` — the pinned-count example no longer quotes file counts.
- `settings/system/database/README.md` — the Reference row names the migration files.

## 2026-09-25 12:13 — McHarbor 2026.10.01 — Testing section current; Terraform section

### Added
- `terraform/README.md`, `terraform/resources.md` — the Terraform provider in
  `src/terraform-provider-mcharbor/`: provider settings, every resource and data source, import
  IDs, what lands in state, and the permission key each operation needs.

### Changed
- `testing/running.md` — the four-backend migration run, the Terraform provider, redocly validation
  and the live `GET /api/docs` (with `?source=core`), `unrecorded-routes.txt`, the runnable
  Playwright suites (`check:a11y`, `test:visual`, `MCHARBOR_API_TARGET`), runner i18n coverage,
  every CI step plus the `migrations` job, and an empty known-failures list.
- `testing/writing-frontend.md` — *Destructive dialogs: the shared pattern*: `MutationConfirmDialog`,
  `ConfirmDialog`'s `permission` prop, and `describeDestructiveDialog`.
- `testing/contracts.md` — the unrecorded-route contract, the option table (`Request`/`Response`,
  `Scoped`, `Paginated` with `per_page` up to 1000, stream kinds), and plugin routes in the live
  document.
- `testing/README.md` — the `test-floor` rule, and the layer table brought up to date.
- `README.md` — Sections and Start here gain the Terraform section.

## 2026-09-25 11:32 — McHarbor 2026.10.01 — Testing section

### Added
- `testing/README.md` — index: every test layer, where it lives, its runner, and whether CI runs it.
- `testing/running.md` — commands for backend, agent, frontend, the contract set, regenerating
  `api/openapi.json` with `MCHARBOR_EMIT_OPENAPI`, the root `tests/test.cmd` runner and its
  staging, the Playwright suites (not installed), the CI steps, and the known failures.
- `testing/writing-frontend.md` — how to create a frontend test: placement and staged-name
  collisions, the `src/frontend/test/` helpers, the four assertions for a destructive control,
  permissions, MSW, i18n, Radix portals, timing, property tests, and the test floor.
- `testing/writing-backend.md` — how to create a backend test: layout, SQLite fixtures, the
  recording router, plugin-linked packages to leave alone, and the toolchain flags.
- `testing/contracts.md` — the permission and route-gating contracts, each assertion, its fix, and
  when `apispec.Exempt` is allowed.

### Changed
- `README.md` — Sections and Start here gain the Testing section.

## 2026-09-25 01:25 — McHarbor 2026.10.01 — Templates, VM backup actions, default layouts, macvlan in the overview pages

### Added
- `virtual-machines/backups.md` — *Actions*: the per-row actions on the machine's Backups
  tab and the host's Backups page (Back up now, Edit, Delete on a schedule; Restore,
  Delete on a backup; Open from the Backups page), their keys, the deep link into the
  machine's tab, and that Download and Cancel are not offered for machines.
- `screens/table-views/README.md` — *The shipped default layouts*: 23 tables open on a
  shipped layout until the user saves one, and Reset to default returns to it.

### Changed
- `virtual-machines/README.md` — *How it works* gains making a template (button placement,
  confirm, `vm.manage`, stopped only) and creating a machine **From a template** (linked or
  full copy, clone route and its audit action).
- `backup/screen/actions.md` — virtual machine rows carry the plugin's own actions and keys.
- `screens/table-views/README.md` — Reset to default now returns to the shipped layout.
- `compute-foundation/getting-started.md` — "Three modes" becomes four, with the macvlan
  row and when to pick it.
- `compute-foundation/README.md` — the Guest networking index row names macvlan and the
  no-address diagnosis.

## 2026-09-25 01:18 — McHarbor 2026.10.01 — Guest network troubleshooting

### Added
- `compute-foundation/guest-networking.md` — the **macvlan** mode: parent interface, VLAN
  tag, the four link modes (`bridge`, `vepa`, `private`, `passthru`) and what each allows
  between guests, host access and its address (prefix must match the LAN, never an address
  in use, no address means no reach), and the four macvlan refusals.
- `compute-foundation/guest-networking.md` — *A guest gets no address*: a four-step
  diagnosis from one `tcpdump` on the parent (request not sent / not answered / answered
  but not received), hypervisor MAC filtering, Wi-Fi, port security and VLANs, reading a
  macvtap's RX counters, the `txqueuelen 0` fault and its live fix, the
  `MCHARBOR_VM_VHOST=off` test, checking which process holds the tap, guest-side causes,
  and a symptom table for host reachability, guest-to-guest traffic and leftover
  interfaces.
- `agents/configuration/README.md` — *Virtual machines* section documenting
  `MCHARBOR_VM_VHOST`.

### Changed
- `how-to/agent/README.md` — *Undoing an override*: `sudo systemctl revert mcharbor-agent`
  followed by `sudo systemctl restart mcharbor-agent`, why the restart is needed, and that a
  VM-shaping variable reaches a guest only on its next stop and start.
- `agents/configuration/README.md` — the same revert-and-restart commands replace the
  one-line revert note.
- `compute-foundation/guest-networking.md` — "three modes" becomes four; the Docker macvlan
  section points to macvlan mode as the route that leaves the host alone.
- `compute-foundation/troubleshooting.md` — rows for a guest with no DHCP address, the
  macvtap RX-drop signature and a macvlan guest that cannot reach its host.
- `virtual-machines/troubleshooting.md` — rows for a VM with no IP and an agent setting
  that did not take effect.

## 2026-09-24 17:45 — McHarbor 2026.10.01 — Table views

### Added
- `screens/table-views/README.md` — personal, server-stored table views:
  the Edit table dialog (Shown list, column settings, Add column, Reset to
  default), drag-and-keyboard column resizing, the saved-filters menu (save,
  apply, update, rename, default, delete), the `/api/table-views/*` routes
  and their no-permission-key status, and the one-time browser import.

### Changed
- `screens/README.md` — points to the new page from the "Lists" section.

## 2026-09-24 00:54 — McHarbor 2026.10.01 — Virtual machine restore

### Changed
- `virtual-machines/backups.md` — restore is available; the "not available yet"
  note is replaced by a *Free space on the host* section stating that a restore
  needs roughly twice the machine's disk size free, why (the current disks stay
  untouched until the rebuilt ones are complete) and that the agent refuses up
  front rather than failing mid-transfer.

## 2026-09-24 00:32 — McHarbor 2026.10.01 — Virtual machine backups

### Added
- `virtual-machines/backups.md` — scheduled off-host backups for machines: how
  the bytes travel and why McHarbor stages nothing, mandatory encryption with
  the key never leaving the host, full versus incremental and every event that
  invalidates a change log, the host-side check that stops an incremental being
  recorded that was not taken, scheduling, retention and the rule that a
  backup an incremental depends on is never pruned, the three guards on
  restore, the permission per action, and a symptom table. States plainly that
  restore is not available on this build yet.

### Changed
- `virtual-machines/README.md` — the new page in the section index.

## 2026-09-23 21:21 — McHarbor 2026.10.01 — QEMU features

### Added
- `virtual-machines/qemu-features.md` — the feature set McHarbor can ask QEMU for
  beyond processors, memory and a disk: the capability gate and what it probes,
  resizable memory, processor hotplug, hugepages, NUMA placement, virtiofs shared
  directories, the direct host channel, per-disk I/O limits, shared disk access,
  `qemu-img` diagnostics, the virtual security key, the `io-error` and
  `guest-panicked` run states, and what the guest agent is used for. Carries the
  permission key per control and a symptom table.

### Changed
- `virtual-machines/README.md` — the new page in the section index, and a line
  under *How it works* saying the host's QEMU is probed rather than assumed.

## 2026-09-23 18:25 — McHarbor 2026.10.01 — The compute host detail page

### Added
- `compute-foundation/host-detail.md` — the new per-host page: the Overview, Settings,
  Tests and Logs tabs, the permission each control needs, the eight log sources and what
  each one reads on the host, the agent build the last three require, and what goes wrong.

### Changed
- `compute-foundation/README.md` — the new page is listed in *In this section*, and three
  stale counts in *What it contributes* are corrected: routes 22 → 43, backend 9 files /
  ~4,250 lines → 21 files / ~8,270 lines, and the migration list now names all five.

## 2026-09-23 17:51 — McHarbor 2026.10.01 — Host updates: how far an upgrade may go

### Changed
- `screens/environments/README.md` — the *Updates* tab paragraph now names the two
  permission keys that gate it (`host_updates.view` to read, `host_updates.manage` to
  schedule or apply), and gains a *How far an upgrade is allowed to go* section. It explains
  why a Debian or Ubuntu kernel is reported as **kept back**, what the new **Install new
  packages when required** setting does, that it defaults to off and removes nothing, and
  that it affects apt only — `dnf`, `apk` and `pacman` already install new dependencies,
  and `zypper` is left alone on purpose because its only equivalent is a distribution
  upgrade.
- `screens/environments/troubleshooting.md` — three rows: kernel packages still listed after
  a successful apply, an unchanged kernel version until the host is rebooted, and the
  setting appearing to do nothing against an agent binary that predates it.

## 2026-09-23 02:20 — McHarbor 2026.10.01 — Alpine is not a compute host either

### Changed
- `compute-foundation/host-requirements.md` — the `### Alpine` package block is gone. It
  sat among the per-distribution install blocks as if it were an option, with the
  disclaimer underneath it; a reader scanning for their distribution found a command to
  run. It is replaced by the plain statement that Alpine is not supported as a guest host,
  matching the wording `getting-started/prerequisites/README.md` and
  `installation/docker-engine.md` already use.
- `compute-foundation/host-requirements.md` — Alpine dropped from the distributions
  `install-host-dependencies.sh` is described as mapping, and `shadow-uidmap` dropped from
  the system-container subordinate-id tooling list. The script still carries those names;
  naming them here implied a host the probe refuses.
- `compute-foundation/supported-platforms.md` — same correction to the mapped-distribution
  sentence under *Recommended guest host*, with the reason stated once: OpenRC rather than
  systemd, which the probe refuses.

Alpine as a **guest** is untouched and remains correct: the image-catalog coverage list and
the Alpine 3.21 system-container root filesystem in `supported-platforms.md`, the
`alpine:3.20` backup helper image in `workflows/nodes/actions/README.md`, the root-CA
install instructions in `screens/security/install-root-ca.md`, and the remote agent's
deliberate static-musl build target in `how-to/plugin/abi-and-libc.md`.

## 2026-09-23 01:05 — McHarbor 2026.10.01 — Add-ons and backup become their own sections

### Added
- `backup/README.md` — a new top-level **Backup** section. The chain from what is backed up
  through consistency, schedule, destination, encryption and retention to a four-layer
  restore, the full permission table, and the index of everything backup touches: the screen,
  a container’s own settings, the storage-destination and snapshot-driver plugins, the two
  settings sections, the six workflow action nodes and the 44 API endpoints.
- `plugins/addons.md` — the former `plugins/addons/README.md`, kept in the plugin section as
  the mention-and-link page for the six add-ons: the table, what they have in common as
  plugins, the compute family, and Reporting hosting an adapter family of its own.

### Changed
- **The six add-ons are now top-level sections**: `virtual-machines/`, `system-containers/`,
  `kubernetes/`, `docker-swarm/`, `reporting/` and `compute-foundation/` moved out of
  `plugins/addons/`. Page contents are unchanged; every relative link in them was resolved
  against the old location and re-emitted against the new one. “In this folder” is now
  “In this section”, and each “Related” block points at `plugins/addons.md` rather than the
  deleted family index.
- `screens/backups/` moved to `backup/screen/` — the screen, its actions, its fields and its
  troubleshooting table, unchanged, now inside the section they belong to.
- `README.md` — the Sections table gains **Backup**; a new **Add-ons** table lists the six
  sections; the Start-here table gains four rows; the folder-layout example shows
  `backup/screen/` and `virtual-machines/`.
- `plugins/README.md` — states the one exception to “one folder per plugin”, renames the
  Feature-plugins row to **Add-ons** noting each has its own section, and points the storage
  and snapshot rows at the Backup section for what uses them.
- `plugins/catalog.md`, `plugins/overview.md` — add-on rows repointed at the new sections;
  “Feature plugins” reads “Add-ons” where it is navigation rather than architecture.
- `plugins/storage/README.md`, `plugins/snapshots/README.md` — **these two families stay in
  the plugin section**; their Related blocks now link to Backup and to the settings section
  where a destination or driver is configured.
- `screens/README.md` — the `/backups` route row points at `backup/screen/README.md` and
  names the Backup section.
- Inbound links repointed in `agents/installation`, `agents/prerequisites`,
  `getting-started/first-run`, `getting-started/prerequisites`, `how-to/README.md`,
  `how-to/reporting`, `api/endpoints/backups.md`, `screens/containers`, `screens/volumes`,
  `screens/dashboard`, `screens/environments`, `settings/automation`,
  `settings/general/themes`, `settings/integrations/{README,storage,snapshots}` and
  `settings/monitoring/data-retention`.

### Removed
- `plugins/addons/README.md` — replaced by `plugins/addons.md` one level up, now that the
  six folders it indexed are sections in their own right.

## 2026-09-23 00:00 — McHarbor 2026.10.01 — No `.apk`, anywhere

### Changed
- `getting-started/installation/README.md` — the native install formats no longer
  include `.apk`. No workflow builds one: `release.yml` packages `deb` and `rpm` only.
- `getting-started/configuration/README.md` — same correction in the Native install
  lead-in, and `MCHARBOR_INSTALL_KIND` is documented as `deb`, `rpm` or `tarball`
  rather than `deb`, `rpm` or `apk`.
- `getting-started/installation/native-linux.md` — "All four artifacts" was left over
  from when the `.apk` was one of them; there are three. Also removed the blank gap the
  earlier `apk add` deletion left in the per-format install block, and corrected the
  install-kind values.

Every other Alpine mention in the set was checked and is correct as it stands: Alpine as
a *guest* OS and system-container rootfs (`compute-foundation/supported-platforms.md`),
as the backup helper *image* (`workflows/nodes/actions/README.md`), as a machine that
*trusts* the McHarbor root CA (`screens/security/install-root-ca.md`), as the remote
agent's deliberate static-musl build target (`how-to/plugin/abi-and-libc.md`), and in
`compute-foundation/host-requirements.md`, where the package block is followed by the
statement that it is listed for completeness and is not a supported guest host.
`prerequisites/README.md`, `installation/docker-engine.md` and
`installation/native-linux.md` already said Alpine is not supported.

## 2026-09-22 22:52 — McHarbor 2026.10.01 — Packaging page matches the tooling again

### Changed
- `how-to/plugin/packaging.md` — **Build** rewritten. It described `make list` /
  `build` / `sign` / `lint` / `clean` under `src/plugins/Makefile`, which delegates to
  `Plugins/*/Makefile`. No such Makefile exists in this repository, so those targets
  iterate over an empty list and report success having built nothing. The page now
  documents `scripts/development/build-plugin.sh <slug> <catalog-url>`, that the version
  comes from `plugin.yaml` rather than an argument, that the catalog URL is not a write
  target, and `build-plugins.sh` for a whole release.
- `how-to/plugin/packaging.md` — **Sign** rewritten. The `make sign-index` /
  `verify-index` block referenced `signing/key.pem`, which does not exist. Signing is
  part of `build-plugin.sh`, through `sign-plugin.py`, and the page now shows the PyNaCl
  virtualenv and `MCHARBOR_PYTHON` that it actually needs.
- `how-to/plugin/packaging.md` — **Publish** rewritten. The catalog is `index.json`
  plus per-plugin entries, `files/` and `icons/`, not a signed `index.yaml`;
  `parseRemotePayload` reads JSON only and nothing in the host parses YAML. The
  `output/` layout, the index step and its drift warnings, and the publish-before-you-
  release ordering are now written down, and `src/plugins/index.yaml` is marked
  vestigial.
- `how-to/plugin/packaging.md` — **The developer loop** corrected. It told the reader to
  run `make build` in the plugin folder and then rebuild the image; `docker/Dockerfile`
  no longer builds or bundles plugins, so an image rebuild delivers nothing. The loop is
  build → copy into `mnt/plugin-catalog` → **Update** in the Plugin Store, which is the
  only path that moves all four values the loader cross-checks.

## 2026-09-22 22:29 — McHarbor 2026.10.01 — Plugin ABI traps and which key signs

### Changed
- `how-to/plugin/abi-and-libc.md` — the ABI-hash table gains the input that names a
  package the plugin never mentions: a shared dependency the plugin's own `go.mod`
  moves. `go get` will downgrade a module the host pins, and the resulting `.so` fails
  `plugin.Open` naming `golang.org/x/sys/cpu`. The packager now holds every host pin
  and logs each one.
- `how-to/plugin/abi-and-libc.md` — new *What it does not protect* under `built_for`:
  it records a version string, so an ABI change that leaves `VERSION` alone is
  invisible to the repair pass. The Alpine→Debian move is the worked example — every
  installed `.so` was musl-linked and skipped, because `built_for` still matched.
- `how-to/plugin/abi-and-libc.md` — new *Two traps worth recognising* under building:
  a CRLF `go.mod` putting a carriage return inside a rewritten import path (only
  plugins with Go sub-packages reach the rewrite, and the printed path looks correct),
  and a payload that omits `migrations/` installing cleanly and then failing one table
  at a time.
- `how-to/plugin/packaging.md` — the *Sign* section named no key. It now states that
  the host trusts `MCHARBOR_PLUGIN_TRUST_KEYS` (`/app/trust/plugin-signing.pub`, from
  the root `signing/` pair), that the unrelated `src/plugins/signing/` pair must not be
  used, that a mismatch installs quietly as unsigned, and lists the three carriers a
  signature can arrive by.

## 2026-09-22 01:45 — McHarbor 2026.10.01 — Clock drift reference

### Changed
- `api/settings/reference.md` — the `audit.clock.reference_url` default is now
  `https://www.cloudflare.com/`. worldtimeapi.org stopped resolving, so every
  drift check recorded `reason=reference_unavailable` and drift was never
  actually measured; the check only reads the response's `Date` header, so any
  reachable host that answers `HEAD` with a 2xx serves.

## 2026-09-22 01:05 — McHarbor 2026.10.01 — No auto environment, and the two host checks

### Changed
- `getting-started/first-run/README.md` — step 1 rewritten: McHarbor creates no environment
  on a fresh install, so the first one is made by hand, and until it exists no page has
  anything to show and no metrics are collected.
- `getting-started/README.md` — the five-minute path no longer tells the reader to confirm
  a local environment that is never created.
- `getting-started/installation/README.md` — the socket mount's "losing it means" corrected
  now that no environment is created for it.
- `screens/environments/README.md` — states that nothing is created for you, and documents
  the two read-only host checks in the create dialog (**Check Docker**, **Check VM
  readiness**): what each runs, which items block, and why neither gates the Add button.
- `agents/prerequisites/README.md` — points at the two checks as the way to answer the
  compute requirements before committing to a host.
- `plugins/addons/compute-foundation/host-requirements.md` — new *Installing the VM
  libraries by hand* section: the four packages that matter, the command for Debian/Ubuntu,
  RHEL/Fedora, SUSE, Arch and Alpine, the module load and `kvm` group step no package
  performs, and the subordinate-id tooling system containers need instead.

## 2026-09-22 00:52 — McHarbor 2026.10.01 — Docker Engine install, and the ABI contract

### Added
- `getting-started/installation/docker-engine.md` — installing Docker Engine on Debian
  12/13, Ubuntu 22.04/24.04/25.04, Fedora 38+ (including the dnf5 subcommand change),
  RHEL/Rocky/Alma 9, openSUSE and Arch, and states that Alpine is not supported at all.
  Notes that the glibc 2.36 floor
  constrains only the *native* McHarbor package and not the container, so a host below it
  runs the container normally. Covers removing Ubuntu's conflicting `docker.io`,
  the `docker` group's root-equivalence, verifying with `docker compose version`, checking
  the socket path via `docker context inspect`, and what rootless changes.
- `how-to/plugin/abi-and-libc.md` — why a plugin only loads into the host build it was
  compiled against: what `plugin.Open` compares and the six inputs that move the hash, why
  `core/pluginruntime` is split from `core/plugin`, the base image of every build stage,
  why the remote agent stays static musl on Alpine, why `go.work` must not return to the
  host build, and how `built_for` and the boot-time repair pass behave.

### Changed
- `getting-started/installation/README.md` — runtime base corrected from `alpine:3.20` to
  `debian:bookworm-slim`, the stale "and the bundled plugins" build-stage claim removed,
  and the new Docker Engine page added to the folder index.
- `getting-started/prerequisites/README.md` — Docker Engine row links the new install
  page; runtime image described as Debian-based rather than Alpine-based.
- `how-to/plugin/README.md`, `how-to/plugin/packaging.md` — both index and link the new
  ABI page; "Changing something shared" now points at the full account.
- `README.md` — the layout example lists the two new pages.

## 2026-09-22 00:27 — McHarbor 2026.10.01 — Plugins move to the remote catalog

### Changed
- `getting-started/installation/native-linux.md` — removed the `.apk` from the format
  list, the `apk add` install command, the `apk del` purge row and the "Alpine's gap"
  section, since Alpine is no longer a native target; replaced the musl note with the
  statement that every artifact links glibc. Added a "Plugins on a native install"
  section covering the empty payload, the outbound HTTPS requirement to
  `https://www.mcharbor.eu/catalog/plugins`, the tarball-upload path for air-gapped
  hosts, and the post-upgrade repair pass with its **Needs repair** state and
  `plugins.manage` gate.
- `how-to/plugin/packaging.md` — build scripts moved from `scripts/plugins/` to
  `scripts/development/`, and `build-signed-plugin.sh` is now `build-plugin.sh`.

## 2026-09-21 16:50 — McHarbor 2026.10.01 — Native Linux install

### Added
- `getting-started/installation/native-linux.md` — a new page documenting the native
  install this release ships alongside the container: the `.deb`, `.rpm`, `.apk` and
  tarball formats and their roughly 1.1 GB size, the glibc 2.36 floor and the exact
  `GLIBC_2.36 not found` failure on Ubuntu 22.04/20.04, Debian 11 and Rocky/RHEL/Alma 9
  (stated without softening the RHEL 9 exclusion), the `/opt/mcharbor` /
  `/var/lib/mcharbor` / `/etc/mcharbor/mcharbor.env` layout, upgrading and the automatic
  plugin re-sync, the `rpm -e` purge asymmetry with the manual cleanup commands, the
  `docker`-group root-equivalence statement, two troubleshooting entries, and Alpine's
  missing OpenRC service file. Sibling to the existing `installation/troubleshooting.md`.

### Changed
- `getting-started/installation/README.md` — a **Container or native** section pointing at
  the new page; the container stays the documented default. New page linked from "In this
  folder".
- `getting-started/configuration/README.md` — a new **Native install** table for
  `MCHARBOR_INSTALL_KIND` (set automatically by the postinstall, not hand-edited), plus
  `MCHARBOR_PLUGIN_CATALOG_ROOT` and `MCHARBOR_THEME_CATALOG_ROOT` added to **App Store and
  plugins**, with a note that `MCHARBOR_PLUGIN_CATALOG_ROOT` is distinct from the
  pre-existing `MCHARBOR_PLUGIN_CATALOG_DIRS`, which drives the plugin-icon fallback.
- `getting-started/prerequisites/README.md` — a new subsection under **Access to the
  Docker socket** stating the native install's equivalent: the `mcharbor` service account's
  `docker`-group membership is root-equivalent on any host running a Docker daemon, the
  same fact the container's socket mount already carries here, expressed through a group
  instead of a mount. Related list gains the new page.

### Note
- The brief for this documentation asked for `.documentation/application/{native-install.md,
  deployment-and-runtime.md, configuration-and-data.md, auth-and-security.md}`. That whole
  `application/` folder no longer exists in this reorganised set, so the content above was
  retargeted to the nearest existing pages instead of recreating deleted ones: the
  container-vs-native comparison went into `installation/README.md`, the configuration
  content into `configuration/README.md`, and the security statement into
  `prerequisites/README.md`, which already carries the container's own version of the same
  statement.

## 2026-09-21 12:43 — McHarbor 2026.10.01 — The database health check

*(Stamped with the workstation clock. The three entries below it read 12:13–15:00 for the
same day; that spread is a clock discrepancy recorded in the 2026-09-21-1156 journal, not
an ordering error introduced here.)*

### Added
- `settings/system/database/health-check.md` — a new page for a feature that shipped with no
  documentation at all: the four check families and what each one can and cannot see per
  driver, why a skip always states its reason, how the orphan check discovers unconstrained
  relations and reports what it could not map, why an index a later migration dropped is not
  "missing", the four remedies and their fixed order, the re-verification before a
  destructive repair, and the governed-table rule that keeps `audit_logs` out of every
  delete path.

### Changed
- `settings/system/database/README.md` — `database.manage` now also names running the check
  and applying a repair; the check is listed under what the tab governs; the new page is in
  the folder index.

## 2026-09-21 12:43 — McHarbor 2026.10.01 — An audit row outlives what it names

### Changed
- `screens/audit/README.md` — new **The trail outlives what it names** section: the
  environment and entity names are stored on the row at write time rather than resolved
  against the current list, so a deleted environment still reads by name and free-text
  search matches the name as it was when the event happened; and `audit_logs` is a governed
  table whose dangling references the database health check reports but never offers to
  prune.
- `screens/audit/fields.md` — the Entity Name and Environment columns record that the name
  shown is the stored one.

## 2026-09-21 12:43 — McHarbor 2026.10.01 — Picking a macvlan parent interface

### Changed
- `screens/networks/fields.md` — Parent interface is a selector over the host's own
  physical, bond and VLAN links rather than a text box, each listed with kind, address and
  MTU, with an **Enter manually** escape; each driver mode carries a one-line description.
  New **Where the interface list comes from** section: why McHarbor's own container cannot
  answer this, the agent and already-in-use sources, what is filtered out and why a bridge
  is among them, and why a socket environment opens straight into manual entry.

## 2026-09-21 12:43 — McHarbor 2026.10.01 — What creating a guest network does to the host

### Changed
- `plugins/addons/compute-foundation/guest-networking.md` — new **What the form tells you
  before you submit** section: the dialog now lists the ordered host-side steps per mode and
  what deleting the network undoes. For external mode it records the 45-second rollback the
  agent arms before it replies — so a long pause, a generic error and a briefly offline
  agent is that rollback working — and the two caveats it does not remove: IPv6 addressing
  is not carried onto the bridge, and the host's own network manager is not told the address
  moved.

## 2026-09-21 15:00 - McHarbor 2026.09.01 - Changing environment variables on an agent

### Added
- `how-to/agent/README.md` - a task-shaped guide for reconfiguring a remote agent: the
  read-once rule, identifying the install, the systemd drop-in / unit / `EnvironmentFile`
  routes, the no-supervisor case, recreating a `docker run` container, the Compose and
  `.env` route with the repository service's `MCHARBOR_AGENT_*` indirection, how to confirm
  from the log that the process was actually replaced, and the changes that need more than
  a restart.

### Changed
- `how-to/README.md` - the Guides table carries the new agent guide.
- `agents/configuration/README.md` - Related points at the new how-to.

## 2026-09-21 12:13 - McHarbor 2026.09.01 - Agent transport security on the Environments list

### Changed
- `screens/environments/fields.md` - the Connection column now carries a shield for agent
  environments, green for an encrypted control channel and orange for plaintext or
  verification-disabled, with the exact mode on hover.
- `agents/protocol/README.md` - the `auth` step records the new `tlsMode` field, its four
  agent-reported values, and the `encrypted` fallback McHarbor derives from the request
  scheme for an agent too old to send one.

## 2026-09-21 13:45 - McHarbor 2026.09.01 - MCHARBOR_PIN names the root CA, and the switch controls it

### Changed
- `screens/security/https.md` - the Remote agents section is rewritten. The pin names the
  **root CA**, not the served certificate, because the leaf is reissued every 90 days and a
  pin on it would drop every agent at each renewal. Records that the agent builds a real
  chain to the pinned anchor and checks the hostname, that a leaf fingerprint is rejected
  with a message saying so, and that turning the self-signed switch off emits no pin at all.
- `agents/configuration/README.md` - `MCHARBOR_PIN` is documented as the root CA's
  fingerprint, with the renewal-survival reason.
- `agents/installation/troubleshooting.md` - points at the root CA rather than the server
  certificate.

## 2026-09-21 13:05 - McHarbor 2026.09.01 - Every install method pins, not just the script

### Changed
- `screens/security/https.md`, `agents/configuration/README.md` - the copy-paste Docker,
  Compose, binary and systemd snippets in the agent dialog are built in the frontend and
  were still emitting only `MCHARBOR_INSECURE`. They now carry `MCHARBOR_PIN` too, so the
  documentation no longer describes the script and the SSH deploy as the only pinned paths.

## 2026-09-21 12:40 - McHarbor 2026.09.01 - Agent installers pin instead of skipping verification

### Changed
- `screens/security/https.md` - the Remote agents section now describes what the installers
  do on their own: `MCHARBOR_PIN` set from the served certificate, the root carried inline
  and passed to the script's own `curl` as `--cacert`, and `MCHARBOR_INSECURE` emitted as
  `false`. Adds why no pin is emitted for an uploaded certificate.
- `agents/installation/README.md` - the unit-file note points at `MCHARBOR_PIN` rather than
  `MCHARBOR_INSECURE`, and says the installer writes it.
- `agents/configuration/README.md` - records that the install script and the SSH deploy set
  the pin automatically.

## 2026-09-21 11:58 — McHarbor 2026.10.01 — A local CA replaces the bare self-signed certificate

### Added
- `screens/security/https.md` — the certificate model end to end: what the four files under
  `$DATA_DIR/tls/` are, how to verify a fingerprint out of band through `docker logs`, how to
  install the root per platform, what **Regenerate** does and does not rotate, `MCHARBOR_PIN`
  for remote agents, and why HSTS waits until the root is installed.

### Changed
- `screens/security/README.md` — the HTTPS line now mentions the fingerprint and the root CA
  download; the folder index gains the new page.
- `screens/security/actions.md` — **Download root CA**, **Regenerate** and **Copy fingerprint**
  added to the action table. The upload row no longer claims a container restart is needed:
  the reload watcher hot-swaps within 30 seconds.
- `screens/security/fields.md` — the fingerprint and root CA read-only fields.
- `agents/configuration/README.md` — `MCHARBOR_PIN` added to the variable table, with the
  paragraph explaining why it is preferred over `MCHARBOR_INSECURE`.

## 2026-09-21 22:40 — McHarbor 2026.10.01 — The local CA, and installing its root everywhere

### Added
- `screens/security/install-root-ca.md` — a new page for the half of the certificate story the
  set did not cover: getting the root **trusted**. How to obtain the file (download, `docker cp`,
  or pulled out of the served chain with `openssl s_client`), how to verify its fingerprint
  before installing a root that can vouch for any name, which of a machine's two or three
  certificate stores each client actually reads, then the procedure for macOS, Windows,
  Debian/Ubuntu (the `.crt` rename that silently decides whether it worked), RHEL/Fedora, Alpine,
  Chrome and Edge on Linux through NSS, Firefox per profile and by `policies.json`, Android
  (browsers yes, apps no, and why), iOS and iPadOS (install the profile, *then* enable it under
  Certificate Trust Settings), and the non-browser clients — curl, wget, git, Node, Python, Java,
  containers, the agent. Closes with the three warnings that survive a correct install, the SAN
  caveat behind the "name does not match" one, and removal per platform.
- `api/settings/README.md` — `GET /api/settings/tls/ca` in the endpoint table and in the TLS
  prose: what it returns, that only the public half is ever read, and the `404` on an install
  that has only ever served an operator upload.
- `api/settings/reference.md` — the `hasCa` / `caFingerprint` / `caNotAfter` fields the TLS
  status payload carries, noted as read from disk rather than from a settings key.

### Changed
- `getting-started/installation/README.md` — the **TLS** section rewritten around the CA. It
  described a bare self-signed certificate and offered "accept the warning" as the way out;
  it now has the two-file table with the ten-year root and the 90-day leaf, says the SAN list is
  fixed at issue time and that **Regenerate** keeps the root, and makes installing the root the
  first of the three ways out rather than an afterthought.
- `getting-started/first-run/README.md` — boot step 5 names the root and the leaf; "Deal with
  the certificate" is now a procedure (download, install once per device, trust survives
  rotation) instead of "browsers will complain".
- `getting-started/prerequisites/README.md`, `getting-started/configuration/README.md`,
  `getting-started/installation/troubleshooting.md`,
  `getting-started/first-run/troubleshooting.md`,
  `agents/installation/troubleshooting.md` — the remaining "self-signed certificate, accept it"
  wording replaced with the local-root model and a pointer to the install page. The agent's
  `x509: certificate signed by unknown authority` row now offers the root and `MCHARBOR_PIN`
  before `MCHARBOR_INSECURE`, which accepts any certificate at all.
- `getting-started/configuration/README.md` — "Trusting a private or self-signed CA" retitled
  **Trusting a private CA on the way out**, with a line separating it from the root clients
  install to trust McHarbor. The two were one search term apart and mean opposite directions.
- `screens/security/https.md` — the four-row install table became eight, covering the stores
  that browser choice rather than OS choice decides, and defers the detail to the new page.
- `screens/security/README.md`, `screens/security/troubleshooting.md` — the new page indexed,
  plus three symptom rows: a root installed into the wrong store, a warning that names the
  address rather than the issuer, and a phone that cannot sign in to fetch the download.

## 2026-09-21 22:10 — McHarbor 2026.10.01 — Preferred host distribution

### Added
- `getting-started/prerequisites/README.md` — an **Ubuntu Server 24.04.5 LTS or 26.04.1 LTS**
  row at the top of the host table, and a paragraph under it saying what "preferred" means:
  McHarbor is a container and runs anywhere Docker Engine does, but those two releases are the
  combination each release is verified on and the one the documentation's package commands
  assume.
- `agents/prerequisites/README.md` — the same row on the agent host table, with the reason
  that matters for an agent: a host that will run guests has to clear the compute probe, and a
  stock install of either release clears cgroup v2, user namespaces and idmapped mounts with no
  boot parameter changed.
- `plugins/addons/compute-foundation/host-requirements.md` — a **Preferred distribution**
  paragraph closing "Decide this first", naming the four probe items a stock Ubuntu Server
  install already clears and the two that are left to arrange.

### Changed
- `plugins/addons/compute-foundation/supported-platforms.md` — both recommendations now name
  the distribution instead of gesturing at one. "A Linux host on `x86_64`" became Ubuntu Server
  24.04.5 LTS or 26.04.1 LTS for McHarbor itself, and "a current systemd distribution with
  cgroup v2" became the same two releases for the recommended guest host.

## 2026-09-21 21:35 — McHarbor 2026.10.01 — A task index on the agents landing page

### Added
- `agents/README.md` — a **Common tasks on the host** table between the folder index and the
  one-page overview. The host-side tasks an operator performs over SSH — read the log,
  restart, change a variable, raise the log level, rotate, update, uninstall — each point at
  the section that covers them, with the closing reminder that the central settings need no
  SSH. The sections live with their subsystem rather than in `how-to/`, which is scoped to
  extending McHarbor; this table is the findability answer instead.

## 2026-09-21 21:20 — McHarbor 2026.10.01 — Changing a native agent's configuration from the terminal

### Added
- `agents/configuration/README.md` — a **Changing a variable on the host, from the terminal**
  section. The page listed every variable and said in one line that they are read at start-up;
  it never said how to change one. Now: that there is no reload signal, the `systemctl edit`
  drop-in and why it beats editing the installer's unit (a reinstall overwrites that file),
  the two drop-in traps (last assignment wins, and a variable is cleared by assigning it empty
  rather than omitting it), direct unit editing with the `daemon-reload` people skip,
  `EnvironmentFile=` for keeping the token out of the unit, kill-and-relaunch with no
  supervisor, container recreation and why it needs the data volume, `docker inspect` to
  recover a lost run line, how to confirm the change took effect, and which settings are
  central rather than agent-side.

### Changed
- `agents/operations/README.md` — the restart subsection now points at that section for
  configuration changes.

## 2026-09-21 21:00 — McHarbor 2026.10.01 — Reading and restarting a native agent from the host

### Added
- `agents/operations/README.md` — the **On the host** diagnostics subsection grew from two
  lines into the full account for a native install: the systemd journal (follow, tail,
  `--since`, `-b`, priority, `systemctl status`, and the two reasons it looks empty — root-only
  access and volatile storage), the no-systemd `/var/log/mcharbor-agent.log` path and why it
  needs `copytruncate` rotation, macOS and Windows where McHarbor ships no service installer,
  what the `slog` text lines look like and which three a healthy start prints, raising
  `LOG_LEVEL` through a `systemctl edit` drop-in rather than the installer's unit, and the
  offline buffer at `$MCHARBOR_DATA_DIR/offline.db`.
- `agents/operations/README.md` — a **Restarting a native agent** subsection: that a restart is
  safe and reconnects on its own, `systemctl restart` / `status`, `daemon-reload` before
  restarting after a unit edit, kill-and-relaunch on a host with no supervisor, and the two
  cases a restart alone does not fix — a regenerated token and a hand-swapped binary.

## 2026-09-20 22:45 — McHarbor 2026.10.01 — The page-head band, and who owns the gutter

### Added
- `screens/README.md` — a **The page head** subsection in the application frame. The band was
  introduced this afternoon and the frame page never described it: what it holds, that it is
  full width under the top strip, and that it supplies the top spacing so the page area adds
  only the horizontal and bottom gutter. That doubling is what made a screen look like it had
  an extra empty band under its title.

## 2026-09-20 22:30 — McHarbor 2026.10.01 — The dashboard page head counts the estate

### Changed
- `screens/dashboard/README.md` — new **The page head** section. The band under the title is
  now a live estate summary, and the page says what governs it: it is fleet-wide rather than
  scoped to the environment switcher, a count the reader may not see is **absent rather than
  zero**, exception counts (agents behind, scans to review, unreachable hosts) appear only when
  they are non-zero, an unreachable host is reported rather than silently dropped, and the
  virtual-machine segment exists only with the plugin installed and `vm.view` held. It also
  gives "needs review" its definition, since a scan carries no review state: an image whose
  latest completed scan found something at critical or high.
- `api/endpoints/monitoring.md` — `GET /api/dashboard/summary`, with the omitted-not-zeroed
  rule stated on the row.
- `api/endpoints/security.md` — `/api/scans/summary` now also returns `needsReview`.

### Note
- No new permission key. Every figure in the summary keeps the gate it already had, and the
  endpoint computes each one only over the environments the caller holds `environments.view`
  on.

## 2026-09-20 21:30 — McHarbor 2026.10.01 — Two pages in the wrong section, and five index orders

### Changed
- `screens/secrets/README.md` → **`screens/security/secrets.md`**. `/secrets` is a redirect to
  `/security?tab=secrets`, and `secrets` is a tab of the Security screen in a group of its own.
  The page already opened by saying "Reach it from Security → Secrets"; only its location
  disagreed. It was also the one screen folder in the set with a single page rather than four.
- `how-to/guest-networking/README.md` →
  **`plugins/addons/compute-foundation/guest-networking.md`**. The How-to section describes
  itself as guides for *extending* McHarbor — "how do I add one" — and guest networking adds
  nothing; it configures Compute on a host. It was the only guide absent from that page's
  "Which surface do I need?" table, and nothing in the Compute documentation linked to it.
- `screens/security/README.md` — the section table was missing two of the screen's twelve
  sections: `elevations` in the Management group, and the whole `secrets` group. "Ten sections
  in five groups" is now twelve in six, the secrets permission family joins the permission
  table, and `secrets.md` heads the folder table.
- `screens/README.md` — `/docker` was listed between `/networks` and `/logs`, reading as a
  member of the Docker sidebar group. That group is Containers, Stacks, Images, Volumes and
  Networks; the Docker screen has **no sidebar entry at all**. It now sits at the end of the
  map saying so. The Secrets row names the redirect, and the "four pages per screen" rule
  states its exception.
- `plugins/addons/compute-foundation/README.md` — the page table is in reading order:
  Supported hosts and guests → Host requirements → Getting started → Configuration → Guest
  networking → Image catalog → Troubleshooting → Developer. It used to lead with Getting
  started and bury Configuration between two extras.
- `agents/README.md` — **Use cases** moved to first. It is the page that decides whether you
  want an agent, and it sat fourth, after Installation and Configuration.
- `getting-started/README.md` — **Changelog** lifted out of the step list, which is introduced
  as "each step is a folder" and which it is not, into its own reference row, with the note to
  read it *before* Upgrading and that it is the **product** changelog — this file is the
  **documentation** one.
- `plugins/README.md` — the family table ran 6, 18, 11, 14, 5, 3, 2, 2. Now Feature plugins
  first, then by size.
- `screens/environments/README.md`, `plugins/addons/compute-foundation/supported-platforms.md`
  — links follow the two moves.

### Note
- 1957 relative links across the set were checked after the moves; none are broken. The eight
  plugin-family counts were re-checked against the directories and are correct.

## 2026-09-20 21:00 — McHarbor 2026.10.01 — Supported hosts and guests, and the sweep since 18:30 on the 18th

### Added
- `plugins/addons/compute-foundation/supported-platforms.md` — a new page answering three
  questions the documentation had spread across four others and never stated plainly: what
  **McHarbor** runs on, what the **agent** runs on, and what a **guest** may be. Carries the
  agent's five published platforms with what each one can and cannot host, the container
  versus native line, a recommended McHarbor host and a recommended guest host, the guest-type
  matrix, the image catalog broken down by kind (24 ISO, 22 cloud image, 3 root filesystem)
  and architecture (40 `x86_64`, 9 `aarch64`), the 26 distributions it covers, and the guests
  with a precondition worth knowing before you start — Windows 11 and its vTPM, virtio during
  setup, Home Assistant OS decompressing after 100%, cloud-init. Linked from the plugin's page
  list, from `host-requirements.md`, and from both prerequisites pages.

### Changed
- `screens/environments/README.md` — a new environment is **Socket** or **Agent**; the legacy
  TCP, TLS, SSH and Podman types are read and offered only on an environment that already uses
  one. New **Creating one, and getting the agent onto the host** section: Manual versus
  Automatic (SSH), SSH credentials as `${secret:NAME}` references, `su` versus `sudo`
  detection, the two install URLs the result always carries, the temporarily hidden
  Prerequisites panel, and that environments are editable after creation. The detail-tab table
  gains `updates` under Host, with what that tab does and the note that it works over the
  agent now; the agent log card's actions are named; the table row carries the host's own IP.
- `agents/installation/README.md` — the binary endpoint answers `HEAD`, which is what both
  install paths probe with; the generated script retries, resumes and verifies the downloaded
  length against `Content-Length`, and a by-hand `curl` does neither; `MCHARBOR_DATA_DIR` is
  in the documented unit, with what is lost without it.
- `agents/installation/troubleshooting.md` — three rows: a TLS `bad record mac` part-way
  through the download and what it means about the path, a length mismatch on a truncated
  binary, and an unquoted install URL printing the script instead of running it.
- `agents/prerequisites/README.md` — the published platform list corrected to what McHarbor
  actually serves, and a **Which hosts can do what** section separating Docker management from
  guest hosting.
- `getting-started/prerequisites/README.md` — a pointer to the stricter answer for a host that
  will run guests.
- `screens/containers/README.md` — the Data group's tabs read Backup, Schedules and Backup
  list; tabs no longer drag to reorder, and pinning is unaffected.
- `plugins/addons/virtual-machines/README.md` — snapshots as a branching tree with names that
  take spaces, memory snapshots, a revert that keeps the branch below it and offers to stop and
  restart the guest, and in-row progress; the prebuilt guest-agent disc; a console that is
  graphical only and survives navigation; the Logs tab on the container log toolchain; the
  list and card carrying the detail page's actions; one directory per guest with relative
  backing references; and imports rewritten — staged on the host, with progress, cancel,
  restart recovery, a Conversion tab, and Secure Boot and vTPM on the convert form. The old
  claim that a conversion dies with the browser tab is gone, because it no longer does.
- `plugins/addons/compute-foundation/README.md` — `compute-images` and `compute-networks` in
  the widget list, and the new page in the folder table.
- `plugins/addons/compute-foundation/host-requirements.md` — a pointer to the inventory page
  beside this checklist.

### Note
- `CHANGELOG.md`, `README.md` and the What's New overlay were brought up to the same point in
  the same change. They are release notes rather than documentation, so they are recorded here
  only as context for why these pages moved.

## 2026-09-20 20:40 — McHarbor 2026.10.01 — Creating a Compute guest network

### Changed
- `how-to/guest-networking/README.md` — new **Creating the network** section. The page
  explained the three modes and how to convert a macvlan host, but never walked the form
  itself. It now covers where it lives (Compute → Networks → Add network), the permission
  split (`compute.manage` to create, `compute.delete` to remove), the three fields every
  mode asks for, and a table per mode. Managed mode gets the addressing written out — the
  `10.100.0.0/24` and `10.100.0.1` defaults, the DHCP pool derived from the subnet when the
  range is empty, NAT and its required outbound interface, and a worked plan for a host on
  a `10.35.0.0/16` LAN. Also the external-mode 45-second auto-rollback, the server-side
  refusal table from `validateNetworkRequest`, the "agent cannot see the host's network"
  case, and how a guest actually attaches to a network once it exists.

## 2026-09-20 18:28 — McHarbor 2026.10.01 — Running the agent natively, as a service

### Changed
- `agents/installation/README.md` — **As a binary with systemd** rewritten. It now says where
  the binary comes from (`GET /api/agent/binary/{os}/{arch}`, the GitHub release only as a
  fallback, `scripts/development/build-agent.sh` for a local build), gives the install
  sequence rather than the unit alone (`chmod 600`, the compose directory, `daemon-reload`,
  `enable --now`, `journalctl`), and states the thing that was missing: the install script
  always prefers the container when Docker answers, so a native install on a Docker host comes
  from **Deploy over SSH → system binary** or from doing it by hand. Windows and macOS get no
  service installer, and now say so.
- `agents/installation/troubleshooting.md` — two rows: a binary install whose unit is never
  written on a systemd host, and one that connects but cannot open the Docker socket.
- `screens/environments/README.md` — the agent-token dialog's **Binary** tab is the native
  install and now carries download, foreground command and systemd unit as three blocks.

### Note
- The `Binary` tab change is a UI change shipped with this entry, not documentation catching
  up with an older release.

## 2026-09-20 12:35 — McHarbor 2026.10.01 — Add-on objects reach the timeline, and their audit rows name an actor

### Changed
- `screens/lifecycle/README.md`, `screens/lifecycle/fields.md` — the Logging timeline now
  carries **virtual machines** and **storage pools** beside the Docker subjects, and the
  **Source** column names the plugin that produced a row. A guest is recorded on a genuine
  transition only, because the reconciler re-asserts a running guest's state once a minute.
- `screens/audit/fields.md` — the **User** column is blank on a row emitted for work nobody
  asked for directly, and an add-on's actions now take their severity from the action catalog
  rather than falling through to a heuristic that filed everything as Info.
- `plugins/developing.md` — the host handle table gains `Lifecycle`, and records that `Audit`
  also offers `EmitEvent` for a row that should name the account behind the request.

## 2026-09-20 12:00 — McHarbor 2026.10.01 — Secret insert is Shift + right-click

### Changed
- `screens/secrets/README.md` — the secret picker now opens on **Shift + right-click**; a plain
  right-click is left to the browser, which is the reverse of the previous modifier rule.

## 2026-09-18 19:00 — McHarbor 2026.10.01 — Calendar versioning

### Changed
- Every plugin page's **Host range** and `version` row — the manifests moved to `>=2026.09.01`
  and to the host's own version, so the 116 rows recording `>=2.1.0 <3.0.0` and `1.0.x` were
  both stale and wrong. 126 files.
- `how-to/plugin/manifest.md`, `plugins/developing.md` — the `version` field is not strict
  semver: leading zeros are permitted, which is what makes `2026.09.01` a legal version.
- Today's entries in this file now read `McHarbor 2026.09.01`. **Older stamps keep `3.0.0`**:
  they record the version that was current when the page was written, and rewriting them would
  falsify the history.

### Note
- References to an agent floor — "needs agent 3.0.0+", "before 3.0.0 DHCP did not…" — are
  deliberately left alone. The `ComputeMinVersion` family of constants keeps its old numbers, so
  the prose and the code still agree.

## 2026-09-18 18:51 — McHarbor 2026.10.01 — Virtual machine diagnostics, and what the catalog now holds

### Changed
- `plugins/addons/virtual-machines/README.md` — the Logs tab and its two sources, and why the
  software TPM is worth reading separately from QEMU; power controls beside the console and why
  they are gated on `vm.manage` rather than `vm.console`; and that a machine's address comes from
  the QEMU guest agent inside the guest, so it stays blank until that is installed. Route count
  31 → 32.
- `plugins/addons/compute-foundation/README.md` — the catalog is 49 images across desktop, server
  and ARM64 Linux plus Windows and Android; server entries prefer cloud images and why; logos and
  the operating-system filter; and the rule that an entry with no verifiable checksum carries none
  rather than a weaker one, with MD5 explicitly not accepted.

## 2026-09-18 16:07 — McHarbor 2026.10.01 — The guest import dialog survives a stray click

### Changed
- `plugins/addons/virtual-machines/README.md` — the import dialog is no longer dismissed by an
  outside click or Escape, and the import runs as a background job that survives the dialog
  closing, with a chip on the machine list to reopen it. States the remaining limit: the
  conversion is tied to the browser tab that started it.

## 2026-09-18 15:29 — McHarbor 2026.10.01 — Creating a VM with no image, or on a disk that already exists

### Changed
- `plugins/addons/virtual-machines/README.md` — two new create paths. A machine can be created
  with no image and no installer disc, starting at the firmware prompt; and the Storage step can
  adopt a volume the pool already holds that no machine refers to, instead of allocating a new
  one. Notes that neither path runs cloud-init, that nothing is written to an adopted disk, and
  that the free-volume list needs `vm.manage` and an agent that answers `vm_disk_list`. Route
  count 30 → 31.

## 2026-09-18 12:20 — McHarbor 2026.10.01 — Guest networking, corrected against a real conversion

### Changed
- `how-to/guest-networking/README.md` — reattaching containers is split into the two cases
  it actually has: a container whose primary network mode was the deleted network cannot be
  reconnected and must be recreated, and restarting one leaves it running with no network.
  Adds the pre-flight that identifies those containers while the network still exists, the
  `ip -d link show | grep -c macvlan` gate before the netplan change, and a correction to
  the rescue-path advice — a second interface can drop during `netplan apply` too.

## 2026-09-18 11:50 — McHarbor 2026.10.01 — Guest networking

### Added
- `how-to/guest-networking/README.md` — the three compute network modes and their Docker
  analogues; why a VM cannot join a Docker macvlan network; the ordered procedure for
  converting a NIC that already carries macvlan into a bridge, including the netplan
  pitfalls and the scheduled-revert pattern; where a guest's IP address comes from.

### Changed
- `how-to/README.md` — lists the new guide.

## 2026-09-17 01:10 — McHarbor 3.0.0 — The `application` scope

### Added
- `screens/secrets/README.md` — `application` joins the Scope table as a fourth scope: what
  it is for, that it needs `secrets.manage_global`, that it resolves **last** and why that
  ordering is what makes it safe to introduce, and that it is not the same thing as the
  `system = 1` "Application credentials" further down the page.

### Changed
- `screens/secrets/README.md` — resolution order is now stack → environment → global →
  application; the insert picker's tree gained a scope level above kind.

## 2026-09-17 00:20 — McHarbor 3.0.0 — The insert picker is a tree

### Changed
- `screens/secrets/README.md` — "Right-click any field": the picker now lists secrets as a
  collapsible kind → group → secret tree, with Ungrouped last within its kind and the whole
  tree force-expanded while a search query is active.

## 2026-09-16 23:05 — McHarbor 3.0.0 — Secret kinds are open, and the vault list groups

### Changed
- `screens/secrets/README.md` — Groups section rewritten for the creatable group selector,
  the **Edit details** dialog (group + description only) that replaces the folder button,
  and the **Group** switch that draws the table as collapsible sections. Notes that
  Description is no longer a column.

### Added
- `screens/secrets/README.md` — **Kinds** section: the eight built-ins are defaults rather
  than a closed set, custom kinds are created from the same selector, and the shape a
  custom kind has to match.

## 2026-09-16 22:45 — McHarbor 3.0.0 — Secret groups

### Changed
- `screens/secrets/README.md` — new **Groups** section under "Using a secret": the optional
  free-text group label, the Group column, the filter chips, **Move to group**, and the
  point that a group is filing only — it is not part of a secret's identity and never
  changes what `${secret:NAME}` resolves to. Routes table notes the `?group=` list filter
  and that `PATCH` now carries the group.

## 2026-09-16 08:19 — McHarbor 3.0.0 — The image catalog, and sharing per host

### Added
- `plugins/addons/compute-foundation/image-catalog.md` — the downloadable image list is now a
  directory of JSON files bind-mounted at `/mnt/compute-catalog`, one per entry. Every field,
  why a checksum is effectively mandatory, what the reload does to entries you delete, and what
  is rejected outright. Written because a plugin's migrations run once at install, so the SQL
  seed could never be updated on a running instance.

### Changed
- `plugins/addons/compute-foundation/configuration.md` — a new "The downloadable image list"
  section covering the catalog and the per-host shared-library switch, plus the two new routes
  (`images/catalog/reload`, `images/{id}/fetch-all`) in the route table.
- `plugins/addons/compute-foundation/README.md` — links the new page.

---

## 2026-09-16 05:12 — McHarbor 3.0.0 — VM hardware and installer discs

### Changed
- `plugins/addons/virtual-machines/configuration.md` — the route table gains
  `POST /api/vms/{id}/media` and `DELETE /api/vms/{id}/media/{diskId}`, both gated on
  `vm.manage`.
- `plugins/addons/virtual-machines/README.md` — route count 28 → 30, and the behaviour the
  Hardware tab now has: disks, discs, interfaces and host devices are changed there with the
  machine stopped, a disc boots after the disks, and ejecting never deletes the image.

---

## 2026-09-15 13:40 — McHarbor 3.0.0 — Getting started with guests

### Added
- `plugins/addons/compute-foundation/getting-started.md` — nothing to a guest you can log
  into, in seven steps: the native-agent decision, the plugins and their permission keys, the
  four wizard steps, getting an image, creating the guest, the console, and what the
  addresses page does and does not show. Ends with the symptoms this session actually
  produced and what each one means.

### Changed
- `plugins/addons/compute-foundation/README.md`, `.../virtual-machines/README.md`,
  `.../system-containers/README.md`, `.../host-requirements.md` — all four now point at it.

---

## 2026-09-15 13:05 — McHarbor 3.0.0 — What a host needs to run guests

### Added
- `plugins/addons/compute-foundation/host-requirements.md` — the authoritative page: every
  check the capability probe performs with what it blocks and how to fix it, the exact
  `CanRunVMs` / `CanRunContainers` formulas, nested-virtualization cases, and the
  container-versus-native-agent decision stated first.

### Changed
- `plugins/addons/virtual-machines/README.md` and `plugins/addons/system-containers/README.md`
  — a **Before you install: what the host needs** section at the top of each. Neither page
  previously said anything about host requirements, which is where a customer looks first.
- `agents/prerequisites/README.md` — the compute table completed against the probe
  (`qemu-img`, user namespaces and subordinate ids were all missing, and all three are
  critical), now says which capability each item blocks, and links to the new page.

---

## 2026-09-15 06:45 — McHarbor 3.0.0 — Agent container installs on the host network

### Changed
- `agents/installation/README.md` — "The container runs on the host's network" replaces the
  opt-in `--compute` section: a container install now uses `--network host --cap-add
  NET_ADMIN` and publishes no port, with `--isolated` (`MCHARBOR_AGENT_ISOLATED=1`) as the
  opt-out. The by-hand `docker run` and the Compose profile match.
- `agents/troubleshooting/README.md` — the empty-picker row now names `--isolated` or a
  pre-change install as the cause.

---

## 2026-09-15 06:30 — McHarbor 3.0.0 — Managed networking and the external switch

### Added
- `agents/troubleshooting/README.md` — three rows under **Compute hosting**: guests with no
  address on a pre-3.0.0 agent, guests with an address but no route out, and an external
  switch that reverted itself.

---

## 2026-09-15 05:50 — McHarbor 3.0.0 — Compute host network visibility

### Added
- `agents/troubleshooting/README.md` — empty bridge and uplink pickers under **Compute hosting**: a containerised agent sees only its own network namespace, and the new **Host network access** capability item names it.
- `agents/installation/README.md` — the install script's opt-in `--compute` flag. Superseded the same day by the 06:45 entry, which made host networking the default.

---

## 2026-09-15 01:46 — McHarbor 3.0.0 — Uploading your own compute image

### Added
- `plugins/addons/compute-foundation/configuration.md` — the shared image library:
  where uploads are written, the bind every host needs, the two-pass SHA-256, what
  *the image is not in the shared library* means, and why uploading has its own
  permission key.

### Changed
- `plugins/addons/compute-foundation/README.md` — `compute.images.upload` added to the
  permissions table, route and migration counts refreshed, and a pointer to the library
  section.

---

## 2026-09-14 18:50 — McHarbor 3.0.0 — Self-signed toggle in the agent install dialog

### Changed
- `screens/environments/README.md` — the install dialog's self-signed-certificate toggle,
  what it changes in each of the four methods, and why it defaults to on.

---

## 2026-09-14 18:30 — McHarbor 3.0.0 — Compose in the agent install dialog

### Changed
- `screens/environments/README.md` — the install dialog now offers four methods in tabs
  (script, Compose, `docker run`, binary), and says why the Compose tab is the one to
  prefer for a host you intend to keep.

---

## 2026-09-14 18:10 — McHarbor 3.0.0 — Migrating to an agent installs the agent

### Added
- `screens/environments/actions.md` — **When a migration fails or stalls**: the three
  failure paths, what each reverts, and the 15-minute deadline after which an agent that
  never connected is rolled back and its container removed.

### Changed
- `screens/environments/actions.md` — migrating to an agent now deploys the agent container
  itself through the connection the environment already has; documents the
  **Install the agent for me** and self-signed-certificate switches, and that the old
  endpoint is kept in reserve for the rollback.

---

## 2026-09-14 17:45 — McHarbor 3.0.0 — Environment connection migration and merge

### Added
- `screens/environments/actions.md` — **Migrating a connection**: what the in-place
  socket ↔ agent conversion keeps, why the cutover waits for the agent to authenticate,
  and what leaving an agent revokes. **Merging duplicate environments**: the dry-run plan,
  the schema walk behind it, and the two rules that decide collisions and secrets.
- `screens/environments/README.md` — **One host, one environment**: why a socket and an
  agent environment for the same machine is a reporting and polling problem, and that
  McHarbor detects the pair by Docker daemon id.

### Changed
- `screens/environments/actions.md` — action table carries **Migrate connection** and
  **Merge duplicate**.

---

## 2026-09-14 17:05 — McHarbor 3.0.0 — A data location instead of a storage pool

### Added
- `plugins/addons/compute-foundation/configuration.md` — **Pools without a pools page**:
  the `POST /api/compute/pools/default` route, and why the directory backend is offered
  on every host even when `qemu-img` is missing.
- `plugins/addons/virtual-machines/configuration.md` — **Storage**: the create wizard asks
  for a data location when the host has no pool, and provisions the directory pool itself.

### Changed
- `plugins/addons/compute-foundation/configuration.md` — route table carries the new
  ensure-default-pool route.

---

## 2026-09-14 13:35 — McHarbor 3.0.0 — Apply continues, stale references pruned

### Added
- `screens/secrets/README.md` — **References to things that no longer exist**: what the
  missing-resource probe does, why a prune is a deliberate action rather than a silent
  side effect of opening the dialog, and why the probe is concurrent and bounded.

### Changed
- `screens/secrets/README.md` — *Apply* no longer stops at the first failure. It runs every
  selected resource in turn and reports each one separately; the guidance now says that a
  run where everything failed points at the rotated value rather than the resources.
- `screens/secrets/README.md` — the route list gains
  `POST /api/secrets/{id}/references/prune`.

---

## 2026-09-14 11:45 — McHarbor 3.0.0 — Rotation impact and apply

### Added
- `screens/secrets/README.md` — a rewritten **Rotating** section covering what a rotation
  actually reaches. Module credentials and workflows are live; containers and stacks are
  not, and the new version stamp on every reference is what makes "out of date" an
  answerable question rather than a guess.
- `screens/secrets/README.md` — the impact dialog, the `secrets.apply` permission, the
  sequential stop-at-first-failure apply, the in-place file-mode refresh and its
  `com.mcharbor.secret-signal` label, and the per-secret automatic apply.

### Changed
- `screens/secrets/README.md` — the permission table gains `secrets.apply`, and the route
  list gains `GET /api/secrets/{id}/impact` and `POST /api/secrets/{id}/apply`.

---

## 2026-09-14 09:10 — McHarbor 3.0.0 — Log severity colouring

### Changed
- `screens/logs/README.md` — records that log lines are now tinted by the severity word
  they contain, and that the level is read out of the line text rather than supplied by
  Docker, so a format that never names its level stays uncoloured.
- `screens/logs/fields.md` — the **Log line** column description names the tint.

---

## 2026-09-13 16:20 — McHarbor 3.0.0 — Release notes brought up to date

### Added
- `settings/system/database/reference.md` — **What each backend is verified against**. The
  116-file migration set is applied from empty against SQLite, PostgreSQL 16, MySQL 8 and
  MariaDB 10.6; the files are never rewritten and SQLite receives them byte for byte. Names
  the three constructs skipped on the external drivers — the audit-log WORM triggers, one
  expression index on MariaDB, and `068_rbac.sql`'s conditional key renames — with what each
  costs, and the one semantic difference (`ON DELETE SET NULL` becoming `NO ACTION` on
  MySQL).

### Changed
- `getting-started/changelog/README.md` — the 3.0.0 section and its release-history row are
  re-dated to 2026-09-13 and list what landed after the first draft of the release: the
  secrets vault, the three external database backends, licensing, per-container Recreate,
  custom branding, agent health and uptime, log search, and the assistant's authoring
  tools. Plugin count 46 → 61.

## 2026-09-13 16:40 - McHarbor 3.0.0 - The secret mount is gated, and mounts are audited

### Added
- `screens/secrets/README.md` - **The container Files tab needs `secrets.reveal`**. The
  `/run/secrets` mount is hidden from the quick-access cards and filtered out of a listing
  of `/run` for anyone without the permission; reads and writes under it return 403 and are
  audited at warning severity, permitted or not.
- `screens/secrets/README.md` - **Every mount and volume is audited in the Files tab**. What
  `file_list`, `file_read`, `file_download` and the six mutation actions record, the
  `mount=` / `volume=` / `type=` fields they carry, innermost-mount-wins attribution, and
  why reads outside a mount are deliberately not logged.

### Changed
- `screens/secrets/README.md` - the `secrets.reveal` row in *Permissions* now says it also
  gates browsing the mount.

## 2026-09-13 15:31 - McHarbor 3.0.0 - AI assistant can author automation

### Changed
- `api/endpoints/ai.md` - **The assistant can author automation, and only what you could
  author yourself**. New paragraph under *Things worth knowing first* covering the four
  consent-gated create tools (workflow, alert rule, update policy, schedule), the
  `ai_assistant.act` + `<module>.manage` pair each requires, the re-check at execution
  time, workflows landing as drafts, and the read-only `alerts.conditions` lookup the
  assistant uses to build a valid rule. No endpoint changed - the tools run through the
  existing consent and execute routes.

## 2026-09-14 04:25 - McHarbor 3.0.0 - File mode on an existing container

### Added
- `screens/secrets/README.md` - **Changing it on a container that already exists**. The
  Recreate confirm dialog now carries the file-mode switch, pre-set to how the container
  was built, because Docker fixes env and mounts at creation and there is no live toggle.
  Documents the `com.mcharbor.secret-refs` label that makes it possible - a running
  container's environment holds only the resolved value, so the references (names, never
  values) are kept on the container and restored before re-planning - and why the switch
  is offered only where it would change something.

### Changed
- `screens/secrets/README.md` - the "where the toggle appears" table gains the container
  detail Recreate dialog as a fourth entry.

---

## 2026-09-14 03:10 - McHarbor 3.0.0 - File-based secret injection

### Added
- `screens/secrets/README.md` - a **File mode** section. Opt in per container, per App
  Store install or per stack, and a referenced secret is written into a read-only volume
  at `/run/secrets` with `<VAR>_FILE` pointing at it, instead of the plaintext going into
  the container's environment where `docker inspect` shows it. Documents the three places
  the toggle appears, the generated `docker-compose.mcharbor-secrets.yml` (your own
  compose file is never edited), the `_FILE` image-support requirement, and the two real
  limits - only a whole-value reference converts, and it is no boundary against anyone
  holding the Docker socket.

### Changed
- `screens/secrets/README.md` - "cannot hide a value from `docker inspect`" is now
  qualified: that is the default, not the ceiling.

---

## 2026-09-14 01:45 - McHarbor 3.0.0 - Secrets moved to Security, right-click insert

### Changed
- `screens/secrets/README.md` - the vault is now **Security -> Secrets**, not Docker ->
  Secrets. It holds registry passwords, git credentials, SMTP settings, TLS certificates,
  OIDC client secrets and agent enrolment tokens; stack environment variables were only
  the first thing it served. `/secrets` still redirects there.
- `screens/README.md` - the screen index follows the move.

### Added
- `screens/secrets/README.md` - **Right-click any field**: right-clicking a text or number
  input anywhere in McHarbor opens a picker of stored secrets and writes the chosen
  `${secret:NAME}` reference into the field. Names and scopes only - the picker cannot read
  a value. Shift+right-click gives the browser menu instead, and the picker never appears
  without `secrets.view`.
---

## 2026-09-13 23:40 - McHarbor 3.0.0 - Secrets vault

### Added
- `screens/secrets/README.md` - the new **Docker -> Secrets** page: what the vault protects
  against and what it honestly cannot (a `docker inspect` on a running container still
  shows the value); `${secret:NAME}` references and the `$${...}` escape; stack ->
  environment -> global scope precedence; the five `secrets.*` permission keys; the reveal
  path (an approved elevation **plus** step-up re-authentication **plus** a recorded
  reason, rate limited to ten an hour, audited before the value is returned and notified to
  administrators); rotation, rollback and the redeploy banner; application credentials and
  the two categories deliberately excluded from the vault (MFA material, machine-rotated
  OAuth tokens); and the **`ENCRYPTION_KEY` backup obligation**, which is now critical
  rather than merely advisable - the vault holds every module's credentials after the
  Phase 5b unification.

### Changed
- `screens/README.md` - Secrets added to the screen index.
---

## 2026-09-13 11:05 — McHarbor 3.0.0 — Per-container Recreate

### Changed
- `screens/containers/actions.md` — added **Recreate** to the action table: it replaces a
  container from its current image and configuration, and is now reachable per container
  from the table row, the card and the detail hero, not only as the bulk "Recreate All".

## 2026-09-13 02:37 — McHarbor 3.0.0 — Plugin-declared OAuth defaults (zero-config sign-in)

### Added
- `plugins/developing.md` — **Zero-config OAuth sign-in (AI providers)**: how an AI adapter
  declares `AIAdapterSpec.OAuthDefaults` (client ID + endpoints, never a secret) so the
  operator signs in with one click, plus the rules that keep it legitimate (no credential-
  store reads, no client impersonation, operator override wins).

### Changed
- `api/endpoints/ai.md` — documented the `/api/ai-providers/oauth-defaults` and
  `/api/ai-providers/{id}/oauth/{status,begin,poll,disconnect}` endpoints; noted that
  `oauth-defaults` now merges plugin-declared client IDs and flags complete configs with
  `pluginProvided`; added `authMethod` / `oauth` to the create/update request bodies.

## 2026-09-13 17:45 — McHarbor 3.0.0 — Reports default to the application logo

### Added
- `plugins/addons/reporting/configuration.md` — **Report branding**: the three-layer
  resolution (report settings → application logo → compiled-in mark), why it is the
  light variant, and why an SVG application logo still works despite the exporters
  embedding raster only.

### Changed
- `settings/general/themes/README.md` — the tab is now **Customization**, and the
  application logo leads the page.

---

## 2026-09-13 17:05 — McHarbor 3.0.0 — Per-variant application logo

### Changed
- `settings/general/themes/README.md` — **Application logo** is now four slots (wordmark
  and icon, each light and dark). Adds the resolution table showing that the dark slot is
  an override falling back to the light upload and then to the McHarbor mark, and notes
  that each preview paints its own ground rather than the active theme's.

---

## 2026-09-13 15:40 — McHarbor 3.0.0 — Custom application logo

### Added
- `settings/general/themes/README.md` — **Application logo**: the wordmark/icon split and
  why there are two uploads, the format and size limits, that the login page shows it to
  anyone who can reach the install, and why the preview sits on the sidebar surface.

### Changed
- `settings/general/README.md` — Themes row now names the application logo.
- `settings/general/themes/README.md` — intro and "What it governs" name the logo.

---

## 2026-09-13 00:48 — McHarbor 3.0.0 — Workload heatmap widget, redesigned sign-in

### Added
- `screens/dashboard/README.md` — the `workload-heatmap` widget: one square per
  container, click a square for its details card.

### Changed
- `screens/dashboard/README.md` — widget count 21 → 22.

---

## 2026-09-13 00:14 — McHarbor 3.0.0 — Trusting a private CA

### Added
- `getting-started/configuration/README.md` — **Trusting a private or self-signed CA** under
  Network trust: the new `MCHARBOR_LOCAL_CA_PATH` mount, why an untrusted chain fails
  outright for Go where a browser would offer a click-through, why there is deliberately no
  skip-verification option, and the two details that bite (the `.crt` extension, PEM not
  DER). Written after a licence activation failed with `x509: certificate signed by unknown
  authority` against an internal licence server.

## 2026-09-12 23:43 — McHarbor 3.0.0 — Agent health and uptime

### Changed
- `agents/operations/README.md` — new **Health and uptime** section. An agent now has a
  derived health (`healthy` / `degraded` / `unhealthy` / `unknown`) alongside its
  connected/disconnected status, derived from the keepalive rather than from the socket;
  the table gives each state, the 2000 ms round-trip threshold and why that figure, and
  the two new Overview cards (health strip plus round-trip chart, uptime strip plus outage
  count). Also records the 30-second sampling cadence, the 7-day retention, that collection
  costs no agent traffic, and that only the HA leader samples.
- `agents/operations/README.md` — `GET /api/agents/{id}/health/history` added to the API
  surface table, gated by `environments.view`.

## 2026-09-12 15:52 — McHarbor 3.0.0 — Release history in Getting started

### Added
- `getting-started/changelog/README.md` — the operator's view of the release notes: the
  versioning scheme and what major/minor/patch each mean here, the remote agent's separate
  version line and its feature floors, the 3.0.0 release with its seven breaking changes as
  a table, and a release history from 3.0.0 back to 1.1.0. The root `CHANGELOG.md` stays
  authoritative and is linked from the page rather than copied into it — it is 10,343 lines,
  and a second copy would drift within a release.
- `getting-started/changelog/README.md` — a note that the root file repeats several
  releases below the 1.1.0 entry (`2.0.0`, `2.0.2`, `1.6.5`, `1.6.6`, and an `[Unreleased]`
  block), and that the first occurrence reading from the top is the current one. Readers
  who scroll the raw file hit the duplicates and have no way to tell which is live.

### Changed
- `getting-started/README.md` — Changelog added to the step table and to "Where to go next".
- `getting-started/upgrading/README.md` — "Read the release notes" now links to the new page
  and says to read **every** version being skipped, not only the target; the page is added
  to Related.

## 2026-09-12 15:13 — McHarbor 3.0.0 — Plugin dependencies and storage capacity

### Added
- `how-to/plugin/manifest.md` — a **Dependencies** section for the `requires` manifest
  field: what the installer pulls in, what uninstall removes (only what it installed
  itself), and the two things it deliberately is not — a version resolver, and a hard
  gate. `requires` added to the top-level field table.
- `how-to/plugin/backend.md` — **Optional contracts**, documenting `StorageQuotaReporter`:
  the `Quota` signature, `plugin.ErrUnsupported` as the capability answer, and the
  `plugin.adapter.storage.quota` audit entry for a real failure.
- `plugins/architecture.md` — dependency install and uninstall behaviour under what the
  host mounts.
- `settings/integrations/storage/README.md` — a **Capacity** section: the bar's amber and
  red thresholds, where the number comes from per destination type, and that a missing
  number means unknown rather than full.
- `settings/integrations/storage/reference.md` — the capacity bar in the settings table,
  and two rows in the symptom table for a missing bar and a failed quota read.
- `api/endpoints/backups.md` — `GET /api/storage-locations/{id}/usage` returns
  `supported: false` with **200**, not an error, when the provider reports no quota.

### Changed
- `how-to/plugin/manifest.md` — the scope-token list now includes `compute.rpc` and
  explains what declaring it grants.
- `plugins/storage/README.md` — every bundled storage plugin except FTP reports capacity.

## 2026-09-11 22:46 — McHarbor 3.0.0 — Unsigned plugins install with a risk warning

### Changed
- `plugins/architecture.md` — "Trust and signing" now describes the shipped policy: an
  unsigned or untrusted tarball installs, is confirmed by the operator in the install
  dialog, and is recorded (`signed: false`, `unsigned: true` on the audit entry, an
  **Unsigned** badge in the App Store). Documents
  `MCHARBOR_PLUGIN_REQUIRE_SIGNATURE=true` as the opt-in strict policy, including the
  misconfiguration case where it is set with no trust keys.
- `plugins/overview.md` — install step 2 and the opening definition no longer describe a
  plugin package as necessarily signed.
- `plugins/README.md` — same correction to the opening sentence.

## 2026-09-11 20:25 — McHarbor 3.0.0 — Terminals report colour support

### Changed
- `screens/environments/actions.md` — terminal sessions now advertise
  `TERM=xterm-256color` and `COLORTERM=truecolor`, and the sixteen ANSI colours follow the
  active theme. Notes that `TERM` lets a program choose colour rather than guaranteeing
  it, so a plain `ls` stays plain on an image that does not alias `ls --color`.

---

## 2026-09-11 19:10 — McHarbor 3.0.0 — Fullscreen on every terminal

### Added
- `screens/environments/actions.md` — the terminal control row ends in a fullscreen
  toggle, `Esc` leaves it, and the same button is on the container terminal and the
  sidebar Terminal page. Notes that the shell is resized to match, so the extra rows and
  columns are real rather than a stretched image.

---

## 2026-09-11 18:40 — McHarbor 3.0.0 — Host terminal gains shell, user and working directory

### Added
- `screens/environments/actions.md` — new "Opening a host shell" section: the Console →
  Terminal tab now offers the same shell / user / working-directory controls as the
  container terminal, what each defaults to, that a missing shell falls back rather than
  failing, that the user switch uses `runuser` with an `su` fallback, and that an older
  agent ignores the choices and connects as root to its detected shell.

---

## 2026-09-11 18:10 — McHarbor 3.0.0 — Host logs notices explained

### Changed
- `screens/environments/troubleshooting.md` — new "Reading the Logs tab's notices" section
  distinguishing the grey informational strips (which log files the host exposes, which
  file was read as a fallback) from the yellow warnings, with a table of what each warning
  means. Three new symptom rows: an empty Logs tab on an agent environment needs agent
  1.8.0+ and a connected agent, and on a local Docker Desktop environment the "host" is
  Docker Desktop's own Linux VM, which has neither useful `/var/log` content nor
  `journalctl` — so both the Logs tab and the Host terminal address that VM, not your
  machine.

---

## 2026-09-11 15:52 — McHarbor 3.0.0 — AI provider sign-in as an alternative to an API key

### Changed
- `settings/integrations/ai/README.md` — new "Two ways to authenticate" section: a
  connection carries either a pasted API key or an OAuth 2.0 device-flow sign-in, the
  choice is made on the configuration step and can be changed from Edit, and the sign-in
  uses an OAuth application the operator registers themselves.
- `settings/integrations/ai/reference.md` — the settings table lists the auth-method
  choice and the five sign-in fields; Send test now covers token refresh, and the
  troubleshooting table gains the three sign-in failures.

## 2026-09-11 15:45 — McHarbor 3.0.0 — Detected drivers grouped by origin

### Changed
- `settings/integrations/snapshots/README.md` — the Detected drivers list is grouped by
  origin under a heading for each, rather than printing the origin per row in a flat list.

## 2026-09-11 15:10 — McHarbor 3.0.0 — Backup failure detail, backup alert conditions, certificate SANs

### Changed
- `screens/backups/troubleshooting.md` — a failed run's info button now carries the
  underlying error, not a pointer to the container logs, so the "no obvious reason" row
  points at the dialog first and the log tab second. Notes what is redacted out of it.
- `getting-started/installation/README.md` — the TLS section lists the SANs the
  first-boot certificate actually carries: `host.docker.internal` and `::1` alongside
  localhost and loopback, plus every address bound to a live non-loopback adapter, so the
  certificate is valid from another machine on the network. Adds that the certificate is
  generated once and keeps its SAN list until it is regenerated.
- `getting-started/configuration/README.md` — `SELF_SIGNED_SAN_EXTRA` records that IP
  entries become IP SANs rather than DNS names; `HOST` records that it feeds the SAN list
  only when it names one interface.

## 2026-09-11 13:20 — McHarbor 3.0.0 — Plugin permission gates, and the communication-plugin install fix

### Changed
- `api/conventions/permissions.md` — the three routes the previous entry recorded as
  authenticated-but-ungated are now gated in code, and the page records what gates them and
  why the plugin-loader **reads** stay open (the frontend loader fetches menu, translations,
  widgets and bundles for every signed-in user).
- `api/endpoints/store.md` — the warning section is replaced by the permission table the
  plugin routes now carry; every plugin route row names its key.
- `api/endpoints/host.md` — `POST /api/lifecycle` now shows `settings.manage`; the note
  explains why the two reads stay open.
- `how-to/plugin/manifest.md`, `how-to/permissions/README.md` — document the permission-key
  grammar (`^[a-z][a-z0-9_.]{0,62}[a-z0-9]$`: no hyphens, no colons) and the install-time
  failure it causes, which is what blocked every communication plugin. Example keys corrected
  from `my-plugin.read` to `my_plugin.read` — the original was itself invalid.

### Notes
- Code changes recorded in
  `.references/backup/2026-09-11-1320-plugin-gates-and-comm-install/CHANGES.md`: the gated
  plugin mount wired and the ungated one removed, `plugins.manage` on the runtime reload,
  `settings.manage` on the lifecycle write, the installer's stale scope allow-list replaced by
  the canonical one, the 11 communication-plugin permission keys renamed, and the example
  skeleton's manifest header corrected from `//` to `#`.
- Verified against the real validators: all 62 plugin manifests now pass, where 23 failed
  before.

---

## 2026-09-11 13:02 — McHarbor 3.0.0 — API reference and how-to guides

### Added
- `api/README.md` — the section index: base path, ports, the envelope, a quick start, and how
  to read the reference.
- `api/conventions/` — the response envelope and every field in it, status codes and what each
  actually means here, request and response headers, the body and rate limits, CORS,
  maintenance mode, the middleware order, and the three route groups.
- `api/conventions/authentication.md` — session cookie and its idle-versus-absolute lifetimes,
  API keys and why a key cannot outrank its owner, the two-step MFA login, lockout, first-run
  setup, password reset, SSO, SCIM tokens, agent tokens, the internal transfer endpoints,
  elevation, and what happens when auth is disabled.
- `api/conventions/permissions.md` — the key shape, the five scopes and the six middleware
  variants, where a grant comes from, the full 114-key catalog with scope and description, the
  seven catalog keys that currently gate no route, and every mutating route that carries no
  permission middleware with the reason for each.
- `api/conventions/parameters.md` — `?env=` and why omitting it is a latent bug, pagination
  and the silently-ignored oversized page size, the four filter patterns, path parameters,
  boolean handling, destructive confirmations, optional-field semantics, and `?vacuum=`.
- `api/conventions/errors.md` — how to read a code, the codes that appear everywhere, the ones
  worth handling specifically, and all 660 codes grouped as the source groups them.
- `api/conventions/streaming.md` — the twelve SSE endpoints and the frames they emit, the four
  WebSocket endpoints, console ticketing, the agent transport's two easy-to-regress
  constraints, and the long-running work that is polled rather than streamed.
- `api/endpoints/` — 21 pages covering all **516 mounted endpoints**, one per area, each with
  the permission keys that govern it, the non-obvious behaviour, a full route table (method,
  path, permission, description, parameters) and the request-body fields per endpoint.
- `api/settings/README.md` — the settings API: generic key-value versus typed group
  endpoints, why an out-of-range generic write silently does nothing, the two ungated reads,
  per-user overrides, secrets, and the backup-key and TLS flows.
- `api/settings/reference.md` — **every setting key**: category, JSON field, type, default,
  accepted range and effect, across agent, scanner, retention, toast, appearance, audit,
  security, general, disk-usage, self-update, licence and TLS — plus the five scanner keys
  that are no longer read, and the three families that look like settings and are not.
- `how-to/README.md` — the guide index, which extension surface to pick, and the three
  constraints that catch everyone.
- `how-to/plugin/` — build a plugin end to end, plus a page each for the manifest (every
  field and the installer's ten validation steps), the backend (lifecycle, handler shape,
  host handles, migrations, adapters), the frontend (the UMD contract, the four UI hook
  points, why the page renders blank) and packaging (build, sign, catalog, the developer
  loop, uninstall's hard failure).
- `how-to/permissions/README.md` — contracting a permission: naming and scope, the five steps
  for a host key, backend enforcement and its exemptions, the frontend honesty obligation,
  plugin key declaration, and a worked four-key split.
- `how-to/widgets/README.md` — built-in versus plugin widgets, categories, sizes, the
  imperative mount contract, and the context object.
- `how-to/nodes/README.md` — the message contract and the clone-do-not-mutate rule, the three
  ways to add a node, config field types and when `text` is the wrong one, and testing a node
  end to end.
- `how-to/ai/README.md` — the AI adapter spec, capabilities as promises, the three client
  methods and their concurrency requirement, connections versus providers, and the
  use/act/manage consent model.
- `how-to/reporting/README.md` — the shipped reporting add-on read as eight design decisions:
  reading through the host API as the security model, the permission split, menu gating,
  generation as a job, audit metadata in the manifest, contributing alert conditions,
  rendering, and scheduling without escalation.
- `how-to/api/README.md` — scripting the API: credentials, naming the environment, branching
  on `code`, paging, streams, polling, confirmations, and the eight things that bite.

### Changed
- `README.md` — adds the API and How-to sections to the section table, the "start here"
  table and the folder-layout example.
- `CHANGELOG.md` — entries now carry a **date and local 24-hour time**; the format block and
  the note above it say so.

### Notes
- Three findings are documented where they occur rather than smoothed over, because the code
  and its own comments disagree: `/api/appstore/plugins/*` (six mutating routes),
  `POST /api/plugins/loader/reload` and `POST /api/lifecycle` are authenticated but carry no
  permission gate in the running server. A correctly gated mount for the plugin routes exists
  in the module's `routes.go` and nothing wires it.

---

## 2026-09-11 — McHarbor 3.0.0 — Workflows

### Added
- `workflows/README.md` — what a workflow is, the execution model in six sentences, where
  nodes come from, and how workflows differ from schedules and webhooks.
- `workflows/getting-started/` — a worked first workflow, and the five things worth knowing
  early: deep-copied branches, a failed node not failing the run, skip versus disable, the
  2000-step and five-minute caps, and map-only paths.
- `workflows/editor/` — canvas, palette, the four-tab configuration panel, sniffers, groups,
  blocked ports, import and export, and workflow variables.
- `workflows/execution/` — the queue walk, the step and timeout limits, ports and emissions,
  blocked ports enforced at both ends, skip / disable / blocked groups, the two failure paths
  and how try-catch frames resolve, run statuses, and the live event stream.
- `workflows/messages/` — the `msg` contract, deep copies by JSON round trip, dot-notation
  paths and why they do not index arrays, the msg / flow / global scopes, and the reserved
  underscore keys.
- `workflows/triggers/` — the nine trigger types, what Active actually arms, webhook path and
  method matching with constant-time secret comparison, the Schedule Trigger carrying its own
  timezone field, and link-in / link-out composition.
- `workflows/runs/` — the run list, why `completed` is not "everything worked", the four debug
  surfaces, and a procedure for finding where a run went wrong.
- `workflows/nodes/` — the catalog index plus one page per category (triggers, actions, logic,
  utility, integrations) listing every one of the 86 built-in nodes with its key, ports and
  full configuration schema, taken from each node's own definition.
- `workflows/developer/` — an index comparing the three ways to add a node, plus `core-nodes/`
  (the catalog folder and the `ExecuteNode` case, with conventions and a checklist),
  `custom-nodes/` (the goja sandbox, its bindings, the 10s default and 60s maximum timeout,
  the 100-log-line cap, and the fact that there is no host bridge), and `plugin-nodes/` (the
  `plugin:<slug>:<key>` shape, manifest declaration, and what happens on uninstall).
- `workflows/reference/` — every route with its gate, the canvas and run data model, the SSE
  event payloads, the runtime limits, and where each thing is stored.
- `workflows/troubleshooting/` — symptom, cause and fix across triggering, unexpected
  behaviour, failures, missing nodes and performance.

### Changed
- `README.md` — the root index gains the Workflows section.
- `screens/workflows/README.md` — cross-links into the new section.

One finding recorded rather than glossed: `workflows.view` exists in the RBAC catalog, gates
the sidebar entry and is required by an AI assistant tool, but is **not enforced on the
workflow read routes** — list, get, runs, export and the live SSE stream are session-protected
only. The mutating routes are gated.

---

## 2026-09-11 — McHarbor 3.0.0 — Remote agent

### Added
- `agents/README.md` — what the agent is, the six situations it answers, and the
  connection in one page.
- `agents/prerequisites/` — host requirements, the one-direction network rule, TLS trust,
  what the agent can do once it is there, and the extra requirements for compute hosting
  (systemd as PID 1, cgroup v2, /dev/kvm and virtualization extensions, QEMU and OVMF,
  idmapped mounts).
- `agents/installation/` — the install script and what it detects, the container command,
  the systemd unit as generated, SSH deployment, verification, reinstalling and
  uninstalling; plus a troubleshooting page for installs that do not connect.
- `agents/configuration/` — every agent environment variable with its default, the offline
  buffer row caps, and the host-side settings that govern all agents at once.
- `agents/use-cases/` — NAT and firewalled hosts, homelabs, not exposing the Docker socket,
  compute hosting, cross-host moves, disconnected sites, backups over a thin link, and
  diagnosing a broken host.
- `agents/protocol/` — the handshake and backoff, every WebSocket message family, why
  hijacked streams need their own families, the stream-ordering hazard, offline replay and
  self-update.
- `agents/operations/` — the agent API routes and their gates, token lifecycle, version
  sweeps, licence seats, and diagnostics including the agent-to-agent transfer test.
- `agents/troubleshooting/` — symptom, cause and fix across connection, performance,
  terminals, transfers, offline replay, compute and licensing, plus a short procedure for
  working out where a problem lives.

### Changed
- `README.md` — the root index gains the Agents section.
- `settings/system/license/README.md` — corrected. An instance id identifies a process, so
  a server and an agent on one host mint two; the licence server collapses them into one
  seat using a machine fingerprint, which is a hint rather than a credential.

Facts come from `src/agent/` (`main.go`, `protocol.go`, `reconnect.go`,
`offline_store.go`, `update.go`, `machine.go`, `compute/capability/probe_linux.go`),
`src/backend/modules/agent/` (`install.go`, `routes.go`), the shipped Compose `agent`
profile, and `core/rbac/permissions.go`.

---

## 2026-09-11 — McHarbor 3.0.0 — Getting started, screens and settings

### Added
- `README.md` — the root index: the four sections, how the set is organised, and the
  conventions it follows.
- `getting-started/` — index plus a folder per step: `prerequisites/`, `installation/`
  (with its own troubleshooting page), `first-run/` (likewise), `configuration/` (every
  environment variable the host and the agent read, with defaults), and `upgrading/`.
- `screens/` — index carrying the full route map and the application frame (sidebar, the
  disabled-not-hidden convention, the environment switcher, search, tabs, shared list
  behaviour, live data), plus **one folder per screen** with four pages each — `README.md`,
  `actions.md`, `fields.md`, `troubleshooting.md` — for containers, stacks, images, volumes,
  networks, docker, logs, terminal, activity, lifecycle, backups, reconciler, workflows,
  environments, git, gitops, store, audit, security, dashboard, notifications and profile.
- `settings/` — index, six group READMEs, and **one folder per section** with `README.md`
  and `reference.md`: general, themes, notifications, ai, communications, storage,
  snapshots, logging, catalogs, alerts, data-retention, schedules, webhooks,
  updates-containers, updates-agents, updates-mcharbor, database, agent, licence and about.

Facts come from `docker-compose.yml`, `docker/Dockerfile`, `docker/docker-entrypoint.sh`,
`core/config/config.go`, `core/rbac/permissions.go`, `frontend/core/router.tsx`,
`resources/layout/sidebar-data.ts`, the `*-tab-groups.ts` files for containers, settings,
security, docker and environments, each module's `routes.go` for the gates quoted, and the
shipped `en` i18n namespaces for labels, columns, filters and help text.

No screenshots anywhere: interface strings are quoted instead, so the pages stay true
through a restyle.

Two drifts recorded rather than reproduced: the commented-out `AUDIT_LOG_RETENTION_DAYS` in
`docker-compose.yml` is read by nothing in the code, and mounting `/var/run/docker.sock`
with `:ro` does not restrict the Docker API.

Six sections have no dedicated permission key and are covered by `settings.manage`:
Settings → Snapshots, Catalogs and Agent, and Security → HTTPS, Scanning and Password.

---

## 2026-09-11 — McHarbor 3.0.0 — Plugin documentation, one folder per plugin

This file starts here. The previous changelog, along with every other page that had been
under `.documentation/`, was untracked and was removed from disk before this entry was
written; only 21 pages existed in git and those are an older structure. The section below
is therefore the first entry of a new set rather than a continuation.

### Added
- `plugins/README.md` — the section index: the eight families, what is in a plugin's
  folder, and the two conventions (the host owns the admin surface; the manifest is the
  source of truth) that explain the shape of everything else.
- `plugins/overview.md` — what a plugin is, feature plugins versus adapter plugins, the
  nine adapter families with their registries, and the install / boot / uninstall
  lifecycle.
- `plugins/architecture.md` — the runtime internals: the `-buildmode=plugin` process
  model and its three consequences, why `core/plugin` and `core/pluginruntime` are split
  (the `plugin.Open` per-package ABI hash), the SDK package table, on-disk layout, the
  trust-key policy, what the loader mounts, boot order, every loader endpoint, clustering,
  and a load-failure table.
- `plugins/developing.md` — the author's guide: folder layout, the manifest with the rules
  the installer actually applies, the full scope-token table, the `Plugin` interface, the
  `HostContext` handles, `ConfigFieldDecl`, migrations, permissions, the frontend bundle,
  i18n, build and signing, the developer loop, and a debugging table.
- `plugins/catalog.md` — all 61 shipped plugins in one table by family, with the host
  ranges they support.
- `plugins/<category>/README.md` for the eight families — `addons`, `ai-providers`,
  `communication`, `identity`, `logging`, `scanners`, `snapshots`, `storage` — each
  covering what the family has in common and how to choose within it.
- **One folder per plugin**, 61 of them, three folders deep at most
  (`plugins/<category>/<slug>/`), each with four pages: `README.md` (what it is, where it
  appears, the permission that gates it, how it works, the capability flags),
  `configuration.md` (prerequisites, every declared field, setup order, host scopes),
  `troubleshooting.md` (symptom / cause / fix, and what **Test** really does), and
  `developer.md` (the adapter it registers, what the host calls and when, its Go file
  layout, its full manifest, and how to build, sign and fork it).

Facts come from `src/plugins/Plugins/*/plugin.yaml`, each plugin's `backend/*.go` (adapter
spec, `ConfigFieldDecl` schema, capability flags, endpoint constants),
`src/plugins/catalog/*.json`, and the host side: `core/pluginruntime/loader.go`,
`core/plugin/contract/contract.go`, `core/plugin/host/manifest_schema.go`,
`core/plugin/host/keys.go`, `core/rbac/permissions.go`,
`modules/appstore/plugins/routes.go`, `modules/plugin_runtime/handler.go`, and the
`routes.go` of every module that owns an adapter family's admin surface.

Three findings recorded rather than smoothed over:

- `POST /api/plugins/loader/reload` carries **no** permission key. The comment above
  `plugin_runtime.Mount` says it requires `plugins.manage`; the handler does not check it
  and the route has no middleware, so any authenticated session can trigger a reload.
- `DefaultPinnedKeys` is empty by design, so with no trust keys configured the installer
  logs a warning and proceeds — signature verification is opt-in until an operator sets
  `MCHARBOR_PLUGIN_TRUST_KEYS`.
- There are no per-plugin Makefiles. `src/plugins/Makefile` iterates `Plugins/*/Makefile`,
  which matches nothing, so its `build` and `sign` targets are no-ops. The build and
  signing commands on every developer page are the ones that actually work.
