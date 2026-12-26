# Changelog

What changed in each McHarbor release, and what an upgrade will ask of you.

The authoritative file is [`CHANGELOG.md`](../../../CHANGELOG.md) in the repository root;
it carries each release from 2026.10.01 on as a summary of what an operator gets, loses or must
act on. Older versions are in [`CHANGELOG-archive.md`](../../../CHANGELOG-archive.md). This
page is the operator's view of it: the current release with its breaking changes first, then
a table of every release back to 1.1.0.

The documentation set has a changelog of its own,
[`.documentation/CHANGELOG.md`](../../CHANGELOG.md), because documentation pages carry no
date stamps. That one records what changed in the *docs*, and against which McHarbor
version each page was verified.

## Versioning

McHarbor uses calendar versions, `yyyy.MM.<sequential>`: the year and month the version was
opened, then a counter that starts at `01` each month. The counter carries no compatibility
meaning: `2026.10.02` follows `2026.10.01` whether the change was a typo or a rewrite, so
read the release notes rather than the number. The current version is the single line in
the repository's `VERSION` file, the same string the About page shows. A separate `BUILD`
stamp (`yyyyMMddHHmm`) records when the artifact was built.

Releases up to 2.0.8 used `MAJOR.MINOR.PATCH`; 2026.10.01 is the first calendar version.

**The remote agent shares McHarbor's version** and is released with it. Some features still
name an older agent floor (interactive terminal exec needs agent v1.1.0 or newer, offline
buffering arrived with agent 2.4.0, compute needs 3.0.0). Those floors keep their old numbers,
and every agent from 2026.10.01 on clears them. [Settings → Updates → Agents](../../settings/updates/agents/README.md)
pushes the matching binary to every connected agent.

## Before you upgrade

Read the release notes for **every version you are skipping**, not just the one you are
moving to. A breaking change in 2.0.0 still applies if you jump from 1.6.6 to 2026.10.01.
[Upgrading](../upgrading/README.md) covers the mechanics, the rollback path, and why
backing up the data volume is step 1.

## Current release

### 2026.12.04 (2026-12-26)

**SLA targets.** Under [SLA targets](../../observability/availability/README.md) you set the uptime and availability
promised for a container, pod, virtual machine, LXC container or other workload, and see how much disruption that still
allows. [Reports](../../reporting/reports/README.md) list them, and a
[status page](../../status-pages/README.md) can show them. Status pages have a new layout.

**Secret managers.** The dialog for an [external source](../../plugins/secret-managers/README.md) opens a setup guide next
to the form. It needs version 2026.12.01 of the plugin; update it in the Plugin Store.

**ARM64 servers.** McHarbor's own plugins now have an ARM64 build. A server that has the wrong build gets the right one at
the next start.

**Virtual machines.** The delete window closes when the machine is gone, and says why when the delete fails.

**Smaller image.** Trivy and Grype are no longer in the McHarbor image, which is 257 MB smaller on disk and 85 MB
smaller to download.

**What an upgrade asks of you:**

- If you scan images with Trivy or Grype: each plugin downloads its scanner from `github.com` when McHarbor first
  starts after the upgrade, about 50 MB. Without internet access, or if you call `trivy` or `grype` in the
  container yourself, [provide the program](../../plugins/scanners/README.md#without-internet-access).
- Setting targets needs the new permission `availability.manage`. Every role with `containers.manage` gets it
  automatically.

The full entry is in [`CHANGELOG.md`](../../../CHANGELOG.md).

### 2026.12.03 (2026-12-23)

**Signing in and approvals.** You can [sign in with a passkey](../../screens/security/passkeys/README.md)
instead of a password; the password keeps working. The new `alerts.acknowledge` permission lets a phone,
an integration or an on-call role acknowledge alerts without managing the rules. A CI job can trade its
OIDC token for a short-lived key, so no API key is stored in CI. A
[service principal](../../screens/security/service-principals/README.md) can decide an
[approval](../../screens/security/governance/approvals.md) on behalf of a named person, which is how Home
Assistant approves from a phone. An API key can require signed requests.

**Encryption keys.** Encryption and passkeys moved from Settings to the Security page. The
[vault seal](../../settings/system/vault-seal/README.md), off by default, keeps the master key off the
disk. With the seal off, you can
[change the master key on the Encryption page](../../settings/system/encryption/README.md). The master key,
session secret and database connection string can be read from
[Docker secret files](../deployment/docker-secrets/README.md). The new built-in role Security may rotate the
encryption keys without other admin rights.

**Secrets.** A secret delivered as a file lives in a sealed volume that file listings and normal shells cannot
read. Secrets have folders with their own access, expiry dates, version history and a policy, including a
reveal that needs two people. The [leak scan](../../screens/security/leak-scan/README.md) finds secrets pasted
into stacks, containers and logs.

**Virtual machines.** A VM can go back to its first snapshot, and a snapshot with memory resumes the VM.
**Create and start** starts the new VM, and an import from Hyper-V, VMware or VirtualBox uses the disk that
has room. The console stays still in a Linux installer.

**Stacks and scanners.** Portainer Swarm and Kubernetes stacks can be imported, stopped. Kubernetes can deploy
a workload from a template. The [Trivy and Grype plugins](../../plugins/scanners/README.md) (2026.12.02)
download McHarbor's own, current builds.

**Beta, not yet tested on real hardware:** the TPM-protected folder for sealed secrets, the vault seal with
several servers behind a load balancer, and the Synology and TrueNAS snapshot plugins. Try them on a test
server first.

**What an upgrade asks of you:**

- Update McHarbor first, then all plugins and agents together, because every one of them is rebuilt.
- Compose examples and the HA template read the session secret and master key from files. Before you switch an
  existing deployment to the new file, put today's values in those files; a missing file stops
  `docker compose up`. On the HA template, rename `secrets/mcharbor_encryption_key` to
  `secrets/mcharbor_master_key`. See [Docker secrets](../deployment/docker-secrets/README.md).
- A deny set for one user now blocks every route and check that uses that permission. Check the users who have
  one, because they can lose access they had.
- Editing an API key asks for your password or a code. Automation that edits other keys needs a key that signs
  its requests.
- Prereleases no longer install by themselves; the two options for that are gone.
- Saving an environment's SSH access with an existing vault secret needs `secrets.use` on that secret.
- Grant the new permissions where wanted: `secrets.mount.view`, `api_keys.workload.manage`, `seal.manage`,
  `kubernetes.deploy`, `kubernetes.data_root.manage` and `kubernetes.stacks.manage`. Everyone who had
  `alerts.manage` gets `alerts.acknowledge` automatically.

The full entry is in [`CHANGELOG.md`](../../../CHANGELOG.md).

### 2026.12.02 (2026-12-06)

An environment can have a data root: a folder on its host where new stacks, App Store apps and containers keep
their data by default, set in the Storage defaults card on the environment's Automation tab. A move copies the
data of the workloads you tick to the new root, verifies the copy, restarts each workload and rolls back one that
fails. The old copy is deleted after the grace period, 24 hours by default. Podman pods and quadlets and Compute
guests move with the root through their plugins. See [Data root](../../environments/data-root/README.md).

**What an upgrade asks of you:** update McHarbor before its plugins. addon-podman 2026.12.04, addon-compute
2026.12.03 and addon-swarm 2026.12.02 need McHarbor 2026.12.02 or newer. Copy the 2026.12.02 agent build
202612061208 onto each native host by hand, because a native agent self-updates only from a published release.
Starting a move needs the new `data_root.move` permission, which no role preset includes.

### 2026.12.01 (2026-12-05)

Safe container updates with registry webhooks, [builds from Git](../../builds/README.md), two-way
[GitOps](../../gitops/README.md), an [SBOM per image](../../sbom/README.md),
[configuration as code](../../config-as-code/README.md), [maintenance mode](../../maintenance/README.md) per
environment, [public status pages](../../status-pages/README.md), [Podman environments](../../podman/README.md),
an [MCP server](../../mcp-server/README.md), the Ingress and TLS plugin, service links, disk capacity per mount, and
five new ticketing channels.

**Breaking changes:** a `generic` update webhook sender must send `X-Mcharbor-Timestamp` and sign
`<timestamp>.<body>` with the webhook secret; a delivery without it, or older than 12 hours, is refused. Docker Hub,
GitHub and Harbor senders need no change. Git traffic no longer goes through a SOCKS proxy: point `HTTP(S)_PROXY` at
an `http://` or `https://` proxy before upgrading.

**What an upgrade asks of you:** update McHarbor before its plugins; every plugin is rebuilt and needs 2026.12.01
or newer, and a host repairs its installed plugins from the published catalog on boot. Copy the 2026.12.01 agent
onto each native host by hand, and do that before restoring new container backups there: they use an archive
format an older agent refuses. Git fetches refuse loopback, link-local, metadata and (unless the repository's own
host is private) private addresses; allow a host with `MCHARBOR_GIT_EGRESS_ALLOW`. A vault secret in a system
container or virtual machine now needs `secrets.reveal`. Grant the new permissions where wanted: `builds.*`,
`config_sync.*`, `status_pages.*`, `environments.maintenance` and `ai_assistant.mcp`.

The full entry, including Changed, Security and Fixed, is in [`CHANGELOG.md`](../../../CHANGELOG.md).

### 2026.11.03 (2026-11-09)

The backup temp folder can be moved, with `MCHARBOR_BACKUP_TEMP_DIR` or under Backups → Settings, and it cleans
itself up: each backup and restore removes its own folder, an hourly sweep clears leftovers, and "Clean up temp"
empties it on demand. Every plugin is rebuilt and needs McHarbor 2026.11.03 or newer, so update McHarbor first. See
[Configuration](../configuration/README.md).

The Containers page no longer fails with "Too many re-renders" when you log in again after an idle timeout, or
when the container list cannot be loaded.

Uploading a file over 8 MiB into a container on a remote-agent environment no longer fails with HTTP 500, and a
failed upload shows the server's reason with a Details action. Every plugin is rebuilt again for this fix, so
update McHarbor before its plugins.

Backups no longer fill the system disk when they are stored elsewhere. A backup builds its archive in the backup
temp folder instead of `<DATA_DIR>/backups/containers`, and a new plan keeps no copy on this server by default.
Existing plans keep their setting; turn **Keep a copy on this server** off to have the hourly sweep free their
earlier copies. See [Keep a copy on this server](../../backup/screen/fields.md).

### 2026.11.02 (2026-11-07)

Test builds of McHarbor, agents and plugins can be offered through switches that are all off by
default, and a plugin or an agent can return to stable. See
[Prerelease channels](../../settings/updates/prerelease-channels/README.md).

**What an upgrade asks of you:** update McHarbor before its plugins, because every plugin in the catalog
is rebuilt for this code and an older McHarbor cannot load it. Cross-site `POST`, `PUT`, `PATCH` and `DELETE` requests from a
browser now get a 403, so add the origin of a UI on a sibling host, or of a plain-http proxy that
rewrites Host, to `ALLOWED_ORIGINS`.

### 2026.11.01 (2026-11-05)

Agent releases and the app, plugin and VM image catalogs now come from the
[McHarbor-Catalog](https://github.com/therealmcsparrow/McHarbor-Catalog) repository on GitHub,
and VM and LXC backups stage their files in the agent's data directory. A container backup plan
can drop McHarbor's own copy of each archive once every destination holds it. Nothing breaks.

**What an upgrade asks of you:** allow outbound HTTPS to `raw.githubusercontent.com` where a
firewall only allowed www.mcharbor.eu. A saved agent release source on mcharbor.eu is read as the
new address, and the built-in catalogs repair themselves on first start. Update each agent to
2026.11.01 to move its backup temp to `<MCHARBOR_DATA_DIR>/backups/tmp`, make sure that disk has
room for a full copy of the largest disk being backed up, and delete the old `.backups` folders
under `/var/lib/mcharbor/compute/vm` and `/var/lib/mcharbor/compute/ct`.

### 2026.10.02 (2026-10-22)

A patch over 2026.10.01. Nothing breaks and no existing setting changes. McHarbor now detects a
full host disk, and shows a disk it cannot read as unknown rather than healthy.

**What an upgrade asks of you:** three default disk alerts are added on first start. They are
ordinary rules: edit, disable or delete them under Settings → Monitoring → Alerts. Update each
agent to the 2026.10.02 build to get the startup cleanup of its orphaned temporary archives. An
agent that cannot report host stats shows **No disk data**, and the alert names the cause as
`agent_too_old`.

### 2026.10.01 (2026-09-21)

A major release, compared with 2.0.8. The core became a slim host shipping Docker management,
dashboards, workflows, backups and governance, while Kubernetes, Swarm, reporting, storage
providers, communication channels, identity providers, scanners, log forwarders, snapshot
providers and AI providers moved into signed plugins.

**Breaking changes (read these before upgrading):**

| Change | What it means for an existing install |
|---|---|
| **Capabilities moved into plugins** | Kubernetes, Docker Swarm, reporting, every external storage provider, every communication channel, every external identity provider, the vulnerability scanners, log forwarders, snapshot providers and AI providers are no longer in the core. Install the matching plugin from the Plugin Store to keep each one. |
| **Removed** | Podman environments, blueprints (use the App Store and stack templates), the topbar help button and its help registry, the built-in storage providers and email-server settings, and seven routes nothing called. |
| **HTTPS by default** | A local certificate authority signs the server certificate on first boot, and the main listener serves TLS on `8705`. TLS 1.3 is the default floor; `TLS_MIN_VERSION=1.2` allows older clients. Install the root once per client to lose the browser warning; see [Installing the root CA](../../screens/security/install-root-ca.md). |
| **Every mutating route needs a permission key** | Routes that needed only a session now need the matching key, and API keys carry an explicit permission list. |
| **McHarbor's own containers and host need `host_self.manage`** | Exec, terminals, file writes, lifecycle actions, recreate and remove on McHarbor's containers; creating containers or stacks on McHarbor's environment with host-level access (host binds, the Docker socket, privileged options); and saving a workflow that acts on McHarbor's containers. See [Self-protection](../../screens/containers/self-protection/README.md). |
| **Credentials are masked unless revealed** | Container inspect, image inspect and history, stack compose text and env vars, and VM cloud-init return `••••••••` for credential-looking values. Revealing needs the `manage` key and is audited. Image export needs `images.manage`. |
| **Everyone is signed out once** | Sessions are now stored hashed. API keys are unaffected. |
| **Stack routes act on the stack's own environment** | Whatever `?env=` says. |
| **Compose runs no longer inherit McHarbor's environment** | They get an allow-list plus the stack's own variables. |
| **The Files tab protects McHarbor's data** | McHarbor's data directory, secrets and `/proc` need `system.manage`. |
| **Forwarding headers count only from `MCHARBOR_TRUSTED_PROXY_CIDRS`** | Behind a reverse proxy, set it. |
| **Exporting the audit log needs `audit.export`** | Roles that exported before need the key added. |
| **A fresh install needs a one-time setup token** | Read it from the container log before creating the first account. |
| **Agents install and update only from McHarbor** | Never from GitHub or a registry directly. |
| **An unrecognised `MCHARBOR_DB_DRIVER` stops the start** | Instead of falling back to SQLite. |
| **The container image is Debian-based** | `debian:bookworm-slim`; Alpine is not supported as a host. |

**Headline additions:** the plugin platform and Plugin Store with 68 first-party plugins and
self-repair after an upgrade; virtual machines and system containers through three compute
plugins; plugin commands in the CLI; host-sourced environment metrics; scheduled self-update
with an install window; two-factor authentication; a tamper-evident audit log; encryption at
rest for every stored credential; and a flatter interface.

The full 2026.10.01 entry, including Fixed and Security, is in
[`CHANGELOG.md`](../../../CHANGELOG.md).

## Release history

| Version | Date | What landed |
|---|---|---|
| **2026.12.04** | 2026-12-26 | SLA targets for uptime and availability, a new status page layout, plugins for ARM64 servers, setup guides for secret managers, and an image without Trivy and Grype; new `availability.manage` permission. |
| **2026.12.03** | 2026-12-23 | Sign-in with a passkey, the vault seal, changing the master key on the Encryption page, secrets in sealed volumes, OIDC workload identity for CI, the leak scan, `alerts.acknowledge`, approvals on behalf of a person, and fixes for virtual machines and snapshots. |
| **2026.12.02** | 2026-12-06 | Data root per environment, with a safe move of existing workloads; Podman and Compute follow it; new `data_root.move` permission. |
| **2026.12.01** | 2026-12-05 | Safe container updates, builds from Git, two-way GitOps, SBOMs, configuration as code, maintenance mode, public status pages, Podman environments, MCP server; signed generic webhooks and no SOCKS proxy for Git. |
| **2026.11.03** | 2026-11-09 | Configurable backup temp location with startup, hourly and on-demand cleanup; `mcharbor backup temp status` and `clean`; every plugin rebuilt and requiring 2026.11.03. |
| **2026.11.02** | 2026-11-07 | Prerelease channels for McHarbor, agents and plugins; return to stable; one shared version order and plugin catalog format v2; cross-site writes refused on every route. |
| **2026.11.01** | 2026-11-05 | Catalogs and agent releases served from the McHarbor-Catalog repository on GitHub; VM and LXC backup temp in the agent's data directory; an opt-out of the server's own container backup copy; LXC incremental listings staged beside the listing. No breaking changes. |
| **2026.10.02** | 2026-10-22 | Disk-full detection: host disk alerts and three default rules; a grey "No disk data" state where McHarbor cannot read the disk; startup cleanup of orphaned temporary archives. Patch; no breaking changes. |
| **2026.10.01** | 2026-09-21 | Plugin platform and Plugin Store; compute (VMs and system containers); RBAC on every route; tamper-evident audit log; encryption at rest; HTTPS by default; calendar versioning. **Breaking**; see above. |
| 2.0.8 | 2026-07-26 | First-run wizard, in-app help, keyboard shortcuts, skeleton loaders, empty states, bulk operations, saved searches, What's New overlay, dashboard templates. |
| 2.0.7 | 2026-07-25 | Container update no longer resets a custom network to `bridge`; container move keeps the original image reference; self-update settings actually persist. `react-router` 8.3.0 clears a CSRF advisory. |
| 2.0.6 | 2026-07-24 | Signal CLI and Asra app definitions; notification-channel hint pointed at the wrong Settings tab. |
| 2.0.5 | 2026-07-20 | Backup-key installation no longer 500s when container auto-discovery fails. |
| 2.0.4 | 2026-07-17 | Raw i18n key rendered in two test dialogs; 73 missing locale keys restored. |
| 2.0.3 | 2026-07-17 | Manual `projectPath` for backup-key install outside Compose. |
| 2.0.2 | 2026-07-17 | **Update now** on the About page; `system.manage` added to the Admin role. |
| 2.0.1 | 2026-07-17 | Lifecycle Log page; security-scan history page. |
| **2.0.0** | 2026-07-08 | Active-active multi-node deployment behind a load balancer; PostgreSQL backend with all 58 migrations made dialect-portable. MySQL/MariaDB followed on 2026-07-10. |
| 1.6.6 | 2026-07-02 | Backups overview page; per-destination backup retry upload. |
| 1.6.5 | 2026-06-30 | Backup retry with live byte progress; storage-type icons per destination. |
| 1.6.4 | 2026-06-27 | Edit a saved backup schedule; container-name resolution for stale ids on the agent. |
| 1.6.3 | 2026-06-26 | **Clear now** for audit and activity log retention. |
| 1.6.2 | 2026-06-22 | Clipboard copy on plain-HTTP LAN addresses no longer silently failed. |
| 1.6.1 | 2026-06-21 | System menu removed from the sidebar. |
| **1.6.0** | 2026-06-16 | Host page with live CPU, memory, load, filesystem and Docker disk breakdown; `host.view` / `host.manage` permissions. |
| 1.5.5 | 2026-06-16 | Used/unused visibility on networks; remove an orphaned network with its container. |
| 1.5.4 | 2026-06-13 | Agent configuration migrated to the `.opencode/` layout. |
| 1.5.3 | 2026-06-12 | App Store Compose generation for env-based list items (Drupal, WordPress, Ghost, Matomo and others). |
| 1.5.2 | 2026-06-12 | Agent-side container backups and full-archive restores for agent environments. |
| 1.5.1 | 2026-06-10 | Version reporting for the local instance and every connected agent. |
| **1.5.0** | 2026-06-07 | Reusable external storage locations (FTP, FTPS, SFTP, Samba, S3, Google Drive, OneDrive); encrypted container backups with plans, schedules and run history. |
| 1.4.1 | 2026-06-04 | Editable Linux device mappings; multi-file and folder upload in the file browser. |
| **1.4.0** | 2026-06-03 | Agent-side Docker Compose execution, so managed stacks and App Store installs run on remote agent environments. |
| 1.3.7 | 2026-06-02 | Token-safe diagnostics in the agent direct-transfer test. |
| 1.3.6 | 2026-06-02 | Agent-to-agent direct-transfer connectivity test. |
| 1.3.5 | 2026-06-01 | Optional direct agent-to-agent snapshot image transfer for moves between remote environments. |
| 1.3.4 | 2026-06-01 | Editable target volume mounts on a container move; agent install commands pinned to the current version. |
| 1.3.3 | 2026-06-01 | Target-agent floor raised to 1.3.3 for image-data moves. |
| 1.3.2 | 2026-05-31 | Longer operation window so remote image and volume moves finish on slower hosts. |
| 1.3.1 | 2026-05-31 | Container moves between Docker environments, with a preview dialog and editable target network settings. |
| 1.2.4 | 2026-05-30 | Frontend and backend dependency sweep. |
| 1.2.3 | 2026-05-30 | Container renaming; workflow nodes for Docker event, health and registry-tag triggers. |
| 1.2.2 | 2026-05-29 | Protected-resource detection for the running McHarbor container. |
| 1.2.1 | 2026-05-27 | System menu with overview metrics, services, processes and dependencies. |
| **1.2.0** | 2026-05-24 | Environments card overview with a persistent table/card switch. |
| 1.1.1 to 1.1.15 | 2026-05-23 to 05-24 | The self-update series: detection, restart, watchdog and cgroup v2 handling for McHarbor updating its own container, plus a confirmation dialog for **Reinstall All**. |
| **1.1.0** | 2026-05-23 | Generic OIDC authentication. |

## Where older versions are

The root `CHANGELOG.md` starts at 2026.10.01. Versions 1.1.0 to 2.0.8 are in
[`CHANGELOG-archive.md`](../../../CHANGELOG-archive.md), each listed once, newest first.

## Related

- [Upgrading](../upgrading/README.md): the mechanics, plugins across an upgrade, rollback, factory reset
- [Settings → Updates → McHarbor](../../settings/updates/mcharbor/README.md): the release checker and **Update now**
- [Settings → Updates → Agents](../../settings/updates/agents/README.md): pushing the matching agent binary
- [Settings → System → About](../../settings/system/about/README.md): the running version
- [`CHANGELOG.md`](../../../CHANGELOG.md): the authoritative, full-detail release notes
- [`CHANGELOG-archive.md`](../../../CHANGELOG-archive.md): the versions before 2026.10.01
- [Documentation changelog](../../CHANGELOG.md): what changed in these pages
