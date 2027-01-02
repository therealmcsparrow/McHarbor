# Changelog

All notable changes to McHarbor are documented in this file.

## [2027.01.01] - 2027-01-02

A shorter menu, with pages that belong together as tabs, and a Lifecycle Log that only shows the environments you may view.

### Action required

- **The Lifecycle Log needs the new permission `lifecycle.view`.** Roles with `events.view` get it on the first start. Give it to an API key that reads `/api/lifecycle` and has a limited list of permissions.
- **If you use the Docker Swarm or Azure Blob plugin, update McHarbor before you restart it.** Both plugins have a new build that needs this McHarbor. An older McHarbor fetches it at its next restart, and the plugin then does not load.
- **The same goes for ten more plugins from build 202701021430 on:** Compute, Virtual Machines, LXC, Kubernetes, Podman, Ingress, Tunnel, Reporting and Loki, and Docker Swarm again. Update McHarbor first, then restart.

### Added

- **Workflow nodes on one, several or all targets.** Every node that works on containers, virtual machines, LXC containers, pods, deployments or Swarm services can take one, several or all of them, on one, several or all environments. Nodes that only need an environment, such as Docker Prune and Stack Manage, can take several too. "All" is worked out when the node runs, so a container you add later is included. McHarbor itself is always left out.
- **Targets from the message.** An action node can take its environment and target from a path in the message: an id, a name, an object or a list.
- **Who started it, in the payload.** Every trigger adds `payload.environment` and `payload.target`, each with id and name. What a payload held before stays as it was.
- **One message or one per target.** An action on several targets sends one message with all results, with failures on the `error` output, or one message per target.
- **Three reports.** Alert History (what fired, how often, how long, and whether it was delivered), Status Pages (each service day by day, as visitors saw it) and Scan Digests & Findings.
- **More graphs in reports.** Every report of the Reporting plugin has at least two graphs, and the LXC isolation report has graphs as well. New are a heatmap, which shows on which hours things happen, and a timeline.

### Changed

- **A shorter menu.** Pages that belong together are now tabs of one item. Under Operate, **Monitoring** holds Alerts, Incidents and Status pages, **Automation** holds Schedules, Runbooks and the Reconciler, and **Activity** holds the Lifecycle Log too. Under Govern, **Scans** holds Security scans, Scan digests, Leak scan and SBOM search.
- **Pages in a better place.** Environments is at the top of the menu, and **Approvals** has its own item under Govern instead of a tab in Security. **Import stacks** is a button on the Stacks page. Alerts and Schedules left Settings.
- **Four groups in Settings.** Data retention is under General and Webhooks under Integrations. The licence and the contact details are tabs of About.
- **Old links and bookmarks keep working,** also those in notifications.
- **Dependencies updated.** The Prometheus, token, PostgreSQL and terminal libraries are at their newest release. The Docker Swarm and Azure Blob plugins have a new build to match.

### Fixed

- **An incident summary tells a recreate from a restart.** A new container under the same name is now an event of its own in the timeline, and the summary no longer says that nobody intervened when McHarbor only has no record of it.
- **The audit log names a recreated container.** It recorded the id of the container that was just replaced, so the entry was also missing from the incident.
- **Fields of plugin nodes that were invisible.** The host picker and the on/off settings of the virtual machine, LXC and compute nodes show up in the workflow editor.
- **The update banner goes away once the update is installed.** It kept offering the version you had just installed until the next daily check. The message "A new version of McHarbor is ready" no longer appears on a page that already is the new one.
- **Alerts and Approvals say why when they cannot be read.** They looked empty.

### Security

- **The Lifecycle Log shows only the environments you may view.** The menu hid the page from people without the permission, but every signed-in account could read the events of all environments through the API and the dashboard widget.

## [2026.12.05] - 2026-12-28

Lists over all environments, downloads that finish before a container stops, and access policies that apply to stacks.
This release also contains security fixes: upgrade soon if more than one person or API key uses your McHarbor.

### Action required

- **Read your access policies before you upgrade.** Policies now apply to stacks. A deny policy on a stack permission, also one without a resource type, removes access to stacks, and an allow policy gives it.
- **Check your scripts and API keys.** Access checks are stricter. Name the environment in every API call (`?env=`), and give a key every environment and permission its script needs. Removing a stack together with its container needs `stacks.delete` on that stack, and `host_self.manage` when the stack runs McHarbor.
- **Name an environment in reports made with a limited API key.** A key limited to environments can no longer make, read or schedule a report over all environments (addon-reporting 2026.12.06). Reports that cover the whole installation are no longer stored under one environment. If you use Kubernetes with roles per environment, delete older stored reports that contain cluster data: they keep the environment they were stored under.
- **Give API keys the plugin permissions they need.** Plugins now check the key itself where some checked only its owner. Examples: privileged LXC containers and vault secrets, moving a virtual machine to another host, attaching a container to a tunnel, and the plugin's part of a report. Update LXC, KVM, Podman, Compute, Tunnel, Loki, Swarm, Ingress, SIEM and Syslog in the Plugin Store (addon-lxc, addon-kvm, addon-tunnel, logging-siem and logging-syslog 2026.12.02, addon-swarm 2026.12.05, addon-compute, addon-ingress and logging-loki 2026.12.06, addon-podman 2026.12.07).
- **Save your schedules once.** Earlier versions saved schedules under Settings → Automation → Schedules but never ran them. Open each one, check its host and save it. A schedule that has not been saved again stays idle.
- **Link your Kubernetes clusters to an environment.** A Kubernetes permission given for one environment now reaches only the clusters linked to it (addon-kubernetes 2026.12.04). Set the environment under Kubernetes → Clusters. A cluster without one needs the permission for the whole installation, and so do managing cluster connections and the data root. Reports follow the same rule: one on a single environment covers only its clusters.
- **Update policies and update settings need `updates.manage` for the whole installation.** They act on every environment. A role assigned for one environment can no longer change them.
- **More requests may wait for approval**, because the approval rule of the environment a stack or migration belongs to applies.

### Added

- **All environments lists.** Containers, Stacks and Images can list every host you may view, with an Environment column. A host that does not answer within 5 seconds is named and left out, and the list refreshes every 30 seconds. Row actions go to the row's host. Bulk actions across hosts ask first with the count per host and name the rows they skip. Create, prune, cleanup schedule, update checks and image import still need one environment. A discovered stack with the same name as a managed stack on another host is marked **Name clash** and cannot be opened or changed from the list. The CLI takes `--all-environments` on `container list`, `stack list` and `image list`.
- **Takeover warning.** The takeover preview lists, per service, the settings the rebuilt Compose file will not carry over. Among them: a port published on one address only, which the rebuilt file opens on every address of the host, a random host port, a changed stop signal, and a container name Compose would not give again.
- **Schedules run.** A schedule starts, stops or restarts one container on a cron expression, with the access of the person who last saved it, and records each run. `mcharbor schedule` lists, enables, disables and deletes schedules.

### Changed

- **Recreate and Update download first.** The new image is downloaded, for up to 30 minutes, while the old container keeps running, and a failed download changes nothing. This applies to update policies too, which now allow 30 minutes for the download and 5 minutes for the replacement.
- **Image pulls run in the background.** Pulls from the Images page show layers and bytes, carry on when you close the dialog or reload, and may take 30 minutes instead of 2. At most 4 run per environment and 16 in total. An error reported inside Docker's pull stream now counts as a failure. The same image under two spellings, such as `nginx` and `docker.io/library/nginx:latest`, is one pull.
- **Access policies apply to stacks.** A policy on a stack permission decides the stack's page, every action on it, its autoscaling and sleep settings, and creating, adopting or linking a container to a stack of that name. It is decided in the environment the stack belongs to. The Stacks page, the All environments list, the dashboard and an environment's stack count show a stack only when its own page would open. A deny policy that reads `request.*` also stops unattended runs, such as the redeploy after a build.
- **Approval rules follow the resource.** For a stack or an environment migration, the rule of the environment it belongs to applies. A request that names no environment gets the rule of the default environment. When the environment cannot be told, and for deleting a user or role and uninstalling a plugin, the strictest enabled rule of the category applies.
- **The policy editor stays reachable.** A signed-in person's access to it comes from roles and deny overrides only, so a policy that refuses too much can always be changed back.
- **Removing a container that keeps its stack says why** the stack stayed.
- **Dependencies updated.** The interface libraries, the S3 client, the script engine of custom nodes, the agent's DHCP library and the CLI runtime are at their newest release.

### Fixed

- **The idle sign-out follows your setting.** People could be signed out after 10 minutes, whatever the setting said.
- **The audit entry at startup is kept** when the database is busy.
- **Open incidents cost far less.** With many open incidents and a long event history, McHarbor read the whole history again every 30 seconds. An index now answers it on SQLite and PostgreSQL. The first start after the upgrade builds it.
- **McHarbor restarts after a crash on Docker Desktop.** The process could stay stuck, so Docker could not start it again. Installs with their own Compose file need `ulimits: core: 1` on the service.
- **An agent that restarts for its update says so.** Its row read "Update by hand" for a few seconds until the agent was back. It now keeps saying "Replacing itself", and an agent that is offline reads "Not connected".
- **Icons match everywhere.** The node store shows the same icon for a workflow node as the editor, where 70 of the 92 built-in nodes showed a puzzle piece. Widgets and nodes from plugins show their own icon too. In the Environments overview, Test Connection has the same icon as on the details page, and Agent installation has an icon of its own. The details page has the same Agent installation button, which keeps the current token.

### Security

- This release contains security fixes. Access checks are stricter throughout McHarbor.

Build 202612291247 of 2026.12.05 also adds:

- **Breaking changes before an update.** A button next to the McHarbor and agent updates shows what can stop working between the version you run and the new one, per version and build. An update from the interface starts only after you confirm that you read it, and the audit trail records that. The list is [BREAKING-CHANGES.md](BREAKING-CHANGES.md). Automatic updates do not ask.

Build 202612291558 of 2026.12.05 also changes:

- **Automatic updates wait when a release has breaking changes,** for McHarbor and for agents, and when the list cannot be read. McHarbor sends one notification per release. Someone reads and confirms the changes under Settings → Updates, and the update runs in the next install window. A release without breaking changes installs on its own as before.

Build 202612292106 of 2026.12.05 also fixes:

- **Workflow conditions compare with the settings you see.** In a Condition, Filter or Assert node, an operator or field you never changed was not saved, and the node then always passed. It now uses what the form shows: field `payload`, operator `==`. Check workflows with such a node, because they can take another path after the update.
- **A failed container move says why.** When the target host already uses a port, the Move dialog names the port, says that the new container was created there but is not running, and what to do. For most other failures it now shows the error from the server instead of "Check server logs for details".
- **The Plugin Store checks a plugin again.** One failed download of a plugin's SBOM marked the release as "could not verify" until McHarbor restarted. McHarbor now tries a failed download again after 30 seconds and repeats a failed check after 5 minutes.
- **Buttons on tiles no longer run off the tile.** In the card view of Containers, Stacks and Environments, and on virtual machine and Compute host tiles, the action buttons continue on a second row when a tile is too narrow. For the last two you need the current addon-kvm 2026.12.02 and addon-compute 2026.12.06: update an older version in the Plugin Store. If you already have these versions, the new build installs the next time McHarbor starts.

Build 202612300356 of 2026.12.05 also changes (**run and check a backup after this update if you back up to SFTP, FTP, Samba, Nextcloud, ownCloud, OpenCloud or TrueNAS**):

- **Moving a container brings its host folders.** Move copied named volumes only and created empty folders on the target. It now also copies the folders and files a container mounts from the host, with a switch per folder. A folder that already holds data on the target is never overwritten, and paths that belong to the host itself, such as `/etc`, are not copied. **Move to another host** does the same for containers outside a stack.
- **Container backups reach storage that signs in with a user name.** Backups to SFTP, FTP, Samba, Nextcloud, ownCloud, OpenCloud and TrueNAS failed with "username is required", although **Test connection** passed. If you use one of these, run a backup after the upgrade and check it.
- **Restoring from a backup file works for large files.** An upload that took longer than 30 seconds stopped with "invalid request". It may now take two hours.
- **The audit log no longer reports tampering that did not happen.** Two entries written in the same second could be sealed in swapped order, and **Verify integrity** then said "Chain broken". New entries are always in order, and the check recognises entries earlier versions swapped. An edited entry, or a deleted one that another entry follows, is still found.
- **Dropdowns in plugin setup windows work with the mouse.** The options were visible, but a click fell through to the form behind them. Only the keyboard worked.
- **Move to another host no longer takes a protected volume for an empty one.** A volume or folder only its own user may open, such as a PostgreSQL data volume, looked empty on the new host and could be overwritten, and its size and checksum were not really compared. It is now recognised, and a check that fails stops the move.
- **Moving a container with a mounted file works.** The target got a folder at the file's path, so the new container could not start.
- **Store cards show everything.** The number of cards in a row follows the space the page has, and buttons, descriptions and image names are no longer cut off.
- **Graphs on tiles no longer overlap** on a narrow screen.
- **The All secrets row** in Security → Secrets is as high as the folders below it.

Build 202701011234 of 2026.12.05 also fixes (**update the addon-kvm, addon-lxc, addon-ingress, storage-samba and storage-ftp plugins as well, and your agents**):

- **If you use the Docker Swarm plugin, update McHarbor before you restart it.** The plugin has a new build that needs this McHarbor. An older build fetches it at its next restart, and the Swarm pages then stay away until you update.
- **A backup on another storage location can be restored when the server's own copy is gone.** Restore stopped with "backup run is not downloadable". It now downloads the backup to the backup temp location first, with progress, and then shows the restore options. The download goes on when you close the window, can be cancelled, and is checked completely before anything is written.
- **A full container restore no longer ends as failed** on `/etc/hostname`. Files Docker manages itself, and other mounts inside the container's filesystem, are left alone. A single file that Docker mounts into the container cannot be replaced: if it differs from the backup, the rest is restored and the run names that file.
- **Backups to Samba work with an empty Path.** They failed although **Test connection** passed. The test now writes, reads and deletes a small file the way a backup does, and the free space shown is right.
- **Going back to a snapshot works for a virtual machine that does not shut down.** After 60 seconds the machine was left off, not restored and without a message. It is now switched off after about 40 seconds at most. The progress is shown on every tab, also after a reload, and a failure stays visible with its reason.
- **A stack can sleep again.** The ingress plugin could not read the request counters of its proxy on a standard Docker setup, so sleep could not be turned on and autoscaling had no request rate. The Sleep and Autoscaling tabs now show the reason when the counters cannot be read.
- **The Files tab of a volume lists everything.** It stopped after 128 MB of file contents, so files next to a very large one were missing.
- **A plugin page opens at once.** The page could keep showing the list after you opened a virtual machine.
- **Smaller fixes for virtual machines.** The host name follows the name you type, leaving the page no longer interrupts taking or removing a snapshot, and the serial console, also of system containers, has its styling back.
- **Prune has filters and a preview for containers, volumes and stacks too,** as it had for images. Set a minimum age, labels to keep, and whether to keep the containers of stacks, take only unnamed volumes or take only stopped containers. **Preview** lists what would go. What Docker refuses to remove is named, and the rest carries on; before, the prune stopped there. In the CLI: `mcharbor container prune`, `volume prune` and `stack prune`.
- **Prune Orphans no longer removes services that are in the Compose file.** With a file indented by four spaces, or a comment behind `services:` or a service name, McHarbor did not see the services and removed their running containers. It now reads the file properly, and refuses when the file includes other files or lists no services. Containers linked to the stack by hand stay, and the button on a stack's own page asks first.
- **Prune Unused leaves a sleeping stack alone.** It removed the stopped containers the stack needs to wake up.
- **A prune preview is not held for approval,** and pruning volumes is now in the audit log.
- **Backups to FTP work.** The plugin never made the folders a backup goes in, and it looked for the **Subdirectory** inside itself, so a backup failed unless those folders happened to exist. It now makes them, and still finds what an earlier version did store. If you use FTP, run a backup and check it.
- **A log filter searches much further back.** It looked only at the 500 lines on the screen and did not say so. It now looks at the last 10,000 lines and says how far it searched, on the Logs page, for a container and for a stack.
- **Saving a Compose file shows what you saved, and says that it is not deployed yet.** The page kept showing the old text, and nothing told you that the containers still ran with the old settings. A **Deploy** button is next to the message. Saving environment variables says the same.
- **Shutting down a virtual machine no longer stops waiting after 60 seconds.** A machine that needs longer ended in an error while it was still shutting down. The shutdown also goes on when you leave the page, and the machine now reads "Stopping" until it is off; it was listed as stopped at once.
- **Cloning a virtual machine or a system container goes on when you leave the page.** The copy was removed from the list while the host was still copying. The list and the machine's page show the progress, neither machine can be started or deleted meanwhile, and a copy may take up to 6 hours instead of 15 minutes.
- **An API key that will expire says when,** such as "in 30 days". It said "now".
- **Editing an image build without target platforms works.** The page crashed.

## [2026.12.04] - 2026-12-26

SLA targets for uptime and availability, a new layout for public status pages, a smaller image without the scanners, and
plugins that work on ARM64 servers. Migrations run on the first start; one of them gives the new permission
`availability.manage` to every role that holds `containers.manage`.

### Action required

- **Trivy and Grype are no longer in the McHarbor image.** The Trivy and Grype plugins download their scanner themselves, from `github.com`, when McHarbor first starts after the upgrade (about 50 MB each, kept on the data volume). Until that is done a scan is refused with the reason; if the download fails, the next scan or **Test** starts it again. On a server without internet access, put the program on McHarbor's `PATH`, for example by mounting it at `/usr/local/bin/trivy`. A script that runs `docker exec <mcharbor> trivy` needs its own copy too.

### Added

- **SLA targets.** Promise an uptime (running, even if degraded) and an availability (running and healthy) per container, environment, Kubernetes or Podman pod, deployment, virtual machine, LXC container or Swarm service, or as a default for a whole type. The new page SLA targets and the pages of a container, virtual machine, LXC container, pod and deployment show how much disruption the target still allows over 30 days. The availability reports and the custom report builder list them (Reporting plugin), `mcharbor availability sla` reads and sets them, and a status page shows them when you switch on **Show SLA targets**. The new permission `availability.manage` goes to every role that has `containers.manage`.
- **Setup guides for external secret managers (`secrets-vault`, `secrets-infisical`, `secrets-bitwarden`, `secrets-1password`, `secrets-keeper` 2026.12.01).** Under Security → Secrets → External sources, the source dialog has a **Setup guide** button that opens numbered steps next to the form: create a read-only login in that manager, store it as a vault secret, fill in the form, and reference a value. Update the plugins to get the guides. Keeper's help text now says the Secrets Manager application is in the Keeper Vault; it named the Admin Console.

### Changed

- **Status pages have a new layout.** Selecting a service opens its last 30 days with how long it was down or degraded. Published pages keep their address and content.
- **The availability card names its figures Uptime and Availability** instead of Available and Healthy, and sits above the health and uptime cards on a container's Overview.
- **The McHarbor image is 257 MB smaller on disk and 85 MB smaller to download**, because it no longer carries Trivy and Grype.
- **The profile page shows your name, account type and two-factor state in the page header**, like a container's page.

### Fixed

- **The delete window of a virtual machine closes when the machine is gone.** It kept saying "Removing" until you closed it. When the host could not remove the machine, the window now says why and offers Delete again (Virtual Machines plugin).
- **The availability card on a container's Overview no longer leaves a tall empty space.**
- **McHarbor on ARM64 hands out the right agent.** The ARM64 image held the agent for ARM64 under the name of the amd64 one, so it offered an amd64 server an agent that could not start there and found none for its own host.
- **Plugins work on ARM64.** Every plugin was built for amd64 only: on an ARM64 server the Plugin Store said "installed" and the plugin never loaded. McHarbor's own plugins now have an ARM64 build, and a server that already has the wrong one gets the right one at the next start. A plugin without a build for your server shows **Not for this processor**, and an upload of one is refused with the reason.

The second build of 2026.12.04 also fixes:

- **The leak scan reads containers again.** It asked the database for a column that no longer exists, so the environment variables and logs of containers were not scanned. Run a scan after the update.
- **Convert to Compose no longer crashes** for a container without values to hide.
- **An address that does not exist says "Page not found"** instead of "Something went wrong".
- **The update banner names the version you are running**; it showed `v{{currentVersion}}`. The labels of the API key usage retention setting are no longer missing.
- **Demo mode: the virtual machine, system container and backup pages load.** They could wait forever. Plugins you installed after your last visit now have demo data, and the Podman page says at once that the demo hosts have no Podman.

The third build of 2026.12.04 also changes:

- **Updating McHarbor from the interface works for a container that runs on a version tag.** It downloaded the version it already had and restarted into it; it now moves to the new version. The image is downloaded before McHarbor stops, so a slow connection no longer makes the update fail, and a download that fails says why. If your compose file names a version, change it there too, or the next `docker compose up` goes back to the old one.
- **Functions for the host are gone where McHarbor or the agent runs as a Docker container**: host updates and reboot, services, terminal and logs, and Restart McHarbor. The API refuses them there with `err.host.container_install`, and saved host update checks and planned reboots no longer run. Native installs and environments over TCP keep them.
- **The folders under Security → Secrets are a tree** you can open and close.

## [2026.12.03] - 2026-12-23

Alert acknowledgement with its own permission, OIDC workload identity for CI, and approvals decided on behalf of a
person, so a phone or an integration such as Home Assistant can act with narrow rights. Upgrade migrations give
existing roles the new permission, add `approvals.run` to the role templates that hold `account.self.manage`, and add
two columns to approval decisions.

### Action required

- **Three features are beta: not yet tested on real hardware.** The TPM-protected folder for sealed secrets, the vault seal with several servers behind a load balancer, and the Synology and TrueNAS snapshot plugins. The screens say so. Try them on a test server before you rely on them.
- **Editing an API key now needs a step-up, and an API key can edit keys only when it signs its own requests.** Saving an edit under Security → API keys asks for your password or an authenticator code (a five-minute window for the new step-up scope `api_keys.edit`); `PATCH /api/api-keys/{id}` from a session without one answers `403 err.auth.sudo_required`. An API key cannot step up, so a key edits other keys (`mcharbor api-key update`, the Terraform `mcharbor_api_key` resource) only when it requires signed requests itself (`403 err.api_key.signing_needs_signed_caller` otherwise), and never switches signing on or off (`403 err.api_key.signing_needs_session`). Automation that renames keys or replaces their allow-lists needs a signed key from this release on. The `--require-signed` flag of `mcharbor api-key update` is removed.
- **Prereleases are for testing only and never install by themselves.** The options **Also install prereleases automatically** and **Also update agents to prereleases automatically** are gone, with their fields on `PUT /api/updates/channels` (`mcharborAutoPrereleases`, `agentAutoPrereleases`; sending one now answers 400) and their `mcharbor settings channels set` flags. An instance that had them on stays on its version until an admin starts the next prerelease. Automatic stable updates are unchanged.
- **Sealed secret mounts change what runs.** `core/docker` and `core/agent` changed, so every plugin and the agent are rebuilt in this release: update all plugins and the agents together. Shells into a container with a sealed mount now open as `65534:65534`; use Open root shell (`secrets.mount.view` and a step-up) when you need root. Grant `secrets.mount.view` to the roles that read sealed files; container backups skip sealed volumes until a backup passphrase is set.
- **Compose examples and Helm chart read the session secret and master key from files.** `deploy/compose/single-node` and `deploy/compose/external-database` no longer pass `MCHARBOR_SECRET` or `ENCRYPTION_KEY`; they mount `secrets/mcharbor_secret` and `secrets/mcharbor_master_key` (host paths `MCHARBOR_SECRET_HOST_FILE`, `MCHARBOR_MASTER_KEY_HOST_FILE`). Before switching an existing deployment to the new file, write the values `.env` holds today into those two files (same values, `chown 1000:1000`, `chmod 0400`); a missing file stops `docker compose up`. The Helm chart mounts `mcharbor_secret`, `mcharbor_master_key`, `mcharbor_backup_key` and `mcharbor_db_dsn` at `/run/secrets` from a projected volume instead of `secretKeyRef` variables; a `helm upgrade` keeps the same values, so nothing changes in the Secret. `deploy/kubernetes/*.yaml` follow the chart.
- **HA template: the master-key secret is now `mcharbor_master_key`.** `docker-compose.ha.yml` mounts `secrets/mcharbor_master_key` (read from `/run/secrets/mcharbor_master_key` without a variable) instead of `secrets/mcharbor_encryption_key` with `ENCRYPTION_KEY_FILE`, and `ha.env.example` names the host path `MCHARBOR_MASTER_KEY_HOST_FILE`. A cluster already on the template renames the file (`mv secrets/mcharbor_encryption_key secrets/mcharbor_master_key`, same bytes) and the `ha.env` entry before recreating; otherwise `docker compose up` stops on the missing file. A compose file of your own that sets `ENCRYPTION_KEY_FILE` keeps working unchanged.
- **Importing Portainer Swarm and Kubernetes stacks needs the updated Docker Swarm (2026.12.04) and Kubernetes (2026.12.02) plugins.** The importer finds them through the new `stack-import` plugin capability, which this release adds to the host; update both plugins from the Plugin Store in the same release. Kubernetes adds the `kubernetes.stacks.manage` key (preset: operator); grant it to whoever imports and applies Kubernetes stacks.
- **New permissions in addon-kubernetes 2026.12.02:** `kubernetes.deploy` (deploy a workload from a template; the operator preset includes it) and `kubernetes.data_root.manage` (set or clear a cluster's data root; global, in no preset). Grant them to other roles where wanted. Deploying needs the cluster credential to create PersistentVolumes, PersistentVolumeClaims and Deployments, and checking a root needs it to create pods.
- **Saving an environment's SSH access with an existing vault secret now needs `secrets.use` on that secret** (at its own scope), not only `environments.manage`. Keeping the secret already filed still saves for `environments.manage` holders. Publish `addon-reporting` 2026.12.03 with this release for the secrets-hygiene report's new sections.
- **Per-user deny overrides now refuse routes and handler checks, so users who have one lose access they had.** Until now a deny on a key only stopped the check that read it: a deny on `alerts.manage` blocked `POST /api/alerts/{id}/acknowledge` but not `PUT /api/alerts/{id}` or `POST /api/alerts/{id}/test`. Every route gate (`RequirePermission`, the global, stack and any-of variants) and the permission checks inside handlers (AI assistant and MCP actions, terminal shells, stack env reveal and import, container secret paths and the file browser, environment connection details, dashboard and maintenance visibility, vault secret use including saving an `ext://` external-source reference, plugin routes, and others) now refuse a user with a live deny (expiry, environment, stack and resource scope honoured) on the key. On a route that accepts several keys a deny on any one of them closes it (see the next entry). A stack-scoped deny does not match an environment-wide gate. A destructive request that an approval rule would hold is checked the same way: if the user's own deny would refuse it, it is refused at once with 403, and nothing is queued and no approver is notified; a deny scoped to one resource is not checked there, so that request is queued and refused with 403 when it is replayed. A grant override still opens nothing, a failed override lookup answers 500, and the system user is unaffected. Before upgrading, review the deny overrides in **Access review**: any user with one is now refused wherever that key is checked.
- **A deny on any key of an "any of" route closes it, and break-glass sets per-user denies aside (audited).** A route or check that accepts one of several keys (`RequireAnyPermission`, `RequireAnyGlobalPermission`, the terminal shell's `terminal.access` or `containers.manage`, the approval gate in front of plugin uninstall) now refuses a user with a live deny on any listed key, even when they hold another one, where a deny used to remove only that key; a user denied `a` who reached such a route through `b` loses it. The policy simulator answers these routes the same way, and its per-key answer gains `overrideDenied` and `denyWaived`. While a user holds an open break-glass session, per-user denies no longer refuse them on route gates, handler checks or `Authorize`; every request a deny would have refused writes one `break_glass.deny_overridden` audit row (warning) per permission, naming the key, the deny row and the session, however many checks along the request read the deny. An API key is still refused, and an ABAC deny policy still refuses during break-glass. A refused any-of route with no listed key held now counts every listed key in `mcharbor_permission_denials_total` (`a|b`) rather than only the first, and a refusal caused by a deny names the denied key.

### Added

- **Built-in role Security.** It can view the settings and the encryption page and rotate the encryption keys, without other admin rights. Until now only Admin could rotate keys. If you already have a role with that name, it stays as it is and no role is added.
- **API keys can require signed requests.** Switch on "Require signed requests" when creating or editing a key under Security → API keys (or `mcharbor api-key create --require-signed`) and the key gets a second secret, the signing secret, shown once and stored encrypted. Every request with that key must then carry `X-McHarbor-Content-SHA256`, `X-McHarbor-Timestamp`, `X-McHarbor-Nonce` and an HMAC-SHA256 `X-McHarbor-Signature` over the key's first 12 characters, its method, path, query and body hash, so a leaked key on its own, a replayed or edited request, or one replayed under another key is refused with 401 (`err.api_key.signature_*`). The signature and timestamp are checked before the body is read; the timestamp must be within five minutes, each nonce is accepted once across every node and across a key and its exchanged children (a database ledger), and only `multipart/form-data` or `application/octet-stream` uploads over 8 MiB or unsized may sign `UNSIGNED-PAYLOAD`. Refusals show as **Signature refused** in the key's usage history and are audited as `signature_refused` with the reason only, at most once per key and reason per minute. A short-lived key exchanged from a signed key gets a signing secret of its own (`mcharbor token exchange --signing-secret-file`); rotating a signed key replaces both secrets. Only a signed-in user can switch signing off (audited at warning); an API key that does not sign cannot switch it on or rotate a signed key. The signing secret is re-encrypted by data-key rotation. The CLI signs every request when `MCHARBOR_SIGNING_SECRET` is set. No new permission: the flag is part of the key (`api_keys.manage`). Module migration `api_keys/002` adds two columns and the nonce table. The Terraform provider signs with its new `signing_secret` attribute (or `MCHARBOR_SIGNING_SECRET`), and MCP clients reach the endpoint through `mcharbor mcp proxy`, a loopback-only signing proxy. Guide: `.documentation/how-to/signed-requests/`.
- **Azure Blob Storage: managed identity and AKS workload identity, both beta (`storage-azure-blob`).** Two new sign-in methods that store no secret. **Managed identity** uses the system-assigned identity of the Azure VM, App Service, Container Apps or Arc host McHarbor runs on, or a user-assigned one chosen by its client ID; **Workload identity** exchanges the federated token an AKS pod is given for an Entra token (tenant and client ID default to the pod's `AZURE_TENANT_ID` and `AZURE_CLIENT_ID`). Grant the identity **Storage Blob Data Contributor** on the container. Tokens are cached per identity and renewed before they expire, a token request is bounded to 20 seconds, and no token or identity header appears in an error. Both methods need an https endpoint, so they do not work with Azurite. The destination form and setup guide, in all six languages, show the fields each method needs. Needs the plugin republished; no host change and no schema change.
- **Vault seal: keep the master key off the disk (off by default).** With the seal on (Security → Management → Encryption), McHarbor starts sealed after a restart and stored secrets stay locked until someone enters the passphrase or enough key shares, on `/unseal` or with `mcharbor unseal`, or until a file named by `MCHARBOR_UNSEAL_FILE` opens it. Everything that needs no secret keeps working; the rest is refused with a clear message or waits. Includes a recovery key, auto-unseal keys per node, replacing the master key after a leak, automatic handover between cluster nodes, instance backups without a key, and `seal-reset` as the last resort. Needs the new permission `seal.manage`, which no role preset includes. If every credential is lost, every stored secret is lost.
- **Sign in with a passkey instead of a password.** Set McHarbor's web address under Security → Authentication → Passkeys, then add a passkey under Profile → Security. It signs you in by itself, without a one-time code, and confirms the actions McHarbor asks your password for. The password keeps working. Passkeys need https and a host name; an IP address does not work. Administrators list and remove a user's passkeys on the Account tab or with `mcharbor user passkeys`.
- **Agent tokens can be rotated from McHarbor.** **Rotate token** on an environment's agent card, or `mcharbor agent rotate-token`, gives a connected agent a new token over its own connection: nobody sees it, the agent stays connected, and the old one works until the agent has stored the new one. Needs an agent from this release, and a volume on the data directory for a container agent. Regenerating a token is now recorded in the audit log too.
- **Single categories can be restored from an export made with the vault seal on.** The restore dialog, and `mcharbor restore --local`, ask for the passphrase, recovery key or key shares that opened the seal when the export was made, use it for that restore only, and seal the restored values under this instance's own key. A restore of single categories never changes this instance's own seal.
- **Key rotation reaches sealed values inside a plugin's JSON cells.** A plugin can now declare an `encrypted-columns` capability in `plugin.yaml`: one of its own tables, the columns that hold values sealed with the host encryption service and, for a JSON column, the paths of the sealed strings inside it (`auth.password`, `headers.*.value`). A data key rotation then re-seals those values in place and keeps the rest of the cell as written; before, such a value stayed under the old key, was only counted as not converted, and held that key in `retiring` for good. The declaration is checked at load and by `mcharbor plugin dev validate`: the table must start with the plugin's own table prefix and every name must be a plain identifier. No bundled plugin needs it, since none stores a sealed value inside JSON, so no plugin changes or needs reinstalling. Hosts released before this one refuse the new kind and drop the plugin's whole capability set, so a plugin should declare it only once it requires this host.
- **Sealed secret mounts.** A secret delivered as a file lives in a sealed volume (mode 0400, root only, named after its stack or container id) that file listings never show, that container shells cannot read because they now open as the unprivileged user `65534:65534`, and that container backups capture only encrypted: AES-256-GCM under a key derived with Argon2id from a backup passphrase (Security → Secrets → Settings; earlier passphrases are kept, a restore asks for the passphrase or skips the sealed volumes; the stored passphrase opens a restore only for a caller with `secrets.mount.view` and a step-up, so an archive uploaded into another container stays sealed). View sealed files and Open root shell need the new `secrets.mount.view` permission and a fresh password check and are audited; an API key is always refused. An environment can keep sealed volumes in a TPM-protected folder (Environment → Access) on a Linux host with TPM2, never on Docker Desktop, and McHarbor refuses a create, recreate, auto-update, rollback or scheduled restart when that folder is missing instead of storing in plain; the TPM folder is `/var/lib/mcharbor-sealed`, the one sealed folder a host has, and the deploy clears it with the pinned busybox helper image, so distroless images work. Environment migration leaves sealed volumes to the deploy on the new host. New permissions `secrets.mount.view` (environment), `secrets.backup_key.manage` and `secrets.sealed_storage.manage` (global); CLI `secrets mount ls|cat`, `secrets backup-key status|set`, `secrets sealed-storage status|set`; the Secrets Hygiene report gains "Sealed volumes per environment". On an environment with a native agent, **Set up TPM encryption** formats the encrypted disk from the panel (step-up and confirmation; root `/var/lib/mcharbor-sealed`) and **Verify** shows whether the agent verified it; CLI `secrets sealed-storage setup|verify`.
- **Native installs keep the master key in a file.** The deb, rpm and tarball installers write `/etc/mcharbor/master.key` (0600, owned by `mcharbor`) and set `MCHARBOR_MASTER_KEY_FILE` in `/etc/mcharbor/encryption-key.env`. An upgrade moves an existing `ENCRYPTION_KEY=` value there unchanged, keeps `encryption-key.env.pre-master-key` until the service has started cleanly on the new file, never generates a key while one exists, leaves both files alone when `master.key` already holds a different key, and changes nothing on a second run.
- **Root secrets are read from Docker secret files first; the environment variables still work but warn.** The master key is read from the first of `/run/secrets/mcharbor_master_key`, `MCHARBOR_MASTER_KEY_FILE` (new: a path, for a mount elsewhere), `ENCRYPTION_KEY_FILE`, `ENCRYPTION_KEY` and the generated `$DATA_DIR/.encryption_key`; the session secret from `/run/secrets/mcharbor_secret`, `MCHARBOR_SECRET_FILE`, `MCHARBOR_SECRET`, then `$DATA_DIR/.secret`; the database connection string from `/run/secrets/mcharbor_db_dsn`, `MCHARBOR_DB_DSN_FILE`, then `MCHARBOR_DB_DSN`. Every start that takes one of them from a variable logs a WARN naming the variable and the file that replaces it (never the value); the secret McHarbor generates into the data directory does not warn. The master-key secret file takes base64, 64 hex characters or the 32 raw bytes, through a new shared `core/keymaterial` package that the backup key now parses with too; `ENCRYPTION_KEY` and `ENCRYPTION_KEY_FILE` keep their value verbatim, so an existing install boots on the same key with no change. A secret file that is mounted but unreadable, empty or (for the master key) not a key stops the start, and so do two sources that hold different values; two that agree are fine, which is how an install moves: add the file, restart, then drop the variable. `MCHARBOR_BACKUP_KEY` was documented as the inline backup key but has never been read; setting it now logs a warning saying so. The Encryption panel reports the Docker secret and `MCHARBOR_MASTER_KEY_FILE` as a key file, and the container file browser refuses `mcharbor_master_key` and the `MCHARBOR_MASTER_KEY_FILE` path like the other key files. `core/config` changed, which is plugin-linked, so every plugin is rebuilt in this release. See `.documentation/getting-started/deployment/docker-secrets/README.md`.
- **OIDC workload identity: CI jobs without a stored API key.** Security → API keys gains a **Workload identity** section of trust policies: an issuer (GitHub Actions or GitLab presets, or any https OIDC issuer), an audience (the instance's own address by default), 1 to 16 claim rules with `*` and `?` globs of which one must pin the repository or project owner (the preset is derived from GitHub's and gitlab.com's issuers, and numeric owner and repository ids are recommended), the roles, permissions and environments to grant, and a key lifetime of 1 to 60 minutes (15 by default). A job sends its CI token to the new unauthenticated `POST /api/auth/workload/exchange` (30 calls per minute per address), which checks the signature against the issuer's keys (RS256/384/512, PS256, ES256/384; never `none` or HMAC), `iss`, `aud`, `exp` and `nbf` with 60 s of skew, an `iat` no older than the policy's maximum token age (60 minutes by default, settable up to 360 for long GitLab jobs), and refuses a token whose `jti` was already used. The issuer's keys are fetched over https only, through the egress guard, cached 10 minutes and refetched once for an unknown key id; only issuers an enabled policy names are ever contacted. The answer is a short-lived key owned by a service account the policy creates (`workload-<policy id>`), audited as `apikey.workload_exchange` with the policy and the token's identifying claims, never the token. Saving a policy revokes the keys it minted; disabling or deleting it stops them at once. CLI: `mcharbor token exchange --oidc-from-env github|gitlab` or `--oidc-token-file <file>`, with `--policy` and `--audience`; `token` is now reserved against plugin roots. New permission `api_keys.workload.manage` (global, in no preset) guards the policy routes under `/api/api-keys/workload-policies`; changing a policy also needs a browser session and a password or authenticator step-up (new sudo scope `api_keys.workload_policy`), never an API key. A policy's service account cannot have its roles edited under Users, get a hand-made key, or run runbook automation. Module migration `api_keys/002_workload_identity.sql` adds two tables and one column; it is additive. `core/auth`, `core/rbac` and `core/pluginruntime` changed, so every plugin is rebuilt in this release. The Bearer check still refuses every other key a service principal owns: only a key an enabled trust policy minted for that principal authenticates.
- **CLI: `mcharbor loki query`, top-level `mcharbor tls`, `availability list`, `secrets source dangling`.** `loki query --env <env> [--since 1h | --start/--end] [--container|--stack|--service|--namespace|--pod] [--text] [--mode] [--limit]` searches the log store through the plugin's own `POST /api/loki/query` (so it needs `loki.query`, is audited with its filters, and the route now accepts a `since` duration). `mcharbor tls status|upload|import|chain fix|ca download` is the same tree as `settings tls`; `tls` is now reserved against plugin roots in `core/pluginruntime/cli_reserved.go`, which is plugin-linked, so every plugin is rebuilt in this release. `mcharbor availability list [--type T]` lists the subjects (including a Swarm service, Podman pod and the Kubernetes workloads) with the ids `availability uptime` and `timeline` take. The CLI reference under `.documentation/cli/reference` is regenerated.
- **Secrets report: references to a removed or renamed external source.** Removing a source used to delete its approvals and with them every trace that a stack, container or workflow referenced it. A new table `secret_source_orphans` (module migration `188`) now keeps one row per approval removed with its source, `GET /api/secrets/sources/dangling` (`secrets.view`, installation-wide) lists them together with approvals whose saved reference names an old source name, and `mcharbor secrets source dangling` prints the list. The Secrets Hygiene report gains a *References to removed secret sources* section. A row clears when the reference is approved again, dropped from an allow-list or its resource is deleted. References to sources removed before this release are not listed. Publish `logging-loki` 2026.12.05 and `addon-reporting` 2026.12.05 with this release.
- **Import Portainer Swarm and Kubernetes stacks, stopped.** The stack importer no longer skips them: a Swarm stack is recorded by the Docker Swarm plugin (Compose file plus its variables, encrypted) and deployed later from its Stacks page under **Imported, not deployed**; a Kubernetes stack is recorded by the Kubernetes plugin for a cluster and namespace chosen in the review and applied later from **Imported stacks**. The review offers each plugin that declares a `stack-import` capability for the stack type (found through the capability registry, never by name), disabled with its key when your role lacks it, and says so when none is installed. Apply re-checks the plugin's own key (`swarm_stacks.manage`, `kubernetes.stacks.manage`) and nothing is deployed or applied on import. CLI: `mcharbor swarm stack-draft list|deploy|delete`, `mcharbor k8s stack-import list|apply|delete`; `mcharbor import apply` uses the provider, cluster and namespace saved in the review.
- **Kubernetes: deploy a workload from a template, with a per-cluster data root (addon-kubernetes 2026.12.02).** A new **Deploy** page creates a single-container Deployment with one replica and a volume claim for its data (`POST /api/kubernetes/templates/deployment`, previewed first through `.../preview`, `mcharbor k8s deploy preview|template`, key `kubernetes.deploy`). With no data root the claim is a plain request on the cluster's default StorageClass; with one, it is bound to a `hostPath` PersistentVolume under `<root>/k8s/<namespace>/<claim>`, retained on delete and pinned by node affinity to the node the root was checked on. A cluster's root is set with `PUT /api/kubernetes/data-root` (`mcharbor k8s data-root get|set`, key `kubernetes.data_root.manage`, global, audited at warning): a short-lived Pod pinned to the node writes and reads back a marker file under the folder and is deleted, and the root is stored only if that passes. System folders are refused. Objects are created through the typed client, so the manifest applier's allow-list is unchanged. Moving existing Kubernetes data to a new root is not supported. Migration `0004_data_root.sql` (plugin) adds one table. Needs `addon-kubernetes` 2026.12.02; no host rebuild of other plugins.
- **Data-root move start and early delete from an API key are parked for approval.** An API key cannot hold the step-up window `POST /api/data-root/{envId}/moves` and `…/items/{itemId}/delete-now` need, so instead of 403 the call is parked as a pending approval (202 `err.data_root.step_up_parked` with the approval id). An operator holding `approvals.decide` and `data_root.move` approves it after stepping up for `data_root.move`; the requester then runs it once through the same key, and the route accepts that single replay through a one-time token. `mcharbor env data-root move start` and `move delete-now` wait for the decision and run it (`--no-wait` prints the id; `--wait-for` bounds the wait), and `mcharbor approvals get` and `approvals execute [--wait]` are new. Running a parked request needs `approvals.run` (or `account.self.manage`) on the key. How long a parked request stays open is the new **Parked request expiry** approval setting (default one hour, 15 minutes to 72 hours, `approvals.manage`; `GET`/`PUT /api/approvals/settings`, `mcharbor approvals settings get|set`).
- **CLI diagnostics for the Jira Service Management, ServiceNow and TOPdesk channels.** `mcharbor jsm test|detect-cloud-id|transitions`, `mcharbor servicenow test|probe|incidents` and `mcharbor topdesk test|incidents`, each with `--channel <id>`, run read-only checks against the ticketing system: the channel's Test connection, the Jira Cloud ID alerts mode needs and the transitions an issue offers, the ServiceNow `correlation_id` length and `close_code` choice, and the open incidents McHarbor opened. Each needs the plugin's own `channels.use_comm_*` key. To read the channel's settings a comm plugin now asserts a new `ChannelConfig` method on its `Comms` handle: the host hands over only a channel of the plugin's own type, only to a request whose caller holds a key that plugin adds, decrypts it in-process and audits the read as `plugin.communication.config_read` without any value. `core/pluginruntime` changed, so every plugin is rebuilt in this release; `comm-jira-service-management`, `comm-servicenow` and `comm-topdesk` move to 2026.12.02 and need McHarbor 2026.12.03 or later. No schema change.
- **CLI: TLS certificate, data-root move start and delete-now, vault move review.** `mcharbor settings tls status|upload|import|chain fix|ca download` reads and replaces the HTTPS certificate for a renewal hook (`settings.view` to read, `settings.manage` to change; `upload` and `import` ask unless `--yes`). `mcharbor env data-root move start` and `move delete-now` send the request and explain the server's step-up refusal, since only a signed-in browser session can hold the step-up window. `mcharbor secrets move-review get|done` reads and clears a moved secret's review flag, and `secrets list` shows it in a REVIEW column.
- **Stale compose snapshots are swept at boot.** The host and the agent remove `compose-runs/run-*` folders a crashed deploy left behind, once they are older than the longest compose run. The agent change ships with the next agent release.
- **Status pages: aligned editor, service dropdowns and plugin services.** The status page editor's fields no longer drift out of line (the help text that sat under some inputs is gone from the service rows). Each service row now reads environment, then kind, then the service, then the name shown publicly; the service is a dropdown of the stacks, containers or plugin services of that environment and kind, with **Enter manually** for one that is not listed yet, and changing the environment or kind clears the service. Plugins can now put their workloads on a page: every `availability-source` capability a loaded plugin declares becomes a kind, listed in the plugin's own language, and the state and 30-day strip come from the availability history that plugin reports. Listing a kind's services and saving one needs `status_pages.manage` plus the read permission the plugin declared, held on that environment; the public page still carries only the name you typed and the state. An item whose plugin is uninstalled stays on the page, reads **No data** and shows as `provider not installed`. Incidents still match stacks and containers only. New routes `GET /api/status-pages/sources` and `GET /api/status-pages/sources/{kind}/subjects` (both `status_pages.manage`), a new read contract `core/contracts/availabilityread` the availability module provides, and no schema change. The `addon-kvm`, `addon-lxc`, `addon-compute`, `addon-swarm` and `addon-podman` plugins declare their workloads as availability sources in the same release.
- **`alerts.acknowledge` permission.** Acknowledging a firing alert (`POST /api/alerts/{id}/acknowledge`, `mcharbor alert ack`) now accepts `alerts.acknowledge` or `alerts.manage`, so a phone, an integration or an on-call role can acknowledge alerts without being able to edit, test or delete rules. The key is global, like `alerts.view` and `alerts.manage`. On upgrade a migration gives `alerts.acknowledge` to every role, role preset and API key scope that holds `alerts.manage`. It also copies every per-user override on `alerts.manage` (a grant or a deny) and every binding in an RBAC deny policy to `alerts.acknowledge`, with the same scope and expiry, so a user denied `alerts.manage` stays denied. Nobody loses the ability to acknowledge. The migration copies only the deny policy bindings and per-user overrides that exist at that moment, so a deny on `alerts.manage` written after the upgrade also blocks acknowledging: `POST /api/alerts/{id}/acknowledge` and `mcharbor alert ack` refuse with 403 whenever `alerts.manage` is explicitly denied for the caller, by a per-user deny override (checked against the `?env=` environment and the environment named in the body, expiry honoured) or by a matching deny policy (while rbac v3 policy evaluation is on). This holds for someone who holds only `alerts.acknowledge` too: a deny on the broader key is read as a deny on acknowledging. No grant is needed or removed, and a user with `alerts.acknowledge` or `alerts.manage` and no deny acknowledges as before.
- **Service principals act through runbooks, workload identity keys and on-behalf approval keys only.** The Bearer check admits a service principal's API key only when the API keys module vouches for that exact key: a key a workload identity trust policy minted, or an on-behalf approval key. An admin holding `users.manage`, `api_keys.manage` and `approvals.decide` (all global), from a browser session after a password or authenticator step-up (new sudo scope `api_keys.on_behalf`), can allow a service principal on-behalf approval keys on its page (`PUT /api/users/{id}/api-keys/on-behalf`, audited `api_key.on_behalf_enabled` at warning); only then does **Create API key** appear and `POST /api/users/{id}/api-keys` mint a key, which carries only `approvals.view` and `approvals.decide` and no role, for the Home Assistant on-behalf flow. For any other principal that route answers `410 err.api_key.principal_keys_retired`. Stopping them (`DELETE …/on-behalf`, audited `api_key.on_behalf_disabled`) revokes the principal's keys at once, and a key later widened by a role or another permission stops authenticating. A workload identity principal can never be allowed. Keys made for a principal before this release do not authenticate, and allowing on-behalf keys again never revives an older one. A service principal's key cannot be edited or rotated (`409 err.api_key.principal_key_immutable`). A request cannot be decided through a key its requester issued (`on_behalf_key_issuer`), and an API key limited to environments now lists and opens only their approval requests. An approval rule that needs more than one approver has the setting **One approval per service account**, on by default for new and existing rules: a service principal can then stand behind only one approval per request (`409`, reason `service_account_vote_limit`), so one integration key cannot fill every approver seat. Listing and revoking a principal's keys is unchanged (`GET /api/users/{id}/api-keys`, `DELETE /api/users/{id}/api-keys/{keyId}`). `GET /api/auth/me/permissions` now also returns `kind`, `user` or `service`. Module migration `api_keys/002` adds the `api_key_on_behalf_principals` table.
- **Decide an approval on behalf of a person.** `POST /api/approvals/{id}/decide` takes `onBehalfOf`, a McHarbor username, from a service principal only; any other caller gets 403 with reason `on_behalf_service_only`. The vote counts as that person's, and McHarbor checks the person, the principal and the key together: the person needs `approvals.decide` and the rule's approver permission in the request's environment, the principal's own permissions bound the vote too, and the key's scopes still gate the route. These are refused with 403: the requester, whether that is the named person or the principal itself (`separation_of_duties`), and a person without the permission (`approver_permission`). A second vote by the same person is refused with 409 (`already_decided`). A username the principal may not name, that is an unknown name, another service principal, or a user who is inactive, disabled or locked, always gets the same 403 with reason `on_behalf_rejected`, so a caller cannot find out which usernames exist; the audit row keeps the real reason. The decision shows the person as approver and "via <principal>" in the approvals list (`via` and `viaId` on each decision). Every refusal is audited as `approval.on_behalf_refused` (warning), and an accepted decision as `approval.approve` or `approval.deny` with both names. A service principal that names nobody decides as itself, as before. `GET /api/auth/me/permissions` now returns `features` on every response, with `approvals.on_behalf` on a server that supports this, so a client such as Home Assistant can tell an older server from a newer one. A migration adds two columns to `approval_decisions`; existing decisions have an empty `via`.
- **Vault folders with their own access, expiry dates, rotation reminders, tags and search.** A secret's group is now a folder path (`prod/db`, up to four levels) shown as a tree beside the Secrets table, with create, rename or move (secrets, subfolders and access move together, all or nothing) and delete (empty folders only). A folder can carry grants for **view**, **use**, **manage** and **reveal** to roles and users (**Access to &lt;folder&gt;**, `secrets.manage_global`, audited at warning as `secret_folder_grants_changed` with the grants before and after). A grant only narrows: access to a secret in a restricted folder needs the role permission and the grant of every restricted folder on its path; a folder without grants inherits from its parent. It is enforced everywhere a person reaches a secret: the list, search, pickers and usage panel leave hidden ones out, `/api/secrets/{id}` routes answer not found, and rotate, edit, move, roll back, apply, prune, delete, reveal, saving a `${secret:NAME}` reference, linking a credential field, GitOps allow-lists, the environment SSH credential picker, plugin reads, bulk edits and the CLI all check it. Deploys, runs and jobs that resolve references saved earlier are not re-checked, so moving a secret into a restricted folder breaks nothing that uses it. Secrets gain an expiry date, a **Rotate every** interval and up to ten tags, with **Due**, **Expiring** and **Expired** badges and filters, a reminder banner, bulk **Move to folder** and **Tag** (`POST /api/secrets/bulk`, checked per row, skipped rows listed), three platform alert conditions (`secret_rotation_due`, `secret_expiring`, `secret_expired`) and an in-app notice naming counts only. Search now matches description, folder, tag, kind, environment, stack and used-by names as well as the name, never a value. New routes `GET|POST|DELETE /api/secrets/folders`, `POST /api/secrets/folders/rename`, `GET|PUT /api/secrets/folders/grants`, `POST /api/secrets/bulk`; `PATCH /api/secrets/{id}` takes `expiresAt`, `rotateEveryDays` and `tags`. CLI: `mcharbor secrets list|set`, `mcharbor secrets folder list|create|rename|delete|access get|set`. The secrets-hygiene report (`addon-reporting` 2026.12.03) gains *Due for rotation* and *Expiring in 30 days*. Alerts and the in-app notice never name a secret in a restricted folder: those are summarised as *N secrets in restricted folders*. Moving a secret out of a restricted folder (by edit, bulk or folder rename) needs every action that folder restricts — view, use, manage and reveal — on both the folder it leaves and the one it enters, so a move can never widen what the mover can do; `secrets.manage_global` is bound by folder grants too. A folder rename checks `secrets.manage` at each moved secret's own scope. Folder paths compare case-insensitively (`OPS` is the folder `ops`). Saving an environment's SSH access with an existing vault secret now needs `secrets.use` on it. Migration `secrets/183_secret_lifecycle_folders.sql` adds two columns and three tables; it is additive. No new permission key. A new or changed folder must follow the path rules; existing free-text groups keep working.
- **Per-secret policy and two-person reveal.** A secret's detail view gains a **Policy** tab: reveal as roles allow, *Nobody reveals it* (refused for everyone, administrators and solo reveal included) or *Two people* (each reveal needs 1 to 3 other people's approval); who may reveal; who may link it; and what its expiry date does (*Warn*, or *Block new use*, which after it refuses new references and every new resolution, including linked registry and Git logins and linked plugin or channel settings, with an error naming the secret, and leaves running workloads alone). A policy only narrows what roles and folder grants allow, and references recorded before it keep resolving. A two-person reveal is requested in the reveal dialog (`POST /api/secrets/{id}/reveal-requests`), decided on **Security → Approvals** by someone else holding `approvals.decide` and the new `secrets.approve_reveal` at the secret's environment, inside their own step-up, and then revealed once within 15 minutes of the approval through the usual reveal path, whose audit entry gains `approval=<id>`. The approval is never a replayable route, so the value only reaches the requester. Tightening a policy applies at once; loosening a two-person or never secret is held for a second holder of the new `secrets.manage_policy` and applied with `POST /api/secrets/{id}/policy/apply`, so one administrator cannot switch a policy off, reveal and switch it back; *Two people* is refused when nobody else could approve. Without the approvals module, two-person rules cannot be set and existing ones fail closed. CLI: `mcharbor secrets policy get|set|apply` and `mcharbor secrets reveal request|cancel` (the reveal itself stays in the browser). The secrets-hygiene report (`addon-reporting` 2026.12.03) gains a *Protected secrets* table. Neither new key is in a role preset: grant `secrets.manage_policy` and `secrets.approve_reveal` to the people who should set policies and approve reveals. Migrations add the `secret_policies` table and two columns to `approval_requests`; both are additive.

- **Leak scan: find vault secrets pasted where they should not be.** Security → Leak scan (`/security/leaks`) reports where a vault secret's value shows up: pasted into a stack variable, a compose file or a stack's `.env`, set in a container's environment, printed in a container or build log, or (opt-in) in a log-store plugin's stored logs. It keeps no copy of any value: each retained version is fingerprinted when it is created, rotated or rolled back (length, a 20-bit anchor and a keyed digest of the value in seven encodings, keyed with the vault's own HMAC key and domain-separated), copy-mode external values are fingerprinted at sync, and versions from before the upgrade are fingerprinted once at the next run (a value that does not open is retried, never called weak). References of cache or live external sources are listed as not scannable. A finding stores the secret, the version, the encoding and where (variable, file, line, log time), never the text around it, and it is classed **leak**, **delivered** (a container env value a recorded reference of the container or its stack puts there, under any variable name; shown on the page only, never alerting; consider file mode) or **old value**. Env and compose findings resolve on their own once the literal is gone; log findings stay open until acknowledged with a reason (`leakscan.finding_acknowledged`, warning). A stack variable finding can be replaced with a `${secret:NAME}` reference through the stack's own save. Scans and the backfill run only on the elected node, on a cron schedule (default every 6 hours) or **Run now** (queued for the elected node from any node; a database claim keeps runs from overlapping); **Rotate** opens the secret's rotation dialog and a container log finding opens the log viewer at its second; a 64 MiB budget per run (a run that reaches it is marked partial and names what it skipped), 8 containers at a time, and per-source limits; container logs over a remote agent and stored logs are off until switched on, container logs on local and direct environments are on. Weak values (under 8 bytes, or short and one character class) are listed, not scanned. New keys `leakscan.view` (environment; given to the Operator and Platform admin presets) and `leakscan.manage` (global); a finding is shown only to a reader who may also view its secret, folder grants included. New routes under `/api/leakscan` (findings, runs, settings, coverage, run, sources, schedule, acknowledge), alert condition `secret_leak_found` (restricted-folder secrets folded into one unnamed subject), in-app notice item `secrets.leak_found` (a count only), a **Leaks** tab on the vault's secret detail, CLI `mcharbor leakscan run|runs|findings|ack`, and a *Leaks* section plus the `leak_findings` ad-hoc source in `addon-reporting` 2026.12.03. Migrations `secrets/185_secret_leak_prints.sql` and `leakscan/001`–`002` add tables only.

- **`approvals.run`: a narrow key for running your own approved request.** An API key that runs or cancels its owner's approval request (`POST /api/approvals/{id}/execute` and `/cancel`, what the Home Assistant integration does) no longer needs `account.self.manage`, which also opened MFA, sudo, profile and elevation routes. Grant the key `approvals.run` (scope `account`) instead; it opens only those two routes, and the request must still be the key owner's own. Keys that hold `account.self.manage` keep working, so nothing breaks on upgrade, and a signed-in user needs no grant. On these two routes a per-user deny override on either key refuses an API key. Every built-in role template that holds `account.self.manage` now also holds `approvals.run`: migration `approvals/189_approvals_run_presets.sql` adds it to those templates (safe to run again), and a fresh install gets it the same way. Roles already created from a template are not changed; add the key to a role or API key that needs it.
- **Kubernetes deployments and statefulsets as status page services.** `addon-kubernetes` declares two more `availability-source` kinds, `k8s_deployment` and `k8s_statefulset` (permission `kubernetes.view`), so a status page can show a workload and its 30-day strip: all desired replicas ready is up, some ready is degraded, none ready is down, and a workload scaled to zero is not listed. Each cluster is read in pages of 500 on the elected node only, and a workload that was deleted closes its history. A cluster that refuses to list one kind marks only that kind unknown. Ships with `addon-kubernetes` 2026.12.03.
- **Link an environment's TLS certificates to the vault.** **Edit environment** on a TLS environment now has a **TLS certificates** block: the CA certificate, client certificate and client key each take **From vault**, **New secret** or **Unlink**, like a registry password. Global secrets and the environment's own secrets can be linked; the link needs `environments.manage` and `secrets.use` at the secret's scope, and is audited as `link_environment_tls` / `unlink_environment_tls`. `PUT /api/environments/{id}` takes `tlsCaSecretId`, `tlsCertSecretId`, `tlsKeySecretId` and the matching `*Unlink`, and environment responses carry `tlsCaLink`, `tlsCertLink` and `tlsKeyLink` (name and version only, hidden from viewers without `environments.manage`). `mcharbor secrets used-by` names the store `environment`.
- **Secret version history in the detail view.** A secret's detail view gains a **Versions** tab: the current version and each archived one with the time a rotation replaced it, read from `GET /api/secrets/{id}/versions` (`secrets.view`). No value is shown.
- **Microsoft Teams channel webhook URL is a secret field (`comm-teams` 2026.12.01).** The plugin now declares `webhook_url` secret, so the channel dialogs offer its vault link control and the URL is redacted from channel responses like the Slack and Discord webhook URLs. Needs the plugin rebuilt with this release.
- **Change the master key on the Encryption page, also without the vault seal.** When McHarbor keeps the key in its data directory, it replaces it at once, without a restart. When you keep the key yourself, McHarbor makes a new one, shows it once and prepares your data; the old key keeps working until you restart with the new one, and you can cancel until then. `ENCRYPTION_KEY_PREVIOUS` is no longer needed for this. It asks for your password or a code, and needs `encryption.rotate`. With the vault seal on, nothing changes: you still use **Replace the master key**. Backups made before a change still need the old key.

### Changed

- **Encryption and passkeys moved from Settings to the Security page.** The encryption keys and the vault seal are under Security → Management → Encryption, and passkeys under Security → Authentication, the new name of the Password tab. Old links still work.
- **McHarbor's program file is 22 MB smaller**, on disk and in the download.

### Fixed

- **Importing a VM uses the disk that has room.** An uploaded disk from Hyper-V, VMware or VirtualBox was always kept on the system disk of the VM host while it was converted, and when that filled up McHarbor said the storage pool was full. The upload now waits on the disk with the most free space, usually the pool. McHarbor checks for enough room before copying and before converting, and names the disk that is short. This needs the new agent on the VM host.
- **"Create and start" starts a new VM.** A VM made from an image, a disc or an existing disk was only created, and was set to start with the host instead. That setting is no longer switched on for you; VMs you made this way keep it until you turn it off in their settings.
- **The phone screen no longer scrolls past the bottom menu.** While the browser showed its address bar, the page was taller than the screen. The same is fixed for the regular interface on a phone.
- **The plugin install window picks a build that works on a prerelease.** On a prerelease of McHarbor it preselected the stable build, which installed but could not load.
- **A VM snapshot with memory resumes the VM.** Going back used to start it from scratch, although the memory was saved. If the VM's hardware changed since, it starts normally and says why.
- **VM snapshots on LVM can be used more than once.** Going back used the snapshot up. Newer snapshots now stay as well.
- **The encryption page remembers a switch to the key ring after a restart.** The result stays visible for a week, on every node, and if McHarbor stopped halfway the page says whether anything was switched and whether you still have to copy the backup.
- **VM snapshots that ZFS removes leave the list.** Going back on ZFS takes newer snapshots with it, but McHarbor kept offering them.
- **A VM can go back to its first snapshot.** The button was switched off for the snapshot a VM currently builds on, which is always the case after the first one. Two reverts within one second can no longer remove the VM's disk, and on ZFS the dialog names the newer snapshots it will remove.
- **The VM console stays still in a Linux installer.** McHarbor kept asking a text screen for a size it cannot take, which made the menu jump and cut it off. It now stops asking and scales the picture.
- **Images from Fedora, Rocky, CentOS, Alpine, NixOS and openSUSE Tumbleweed pass their checksum check.** The agent now reads every format these publishers use, and knows the Fedora 45 signing key.
- **The Synology and TrueNAS snapshot plugins show their own form and setup guide** under Settings, Integrations, Snapshots.
- **An image without a valid checksum no longer simply fails.** McHarbor shows what is wrong and asks whether to keep using it. A failed signature is still refused.
- **Compute images refreshed:** Ubuntu Server and Desktop 26.04 and 26.10, NixOS 26.11, Fedora 45 and newer versions of eight others.
- **FTP, SFTP and Samba destinations can be set up again.** Choosing one of these storage types showed an error instead of its form and setup guide. A port typed in a plugin form is now saved, and a Samba domain reaches the plugin.
- **CPU usage of a host no longer jumps to a nonsense value** when the system's counters step back.
- **Opening many pages no longer blocks signing in.** Every page load counted towards the limit of ten sign-in requests a minute per address. Reading the sign-in status and the password rules now has its own, larger allowance; the sign-in limit itself is unchanged.
- **An API key can no longer edit or rotate a key that can do more than it can.** Editing already refused permissions the calling key lacks, but not a key fenced to environments outside the caller's fence, and rotation checked neither, so a narrow key holding `api_keys.manage` could rotate a wider key of the same owner and read its new secret. Both now answer `400 err.api_key.grant_exceeds_caller`. Signed-in users are unaffected.
- **Stack counts show only the stacks you may see.** The dashboard, its page-head total and the environments list counted every stack, so the number could differ from your Stacks page and reveal that hidden stacks exist. A role limited to single stacks now sees its own count.
- **The agent list and the Docker daemon details now follow environment permissions.** `GET /api/agents` lists an agent environment only when the caller holds `environments.view` on it, and `GET /api/docker/info` needs `environments.view` or `containers.view` on the environment; a per-user deny closes either. Before, any signed-in user could read both.
- **Module migrations apply on Postgres, MySQL, MariaDB and SQL Server.** Several module migrations used SQL only SQLite accepts, so a new install on a database server could stop at start-up. They now apply from empty on all five engines, which CI checks. The leak scanner reads its sources once more from the start after this update.
- **Cluster migration plan: the backup-key and shared-secret checks read what the node actually loaded.** The backup-key check read `BACKUP_ENCRYPTION_KEY_FILE` and `MCHARBOR_BACKUP_KEY` from the process environment, where the second is removed at startup and the first is only a default, so it said "attention" on nodes with a key and "pass" on nodes whose variable named a missing file; it now reports whether a backup key was loaded at boot. The shared-secret check no longer counts the secret McHarbor generated into the data directory as one set on every node.
- **Role grants added by module migrations now apply on PostgreSQL, SQL Server, MySQL and MariaDB.** The `json_type` guard failed outright on PostgreSQL and SQL Server, and the correlated `json_each` guard was skipped on MySQL and MariaDB, so those installs never received grants such as `secrets.use`, `availability.view` or `alerts.acknowledge`. The dialect translator now expresses both, and a repair migration in each affected module grants what was missed (safe to replay). Module migrations also feed the keyed-column list before they run. **This edits `core/db`, which every plugin links: rebuild and republish all plugins with this release.**
- Development databases that ran the first version of migrations 184 (secret policies, approval subjects) gain the `version` and `subject_fingerprint` columns they lack, through migrations that add a column only where it is missing.
- On SQL Server, a `LIMIT` that ends a `UNION` after its `ORDER BY` is translated (the leak-print backfill's unprinted-versions list never ran there).
- The scan digest is cut to what each channel type accepts (2,900 characters for Slack, 3,900 for Telegram, WhatsApp and ntfy, 6,000 for Teams, 20,000 for e-mail; 1,900 elsewhere) instead of 1,900 for all.
- A status page now shows incidents for plugin services (a VM, a pod), matched by kind, environment and service id.
- A credential link kept from before a secret's policy can be unlinked one by one from the Policy tab (`secrets.manage`, confirmed and audited), and with `mcharbor secrets unlink`.
- The alerts module reads API keys through a contract the api_keys module provides, no longer its table.

- **Nits batch 4: vault, Kubernetes, SARIF, hooks and API keys (`addon-kubernetes` 2026.12.02).** A stack deploy and a workflow node refused for an expired vault secret name it only to someone who may view it in the vault. The `.env` import dialog can accept a linked secret's differing value (the CLI's `--accept-different`). The solo-reveal notice to administrators is translated. Kubernetes: an in-flight policy apply is drawn as in progress, not as a failure; Argo CD sync, health and operation statuses are translated; pod, deployment and statefulset availability each get their own time limit. SARIF drops reference links with credentials or private hosts. A deploy refused by a hook shows in the reader's language in a GitOps promotion and in the workflow node. API keys can no longer overshoot the cap of 50 live exchanged keys when exchanges race. An upgrade migration adds `approvals.run` to existing roles that hold `account.self.manage`.
- **Data root: a compute move now stops system containers, forgives a guest you stop yourself, and repoints linked clones (`addon-compute` 2026.12.04, agent build pending).** Moving Compute's data to a data root shuts down running system containers as well as virtual machines, and the 30-minute health window waits for each of them to run from the new location. A guest you stop or delete during the window no longer rolls the whole compute move back; only a guest that crashes or that QEMU pauses on a disk error does. Purging the old copy first repoints a linked clone (a disk backed by a base image in the old location) at the base's copy, so the purge no longer leaves it broken or blocked. The old copies list names every row by its kind, and the unclear "you do not hold the permission" refusal now names the plugin's own permission and what to do.
- **Data root: two hosts claiming the same name at once no longer fail with "database is locked".** A claim read and then wrote in one transaction, so a rival commit in between returned SQLite's busy error instead of waiting. Claims now retry on a busy database, like the other stores, and the loser gets the usual "name taken" error.
- **Policy editor: inserting a reference no longer moves the cursor while you type.** The cursor was restored one frame later, which could land after the next keystroke and put text in the wrong place (for example `vcpus> 8` instead of `vcpus > 8`).
- **Cluster: a node-to-node agent link closed just as it opened no longer hangs.** When a link was closed before its reader had started (an idle link reaped at once, a node shutting down), the reader stopped without marking the link ended, so its keep-alive and any open session on it waited forever. The link now always ends, whenever it is closed.
- **Long error messages are shown in full.** A dashboard widget that fails and the degraded-state banner wrapped their error text instead of cutting it off.
- **Vault folders and per-secret policy: four follow-ups.** An expired secret whose policy blocks on expiry is now named in the refusal of every caller that maps it to its own message: a registry, Git, AI provider, channel, identity provider or storage location whose linked credential or setting points at it answers 409 with its own code (`err.registry.secret_expired`, `err.git.secret_expired`, `err.ai_provider.secret_expired`, `err.comm_channel.secret_expired`, `err.identity.secret_expired`, `err.storage_location.secret_expired`) naming the secret, and the AI provider and identity connection tests say so instead of *could not be decrypted*. A secret moved to another folder while something uses it is flagged **Review links**: its links keep resolving, the **Used by** tab says where it moved from and to, and someone who may manage it clicks **Mark reviewed** (`GET` and `DELETE /api/secrets/{id}/move-review`, audited as `secret.move_reviewed`); moving it back clears the flag. Renaming or moving a folder now needs only manage on the folder and on the folder it moves into, since its access travels with it; when the folders above the new path would give anyone, not only the mover, an action on a secret inside that they lack today, it also needs `secrets.manage_global` (else `err.secret.folder_rename_widens`) and is audited at warning as `secret_folder_rename_widened` with who gains what. Moving one secret by **Edit details** or **Move to folder** follows the same rule (403, or the bulk row skipped as `widens`; audited as `secret_move_widened`), and every move and rename checks the folder access again inside its own transaction; on Postgres, MySQL and SQL Server grant changes, moves and renames also serialize on one access-lock row (migration `secrets/187_secret_access_lock.sql`, one table and one row). The identity provider connection test names an expired secret only to someone who may view it. The expired secret's name is given only to a caller who may view it; anyone else gets the module's `…secret_expired_hidden` code. **Mark reviewed** names the move it was shown (`?movedAt=`), so a newer move is never cleared unseen (`err.secret.move_review_stale`). A repeated reveal request, or a repeated held loosening, reports the open approval's own `expiresAt` instead of 24 hours from the repeat, and a held loosening replaced by another administrator is recorded as cancelled by that administrator (`cancelledBy`, shown on **Security → Approvals**), not by the person who asked. Migrations `secrets/186_secret_move_reviews.sql` (one table) and `approvals/186_approval_cancelled_by.sql` (two columns) are additive.
- **Leak scanner: five follow-ups.** A container-log finding now opens the log viewer on a two-minute window around the hit (`GET /api/containers/{id}/logs` takes `until` beside `since`, and a window is read without `tail`, capped at 5000 lines) with that line marked and scrolled into view, instead of only the last 500 lines. External copies stored before leak fingerprinting are fingerprinted once by the leader (marked, so it never repeats). An acknowledged finding on an external copy resolves when its source is dropped, keeping who accepted it and why with a "source removed" note, and stays visible; a copy that cannot be opened is set aside and retried after a day instead of blocking the backfill. Stored-log windows keep a (timestamp, offset) position, so more lines than the cap sharing one timestamp can no longer be read again and again. The vault's unprinted-version query is a `CASE` over `EXISTS` and the version prune reads the newest version through a derived table, which fixes rotation on a MySQL-backed install (error 1093).
- **Kubernetes policy packs: five follow-up fixes.** A rollback after a timed-out apply now runs on its own 30 second context, so the objects it created are deleted and the record is marked failed instead of every delete failing. A failed re-apply no longer overwrites the last good record: the pack, templates and labels stay as they were and the attempt is kept separately, so **Revert** clears both. The Policies table and namespace dialog show the record's state (**Applying** or **Apply failed**) and a failed apply no longer reads as drift, in the table or in the **Namespace policy drift** alert. Reverting every pack of a namespace deletes the default-deny objects before the allow objects. A network pack whose parameters do not validate is refused instead of recorded with empty ones.
- **Ingress firewall and Compute status: follow-ups (`addon-ingress` 2026.12.03, `addon-compute` 2026.12.04).** Two routes whose prefixes differ only in case (`/api` and `/API`) can no longer be created at the same moment, on one node or several: a stored, normalized prefix key now carries a unique index, and existing ties are flagged in the route list instead of failing the upgrade. The add-on's WAF migrations now also apply on MySQL. A Compute storage pool the agent reports broken shows as down on status pages again, while an unreachable agent stays unknown; pools are sampled four at a time with a per-pool timeout.
- **The McHarbor image is published for ARM64 again.** `latest` and the last three releases were for amd64 only, so a Raspberry Pi or another ARM server could not pull them.
- **A new plugin catalog no longer waits for its signature.** The index and its signed timestamp are now published together. Before, a new installation could not load the plugin list until the timestamp followed; during 2026.12.03 that took 28 minutes.

### Security

- **The bundled scanners no longer carry known holes themselves.** Trivy and Grype are compiled in the image build with the current Go version, because their own releases still use an older one.
- **Plugin frontends use patched packages.** All 60 plugin frontends moved to current versions of vite, react-router, source-map-js and i18next, and their bundles were rebuilt.
- **Agent: the token stays out of URLs, install commands and Windows environments.** The agent sends its token in the `Authorization` header instead of `?token=`, which proxies and access logs can record; it uses the URL only against an older McHarbor, and older agents keep working. The Docker, Compose and binary commands in **Add environment** seal the token or mount it as a secret file instead of passing `MCHARBOR_AGENT_TOKEN`, and need an agent from this release. On Windows the agent now seals its token with Windows data protection for the account it runs as.
- **Agent: the token no longer has to live in the agent's environment.** The agent reads its token, in order, from `MCHARBOR_AGENT_TOKEN_FILE`, a `mcharbor_agent_token` secret (`/run/secrets/mcharbor_agent_token`), a `mcharbor_agent_token` systemd credential, its own seal (`$MCHARBOR_DATA_DIR/token.sealed`), and only then `MCHARBOR_AGENT_TOKEN`. A token found in `MCHARBOR_AGENT_TOKEN` is deprecated: the agent warns, seals it after its first successful connection (`systemd-creds` on a native systemd host running as root, otherwise AES-256-GCM bound to the machine id and a salt kept in the seal, mode 0600; never on Windows, where the agent warns and `MCHARBOR_AGENT_TOKEN_FILE` is the answer), and the variable can then be removed. The install script and the SSH deploy now hand the token over as `LoadCredentialEncrypted=`/`LoadCredential=` (binary), or have the image seal it into the container's data directory and check it opens (container); the unit is created 0600, and the SSH deploy sends its script on stdin rather than as the remote command; an agent or systemd too old for that still gets the variable. New `mcharbor-agent token seal|status|forget` commands on the agent host. Existing installs need no action. The seal stops the token turning up in `docker inspect`, `systemctl show` or a copied unit file; it does not protect against root on the agent host (see Agents → Token storage). The agent change ships with the next agent build.
- **Ingress: the rendered Caddyfile no longer holds wake tokens (addon-ingress 2026.12.05).** The proxy reads each parked route's token from a mode-0600 file (`/etc/caddy/wake/<route id>`) through a `{file...}` placeholder, so neither the controller's Caddyfile nor its stored copies carry it. Routes parked before the upgrade lose the plaintext copy at the next reload.
- **Loki: the shipper's Docker proxy strips container environment variables (logging-loki 2026.12.05),** and the Kubernetes applier accepts only the Alloy image digest the plugin pins (addon-kubernetes 2026.12.03).
- **Kubernetes: Helm values in the Argo CD diff can be revealed (addon-kubernetes 2026.12.03).** `Reveal Helm values` (`POST .../diff/reveal`, `kubernetes.gitops.manage`, audited as `plugin.kubernetes.argocd.values_revealed`) shows them, still masking values under password, token, secret and key names.
- **Ingress: wake tokens are now encrypted at rest.** The bearer value the proxy sends as `X-McHarbor-Wake` when it wakes a parked stack was stored as plaintext in `plugin_addon_ingress_routes.wake_token`, and again inside the last good Caddyfile kept in `plugin_addon_ingress_controllers.last_good_config`. The `addon-ingress` plugin now seals both with the host's encryption service when it saves them and opens them when it reads them, so the Caddy config it renders is unchanged. On upgrade the plugin seals the values already stored the first time it starts, up to 1000 rows of each per start (it logs how many are left), with no schema change; a value not yet sealed still works until then. A wake token that cannot be opened (a changed encryption key, a damaged value) is never used: only that route is flagged with an error and served without a token, so waking it fails while the other routes keep working, and the route can still be deleted or parked again for a fresh token. A stored Caddyfile that cannot be opened is dropped and rendered again. The Caddyfile the proxy reads from disk still holds the tokens.
- **Go 1.27.5 and `golang.org/x/net` 0.64.0.** Every build moves to Go 1.27.5: the release, pre-release, alpha, beta, dev and test workflows, the pull-request build, and the backend, agent, CLI and plugin-packager images. The backend, agent, CLI, Terraform provider and add-on modules move to `golang.org/x/net` 0.64.0 (and `golang.org/x/crypto` 0.60.0). Together these fix GO-2026-7037, 7038, 7039, 7049, 7051 and 7052 in `net/http`, `mime/multipart`, `encoding/json` and HTTP/2. The `addon-kubernetes` module also picks up chi 5.5.0, pgx 5.13.0, `modernc.org/sqlite` 1.64.0 and `modernc.org/libc` 1.80.1, and govulncheck in the pull-request build now covers the CLI and the Terraform provider.
- **The in-app notification policy follows the other settings routes.** Reading or changing it (`GET` and `PUT /api/notifications/policy`) now checks `settings.view` or `settings.manage` from roles only, like every other settings route. An ABAC deny policy no longer blocks a role holder there, an ABAC allow policy no longer grants it without the role, a role bound to one environment no longer counts, and a refusal is no longer written to the denied-access audit.
- **The Trivy and Grype plugins download McHarbor's own, current builds.** On an installation without Docker they fetched the official Trivy 0.75.0 and Grype 0.120.0, whose libraries have known vulnerabilities. They now fetch Trivy 0.77.0 and Grype 0.124.0, the same programs the container image has. Update both plugins (2026.12.02) to get them.

### Internal

- **Documentation checked against the release.** All plugin pages name the released version, and a test keeps it that way. HTTPS and identity providers are described where they are: under Security.
- **Dependencies and build tools updated.** Agent: runc 1.6.1. Screens: TypeScript 7.1, react-i18next 18.0.4 and Vite+ 1.11, with the code changes its new lint rules ask for.
- **`secrets-hygiene` sanity check and CI step.** `scripts/sanity/secrets-hygiene/check.ps1` fails on a root secret (`ENCRYPTION_KEY`, `MCHARBOR_SECRET`, `MCHARBOR_DB_DSN`, `MCHARBOR_BACKUP_KEY`) set as a variable in compose files, `deploy/`, `docker/`, `packaging/`, CI workflows or fenced documentation examples, on a tracked secret file, and on a stale allowlist entry, and asks for review of real-looking key material. The single-node and external-database Compose examples, the Helm chart and its manifests, and the native packaging are allowlisted with the follow-up that removes each. It runs next to gitleaks in `dev`, `test`, `alpha`, `beta`, `pr-main` and `release`.
- **The pull-request build passes on a clean runner.** The route and schema goldens are regenerated (the schema test now ignores line endings), the KVM add-on's frontend dependencies are installed before the frontend tests, the hook tests read Windows-style `vet` paths on Linux too, 113 frontend files are formatted, the inittab test no longer needs root, the Terraform provider moves to gRPC 1.84.0, the i18n ratchet baseline lives in `scripts/sanity/i18n-untranslated/ratchet-baseline.json`, gitleaks allowlists three test fixtures by path and rule, and four tests that depended on timing or on Windows now hold on Linux under load. The sanity checks are clean: new columns are classified in the encrypted-columns matrix, `secrets_meta` SQL moved into a store, and the permissions check accepts a roles-only gate marked `// global-gate: <reason>` on a key that is not environment-scoped (used by the data-root route and the routes that manage another user's API keys, so an ABAC allow can never move the data root or mint a key).
- **Pull requests to `main` now run the build checks and the Go tests.** A new workflow, `.github/workflows/pr-main.yml`, runs on every pull request that targets `main` (and on demand): the same checks as the `Build & verify` job of `test.yml` (Go build and vet, the permission, route and OpenAPI contract tests, the Terraform provider and CLI generation checks, the agent build, the frontend type check, tests, lint and build, golangci-lint, govulncheck, the sanity checks, gitleaks and the version lockstep) plus the Go test suites of the backend and the agent, without the race detector (on a hosted runner the race-enabled suite runs past its time limits; `test.yml` keeps the race run). It only reads the repository: it publishes nothing, pushes no image, uploads nothing and uses no secret. The migration and failover jobs of `test.yml` are not part of it. A newer push to the same pull request cancels the run in progress. `prod.yml` is unchanged; it still runs on push to `main`. No effect on the product itself.
- **Generated API clients compile again.** Routes whose handler is an anonymous function got operation IDs like `stacks1Post`, and three stack routes (`/restart`, `/up`, `/update`) shared one, so regenerating the Terraform provider and CLI clients failed. Such routes are now named after their path (`stacksRestart`, `stacksUp`, `stacksUpdatePost`, `healthGet`, `clusterInstancesDrain` and others), `openapi.json` is regenerated, and the Terraform provider and CLI clients are regenerated from it. Code that calls the generated Go clients by the old numbered names (`Health1`, `Stacks1Post`, `Cluster1`) must use the new names.
- **The release page gets its text again.** The three workflows that write it share one tested script, and the text goes through a file instead of a shell command.
- **Plugins can be built on 4 or 8 GitHub machines at once.** It is a choice in the Catalog and Prerelease workflows; one machine stays the default, and signing stays one job.

## [2026.12.02] - 2026-12-06

A data root per environment, with a safe move of existing workloads, and Podman and Compute that follow it. Update
McHarbor before its plugins.

### Action required

- **Update three plugins to the builds that need McHarbor 2026.12.02:** addon-podman 2026.12.04, addon-compute
  2026.12.03 and addon-swarm 2026.12.02. Each declares `>=2026.12.02` as its minimum host, so an older McHarbor
  refuses them. A host repairs its installed plugins from the published catalog on boot.
- **Update native agents by hand to the 2026.12.02 build 202612061208.** Data-root checks and moves need an agent
  from 2026.12.01 build 202612052031 or later; purging a Compute source after a move needs 2026.12.02 build
  202612061208. A native agent self-updates only from a published release, so copy the build onto each host.
- **New permission to grant where wanted:** `data_root.move`. No role preset includes it.
- **New permission to grant where wanted:** `environments.migrate` (moving an environment to another host). No role
  preset includes it; it is checked at both the old and the new environment and can copy host folders on opt-in, so
  grant it to administrators only. A new approvals category, `environment.migrate`, can require a second person for
  starting a migration and its two commit steps.
- **New permissions in addon-ingress 2026.12.03:** `ingress.waf.view` (editor and operator presets) and `ingress.waf.manage` (operator preset), for the ingress web application firewall.
- **New permission in addon-kubernetes 2026.12.01:** `kubernetes.gitops.manage` (Argo CD sync and refresh, Flux reconcile, suspend and resume). The operator preset includes it; grant it to other roles where wanted.
- **New permission in addon-kubernetes 2026.12.01:** `kubernetes.policy.manage` (apply and revert Pod Security and network-policy packs). The operator preset includes it; grant it to other roles where wanted. Applying packs needs the cluster credential to patch namespaces and to patch and delete NetworkPolicies.
- **Switch to the new key format (existing installs).** McHarbor keeps running in the old format until an admin opens Settings → System → Security and chooses **Back up and switch** (recommended) or **Switch without a backup**. The backup is sealed with an instance-backup schedule's stored key; when none works, the dialog asks for a passphrase. Once the key ring exists, the backup is copied to that schedule's storage locations (for a passphrase, the oldest enabled schedule's), like a scheduled backup; a failed copy is reported on the switch card, in `mcharbor encryption status` and in the audit trail (`encryption.switch_backup_copy`) but never stops the switch, and with no storage location the backup stays on the host and the card says so. A storage location's error is now stored with credentials and secret query parameters removed, for scheduled backups too. A fresh install switches at first start. The switch cannot be undone from the old version: an older McHarbor cannot read the new format, and the pre-switch backup restores only on this version or newer. To go back, restore the backup on this version, then switch to the old image. Keep the old `ENCRYPTION_KEY` with old backups.
- **Upgrade every cluster node together.** Stop all nodes, upgrade, start. There is no mixed-version mode.
- **A full or migration instance restore in a cluster needs the other nodes stopped first.** It is refused while another node's heartbeat is current, or while the cluster status cannot be read, because that node's background work, the re-encryption run included, would keep writing into the restored database. With every node stopped, `mcharbor restore --local` is the offline override and does not check the cluster. On the restoring node the re-encryption run and the ring reload pause until the restart.
- **Audit export signatures and audit-trail filter digests made before the upgrade cannot be reproduced after it,** because fingerprints now use their own key. Nothing verifies old ones.
- **New permission to grant where wanted:** `encryption.rotate`. Administrators hold it; no role preset includes it.
- **A deploy from Git now references only the vault secrets its stack allows.** On the first start after the upgrade, every stack already linked to Git gets its **Allowed vault secrets** seeded once from the `${secret:NAME}` references its saved Compose file and variables use, so what ran before keeps running; each seeded stack is audited as `gitops.stack_source.allowed_secrets_seeded`. Any reference a repository adds after that is refused until someone with `stacks.manage` and `secrets.use` on that secret allows it on the stack's Git tab. A promotion or preview stack with no Git source has an empty list.
- **Saving a `${secret:NAME}` reference now needs `secrets.use` on that secret, and only recorded references resolve.** Stack variables (creating a stack, editing it, the Environment tab, `mcharbor stack env set`), App Store installs (a catalog default that names a vault secret included), workflow node fields (canvas save and import) and build definitions (Git token and build arguments) used to accept any secret name a `stacks.manage`, `workflows.manage` or `builds.manage` holder typed. Now a new or changed reference is refused with 403 naming the variable or field and the secret, unless the saver holds `secrets.use` at the secret's scope; the save records the link and its audit entry lists it (`secrets_linked=...`). A value already recorded or unchanged still saves for anyone. Deploys, workflow runs and builds resolve a vault reference only when it was recorded for that stack, node or build and field, and only for the same secret, so a newer stack- or environment-scoped secret with the same name is refused until it is saved again. Workflow node records are now keyed on the workflow and the node together. **On the first start after the upgrade, every reference already stored is recorded once** (audited as `stack.secret_references_seeded`, `workflow.secret_references_seeded` and `build.secret_references_seeded` by `mcharbor-upgrade`), so what runs today keeps running. **A reference whose secret did not exist at that moment is not recorded:** once the secret exists, save the stack, workflow or build once as someone holding `secrets.use`. A stack, workflow or build whose stored data cannot be read is skipped and audited (`*.secret_references_seed_skipped`) so the recording always finishes; its references are refused until it is saved once by someone holding `secrets.use`. Until the recording has finished, a resource saved before the upgrade does not refuse a reference for lacking a record (and that use never creates a link), while anything saved or created after the upgrade is checked at once. A recording that fails or that another node holds is retried in the background and, after five tries, audited as `*.secret_references_seed_incomplete`. A workflow node with no environment setting is recorded for every secret of that name its runs can reach. A GitOps push now stores a `.env` reference whose secrets are all on the stack's **Allowed vault secrets** and records it, audited as `gitops.push.secrets_linked`; before, such a value was ignored. Flow variables starting with `_` are reserved: a **Set variable** or flow-scope **Change** node that names one now fails. The vault pickers, including Shift + right-click, grey out secrets you cannot use.
- **Moving a GitOps stack to another environment now needs the old copy removed first.** Editing a pipeline stage's target environment used to take the stack down in the old environment and deploy it in the new one; with stack names unique across environments the deploy is now refused, the promotion fails with the environment where the stack lives (shown on the stage's deployment history), and nothing is taken down. To move a stack, remove it from the old environment first (Stacks → Delete, or `mcharbor stack rm <name>`), then promote again. The same applies to a workflow Stack Manage `deploy` of a name that exists in another environment.
- **`DELETE /api/secrets/{id}?force=true` no longer deletes past a live reference for every `secrets.delete` holder.** A reference whose stack, container or workflow still exists (or cannot be confirmed gone) now blocks a normal delete with 409 `err.secret.live_in_use`, whose `data.usedBy` lists those resources and `data.canForce` says whether you may force. Forcing past them needs `secrets.manage_global`; anyone else gets 403 `err.secret.force_denied`. A forced delete is audited at warning and its `delete_secret` entry lists every live reference it broke (`broken=...`). References to resources that no longer exist never block and are pruned with the delete (`pruned=<n>`). Update CLI scripts and Terraform plans that relied on `force=true`.
- **Linking a stack variable to an existing vault secret that holds a different value is now refused** (409 `err.stack.env_import_vault_differs`, naming the variable and the secret). This covers the `.env` import's *link*, `mcharbor stack env import --link-existing`, the stack importers and the new move-to-vault route; before, the link silently replaced the stack's value with the secret's. Set `acceptDifferent` on the row (`mcharbor stack env vault --link --accept-different`) to link anyway.

### Added

- **Move an environment to another host.** An environment's Overview → Move to another host
  (`/environments/<id>/migrate`, `mcharbor env migrate`) moves its managed stacks with their volumes and data-root
  folders, standalone containers and the environment-scoped secrets they use to another environment in the same
  McHarbor. A dry run lists every finding on the target (name, port and container-name clashes, a non-empty volume,
  a missing external network, another architecture, an older agent, a missing or different data root), what is not
  moved and why (plugin-managed, Swarm, devices), measures every volume and a 64 MiB probe of the real throughput,
  and estimates each stack's downtime. Host folders outside the data root are copied only when ticked, never `/`,
  `/etc`, `/proc`, `/sys`, `/dev` or a socket. The run (per stack, or one window) pulls images first, stops a stack,
  copies its data through the container move's transfer paths into volumes labelled `com.mcharbor.migration`,
  compares files and bytes (optionally a checksum), moves the stack record with its stack secrets and references in
  one transaction, starts it on the new host and waits for healthy services and bound ports; a failure rolls that
  stack back to the old host. Both hosts are in maintenance while it runs, and an interrupted run resumes after a
  restart. The old host is untouched until the separate commit steps: remove the old containers, remove the old
  volumes (typed name), and retire the old environment through the existing merge after an offered instance backup,
  so the new environment keeps its id. No new agent message: agents older than the pull transfer use the slower
  Docker copy. Audited as `envmigrate.*`. While a stack group moves, its deploys, GitOps pushes, schedules,
  autoscaler changes, sleep and wake are refused (`err.stack.migrating`); stopped source containers get restart
  policy `no` (restored on rollback) so a reboot of the old host cannot start a stale copy; a rollback never starts
  the old copy while the new one still runs, and discards what was written on the new host. Cancel also rolls back
  a run that already ended. Commit steps are refused while an old container runs, verify every removal and list
  what is left per item; retiring is blocked while a stack or container did not move. The hold is shared by every
  node of a peer-mode cluster and also refuses restarts; restarting the stale copy in the old environment is refused
  (`err.stack.record_elsewhere`). Once a commit step removed part of an item's old copy, that item can no longer be
  rolled back and the migration no longer cancelled, and a rollback never touches the new copy unless the old one is
  confirmed whole. A commit step or rollback whose lock another node took over (staleness judged by the database
  clock) stops before its next removal or start and records nothing more (`err.envmigrate.lock_lost`); a migration
  is not planned or started while a data-root move runs for a workload it covers (`err.envmigrate.data_root_move`).
- **Vault UX: move to vault, one-dialog rotation, the live-reference delete rule and solo reveal.** A stack's Environment tab marks secret-looking variables with **Looks like a secret · Move to vault**, which moves the stored value into a `<STACK>_<KEY>` secret on the server (`POST /api/stacks/{name}/env-vars/vault`, `mcharbor stack env vault`; `stacks.manage` plus `secrets.manage` and `secrets.use`, audited as `stack.env_vaulted`), and **Not a secret** hides the hint until the value changes. The stack editor, the App Store install form and the container create form show the same hint for values typed there. The same tab shows which vault secrets the stack uses and which are stale (`GET /api/secrets/usage`, `mcharbor secrets used-by --resource stack:<name>`). Rotating is one dialog: new value, what it restarts (pre-selected) and confirm, with per-row results and **Roll back value**. A secret's detail view has a **Used by** tab; unused secrets (no references, not read for 90 days) get a badge and a filter (`?unused=true`). **Security → Secrets → Vault settings → Solo reveal** (off by default) lets `secrets.manage_global` reveal without an elevation, with every other reveal control kept; turning it on needs a step-up, every change is audited at warning (`secrets.solo_reveal_changed`) and announced to administrators, and each reveal records `path=elevation` or `path=solo` (`mcharbor secrets settings get|set`). No new permission key.

- **Web application firewall in the ingress proxy (`addon-ingress` 2026.12.03).** A new **Firewall** tab on the Ingress page runs the OWASP Core Rule Set v4 through Coraza in the Caddy proxy, per route: off, detect only or block, with a paranoia level (1-4), inbound anomaly threshold (default 5) and request body limit (default 32 MiB; a larger body is answered 413 on a route in block mode and only logged on a route in detect mode; responses are never buffered) per environment. A request is tied to a route the way Caddy's path matcher reads its path (case-insensitive, dot segments and doubled slashes resolved), and anything ambiguous gets the hostname's strictest mode. A route whose path prefix differs from another route's on the same hostname only in case or a trailing slash is now refused (`ingress.route_prefix_taken`); such routes saved earlier are flagged and get the strictest mode of the two. Loosening the settings is audited at warning, and the first enable on an environment also needs `ingress.manage` because it recreates the controller. Exclusions are structured only, never raw SecLang: remove a rule from a route, or one parameter, header or cookie from a rule, offered from each event ("Exclude this rule for this route", "Exclude this parameter"). Events (rule, message, severity, detected or blocked, host, route, path) are read from the proxy log once a minute by one node at a time, without query strings and with client addresses cut to /24 or /48, and kept 30 days or 100,000 rows per environment. The firewall runs before every route handler, so a blocked request cannot wake a sleeping stack. A controller moves to McHarbor's Caddy+Coraza image (`ghcr.io/therealmcsparrow/mcharbor-caddy:2.11.9-waf.N`, built, scanned and cosign-signed by the new `Caddy WAF image` workflow, pinned by digest) only when the firewall is first enabled on its environment, after a confirmation, through the upgrade path that restores the previous controller and mode if the new one does not come up; turning the firewall off keeps that image. Lowering a route's mode and adding or removing an exclusion are audited at warning (`plugin.ingress.waf.mode_changed`, `plugin.ingress.waf.exclusion_added`, `plugin.ingress.waf.exclusion_removed`; settings as `plugin.ingress.waf.settings_changed`). The exposure report shows each route's mode and, for readers with `ingress.waf.view`, its blocked count. New routes `GET|PUT /api/ingress/waf`, `GET /api/ingress/waf/events`, `PUT /api/ingress/routes/{id}/waf`, `POST|DELETE /api/ingress/routes/{id}/waf/exclusions[/{exId}]`, plugin migration `0004_waf.sql`. No command line yet.
- **Import stacks from Portainer, Dockge and Arcane.** Docker → Import stacks (`/stacks/import`) reads a
  Dockge 1.x or Arcane 2.x/3.x stacks folder on an environment, a Portainer 2.x through its API with an access
  token, or an uploaded Portainer backup (plain or password-encrypted in all three formats; an encrypted
  `portainer.edb` needs the Portainer secret key). Every stack is staged for review with its findings: name
  collisions, relative bind mounts with their size and whether the old stack still uses them, host ports,
  `container_name`, privileged and host-network services, override files and `COMPOSE_FILE`. You choose per
  mount whether the data stays in the original folder, is copied into the data root, or starts empty.
  Credential-looking variables go to the vault through the stack `.env` import, registries arrive with their
  password as a vault secret, and stacks are created stopped: nothing deploys until you press Deploy. Swarm
  and Kubernetes stacks are listed with the reason they are skipped. The new key `imports.manage` is granted
  by no role preset; applying also checks `stacks.manage`, `secrets.manage` and `secrets.use`, or
  `registry.manage`; a session is visible only to holders of `imports.manage` on the environment it was read
  from. Uploads are read as a stream and never extracted, the Portainer database is parsed in a short-lived
  child process rather than in the server, the token, password and key are used
  once and never stored, and staged files are encrypted and deleted after 24 hours. CLI: `mcharbor import
  scan|list|show|apply|discard`. Adds the dependency `go.etcd.io/bbolt` v1.5.1 (MIT) to read Portainer
  databases; no module a plugin links moved.
- **Loki log store plugin (`logging-loki`) and a Stored mode on the Logs page.** Logs now outlive their containers.
  The plugin either deploys Grafana Loki on one environment or connects to a Loki you run; in both cases McHarbor
  runs an nginx gateway on that environment, over TLS with a self-signed certificate it pins (fingerprint shown),
  that maps each bearer token to one tenant (an environment's push token may only push, as that environment;
  McHarbor's read token may only read, one tenant at a time). A connected Loki's credential, taken from the vault
  by name, stays in the gateway and McHarbor's own reads; shippers only ever get push tokens. Each environment
  ships through Grafana Alloy: on Docker via an nginx Docker-API path allow-list (GET only: ping, version,
  container list, inspect, logs, networks; inspect still shows environment variables), on Kubernetes via a
  generated DaemonSet manifest that the Kubernetes plugin can apply for you under a strict allow-list. Every
  image is pinned by digest. Each environment is its
  own tenant with its own retention (1–400 days, 30 by default; read-only for a connected Loki). The Logs page
  gains **Live | Stored** while a log store is loaded: a range of up to 30 days, stack, service, container,
  namespace and pod filters, contains/exact/regex text, "load older" paging and export. McHarbor builds the LogQL
  itself and always pins the environment; raw LogQL is never accepted. Tokens are generated by the plugin and kept
  sealed; the read token never reaches the browser. New host capability kinds `log-store` and `kubernetes-apply`,
  new routes `GET /api/logs/stored`, `/api/logs/stored/labels`, `/api/logs/stored/shipper/targets` and
  `POST /api/logs/stored/shipper/apply` (all behind `logs.view`, with each plugin's own key checked again). New keys
  `loki.view`, `loki.query` (editor, operator), `loki.manage` (operator), `loki.delete` (no preset), and in
  addon-kubernetes `kubernetes.apply` (operator). Both plugins need this McHarbor release; reports and CLI
  commands for the log store are not there yet.
- **Policy packs in the Kubernetes plugin (addon-kubernetes 2026.12.01).** A new **Policies** entry in the Kubernetes section shows per namespace the Pod Security labels (enforce, audit, warn), the pods that violate the enforced level and those that would violate a target level (Restricted or Baseline) with each failing check, judged by the upstream `k8s.io/pod-security-admission` evaluator (the API server's own checks), plus whether a default-deny NetworkPolicy covers ingress and egress. It always states that NetworkPolicy only works on a network plugin that enforces it and names the plugin when a known DaemonSet is found in `kube-system` (a labelled heuristic). Packs: **Baseline enforced, Restricted warned and audited** (recommended), **Restricted enforced**, **Observe only**, and the network packs default-deny ingress, default-deny egress with DNS allowed, allow from the same namespace and allow from labelled namespaces. Every pack is previewed by a server-side dry run that shows the API server's own warnings; Pod Security labels pin the cluster's minor version (never `latest`) and are written with a `resourceVersion` precondition; network objects are named `mcharbor-pack-<pack>-<n>`, carry both McHarbor pack labels and are server-side applied as `mcharbor`. Enforcing on a namespace with violating pods needs the namespace typed and an acknowledgement (existing pods keep running, their next rollout is refused); so does every default-deny pack, whose confirm states the traffic it cuts, the pods it reaches and the network plugin caveat. An apply is bound to its preview and refused when the namespace, its pods' findings or its NetworkPolicies moved since; a failure part way is rolled back (allow objects are written before deny objects) and the record stays revertable. Enforce and default-deny are refused on `kube-system`, `kube-public`, `kube-node-lease` and `mcharbor-*`. Revert restores the labels from before McHarbor first touched the namespace, and deletes only the objects the stored record renders that still carry both pack labels. Drift from what was applied is a badge and the new alert condition `namespace_policy_drift`; the reports `exposure` facet lists namespaces with no ingress default-deny or pods below Baseline; runbook step `k8s.policy.check`. Reads and the preview need `kubernetes.view`, apply and revert the new `kubernetes.policy.manage` (env; operator preset), audited as `plugin.kubernetes.policy.applied` (warning when it enforces or denies) and `plugin.kubernetes.policy.reverted`. Plugin migration `0003_policy_packs.sql` adds `plugin_kubernetes_policy_assignments`. New plugin dependency `k8s.io/pod-security-admission` v0.37.0 (same minor as client-go). No CLI commands yet. The plugin ships with this release.
- **Argo CD and Flux in the Kubernetes plugin (addon-kubernetes 2026.12.01).** A new **GitOps** entry in the Kubernetes section lists a cluster's Argo CD applications and Flux Kustomizations and HelmReleases with sync status, health, drift and the last operation, read live through the cluster's own credential and cached for 15 seconds. Argo CD drift is per resource (out of sync, and live-only resources a prune would delete, counted apart; hooks are not drift); Flux drift is not ready, an applied revision behind its source, or the HelmRelease drift condition. A cluster without Argo CD or Flux shows that it is not installed, and a refused credential names the verb and resource it lacks. Actions: Argo CD sync and refresh, Flux reconcile, suspend and resume, each gated by the new `kubernetes.gitops.manage` permission (env scope; the operator preset) and audited (`plugin.kubernetes.argocd.synced|refreshed`, `plugin.kubernetes.flux.reconciled|suspended|resumed`; suspend and a sync with prune at warning). Sync and Suspend ask first. The operator chooses per sync whether it goes through Argo CD's API (Argo CD's RBAC, sync windows and source checks apply) or the Kubernetes API (McHarbor's permissions only; the dialog states it bypasses Argo CD's sync windows and RBAC); the Kubernetes path refuses while an operation runs, writes `operation` behind a `resourceVersion` test and names the McHarbor user in `initiatedBy`. Prune is off by default and also needs `kubernetes.delete`. A cluster can carry an optional Argo CD connection (`https` URL, local-account or project-role API token stored sealed and never returned, optional CA, default sync path; `kubernetes.clusters.manage`), which enables the field-level diff in the drawer and the Argo CD sync path; calls are TLS-verified, go only to that URL, refuse metadata addresses and redirects. A Secret's values are never shown in the diff. Runbook steps `k8s.argocd.sync` and `k8s.flux.reconcile`, Argo CD applications in Ctrl+K, and every application and Flux object in the reports `health` facet. Plugin migration `0002_argocd.sql` adds `plugin_kubernetes_argocd`. No CLI commands yet. The plugin ships with this release.
- **Build without a Dockerfile (Railpack and Nixpacks).** A build definition has a new **Build with** choice: `dockerfile` (the default, unchanged for every existing definition), `railpack` or `nixpacks`. A buildpack run stages the fetched source into a scratch Docker volume on the builder environment, runs the pinned tool as a helper container (Railpack v0.46.1 from `ghcr.io/railwayapp/railpack-frontend` by digest; Nixpacks v1.41.0 in a helper image built on the builder from a digest-pinned Alpine and a checksum-verified release), writes the build plan into the context and then builds and pushes. Planning needs only the Docker API, so it works on an agent environment too, with no new agent message. Nixpacks builds its generated Dockerfile through the normal flow (cache mounts left out; the plan's safe variables become `ARG` defaults in the Dockerfile, and reserved or unsafe ones are dropped and named in the log, so repository-controlled input never reaches a docker process environment) and plans with no network. Build arguments of the buildx routes (Railpack, several platforms) refuse reserved names such as `PATH` and `DOCKER_HOST`, when saving and at run time. Railpack builds with `docker buildx` and its BuildKit frontend, so it needs push on and, for now, a local-socket builder (an agent reserves the `BUILDKIT_SYNTAX` argument), builds one platform, and its planner downloads Mise, so a Railpack definition needs the new **Allow network during planning** switch (`planNetwork`, `--plan-network`); planning runs repository files in an isolated read-only helper, so use a dedicated builder environment. The run log names the detected language, packages, plan steps and start command, and a failing tool fails the run with its own message. Stale `mcharbor-buildpack-*` scratch volumes (labelled, over an hour old, unused) are swept. Build arguments reach the build but not the planning step. `mcharbor build set <id> --builder dockerfile|railpack|nixpacks` changes it and `build list` shows a BUILDER column. Migrations `172_build_definition_builder.sql` and `173_build_definition_plan_network.sql` add one column each. No new permission (`builds.manage`).
- **Tunnels plugin (`addon-tunnel`).** Publish services through a Cloudflare Tunnel or Tailscale without opening a port. A tunnel is a managed connector container, labelled and pinned by image digest, either one per environment or a sidecar on one stack's network, chosen when you create it. Its token or auth key is a vault secret taken by name and written into the container as a file (never an environment variable); creating a tunnel needs `secrets.view` and `secrets.reveal`. **Publish a service** gives a container a hostname, picked from a list and confirmed in a dialog that says where it becomes reachable: for Cloudflare it writes the tunnel's ingress rule and a marked, proxied CNAME through the Cloudflare API, and refuses a hostname that already has an ingress rule or any DNS record, leaving them untouched; for Tailscale it rewrites the node's serve configuration for the node's own `*.ts.net` name, with Funnel optional on ports 443, 8443 and 10000 and a second explicit confirmation. A target is always a container the tunnel may reach (never an IP address or host alias), a connector joins one network only (never host or bridge, and a stack's sidecar only that stack's), and an environment tunnel needs `containers.manage` to attach a container to its network. A container with a dot in its name is never published. When a published container stops or disappears, its exposure is suspended (Cloudflare answers 503 and keeps the DNS record, a Tailscale node stops serving it), shown as **Target missing** and audited, and resumes by itself when the same container is back. Removing a tunnel withdraws its hostnames first, then deletes the connector and what it owns; **Clean up orphans** removes only connectors carrying the plugin's label. The plugin declares `hostname-provider` (`POST/GET/DELETE /api/tunnel/hostnames`), so PR previews can take their public name from a tunnel. New permissions `tunnel.view`, `tunnel.manage` and `tunnel.delete` (no role preset includes `tunnel.delete`). `mcharbor tunnel list|create|expose|remove`. New tables `plugin_addon_tunnel_tunnels` and `plugin_addon_tunnel_exposures`. The plugin ships unbuilt until the frontend bundle is built and the catalog published.
- **External secret managers.** A stack can reference a value held in HashiCorp Vault or OpenBao, Infisical, Bitwarden Secrets Manager, 1Password or Keeper as `${secret:ext://<source>/<path>#<field>}`. Install the manager's plugin (`secrets-vault`, `secrets-infisical`, `secrets-bitwarden`, `secrets-1password`, `secrets-keeper`), then add a source under **Security → Secrets → External sources** with its address, a vault secret holding its login, and a mode: **keep a sealed copy** (default; fetched once and kept sealed with the source, outside the vault list and out of reach of `${secret:NAME}`, refreshed with `mcharbor secrets sync`), **fetch and cache** for a set time, or **fetch every time** (never stored). A source's login is only ever a vault secret, and a source is installation-wide or scoped to one environment. Saving a reference approves it for that stack, container or build (in its environment, a container by its Docker id rather than its name) and needs `secrets.use` on the source; at deploy time only approved references resolve, whoever runs the deploy, so a background run cannot be used to read a source the author could not. Deleting the resource deletes its approvals. Every fetch is audited; a fetch, sync or test that takes longer than 10 seconds or fails stops with an error that names the reference and never the manager's own text. Self-hosted addresses on plain HTTP or on the McHarbor host need an explicit opt-in per source. Adding a source or refreshing a copy needs `secrets.manage_global`, testing one `secrets.use`. The vault picker gains an **External** tab, and `mcharbor secrets source list|add|test|remove` covers it from the CLI. Plugins declare the new `secret-source` capability. LastPass is not offered: it has no supported machine API for reading secrets.
- **Import a .env file into a stack.** A stack's **Environment** tab has an **Import .env** button: paste text or choose a file, review a preview (new, changed or unchanged per variable; a credential-looking value is never sent back to the browser), pick **Merge** or **Replace** (a replace asks first and lists what it removes) and import. Values that look like credentials (a name with `PASSWORD`, `TOKEN`, `SECRET`, `KEY` and the like) are offered to the vault, ticked by default and untickable one by one, under a `<STACK>_<KEY>` name you can edit; the stack then stores `${secret:NAME}`. A vault name that already exists is never overwritten: link the existing secret or rename the row. The import is all or nothing, and the vault secrets it created are removed again if saving the stack fails. A new strict parser reads comments, `export`, single, double and no quotes, `\n` and `\"` escapes, multiline double-quoted values, `KEY=`, and duplicate keys (the last wins, with a note); `${VAR}` stays literal; a bad name, a missing `=` or an unclosed quote is refused with its line number; the cap is 1 MiB and 2,000 variables. `POST /api/stacks/{name}/env-vars/import/preview` and `POST /api/stacks/{name}/env-vars/import` need `stacks.manage`; vault rows also need `secrets.manage` and `secrets.use` (the checkboxes are disabled with the reason when either is missing, and linking an existing secret needs `secrets.use` at its scope). An import is audited as `stack.env_import` with the counts and the vault names, never a value. `mcharbor stack env import <name> --file .env [--replace] [--vault KEY[=NAME]] [--no-vault] [--link-existing] [--yes]` does the same from a terminal and previews first. A value equal to the hidden-value placeholder keeps the stored value (and is refused with its line when nothing is stored or the row goes to the vault); a plain value that contains `${secret:NAME}` needs `secrets.use` at that secret's scope, and is refused otherwise. The stack's `.env` file is now written in key order, and a value that Compose would misread, such as a multiline private key or one with leading or trailing spaces, is double-quoted and escaped; every other value is written as before. No new permission, and no migration.
- **Data root per environment.** An environment can now have one data root, a folder on its host where new stacks, App Store apps and containers keep their data by default. Set it under the environment's Automation tab, in the Storage defaults card, with `environments.manage` granted globally. McHarbor checks the folder on the host first, refuses system locations, and asks you to acknowledge ownership and network-filesystem warnings. Existing workloads stay where they are; moving them comes later. Agents need the build that carries data-root support, and the release rebuilds every plugin that links the agent protocol.
- **Move workloads to a new data root.** A move copies the data of the stacks and containers you tick to the new root, verifies the copy, points the workload at it and restarts it, one workload at a time. A workload that fails is rolled back and the move continues; writes made during the 30-minute health window are lost on rollback. The old copy is deleted after the grace period (the environment's `graceHours`, 24 by default, 0 deletes at once) only when seven checks pass, and a workload with a backup plan gets a fresh backup first. Starting a move needs the new `data_root.move` permission and `environments.manage`, both granted globally, plus a step-up confirmation; no role preset includes `data_root.move`. File capabilities and setuid/setgid bits are not copied. Named Docker volumes and Compose projects McHarbor does not manage as stacks are not moved. `mcharbor env data-root move plan|status|keep` covers planning and keeping a copy; starting a move and deleting a copy early stay in the UI.
- **Plugins can take part in a data-root move.** A plugin declares a `data-root-participant` capability and its workloads join the plan, move under the same safety checks and are called as the operator who started the move. A plugin that cannot answer is listed as unavailable and does not stop the plan. Plugins can also subscribe to the new `environment.data_root_changed` event, replayed at start-up.
- **Podman pods and quadlets move with the root.** The Podman plugin lists pods and quadlets with data under the root and moves them. A pod is movable only when McHarbor stored its original YAML at play time; any other pod is listed as not movable (`pod_spec_unknown`). The pod and quadlet forms pre-fill `<root>/<pod>/<container>/…` while Use default is on; a host path still needs `host_self.manage`. Needs the updated Podman plugin.
- **Compute follows the data root.** With a root set, Compute keeps VM, container-disk and image folders under `<root>/compute`, ahead of the per-host and global settings. It does not apply them while a guest runs and shows them as not applied. Ticking Compute in a move runs its own mover: the source is kept through a 30-minute health window and the grace period, then purged after the checks pass, and a failure in the window switches back. Compute cannot start guests, so start the stopped guests from the new location by hand. Needs the updated Compute plugin and an agent that keeps the source on a compute move.
- **HTTPS certificate chains are stitched for you.** Settings → Security → HTTPS takes the certificate, an optional intermediate chain and the private key as separate fields, or imports one PEM, CRT, CER, DER, KEY or PFX/P12 file and fills them. Saving puts the chain in serving order, refuses a key or intermediate that does not belong, and downloads a missing intermediate from the URL the certificate names, so an uploaded certificate no longer shows as Not secure because the server sent it alone. The certificate panel shows Chain complete, Intermediate missing or Private CA, and Fix chain repairs a certificate uploaded earlier without its intermediate. The listener reloads in place. Everything needs `settings.manage`; no new permission.
- **An install without a licence key now says it exists.** About once a day, and only while no licence key is configured, McHarbor sends the licence server four things: a random install id generated once on the install, `server`, the McHarbor version and the build stamp. Licence checks and activations now carry the build beside the version too. The server keeps those plus the first and last date seen, for 12 months, and never your IP address or hostname. Agents send nothing. Set `MCHARBOR_INSTALL_PING=false`, or the `license.install_ping` setting to `false`, and nothing is sent. A failed ping is retried later and never shown or blocks start-up.
- **Credential fields can link to a vault secret.** Registry passwords, git credentials, API tokens and SSH key passphrases, the nine storage-location credentials, AI provider API keys and OAuth client secrets, and identity provider client secrets take a **From vault** link instead of their own value. The secret fields of communication channels and identity providers (an SMTP password, an LDAP bind password) link from the **Link settings to the vault** block in the edit dialog (a storage location has **Link credentials to the vault**), while typing stays in the plugin's form, where Shift + right-click which inserts `${secret:NAME}` and becomes a link on save. A linked field uses the secret's current value: rotate the secret and every store follows, and nothing is cached. A missing secret fails with an error naming the secret and the store, never an empty credential. **New secret** in every vault picker creates and links in one step. Linking needs the new `secrets.use` permission, checked at the secret's scope and added to every role and preset that holds `secrets.manage`. A row with no environment links global secrets only. Typing `${secret:NAME}` into a credential field is now refused; text saved that way earlier is converted into a link once at start-up when it is exactly one reference to exactly one allowed secret, and anything else is left and logged. A secret that a field links to cannot be deleted, even with force, until the links go; the delete dialog lists them and shows where the secret is used. `mcharbor secrets used-by <name>` prints the same list and needs `secrets.view`. Not yet: environment TLS certificates and keys and SSH keys cannot be linked, and the create dialogs for channels and identity providers have no **Link settings to the vault** block.
- **Encryption key ring: rotate keys without losing a value.** The key you configure (`ENCRYPTION_KEY`, `ENCRYPTION_KEY_FILE` or the generated file) is now the master key. It wraps data keys stored in the database, and every sealed value names the data key that opened it. Settings → System → Security shows the ring, the master key source and the progress of re-encryption. **Rotate data key** makes a new key active and re-seals every stored value in the background; a restart resumes where it stopped, and old-format values keep working until re-sealed. Retired keys are kept, so old backups still open. Vault values are bound to their secret. Agent token and SCIM fingerprints use a key of their own. Rotating needs `encryption.rotate`, and `mcharbor encryption status|rotate|reencrypt|switch` does the same from a terminal. Plugin tables are covered by discovery: a value embedded in a larger JSON cell is not found, and the panel counts what it could not convert.
- **Change the master key.** Set the old key as `ENCRYPTION_KEY_PREVIOUS` (or `ENCRYPTION_KEY_PREVIOUS_FILE`) and the new one as `ENCRYPTION_KEY` on every node, then restart them together. McHarbor re-wraps the data keys and re-seals the rest; the panel says when the previous key can be removed. A wrong master key refuses to start. A backup taken during the change needs the previous key.
- **Key file warning.** When the master key is the generated file in the data directory, the panel says a copy of the data directory is a copy of the key, and how to move it to `ENCRYPTION_KEY_FILE`.
- **Sign-in history and new-location notices.** Profile → Security lists your recent sign-ins and failed attempts with time, IP address, browser and result, and the session list now shows each session's address and browser (sessions from before this release show neither). Administrators with `sessions.view` (not `users.view`: sign-in addresses are session data) see the same history on a user's Sessions tab, through `GET /api/users/{id}/sign-ins`, or with `mcharbor user sign-ins <id>`; your own is `GET /api/auth/sign-ins`. Password, LDAP, OIDC, SAML and second-factor sign-ins are all recorded; a session an identity plugin mints itself is recorded without an address. A successful sign-in from an address and browser family the account has not used in 90 days puts a notice in that user's inbox only, never on the first sign-in of an account (accounts that signed in before the upgrade are not "first"); turn it off for everyone with the `access.credentials` notification item. History is kept for `security.signin_history_days` (Security → Password, 7 to 365 days, 90 by default) and pruned by the elected node soon after it takes the role, then daily. Successful sign-ins are now recorded next to the failures, so the history starts filling from the upgrade. In-app notifications gain a recipient column through a migration in the `in_app_notifications` module; existing notifications stay visible to everyone.
- **Scheduled image cleanup.** Images → Cleanup schedule removes unused images on a cron schedule, per environment, with the readable schedule field. A schedule takes an age limit (images created more recently are kept; a schedule saves 14 days when left at 0), labels to keep (`key` or `key=value`) and a dangling-only option, and shows its next run and what the last run removed, freed and could not remove. A schedule may run at most every 15 minutes. One node of a cluster runs due schedules, once for each due time; an environment in maintenance is skipped and the run is not made up, and nothing runs in demo mode. Images are removed one at a time and never with force, so an image another image still builds on is reported and left; each run is audited as `images.prune_scheduled` by the system actor. Saving and deleting need `images.manage`, reading needs `images.view`; no new permission, and the new `image_cleanup_schedules` table belongs to the images module. The Prune Unused dialog gains the same three filters and a **Preview** that lists each image with its size, age and reason before you confirm; a prune with no body behaves as before, including the dashboard quick action. A prune now carries on after an image Docker refuses to remove and ends with a warning naming how many stayed, instead of stopping at the first; an image with several tags is untagged by reference. `mcharbor image prune [--older-than] [--keep-label] [--dangling] [--dry-run]` and `mcharbor image cleanup-schedule get|set|delete` do the same from a terminal.
- **Container updates roll back an unhealthy container.** When an update policy recreates a container, the old container is now kept, stopped, until the new one reports healthy, or, for an image without a healthcheck, is still running after the settle time. If the new container reports unhealthy, exits, restarts, or is not healthy within the health wait, it is removed and the old container is started again under its own name and image; the history row reads *Rolled back* with what the wait saw, the **Update failed** alert fires, and the audit log records `container_update.rolled_back`. It is on for every policy, existing ones included, with a 120-second health wait and a 30-second settle time; change or turn it off under **Edit update safety** (`updates.manage`), with `mcharbor container updates set --rollback/--health-timeout/--settle`, or in an UpdatePolicy file. **Apply anyway** is health-gated too, keeps running if the browser goes away, and answers 409 when it rolls back. A digest that was rolled back is not tried again on that container (*Held back*, reason `rolled_back_previously`) until a newer digest arrives or an operator applies it anyway. Only a container that was running is waited on, and a healthcheck start period longer than the wait extends it. Data a new image migrated on a volume is not rolled back. The cost: each recreate now takes up to the health wait longer, and a policy run waits for it. A migration adds three columns to `update_policies`. Pull-only policies, self update, agent updates, stacks and the app store are unchanged.
- **Stacks run a workflow before and after a deploy.** A managed stack's new **Deploy hooks** tab picks a workflow McHarbor waits for before each deploy and one it starts afterwards. A before-deploy workflow that fails or times out refuses the deploy (`409`, `err.stack.deploy_refused_by_hook`, with the workflow and run in the response and a link to its runs on the stack page), or, set to *Warn and continue*, lets it go ahead and records a warning. The wait is 5 minutes by default and 60 at most, checked on the server. The after-deploy workflow starts on success, on failure or always, without being waited for, and its run id is kept in the stack's deploy history. Every action that runs Compose for a stack fires them: create with start, up, update, reinstall, restart, a Git redeploy and the redeploy after a build; down, stop and remove do not. The new **Stack Deploy** trigger node starts any active workflow when a stack deploy starts, succeeds or fails, filtered by stack name and environment. A stack with a before-deploy hook deploys in the background: Up, Update, Reinstall and Restart answer `202` with the deploy's history id, the stack page follows its row, and `mcharbor stack up|restart` wait for it (`--no-wait` returns at once). A hook workflow that deploys its own stack is refused with `err.stack.deploy_hook_recursion`, as is a stack that hook and deploy-event workflows deploy more than three times in ten minutes (a deploy that arrives while another waits on its hook is refused with `err.stack.deploy_in_progress`). The workflow Stack Manage node's `deploy` now goes through the stacks module, so its deploys fire the events and hooks. Stack names are unique across environments, so a deploy by name from the node, or from a GitOps stage, is refused with `err.stack.in_other_environment` (six languages) naming the environment where a stack of that name already lives; nothing is created, redeployed or taken down in either environment. A stack of that name that an operator or another pipeline manages in the same environment is no longer overwritten either: the node reports it on its `error` port and runs nothing. The node used to run `docker compose -p <name>` against any environment, so one name could be deployed to two environments; that no longer works, and a workflow that did it needs two names. A deploy a hook or deploy-event workflow starts is refused, with its own code, if McHarbor cannot read the count that the loop cap relies on. Setting hooks needs the new `stacks.hooks.manage` permission on the stack, plus `workflows.view` to pick the workflow and `workflows.run`, because the hook runs that workflow as the system; a migration adds the key to every role and preset that holds both `stacks.manage` and `workflows.run`. Audit entries `stack.hooks_update` and `stack.deploy_refused_by_hook`; `mcharbor stack hooks get|set`. Without the workflows module the tab says hooks are unavailable and deploys run as before. A migration adds two tables, `stack_deploy_hooks` and `stack_deploys`; there is no reverse migration. Not covered: down, stop, remove, data-root moves, single containers and compose edits from a hook. Run links open the workflow's run list, not the one run.
- **Alert when updates are waiting.** A new Platform alert condition, **Updates waiting**, fires for an enabled update policy that has an update it is not applying: a cooldown or scan gate holds it, or it was pulled but not restarted. It reads what the update runner already recorded and makes no registry call, resolves when every target is updated, and takes an optional **Waiting for at least (hours)** so short holds stay quiet. It sits beside the per-container **Image update** condition. No new permission: rules still need `alerts.manage`.
- **Availability history and uptime.** McHarbor now records when each container, environment and Kubernetes pod was up, degraded, down or not observed, as spans written on each state change plus a reconcile every minute on the cluster leader, and answers uptime over 24 hours, 7 days and 30 days from them. A container's **Overview** and an environment's **Overview** show an availability strip with the **Available** and **Healthy** figures; a new **Status History** dashboard widget lists the environment's least available subjects first; `mcharbor availability uptime` and `timeline` answer from the CLI; the Availability report gains a **Measured availability** section (`int_availability`). Time McHarbor was not running is recorded as not observed and left out of every percentage. On a cluster one node reconciles, and an agent connected to another node is read through the agent lease rather than recorded offline; a Kubernetes cluster that cannot be read, or a disabled Kubernetes plugin, turns its pods not observed. Closed spans are kept for **Settings → Data retention → Availability history** days (default 90, 7 to 730). New permission `availability.view`, added by migration to every role and preset that holds `containers.view`. Plugins report their own subjects through a new `availability-source` capability; the Kubernetes plugin's pod history needs addon-kubernetes rebuilt, and the report section needs addon-reporting rebuilt, from this source.
- **Scan exports, a fix filter and scan digests.** `GET /api/scans/{id}/sarif` (with a **Download SARIF** button on the scan history and on a container's scan list, and `mcharbor scan sarif <id>`) writes a scan as SARIF 2.1.0 for GitHub code scanning or DefectDojo: one run, one rule per vulnerability id, one result per finding with the image and package as its location and the fixed version in its properties. It needs `scans.view` in the scan's environment. `fixable=true|false` filters the scan list, the summary and the vulnerability list on whether a fixed version exists, with the counts following; the scan history and each scan's vulnerability list have a **Fixable only** switch, and the CLI has `mcharbor scan --fixable`. **Security → Scan digests** sends a summary on a schedule to the channels you choose: environments (all or some), a lowest severity, and any of new since the last digest, totals per severity, top images and fixable only, hourly, daily or weekly in the readable schedule builder or as advanced cron, at most every 15 minutes (the server refuses a tighter one). An empty digest is skipped unless **Send even when there is nothing to report** is on. The cluster leader sends each due digest once, through the existing notification dispatcher. `mcharbor scan digest list|set|delete` covers it. The SARIF is shaped for GitHub code scanning (image repository as the location, a stable fingerprint per finding, at most 25,000 results with a note when cut). A digest message is at most 1,900 characters and ends with "…and N more findings in McHarbor" when lines were left out; a run that reached no channel keeps its window so the next one still carries the findings. Seeing and changing digests needs the new global `scans.digests.manage`, added to every role and preset that holds `scans.manage`, and saving one needs `scans.view` on every environment it covers (global for all environments); creating, changing, deleting and sending are audited. A migration adds the `scan_digests` table and that permission.
- **Browse, download, upload and edit the files inside a volume.** A volume's detail page has a new **Files** tab: one folder at a time, with download (a folder as tar, up to 512 MiB), upload, a text editor for UTF-8 files of 1 MiB or less, rename, delete with confirmation and new folder, and a warning that names any running container that mounts the volume. McHarbor reads the volume through a short-lived `busybox` helper container pinned by digest (never started for reads, the volume mounted read-only), so it works on agent environments with no agent upgrade; an offline host has to load that image by hand once. Paths are checked against traversal, symbolic links are listed but never followed, and McHarbor's own, secret, protected and bind-backed volumes are refused. Two new environment-scoped keys, `volumes.browse` and `volumes.write`, are granted on upgrade to every role and preset holding `volumes.view` and `volumes.manage` respectively; downloads and writes are audited as `volume.file_download`, `volume.file_write` and `volume.file_delete`, with paths and never contents. CLI: `mcharbor volume files ls|get|put|rm <volume>[:<path>]`.
- **Azure Blob Storage backup destination (new plugin `storage-azure-blob`).** Back up to an Azure Blob Storage container, signing in with a storage account key, a SAS token or a Microsoft Entra ID service principal (tenant, client id, client secret). Large backups stream as 16 MiB blocks; **Prefix** scopes every upload, download, delete and listing; **Endpoint override** reaches sovereign clouds, private endpoints and Azurite. The test reports rejected credentials, missing permissions, a missing container and an unreachable endpoint separately. The account key, SAS token and client secret are secret fields that can link to a vault secret. Delete removes the blob but not its snapshots. Not included: managed identity, Azure Files, a quota bar. It installs from the plugin catalog once published, and needs McHarbor 2026.12.01 or later.
- **API keys can be locked to IP addresses.** Security → API keys → create or edit a key takes an **IP allow-list** of up to 32 IPv4/IPv6 addresses or CIDRs; `mcharbor api-key create|update --allow-cidr` does the same, and `update --clear-allow-cidrs` lifts it. A key used from anywhere else is refused with 403 (`err.api_key.ip_denied`), shown as **IP not allowed** in its usage history, and its last-used time does not move. The address is the one the trusted-proxy resolver produces, so behind a reverse proxy list the proxy in `MCHARBOR_TRUSTED_PROXY_CIDRS`; a forwarding header from any other peer is ignored. An empty list allows any address, a malformed entry is refused on save, and rotation keeps the list. A schema migration in the `api_keys` module adds three columns to `api_keys`; no new permission.
- **Short-lived keys for CI.** `POST /api/api-keys/exchange`, or `mcharbor token exchange --ttl 15m [--scope …]`, trades the calling API key for a child that expires after 15 minutes by default and 60 at most, never after its parent. The child can only narrow the parent's scopes, roles, environment fence and IP allow-list, cannot be exchanged, edited or rotated, and stops working the moment the parent is revoked, rotated, deleted or expires. It shows as **Short-lived** in the key list. Expired children are deleted with their usage history 24 hours after they expire, on the elected node, and never fire the API-key age or expiry alerts. Any API key may exchange itself, including a device sign-in key, 30 times a minute per client address and with at most 50 unexpired children at a time; a browser session cannot. The audit row names the parent and the lifetime, never the key. The docs carry GitHub Actions and GitLab CI samples that store one parent key as a CI secret and exchange it per job. Exchanging a CI provider's OIDC token, with no stored key at all, is planned for a later release.

- **Redeploy on push for stacks that share a repository.** A stack's Git tab has a new **Redeploy on push** switch, off by default, and an **Also watch** list of globs. Point the GitHub, GitLab or Gitea webhook at `POST /api/webhooks/gitops/push?repo=<repoId>` (the URL and a copy button are under GitOps → Push webhook) and sign it with the repository's existing webhook secret. A push redeploys only the opted-in stacks on that branch whose Compose file, env file or Compose folder it changed, or that match a watched glob; each stack is redeployed once per push, a redeploy that is already running is not duplicated (the next one waits and a newer push replaces it), and the stack's own refusals apply. Changed paths come from the payload; when it may be truncated McHarbor fetches the two commits and diffs them, and on a force push, a new branch or a failed diff every opted-in stack on the branch is redeployed. A changed env file is merged into the stack's variables, keeping any variable that links to a vault secret; a vault reference written in the repository's file is never stored, because a link is made in McHarbor only. A push answers `202` and the diff runs after it; the same ref and commit is refused under any delivery id, a stack that already runs the commit or a newer one is skipped, a deploy a before-deploy hook refuses leaves the stack's files as they were, and a stack that runs McHarbor cannot opt in. Deliveries are signed, replays of a delivery id answer `409`, the route is rate-limited, each accepted delivery is audited as `gitops.push_received`, and the last 50 per repository are listed with each stack's outcome. Switching the toggle or the watched paths, and any edit of the Git source while it is on, needs `gitops.manage` and `stacks.manage` on the stack; changing the repository's webhook secret needs `stacks.manage` on every opted-in stack. `mcharbor gitops push-deliveries <repo-id>` and `mcharbor stack git <stack> --redeploy-on-push=true|false` cover it from the CLI. A migration in the `gitops` module adds two columns to `gitops_stack_sources` and two tables.
- **Allowed vault secrets for stacks that deploy from Git.** Anyone who can push to a repository could put `${secret:NAME}` in its Compose or env file and have any vault secret in scope resolved into a container they control. Each stack's Git source now carries a list of the vault secrets its repository may reference. A push redeploy, a promotion or a pull-request preview whose Compose file (or applied env file) references any other secret, including an external `${secret:ext://...}` reference, is refused before anything is saved or deployed, naming the stack and the secret (`err.gitops.secret_not_allowed`). The list is on the stack's Git tab under **Allowed vault secrets**; changing it needs `gitops.manage` and `stacks.manage` on the stack, and adding a secret also needs `secrets.use` where that secret lives. Every change is audited as `gitops.stack_source.allowed_secrets`. From the CLI: `mcharbor stack git <stack> --allow-secret NAME...` or `--clear-allowed-secrets`; over the API: `PUT /api/gitops/stacks/{name}/allowed-secrets`. Stacks that do not deploy from Git are not affected. A migration in the `gitops` module adds two columns to `gitops_stack_sources`. The Compose file is checked as Compose reads it (YAML escapes, `$$`, `${VAR:-...}` defaults), so an escaped reference cannot slip through, and a file with more than 64 YAML documents is refused rather than checked in part (`err.gitops.compose_too_many_documents`); an env value equal to the stack's stored link is not refused; pointing the source at another repository empties the list.
- **A container recreate resolves only vault references McHarbor linked for it.** Recreating a container (editor, update auto-rollback, reconciler) or refreshing its secret files used to resolve any `${secret:...}` in its environment or its refs label, including a literal one a Compose file put there. Now only references McHarbor recorded resolving for that container resolve; a reference typed into the editor, or one on a variable with no recorded reference yet, needs `secrets.use` where the secret lives; anything else refuses the recreate (`403`, `err.container.secret_ref_unlinked`, the variable named in the error's details). Creating a container that references a secret needs `secrets.use` too, not only `containers.manage`. External references (`ext://<source>/<path>[#field]`) can be listed and linked with the global `secrets.use` grant. The reconciler turns a desired env value that names a vault secret the container was not built with into a manual step (`secret_reference`).
- **Autoscaling for Compose services.** A managed stack's new **Autoscaling** tab (and `mcharbor stack autoscale get|set`) keeps a service between a minimum and a maximum number of replicas by CPU, memory and requests per second per replica, any combination, each with a scale-up and a scale-down cooldown. It is off for every service until you turn it on. Only the cluster leader acts: a service scales up when any target is exceeded and down only when every target is below its limit, never outside the bounds, and a stopped stack is never started. A scale runs `compose up -d --scale` for that one service, without recreating the others; it is recorded on the stack's history, audited as `stack.autoscale`, published as the `stacks.scaled` event, and runs no deploy hook. A service with `container_name`, a fixed host port or host networking, or the stack that runs McHarbor, is refused with a clear message. New permission `stacks.autoscale.manage` (stack scope), added to the role presets that hold `stacks.manage`; reading needs `stacks.view`. The request rate and the load balancing need the ingress plugin: it gains the `ingress-metrics` capability, enables Caddy's per-host metrics, and puts every replica of an autoscaled service behind one name on the ingress network so Caddy balances across them. **The changed addon-ingress is published with the next release; an older McHarbor rejects the unknown capability, and until the plugin is updated a service scales by CPU and memory only.** The plugin also gains **Upgrade controller** (`mcharbor ingress controller upgrade --confirm`, `ingress.manage`, audited): controllers installed before the Caddy image was pinned have no request metrics, and the upgrade recreates the proxy on the pinned image, keeping routes and certificates and restoring the old controller if the new one does not come up. The autoscaling card says so when a request-rate target needs it.
- **Scale-to-zero for stacks served through the ingress proxy.** A managed stack's new **Sleep** tab (and `mcharbor stack sleep get|set|wake`) stops the stack with `compose stop` after a set number of minutes without requests, counted from the same per-hostname proxy counters as autoscaling, and starts it again on the next request. A browser sees a "Starting <stack>…" page that reloads itself until the stack is up; any other request is held (60 seconds unless set) and then passed through, or answered `503` with `Retry-After`. "Up" means ready: the stack's healthchecks report healthy and every route target accepts a connection from the proxy. Concurrent requests start the stack once, and at most 500 requests are held at once. While it sleeps, the stack's routes keep their upstream and ask McHarbor's new public wake route (`GET /api/stack-wake`) first, authenticated by a per-sleep token that only wakes that one stack, rate-limited, and answered with a bare `404` for anything else; the proxy reaches it at the policy's **Wake address** (or `MCHARBOR_WAKE_URL`), such as `http://mcharbor:8705`, over a separate `mcharbor-wake` network that only the proxy and McHarbor join (never the network the routed workloads share), and on that network McHarbor answers nothing but the wake route. A sleep is skipped while a deploy runs, McHarbor's own stack and a stack no route points at are refused, a sleeping stack's autoscaling is paused and its services go back to their minimum on wake, and every sleep and wake is on the stack's history (**Sleep**, **Wake**) and audited (`stack.sleep`, `stack.wake`). New permission `stacks.sleep.manage` (stack scope), added to the role presets that hold `stacks.manage`. **It needs the changed addon-ingress, published with the next release:** the plugin gains the `ingress-sleep` capability and `POST /api/ingress/sleep`, lists the compose projects behind each hostname in its metrics, and adds three route columns. An older McHarbor rejects the unknown capability, and until the plugin is updated the Sleep tab says the plugin is missing.
- **PR previews can get their URL from a hostname provider.** A GitOps pipeline with the **PR preview** trigger has a new **Preview routing** section (and `mcharbor gitops preview route <pipeline-id> --provider <plugin> --environment <id> --target <container> --port <n>`, `--off` to stop, `mcharbor gitops preview providers` to list the choices). The provider is chosen from the installed plugins that declare a hostname provider, so nothing in McHarbor names one; with none chosen the URL stays informational, as before. When a preview is provisioned McHarbor asks the provider for its hostname, and the URL shown on the preview and posted on the pull request is the provider's. The hostname is given back when the pull request closes or merges, on a manual destroy, when the TTL runs out, when the reaper tears the preview down, and before a pipeline is deleted. A provider that cannot release it does not hold the teardown up: the hostname stays on the preview row with a warning and the reaper retries every tick (a provider that is no longer installed for 24 hours). A provider that is missing, refuses the hostname or is offline never fails a preview: it keeps the informational URL and the reason sits behind the warning icon. The provider's routes run as the pipeline's preview owner. Whoever changes the routing becomes the owner and must hold `environments.manage` on the route environment (only an administrator may name someone else), the target must start with `{stack}` and add only name characters so a route only reaches the preview's own stack, and the owner is checked again at each request; the plugin's own permission applies on top. A hostname nobody can release any more is marked orphaned with an audit entry, a pipeline delete releases every routed preview and is refused (409, hostnames listed) if one cannot be released, and a pending route is re-read on each reaper tick. Choosing a provider needs `gitops.manage`. New: `GET /api/gitops/hostname-providers` (`gitops.view`), the `preview.routeProvider`, `routeEnvironmentId`, `routeTarget` and `routePort` fields on a pipeline, `routeProvider`, `routeHostname`, `routeStatus` and `routeWarning` on a preview, and the `previewRouting` What's New item. No new permission; one module migration (`gitops/161_preview_routing.sql`, additive columns). The ingress plugin's hostname routes were already complete, so no plugin changes.

### Documentation

- **A comparison page and a licence FAQ.** `.documentation/comparison/` sets McHarbor beside Arcane, Portainer and Dockhand as of a 2026-12-16 scan, and answers who runs McHarbor free and who needs a commercial licence, including a freelancer or small business running it for clients. The README Licensing section says the same. Nothing in the product changed.

### Fixed

- **Scale-to-zero and secret-reference review nits.** With the ingress plugin unloaded, McHarbor now drops the wake addresses it no longer holds instead of keeping every armed address until restart. A `mcharbor-wake` network an early development build created without the internal flag is recreated as internal on the next park when only the proxy and McHarbor are on it, and a park is refused for that route, with a message to disconnect the container or remove the network, when anything else is. **This needs the changed addon-ingress 2026.12.02, published with the next release.** The one-time secret-reference recording now skips and audits (`workflow.secret_references_seed_skipped`, `build.secret_references_seed_skipped`) a workflow whose canvas is NULL or not valid JSON and a build definition whose stored JSON is corrupt, so it always finishes. The bundled app-catalog tests skip, instead of failing, in a checkout without `mnt/app-catalog`. The vault allow-list, restore window and recording-status behaviour is now documented. No new permission, no schema change.
- **Vault links: the last review nits.** Deleting a secret now checks its links, prunes dead references and deletes in one transaction, and the orphan sweep is one transaction too. Linking a secret that does not exist answers like a refusal until the caller holds `secrets.use`, and the secret is checked again inside the link transaction. A storage location's stored config is read inside the update that rewrites it, and so is an identity provider's. An update whose link step fails after its writes committed is now audited (registry, AI providers, Git, storage locations, identity providers). A registry service without an authorizer refuses a link instead of crashing. A Git repository's own SSH key is checked at save against a passphrase that is being linked, and the HTTP 403 of a refused link update is tested. An identity provider's test step no longer carries the raw error text, a client secret typed into the plugin form is trimmed, one malformed entry in a stored link map shows that field as broken instead of failing the whole view, and the "cannot be linked" message no longer says "client secret" for other fields. A channel without a vault saves everything that changes no link. Browsers are told not to autofill password inputs of a plugin's edit form, so a saved password cannot replace a link. The secret picker resets without updating state while rendering, the delete dialog hides the typed-name field when links block the delete, no longer nests alerts and describes why Delete is disabled. `mcharbor secrets used-by` prints the environment's name in its ENVIRONMENT column. Migration `180_secrets_use_presets.sql` no longer fails on a role preset whose permissions are not valid JSON (only installs that have not run it yet benefit). No new permission, no schema change.
- **A refused image cleanup keeps every tag.** Removing an unused image that carries several tags untags it one reference at a time; when the last untag was refused (a child image still needs it), the earlier tags were already gone. They are now put back, so a refused image is left exactly as it was.
- **A partly refused image prune shows one toast.** Pruning images no longer shows "Unused images pruned" next to the warning naming the images Docker refused; only the warning appears, titled **Prune images** in its details.
- **A leap-day cleanup schedule is accepted.** A schedule such as `0 3 29 2 *` was refused as running too often, because the frequency check looked one year ahead; it now looks eight years ahead. A schedule that can never fire (`0 0 30 2 *`) is refused when saved (`err.image.cleanup_never_runs`) instead of running every minute, and a refused prune puts removed tags back from the image ID and reports any it could not restore, in the refusal and the audit entry.
- **First-run setup counts as a sign-in.** Creating the first administrator is recorded in the sign-in history like any login, so the second sign-in from a new place is judged against it. A sign-in whose account marker cannot be written is also written to the audit log as `login.marker_failed`.
- **A container's Health and Uptime history shows again, from before today.** The health collector swept the local Docker socket twice, once as the implicit local connection and once as the environment that points at it, and the copy without an environment won, so the Overview tab's Health and Uptime cards, the status pages' 30-day strips and the capacity views found almost nothing. The collector now sweeps the implicit local connection only when no environment exists, a request without `?env=` reads the default environment's series, and a one-off data migration in the containers module moves the stored samples, probes and daily rollups that have no environment to the environment their container was also recorded under, or else to the socket environment McHarbor used for the local connection (the default, else the oldest). Rows it cannot place (no environment, an agent default, a container seen under two environments) stay as they are; rows written while no environment exists move to the first socket environment as soon as it is created. An inactive environment's socket is not sampled. A compose recreate keeps the history, and the container compose renames to `<id>_<name>` during a recreate is no longer sampled. The **Availability history** card now says **Tracking since** and how much of the window its figures cover instead of showing 100 % for 30 days on three hours of data, draws time before tracking began as a dashed outline apart from **Not observed**, labels both figures as a share of observed time, starts a container's history when Docker started it (as plain running; the health is recorded from when McHarbor saw it), shows **Healthy** and **Starting** in the strip, and no longer opens a stray subject for the renamed container. No new permission.
- **OIDC sign-in through the host callback works again.** `GET /api/identity-providers/callback` treated every valid sign-in state as expired and sent the user back to the login page with "oidc_failed". A state is now refused only when it is unreadable or past its expiry.
- **Container backups upload again.** A backup that McHarbor runs itself, rather than through a remote agent, failed at the upload step with "backup run is not downloadable". The upload now accepts the archive in the run's own temporary folder, and still refuses it to any other run.
- **Choosing what to back up no longer pushes the screen out of view.** Picking Off, Choose or Full for an item in the backup settings of a container could scroll the whole app up, as far as a blank page, with no way to scroll back.
- **Stopped McHarbor helper containers can be removed.** A leftover helper was locked like McHarbor itself, so only `docker rm` on the host could clear it. Remove now works on one that has exited, for a user with `containers.delete` and `host_self.manage`. No host folders are deleted.

## [2026.12.01] - 2026-12-05

Safe container updates, builds from Git, two-way GitOps, SBOMs, configuration as code, maintenance mode, public
status pages and Podman environments. Update McHarbor before its plugins: every plugin is rebuilt for this release
and needs McHarbor 2026.12.01 or newer.

### Breaking changes

- **A deny now wins over an allow of equal priority.** When an allow policy and a deny policy matched with the same
  priority, either could win; now the deny does. Someone who relied on that allow can lose access after the update. To
  keep it, raise the priority of that allow policy above the deny.
- **Generic update webhooks must send a signed timestamp.** A sender of the `generic` kind has to send
  `X-Mcharbor-Timestamp` (Unix seconds or an RFC 3339 time) and sign `<timestamp>.<body>` with the webhook secret.
  A delivery without the header is refused, and so is one older than 12 hours or more than 1 hour ahead of the
  clock. `X-Delivery-Id` and the other sender id headers are ignored: replay protection now keys on a digest of the
  signed material. Update every generic sender before it posts again; Docker Hub, GitHub and Harbor senders need no
  change.
- **A SOCKS proxy no longer carries Git traffic.** Guarded Git fetches over http and https, SSH Git and
  forge API calls accept only an `http://` or `https://` proxy in `HTTP(S)_PROXY`; a `socks5://` proxy that used to
  work for Git fetches is now refused. Point those hosts at an HTTP proxy before upgrading.

### Action required

- **Database migrations 136 to 156 run on start.** They are additive (new tables and columns) and need no action.
  Migrations 157, 158, 159, 161 and 165 (webhook scope, environment-scoped stack Git plans, environment public host,
  build creator id, approval sources) are owned by their modules and also run on start.
- **The agent pool registry and per-mount disk stats need an agent built from this release** (2026.12.01, build
  202612031446 or later). An older agent keeps working: it reports the root filesystem only, and the Compute plugin
  falls back to the pool target it stored itself.
- **Bundled plugins that link `core/agent`, `core/i18n`, `core/db` or the reporting spec are rebuilt again** —
  addon-compute, addon-kvm, addon-lxc, addon-swarm, addon-kubernetes, addon-reporting and addon-ingress among them.
  A host repairs them from the published catalog on boot.
- **Update native agents before restoring new container backups on them.** New backups are written in an
  authenticated archive format (v2). An agent older than this release refuses a v2 archive rather than misreading
  it; its own backups and every older backup keep restoring.
- **Every plugin is repaired from the catalog.** The release changes packages every plugin links against, so a plugin
  built for 2026.11.03 does not load. A host repairs its installed plugins from the published catalog on boot; a host
  that cannot reach the catalog keeps them offline until it can.
- **Native agents must be updated by hand.** A native agent self-updates only from a published release, and the LXC
  OCI unpack runs in the agent: copy the agent built for 2026.12.01 onto each native host that should create system
  containers from registry images.
- **Using a vault secret in a system container or virtual machine now needs `secrets.reveal`** as well as
  `secrets.view`, on the environment the guest is created in. Roles that created guests with a vault credential
  before are refused with "err.ct.vault_reveal_required" until the key is granted.
- **Git write-back commits are authored as the McHarbor user.** The author email is always
  `<username>@users.mcharbor.invalid`; the profile name and email are stated as a claim in the pull request body, never
  used as the commit identity. The committer is McHarbor.
- **Git fetches refuse loopback, link-local and metadata addresses**, and private ranges unless the repository's own
  host is private. A Git host on an address McHarbor now refuses is allowed with
  `MCHARBOR_GIT_EGRESS_ALLOW`, a comma-separated list of hosts, IPs or CIDRs, set in the McHarbor container's
  environment.
- **New permissions to grant where wanted:** `builds.view|manage|delete`, `config_sync.view|manage`,
  `status_pages.view|manage`, `environments.maintenance`, `ai_assistant.mcp`, and for plugins `compute.balance.view`
  and `compute.balance.manage`.
- **Migration 167 (`appstore_plugins/167_plugin_catalog_trust.sql`)** adds the `plugin_catalog_trust` table that
  remembers the last accepted catalog copy per source. It is additive and runs on start.
- **Migration 166 (`updates/166_agent_update_attempts.sql`)** adds the `agent_update_attempts` table that lets the
  nodes of a high-availability cluster agree on which agent was just asked to update. It is additive and runs on start.
- **The Operator and Platform Admin roles gain `system.view`.** A module migration adds the key to both roles on
  start (it is idempotent). Custom roles are not changed.

### Added

- **Registry webhooks and pull events for container updates.** Docker Hub, GitHub (GHCR), Harbor and generic
  webhooks queue an update check for the containers using the pushed image, and a Docker image pull triggers a
  debounced check on the environment that pulled, so schedules become the fallback. Secrets are stored encrypted and
  shown once; a replayed delivery is refused for 24 hours. Manage under Settings → Updates → Containers
  (`updates.manage`) or with `mcharbor container updates webhook list|create|rotate|delete`.
- **Builds: pushed commit, SBOM and stack redeploy.** A webhook build checks out the pushed commit rather than the
  ref head; each pushed build records an SBOM on its run (a failure is recorded, the build still succeeds); a
  definition can opt in to redeploying the managed Compose stacks that use its image, re-checking `stacks.manage`
  for the definition's creator per stack. `mcharbor build set <id> --redeploy-stacks`.
- **Configuration as code from Git, and two new kinds.** A folder of a registered Git repository is polled; each new
  commit is proposed for review or applied as the source's owner, and a commit that widens access or touches ABAC
  policies always waits for a person (`config_sync.manage`; `mcharbor config git show|set|plan|apply|remove`).
  ABAC policies and workflows can be exported and imported: a widening policy step must be accepted explicitly
  (`--accept-widening`) and needs every key it grants, deny policies are never pruned, and workflow credentials are
  exported only as `${secret:…}` references.
- **API token and key passphrase for SSH-key repositories.** An SSH-key repository can store a forge API token, so
  pull-request write-back, **Merge pull request** and preview comments work, and a passphrase for an encrypted key.
  Both are write-only, encrypted and adopted into the vault (`gitops repo create|update --api-token-file
  --ssh-passphrase-file`).
- **Disk alerts per mount.** `host_fs_percent` raises a subject for every real filesystem on a host (a separate
  Docker data root, `/data`, a ZFS dataset); Environment → Host lists each mount with its use and inodes;
  `mcharbor capacity mounts` prints the same.
- **Agent pool registry.** The Compute plugin registers each storage pool with the agent (on change, at start and on
  every reconnect); guest storage messages use the registered backend and target, never the client's.
- **SBOM compliance control, retention and workflow node.** The CIS pack gains control 6.3 (an SBOM is stored for
  every running image); stored SBOMs are pruned after the scan retention period; a **Generate SBOM** workflow node.
- **Reports.** The ad-hoc studio gains debug-shell leftovers, container update history, pull-request previews and
  GitOps promotions; runbook runs gain `trigger`; the protection facet adds an update-posture line, the inventory
  facet per-image SBOM package counts, and the capacity facet a CPU-spread row. PDF and Word exports carry a SHA-256
  content digest anyone can recompute from the stored report.
- **System containers from OCI images, follow-ups.** Creating from an image lists what could not be mapped exactly
  before the container opens; the overview shows the source image, its digest and the init the agent detected (so an
  Alpine minirootfs reads as busybox rather than openrc); an image that needs a non-root user but ships no `setpriv`
  starts through `su`.
- **Launcher links from plugins.** The `service-link-source` capability lets a plugin contribute links; ingress
  hostnames appear in My apps, the Ctrl+K Apps group and `mcharbor links list`.
- **CLI.** `mcharbor host service --self`, `mcharbor host reboot status|inventory|schedule|cancel [--self]`,
  `mcharbor backup stack-git runs`, and `mcharbor support diagnostics` lists debug shells whose cleanup failed
  (`GET /api/containers/debug-shell/leftovers`, `containers.view`). Terraform gains `mcharbor_gitops_pipeline`.
- **Interface.** The audit trail keeps its filters in the URL and the Updates page links to it (**View changes**,
  `audit.view`); stack Git backup plans show their run history; the incident detail header has Narration settings.
- **SSH-key Git repositories.** A repository can authenticate with an SSH deploy key, and sync, pipelines,
  promotions, previews, stack configuration backup and write-back all use it. McHarbor connects only when the
  server's host key matches a key you pinned on the repository (a `known_hosts` line or a `SHA256:` fingerprint);
  there is no trust on first use. **Fetch host key** in the repository form lists the keys the server offers with
  their fingerprints for you to compare and trust, and stores nothing until you save. Passphrase-protected keys are
  refused, and the key is never returned by the API. Without an API token, pull-request write-back pushes the branch
  but opens no pull request. Needs `git.manage`. `mcharbor gitops repo create|update|fetch-host-key`. Migration 150
  adds the pinned host keys column.
- **Choose which in-app notifications people see.** Settings → General → Notifications lists every in-app notification
  as an item (an area and an action, such as Containers · Started or Alerts · Fired). An administrator turns an item
  off for everyone, or leaves it on and lets each person hide it for their own account (**Users may change**, only
  available while the item is on); Profile → Notifications holds those personal choices. Hiding is applied when
  notifications are read, so the list, the bell count and **Mark all read** skip hidden items and nothing is deleted:
  turning an item back on shows its history again. Email, chat and other channels are unchanged. Migration 149 adds the
  item key to each notification and the two preference tables, and older notifications are stamped in the background on
  first start. CLI: `settings notifications policy list|set` and `settings notifications prefs list|set`.
- **Config-as-code plan warnings.** A plan now warns, without blocking, about each `${secret:NAME}` reference no vault secret answers at the stack's scope, and a caller with stack permissions on one environment can import the first stack there.
- **Safe container updates.** Container update policies now run. A policy follows new digests of the container's tag,
  or, with the semver strategy, moves to the highest tag of the same shape inside the same major version, read from
  the registry with the credentials McHarbor stores. A minimum image age holds a new image until it has been seen
  for that long, and a scan gate holds it when the scan finds more than you allow. Each run is written to the
  policy's history with the reason it acted or waited, and **Apply anyway** overrides a held update. The runner is
  off until you switch it on under Settings → Updates → Containers; McHarbor itself and the connected agent are never
  updated by it. Deleting a policy now asks for confirmation. `mcharbor container updates`. Migration 136.
- **Images from Git.** A new Builds page builds an image from a Git repository on a chosen environment, by hand, on a
  schedule or from a webhook, keeps each run's log, and can prune the builder cache. Registry credentials and build
  secrets come from the vault as `${secret:NAME}`, resolved at environment scope only and redacted from the log;
  saving a definition that references a secret needs `secrets.reveal`, and a literal value for a build argument
  named like a password or token is refused. Needs `builds.view`, `builds.manage` and `builds.delete`
  (environment scope). `mcharbor build`. Migration 137.
- **Two-way GitOps.** A stack linked to a Git repository can commit the Compose and environment edits you save back
  to it: straight to the branch, or on a `mcharbor/<stack>-<timestamp>` branch with a pull request opened on GitHub,
  GitLab or Gitea. A remote that moved is refused with the remote and local difference, and McHarbor never
  force-pushes. A file reached through a symlink or inside `.git` is refused, and so is a Compose that carries a
  literal credential, rather than pushing it. Every write-back is audited. `mcharbor stack writeback` and
  `mcharbor stack push`. Migration 138. The pull request can be merged from the stack's Git tab or with
  `mcharbor stack pr merge`, which needs `gitops.approve`; the Git host decides whether it is mergeable and its
  refusal is shown. Repositories that use an SSH key are still refused by write-back.
- **SBOM per image.** Generate a software bill of materials for an image with an installed scanner that supports it
  (Trivy and Grype), keep it by image digest and format, export it as CycloneDX or SPDX, and search every package
  across the fleet under Security → SBOM search. Generating needs `scans.manage`, reading `scans.view`.
  `mcharbor image sbom` and `mcharbor sbom search`. Migration 139.
- **Configuration as code.** Export update policies, alert rules, stacks, custom roles and environments as YAML,
  import a file to see a plan (create, change, delete, unmanaged, per-field difference), and apply it. A plan that
  went stale is refused, each step needs the permission of its own kind, and secrets appear only as
  `${secret:NAME}`. Settings → System → Configuration as code; needs `config_sync.view` and `config_sync.manage`.
  `mcharbor config export|plan|apply`. Every apply is recorded (who, when, what was created, changed and deleted, and
  whether it succeeded, failed or was refused) and listed on the same page, through `GET /api/config-sync/runs` and
  with `mcharbor config runs`. Migration 148.
- **Stack configuration backup to Git.** A plan commits every stack's Compose, environment (secrets as
  `${secret:NAME}`) and metadata to a repository on a schedule, only when something changed. Restore lists the
  commits, shows the plan and applies it. Under Settings → System → Configuration as code; it reuses the
  `backups.*` and `restore.*` keys as global grants. `mcharbor backup stack-git`. Migration 143.
- **Alert rules from the CLI.** `mcharbor alert list|get|set-threshold|enable|disable|delete|test|history` script
  rule thresholds, mute a rule during maintenance and read what fired. Reads need `alerts.view`, changes and test-fire
  `alerts.manage`, delete `alerts.delete` and `--confirm <id>`.
- **Maintenance mode per environment.** An environment in maintenance has its alerts suppressed, auto-heal paused
  and container update policies held, with a banner on every page that shows it. It can end at a set time, open on a
  cron schedule, and first drain VMs and Swarm services off the host through plugins that declare a
  `maintenance-drain`; what moved and what could not is shown and audited. A scheduled window can drain too, as its
  creator, whose permission is checked again when the window opens. A change ticket opens on an ITSM channel when one
  is configured, and every period is kept in a history (`GET /api/maintenance/history`,
  `mcharbor env maintenance history`). The `maintenance-drain` capability takes an optional `restore` route; when
  maintenance ends the host calls it as the operator who drained, so a Swarm node McHarbor drained goes back to
  active (a node an operator drained by hand is left alone). New permission `environments.maintenance`
  (environment scope); `mcharbor env maintenance on|off|show|list|plan`. Migrations 140, 144 and 145.
- **Public status pages.** Create pages under Status pages that show chosen stacks and containers under names you
  type, with 30-day uptime strips from the container health history and, optionally, recent disruptions. A published
  page is reachable without login at `/status/<address>`; the rate-limited JSON route is
  `GET /api/public/status/{address}`. Hosts, environments, container and image names and incident text never appear,
  and an unknown and an unpublished page return the same 404. An item in an environment you cannot view cannot be
  added, and the editor counts the ones it hides from you. Needs `status_pages.view` / `status_pages.manage`
  (global); publishing is audited. `mcharbor status-page list|publish|unpublish`. A per-page uptime report is not
  part of this release. Migration 141.
- **Status page on its own domain.** A page can be served on a hostname such as `status.example.com`, published by an
  installed plugin that declares the new `hostname-provider` capability (the Ingress and TLS plugin does, with a route
  to McHarbor's own container and its usual HTTPS). On that hostname McHarbor serves only the page: `/` redirects to
  `/status/<address>`, and any other path, including the API, answers the public 404; an unpublished page answers 404
  everywhere. With no provider installed the field is disabled and says why. Set it from **Domain** on the page row or
  with `mcharbor status-page domain set|clear`; it needs `status_pages.manage` plus the provider's own permission, and
  is audited at warning severity. Ingress must be installed on the environment McHarbor runs on. Migration 147.
  **Check DNS** in the dialog resolves the name first and warns, without blocking, when it does not resolve or points
  at a private address. Ingress marks the routes it creates for a hostname, and releasing a domain removes only
  those, never a route made by hand.
- **Ingress and TLS plugin (`addon-ingress`).** A Caddy ingress controller per environment with routes, automatic
  certificates, port checks and expiry tracking, and the hostname provider for status pages. The `mcharbor ingress` commands list, add and delete routes, list certificates and reload the controller.
- **Podman environments (compatibility mode).** An environment now has a runtime, detected from the daemon when you
  test the connection, or set to `podman` when created. A Podman environment resolves its local socket from the
  rootful and rootless Podman paths, shows a Podman badge, and disables what Podman cannot do: the Swarm section and
  Builder cache prune say why. `mcharbor env list` and `env get` show the runtime. The `podman` option that the
  connection-type error message promised but never accepted is removed from the message. Pods and quadlets come with
  the `addon-podman` plugin (below). Migration 146.
- **Podman follow-ups.** The create and edit environment dialogs have a Container runtime selector (Auto-detect, Docker,
  Podman); an agent environment now reports its runtime each time the agent connects, with no Test connection; a stack
  operation on a Podman environment is refused with an actionable message when `docker compose` is unavailable on the
  McHarbor host; and the Reporting environment inventory names the engine and whether it is rootless. Verified against
  Podman 6.2.1.
- **MCP server.** Outside agents (Claude Code, IDEs) can use McHarbor's AI tool catalogue over the Model Context
  Protocol at `POST /api/mcp`, with an API key only, never a browser session. It is off until you switch it on under
  Settings → AI → MCP and needs `ai_assistant.mcp`; every tool still checks its own permission and
  `tools/list` shows only what the key may call. Read tools run directly; tools that change something are held as
  actions that a signed-in person approves or denies on the same page. Calls are rate-limited per key and audited.
  `mcharbor mcp config` prints the client setup and `mcharbor mcp status` reads the switch; switching the endpoint
  and deciding held actions are done in the browser only, because those routes refuse every API key and the CLI
  signs in with one.
- **Explain with AI.** Failed rows and container state badges get an **Explain** action that sends bounded, redacted
  evidence to the default AI connection and shows a summary with the evidence it cited and gated suggestions.
  `mcharbor explain container`.
- **Convert a running container to Compose.** A container's row action previews the Compose file McHarbor would
  generate from its inspect data, with notes on what it could not carry over, and adopts it as a managed stack.
  `mcharbor container to-compose`.
- **Service links.** The `mcharbor.url`, `mcharbor.urls` and `mcharbor.url.<name>` labels (and `homepage.href`) put
  an Open button on container and stack rows and cards, an Apps group in Ctrl+K, and a My apps dashboard widget.
  `mcharbor links list`.
- **Site map widget.** Give an environment a location (latitude, longitude, label) and the Site map dashboard widget
  shows every environment on a self-hosted world map, coloured by health, with the unplaced ones listed beneath.
  Migration 142.
- **Virtual machine load balancing.** The Virtual Machines plugin recommends moves between hosts, applies them after
  approval or automatically inside a window, honours affinity and anti-affinity rules, names a target storage pool per
  host, and does not propose a move to a host that lacks a bridge the VM uses. Needs `compute.balance.view` and
  `compute.balance.manage`; the plugin also declares a `maintenance-drain` for VMs. `mcharbor kvm balance`.
  A group can map bridge names (for every host or per target host), so a VM can move to a host whose bridge is named
  differently; macvlan network cards are listed as not checked on the target. Groups are managed from the CLI too:
  `mcharbor kvm balance group create|update|delete`, with `--pool host=pool` and `--bridge-map host:src=dst`.
- **System containers from OCI images.** The System Containers plugin creates a container from any registry image:
  McHarbor pulls it with a registry credential held in the vault, unpacks the layers on the agent with whiteout,
  traversal, symlink and extended-attribute guards, and maps ENTRYPOINT, CMD, environment, working directory and
  user to an init. `mcharbor lxc container create --from-oci --registry-secret`.
- **Reports cover the new areas.** The Reporting plugin gains build runs, SBOM package counts, write-back and
  configuration-sync runs, maintenance windows, status-page uptime and stack Git backups in its delivery,
  availability, recovery and drift reports.
- **Install McHarbor as an app, acknowledge from a notification, and launch saved instances.** An install guide with a
  QR code and an Install button on Android, an Acknowledge action on alert push notifications
  (`POST /api/alerts/{id}/acknowledge`, `alerts.manage`; `mcharbor alert ack`) and an Instances page that remembers
  the McHarbor servers you use.
- **Disk capacity per mount.** Every real mount is sampled on its own and projected by `capacity_days`; a mount on the
  same disk as the root filesystem is not counted twice, and a mount unseen for 24 hours drops out. The capacity
  report gains a "Mounted filesystem" row. Needs an agent from this release for mounts beyond the root.
- **Update webhooks can be scoped.** Limit a webhook to chosen update policies and environments with the scope button on each webhook row
  under Settings → Updates → Containers (`PUT /api/updates/webhooks/{webhookId}/scope`, `updates.manage`;
  `mcharbor container updates webhook create --policy --env-scope` and `webhook scope`). Migration 157.
- **Stack Git backup plans for one environment.** A plan can be created for a single environment under Settings →
  System → Configuration as code. It exports only that environment's stacks, its scope cannot be changed afterwards,
  a role holding the backup and restore keys on that environment manages it, and a scheduled run re-checks the
  owner. `mcharbor backup stack-git list` shows an ENVIRONMENT column. Migration 158.
- **Build history shows SBOM and redeploy outcomes.** The history dialog and `mcharbor build history` list the SBOM
  stored for a run and each stack redeploy with its result; the reporting `int_build_runs` source gains `sbom_id`,
  `sbom_status` and `redeploys`. A definition now stores its creator's user id (migration 161); when that user is
  deleted or deactivated, the redeploy is skipped with the outcome `creator_unavailable` instead of running as nobody.
- **VM balancing: macvlan check, approval and history.** The agent reports which links a macvlan interface can stack
  on, so a move to a host without that link is no longer proposed (an older agent keeps the "not checked" note). A
  balancing group can set **Require approval**: applying moves, and each automatic run, waits in Security → Approvals
  until someone other than the requester decides. This uses the new `approval-source` plugin capability, which the
  host approvals queue polls (migration 165, Virtual Machines plugin migration 0014). The Reporting plugin gains a
  `kvm-balance-history` report type. Needs `compute.balance.manage`. Terraform gains `mcharbor_vm_balancing_group`.
- **Compliance from the CLI.** `mcharbor compliance run --wait` polls the run until it finishes and exits non-zero
  when it fails; `mcharbor compliance results` prints one row per control with its status and reasons.
- **High availability follows a moved agent.** When an agent's lease moves to another node, a browser terminal session
  ends with its own close reason (code 4010) and reopens against the new owner instead of hanging. Agent
  self-update and **Test transfer** now reach agents held by another node through the signed node-to-node endpoint.
- **Environment Public host.** An environment has an optional **Public host** (a host name or IP with an optional
  port, no scheme or path; `environments.manage`). `{{host}}` in service links resolves to it before the browser's
  host, in the interface and in `mcharbor links list`; the Ingress plugin's links now group under their container.
  Migration 159.
- **Signed agent image digest.** The stable release path records the pushed agent image digest in `image.txt` and
  lists it in the signed `SHA256SUMS`; the host pulls the agent image by that digest. A release without one falls
  back to the default repository tag and logs a warning once. `build-agent.sh --image` and the `agent_image_digest`
  input of `catalog.yml` supply it.
- **Modular core (internal).** Operators notice nothing. For contributors: modules now meet the core through typed
  contracts in `core/contracts`, hooks replace feature fields and setters, modules own their permissions, error
  codes and migrations, the frontend `PERM` map is generated from the backend catalog, and each frontend module
  declares itself with `defineModule`. Core packages that plugins link changed, so every installed plugin is
  repaired from the catalog on the next host boot (see Action required).

- **Plugin SBOMs, checked by your host.** Every plugin release the catalog builds now carries an SPDX SBOM beside
  its package: the Go modules inside the plugin and the npm packages behind its interface, with the package's SHA-256
  written into the document and a signature of its own. The Store shows "Verified by your McHarbor host" on a release
  whose SBOM this host checked itself, and a warning shield when the check failed. `mcharbor plugin sbom <slug>
  [--version V] [--verify]` prints the host's verdict and the dependency list, and `--verify` exits 1 unless the
  host verified it. Releases published before this build have no SBOM until their next build, and an SBOM never
  blocks an install or an update. Needs `plugins.view`.
- **A banner when this host refuses the official plugin catalog.** The Plugin Store names each catalog source the
  host refused (expired signature, older copy offered, unknown signing key, unreadable trust list, missing signature
  file, index that does not match its signature), shows the server's own explanation, and says which earlier copy
  it is still using. `mcharbor plugin catalog trust` prints the same state per source. The source address in that
  state is returned only to a caller who also holds `settings.view`.
- **Approvals can hold plugin actions.** The approval gate now covers routes a plugin declares, not only host routes.
  A rule's category can be `plugin:<permission key>`, such as the key a plugin's delete action requires; the rule
  builder under Security → Approvals lists each installed plugin's actions with the plugin's own description, and the
  server refuses a key no installed plugin declares (400, reason `unknown_plugin_permission`). Whether the requester
  may run the action is checked at hold time with the same decision the plugin route's own gate makes.
  `mcharbor approvals categories` and `mcharbor approvals rules list|create|delete` script the rules (`approvals.view`,
  `approvals.manage`).
- **Consoles and log follow survive a moved agent.** When an agent's lease moves to another node, virtual machine
  (VNC, serial, SPICE) and system container consoles close with code 4010 and reopen on their own, as the
  terminal does. A container log follow on an agent environment keeps retrying for up to two minutes and resumes from
  the last line it showed, instead of ending silently.
- **Builds store an SPDX SBOM beside the CycloneDX one.** After a push, the builder environment runs Syft
  (`anchore/syft` v1.57.2, pinned by digest) on a saved copy of the image, with no network and no capabilities, and
  stores the SPDX 2.3 document with the image's other SBOMs. The run records `spdxSbomId` / `spdxSbomError`, the
  build history offers **Download CycloneDX** and **Download SPDX**, and `mcharbor build history` gains an SPDX
  column. The first run pulls the Syft image on the builder; an air-gapped builder needs it pre-pulled. A failed SPDX
  run is recorded and never fails the build. Module migration `builds/170` adds two columns. The Reporting plugin's
  build-run rows (ad-hoc studio, change delivery, Builds facet) carry `spdx_id` and `spdx_status` (`generated`,
  `failed` or `none`) beside the CycloneDX columns; the error text is never included. This needs the rebuilt
  `addon-reporting` plugin.
- **Freshservice channel.** The new `comm-freshservice` plugin (2026.12.01) opens, notes and resolves Freshservice
  incident tickets from alerts through API v2 with an agent API key. Tickets are tagged `mcharbor` plus a per-alert
  token (or a custom ticket field), and a failed duplicate search never creates a ticket. Status comes back through a
  Workflow Automator Trigger Webhook or polling that backs off when the account-wide rate limit runs low. Needs the
  `channels.use_comm_freshservice` permission and McHarbor 2026.12.01 or newer; set up under Settings → Integrations →
  Communications.
- **OpenText Service Management channel.** The new `comm-opentext-sm` plugin (2026.12.01) opens, comments on and
  resolves OpenText Service Management (SMAX) incidents from alerts through the Case Exchange REST API as an
  integration user. A hashed `ExternalId` lookback keeps a retry from creating a second incident, a 200 response with
  `completion_status` `FAILED` is reported with the vendor's message, and status comes back by polling or an
  Integration Studio rule with a static secret header (OpenText cannot sign webhooks). A tenant administrator must
  create the integration user and an External System whose Authorized User it is. Needs the
  `channels.use_comm_opentext_sm` permission and McHarbor 2026.12.01 or newer; set up under Settings → Integrations →
  Communications.
- **Jira Service Management channel.** The new `comm-jira-service-management` plugin (2026.12.01) raises, comments
  on and resolves Jira Service Management requests from alerts, on Cloud (email and API token) and Data Center
  (personal access token). A channel runs in `request` mode (service desk request found again by a label and a token in
  the summary) or, on Cloud only, in `alerts` mode (JSM Operations alerts, deduplicated by alias). Status comes back by
  polling or a signed admin webhook. Needs the `channels.use_comm_jira_service_management` permission; set up under
  Settings → Integrations → Communications.
- **ServiceNow channel.** The new `comm-servicenow` plugin (2026.12.01) opens, notes and resolves ServiceNow incidents
  through the Table API (`incident` mode), or sends Event Management events (`event` mode, needs an ITOM licence).
  Authentication is a basic integration user or OAuth client credentials. A hashed `correlation_id` keeps a retry from
  creating a second incident, and a resolve sends the `close_code` your instance requires. Status comes back through
  a Business Rule or polling. Needs `channels.use_comm_servicenow`.
- **TOPdesk channel.** The new `comm-topdesk` plugin (2026.12.01) opens, notes and closes TOPdesk incidents through the
  operator Incident Management API with an API account and application token. A hashed `externalNumber` keeps a retry
  from creating a second incident; status is read back after an action-sequence call or by polling. Needs
  `channels.use_comm_topdesk`.
- **Multi-platform image builds.** A build definition may now list up to eight target platforms (for example
  `linux/amd64,linux/arm64`). Two or more build one manifest list with `docker buildx` and must be pushed. The builder
  must be the McHarbor host with `docker buildx` (the McHarbor image now includes `docker-buildx-plugin`) or a native or
  container agent built from this release, build 202612041711 or later; otherwise the save is refused and says why.
  The build editor has a platform selector, `mcharbor build set <id> --platforms linux/amd64,linux/arm64` sets the
  list, and `mcharbor build list` shows a PLATFORMS column. Logins for the base images in the Dockerfile's `FROM`
  lines are offered to the builder only when the definition's creator holds `registry.view` globally, with no
  deny. Single-platform builds are unchanged. In an active/active cluster the agent may fetch the build context from
  any node: the one-time token lives in the shared database (migration `builds/171_build_context_transfers.sql`) and a
  node that did not start the run streams the context from the one that did over a signed node-to-node hop. A relay
  that fails partway fails the run; start it again.
- **System containers pull private images with a stored registry login.** In the LXC create dialog, **Stored registry
  login** lists the registries under Settings → Registries; the host resolves the login for the pull and the browser
  never sees the password. It needs `registry.view`, not `secrets.reveal`, and the registry must serve the image's
  host. Each use is audited as `registry.credentials.use`. The container page gains **New container from this image**,
  which opens the create dialog filled in from that container and leaves the original alone. The plugin's CLI create
  command takes `--registry-id`. The vault-secret route is unchanged.
- **Podman pods, Kubernetes YAML and Quadlets.** The new `addon-podman` plugin (2026.12.02) lists, inspects, starts,
  stops, restarts, pauses, kills and removes pods on Podman environments, plays and tears down Kubernetes YAML, and
  generates YAML from a running pod. New keys: `podman.pods.view`, `podman.pods.manage`, `podman.pods.delete`,
  `podman.kube.manage`, `podman.kube.delete`, `podman.quadlets.manage`. It reaches Podman over a socket, TCP, or an
  agent: an agent environment needs an agent at build 202612041917 or later that reports `podman_socket`, so update
  the native agent by hand. The **Quadlets** tab lists, edits, removes, starts and stops `.container`, `.pod` and
  `.kube` unit files on an agent host. It needs a native agent on a systemd host and the same agent build, but not
  the Podman socket. A unit that reaches the host (host paths, privileged mode, host networking, extra commands or
  dependencies on other units) needs a global `host_self.manage` grant, a unit named after a critical host service
  (`sshd`, `dbus`, `systemd-*`, `mcharbor*`) is always refused, and every read of a unit is audited at warning
  because it can hold secrets. Anyone holding `podman.quadlets.manage` on an environment acts as root on that
  agent host, so grant it like host administration. Playing YAML that mounts a host path, runs privileged or shares
  the host's namespaces needs a global `host_self.manage` grant (403 `podman.host_access_required`, audited), and
  generated YAML hides environment values, Secrets and ConfigMaps from a user without `containers.manage`. The
  plugin has no CLI commands yet.

### Changed

- **Dependencies updated.** Backend: AWS SDK for Go v2 1.49.0 (S3 1.117.1), `go-sql-driver/mysql` 1.11.0 and
  `modernc.org/sqlite` 1.64.0; these reach packages plugins link, so every plugin is rebuilt for this release. Agent:
  runc 1.6.0, `opencontainers/cgroups` 0.1.2, `go-systemd` 22.8.0, `godbus/dbus` 5.2.4, `klauspost/compress` 1.20.5,
  `ulikunitz/xz` 0.5.18. CLI: bubbletea 1.3.11, `oapi-codegen/runtime` 1.9.1. Frontend: i18next 27, react-i18next 18,
  Preline 5.1.0, Tabler icons 3.55.0, react-grid-layout 2.4.0, Recharts 3.11.3; build tooling Vite+ 1.8.0, Vitest 5.1.1,
  jsdom 31. The Alpine stages of the images move to Alpine 3.24, and the release workflows to the current GitHub
  Actions, with cosign kept on v2.6.2 so image and checksum signatures verify exactly as documented.
- **Stack operations on an agent environment check for Compose first.** If the agent reports that it has no
  `docker compose`, the operation is refused with `err.stack.agent_compose_cli_missing` instead of failing partway.
  An agent too old to report it is not checked. A nightly Podman compatibility workflow (`podman-compat.yml`) now
  runs the Podman proof tests in CI; it changes nothing for operators.
- **Git fetches through a proxy resolve once and tunnel to the checked address.** `HTTP(S)_PROXY` still works for Git
  over http and https: McHarbor resolves the Git host once, refuses a loopback, link-local or metadata address, and
  sends the proxy a CONNECT to that literal address, so a changing DNS answer cannot redirect it. The proxy's own
  address is checked too (loopback and private proxies are allowed; metadata and link-local are not, unless listed in
  `MCHARBOR_GIT_EGRESS_ALLOW`). A SOCKS proxy is refused (see Breaking changes). If a fetch that worked through a
  proxy now fails with a refused destination, check the proxy's address against that list.
- **Update webhook ledger.** A replayed delivery is detected by the digest of its signed material, not by a sender
  header.
- **Webhook scopes are pruned.** Deleting an update policy removes it from every webhook scope, and an environment
  that is deleted or merged is dropped from, or rewritten to its target in, each scope. A scope that would be left
  empty keeps its dead id and matches nothing; it never widens to every policy or environment.
- **Permission buttons read the environment.** `GET /api/auth/me/permissions` gains an `environments` map (what the
  caller holds beyond the global grant, per environment), and the Stack Git backup actions are enabled for a role
  granted on that plan's environment, not only for a global grant. The route gates are unchanged.
- **Cluster nodes share limits.** A node closes a relay link to a remote agent after 10 minutes idle, holds at most
  256 such links and serves at most 1,024 relays for other nodes. The route a transfer learned is kept per
  environment, so a reopened link reuses it. The automatic agent update sweep records its attempts in the shared
  database, so two nodes do not ask the same agent to update at once; if that record cannot be written the sweep
  skips the agent.
- **A status-page change reaches every cluster node at once.** The node that sets or clears a custom hostname, or
  publishes, withdraws, edits or deletes a page, now tells the other nodes over the signed node-to-node link
  (`POST /api/internal/node/cluster-event`), and they drop their hostname table and rendered pages straight away
  instead of serving the old binding for up to 15 seconds. A node that cannot be reached still catches up when its
  15 seconds run out. Nothing to configure; a single node behaves as before.
- **Every API response carries `version`.** The response envelope gains `"version": 1`; clients that ignore unknown
  fields are unaffected. The CLI prints the server's `detail` and the request id on stderr when a command fails.

### Security

- **Known vulnerabilities in the images and bundled tools fixed.** The production image upgrades its Debian packages
  at build (libpam, libzstd, zlib) and the agent image its Alpine packages (busybox `ssl_client`, libcrypto3 and
  libssl3). The bundled scanners move to Trivy 0.77.0 and Grype 0.122.1 (containerd, go-jose, `golang.org/x/net` and Go
  standard library findings). The backend, agent and CLI build with `golang.org/x/net` v0.63.0, and the agent with a
  `klauspost/compress` past GO-2026-6865. Release checks run govulncheck v1.10.0, which reads Go 1.27 sources.
- **The policy editor cannot grant what its author does not hold.** Creating, editing, enabling or deleting an ABAC
  policy now applies the rule a configuration import already applied: the author must hold, globally, every
  permission the change grants or guards. Otherwise the change is refused with 403
  `err.rbac.policy_grant_not_held`, naming the missing key, and nothing is written. A policy administrator who relied
  on the editor to hand out keys they lack now needs those keys, or an administrator who holds them.
- **An unattended configuration apply treats request attributes as unknown.** With no request behind it, a policy
  that reads `request.*` (an IP allow-list, for example) now fails closed for the Git source's owner: a deny applies
  and is audited as `abac.denied` with `request=unknown`, and an allow never grants. A deny that guards
  `config_sync.manage` turns the commit into *Needs review*; one that guards a step's key leaves that step unapplied.
- **Build webhooks refuse a replayed delivery** (by delivery id and signed-body hash, 24 h window; 409
  `err.build.webhook_replay`).
- **Forge API calls follow the Git egress rules**: pull-request, merge, probe and comment calls refuse loopback and
  metadata addresses, connect to the address they checked even through a proxy, and refuse cross-host redirects.
- **Agent release images**: a release without a signed image digest is no longer pulled from a non-default image
  repository, and the settings audit entry records the repository and platforms.
- **Compliance counts** no longer count service principals as local, MFA or external users.
- **Plugin refusals have their own codes** (`err.plugin.requires_newer_host`, `err.plugin.prerelease_not_enabled`,
  `err.plugin.reconcile_failed`, `err.forbidden_cross_site`).
- **Builds:** vault secrets in a build need `secrets.reveal`, resolve at environment scope only and are redacted from
  the log; the list of builds and builders shows only environments where you hold `builds.view`; the in-memory log
  keeps a bounded tail.
- **Write-back:** files are written through a rooted directory handle after every path component is checked, so a
  repository that links a directory to somewhere else cannot make McHarbor write outside its clone; a conflict
  response masks credentials in the Compose it returns.
- **Git egress:** loopback, link-local and metadata addresses are refused at dial time, redirects included, for
  builds, GitOps and write-back.
- **Git over SSH:** an SSH Git host gets the same egress rules, checked on the address McHarbor then dials, and an SSH
  URL with an option-like host, user or path (`-…`, `ext::`, `--upload-pack`) is refused. An SSH Git session without
  an operator-pinned host key is refused everywhere, so a build from an SSH URL no longer falls back to an SSH agent
  or `~/.ssh/known_hosts`. Updating a repository without resending its credential no longer replaces the stored
  credential with the masked placeholder.
- **MCP:** a key cannot approve its own actions, an approval is re-checked against the proposing key and the
  environment it was scoped to, approval executes once, and a revoked key's held actions are refused.
- **LXC from OCI:** the plugin needs `secrets.reveal`; the agent sends credentials only to the registry host of the
  reference, follows only https redirects, allows a fixed set of extended attributes, rewrites file capabilities,
  refuses sparse files, caps layer members and unpacked size, and creates the container directory with mode 0700.
- **Status pages:** an item needs view access to its environment, the rate-limit key for IPv6 clients is the /64,
  responses are `no-store`, and publishing is audited.
- **Vault in virtual machines:** cloud-init secrets need `secrets.reveal`, and a missing RBAC handle refuses the
  request.
- **Backup archives:** new encrypted backups use an authenticated format (v2) that refuses a reordered, missing,
  repeated or cut-off chunk and an edited header; backups written by earlier builds still restore.
- **The official plugin catalog can be verified against a signed trust list.** The catalog index is covered by signed
  metadata (a root that lists the keys, a snapshot of the index and a timestamp that expires after 30 days), and a
  host refuses an index that is expired, older than one it already accepted, signed by an unlisted key or different
  from what was signed. It keeps its last accepted copy, installed plugins keep running, and installs and updates
  from the catalog pause until a fresh copy is published. This is hardened, not a guarantee against every
  catalog compromise. Verification is active only in a host build that carries a pinned root (`catalog.sh pin`);
  until the publisher pins one, a host accepts the catalog as before. Local and third-party catalog sources keep
  the existing package-signature check and are shown as unverified.
- **Publishing the plugin catalog is checked before it is signed (publishers only).** `pluginsigner -guard-publish`
  refuses to sign an index whose unchanged entries differ from the last signed copy, or whose rebuilt entries go
  backwards in version or fail their tarball checksum or release signature. A catalog's trust metadata is also
  rejected when its index bytes, expiry or version order do not match. This changes nothing for operators.
- **Release builds need a pinned catalog root.** The Release workflow fails until a root is pinned, unless it is run
  with `allow_unpinned` (or the repository variable `CATALOG_ALLOW_UNPINNED` is `true`). This is a CI step, not a
  change to a running McHarbor.
- **Build signing and provenance.** Agent and plugin signing keys sit in the `agent-signing` and `plugin-signing`
  GitHub environments, the weekly catalog freshness signature in `catalog-timestamp`, and release artifacts carry
  build provenance attestations. The release workflow is read-only by default and installs npm packages without
  running their scripts on pull requests.
- **The official plugin catalog is now published signed.** The first signed publish carries root 1, an index
  snapshot and a timestamp that expires after 30 days, and this build pins that root, so the host verifies the catalog
  as described above. The root signing key is held offline, outside the repository.
- **A deny wins a tie.** Policies are evaluated by priority, then deny before allow at equal priority, then name.
  A policy whose resource type or action had stray whitespace could silently stop denying; those fields are now trimmed
  before they are stored. If an action that used to pass is now refused, look for an allow and a deny at
  the same priority and raise the allow's priority deliberately.
- **Unattended runs obey deny policies.** Runbook steps, scheduled GitOps backups, build redeploys and configuration
  apply now go through the full authorizer as the user who owns them, so a deny policy on that user stops the run.
  Previously these checks skipped attribute policies.
- **Build contexts are unpacked inside a rooted directory on the agent.** A build context that links a directory to
  somewhere else, repeats a name, or lists an entry below a link can no longer write outside its work folder, and the
  host refuses such an archive before sending it. This ships with the agent build that adds multi-platform builds.
- **Quadlet writes are guarded before they reach the agent.** The Podman plugin refuses a unit it cannot read, one
  that reaches the host without `host_self.manage` (including a pod joined with `Pod=`, a `LogOpt` host path and
  dependencies on units it did not generate), and one that would replace an existing host service; the agent
  repeats the replacement check against systemd before it writes.
- **Syft runs constrained.** The SPDX step runs with 2 GiB of memory, 256 processes, a read-only root and a temporary
  folder, and its errors are redacted. A start-up sweep removes leftovers from a crashed run.
- **Cluster events are authenticated and bounded.** `POST /api/internal/node/cluster-event` accepts only the signed
  node-to-node request and refuses replays, edited bodies, other methods and oversized bodies.

### Fixed

- **The compute plugin no longer logs a warning about the image catalog's `index.json`.** `addon-compute` skips the
  staging index file when it reads a catalog folder.
- **A VM's `numaHostNodes` no longer locks the Features settings group.** In the `addon-kvm` plugin, a changed NUMA
  host-node list is now treated as a setting that applies at the next cold start, so the group is editable
  while the VM is stopped.

## [2026.11.03] - 2026-11-09

The backup temp folder can now be moved and cleans itself up. Update McHarbor before its plugins: every plugin is
rebuilt for this release and needs McHarbor 2026.11.03 or newer.

### Added

- **Configurable backup temp location.** Container backups and restores spool their work files in
  `<data directory>/backups/tmp` unless you set another folder under Backups → Settings, or with
  `MCHARBOR_BACKUP_TEMP_DIR`, which overrides the saved setting. A new folder must be absolute, outside system
  folders, the data directory and the local backup directory, not world-writable, and pass a write test. On a
  native install with `--no-run-as-root` a refused folder shows the exact `ReadWritePaths=` drop-in and `chown`
  to run. Changing the folder needs a global grant of `backups.manage` and is audited.
- **Temp cleanup.** Each backup and restore works in its own folder, removed when it ends, whatever the outcome.
  McHarbor sweeps the temp folder, its previous locations and leftover partial copies in local destinations at
  startup and every hour, removing McHarbor-named entries older than an hour that no running backup owns. "Clean
  up temp" in Backups → Settings shows the size and entry count first and removes every McHarbor entry when no
  backup is running; it needs a global grant of `backups.manage` and is audited.
- **`mcharbor backup temp status` and `mcharbor backup temp clean`** in the CLI, with the same permission.

### Changed

- **A new backup plan keeps no copy on this server.** "Keep a copy on this server" now starts off for a new plan,
  and a plan created through the API without the field gets off too. A manual one-off backup follows the same
  default. Existing plans keep the value they have. Restore and download fetch an archive back from a destination
  when the server has none, which needs the storage plugin that wrote it.
- **Backups build their archive in the backup temp folder.** The archive used to be written to
  `<data directory>/backups/containers` and copied to the destinations from there. It is now built in the run's
  own temp folder, and the temp folder needs room for the largest archive a run produces. It stays on the
  server only when the plan keeps a copy or a destination failed: in `<temp root>/mcharbor-archives` when a
  temp location is set, in `backups/containers` otherwise.
- **Backend and frontend dependencies updated** within their current major versions, among them chi 5.5,
  the Docker API 1.57 and client 0.6.3, the SQLite driver 1.63, pgx 5.13, OpenTelemetry 1.47, `golang.org/x/crypto`
  0.59, Radix, TanStack Query and React 19.3.1. Every plugin is rebuilt against them and moves to version
  2026.11.01. Update McHarbor first, then update the plugins from the Plugin Store: a 2026.10.01 plugin does not
  load on this build.
- The startup sweep of `.mcharbor-agent-backup-*` partials now waits an hour instead of ten minutes, and also
  removes `.mcharbor-backup-*` partials.
- The generic settings route refuses `backup_temp_dir` and `backup_temp_dir_retired`; only the backup temp route,
  which validates and audits, writes them.

### Fixed

- **Plugins that bring their own Go dependencies load on an updated host.** Packaging a plugin could downgrade a
  module the host only uses indirectly, so the Kubernetes plugin failed to load with "plugin was built with a
  different version of package golang.org/x/net/idna". The packager now keeps every module in the host's module
  graph at the host's version.
- **Kept backup archives follow the Backup temp location.** Once a temp location is set
  (`MCHARBOR_BACKUP_TEMP_DIR` or the setting), an archive kept on the server, whether the plan keeps a copy, a
  destination failed or you uploaded it, is stored in `<temp root>/mcharbor-archives/<run id>/mcharbor.tar`
  instead of `<data directory>/backups/containers`, so the data directory's disk no longer fills up. Archives
  kept before the change, or under an earlier temp location, stay where they are and still download, restore and
  delete. **Keep a copy on this server** is switched off once on every existing plan, because plans made before
  it defaulted to off had it on. Turn it back on for any plan whose server copy you want. A fetched-back copy is
  now read only when its folder is McHarbor's own with mode 0700.
- **Archives fetched back from a destination are staged safely in the backup temp folder.** A restore, browse,
  download or migration that fetches an archive from a destination now writes it into its own
  `mcharbor-fetch-<run id>` folder (mode 0700) under the backup temp location instead of `backups/containers`.
  A planted file or link at that name is replaced rather than followed, a leftover copy is reused only when it is
  a regular file of the recorded size, and the hourly sweep leaves the copy alone while it is being read.
- **The Containers page no longer crashes after you log in again.** Logging back in after an idle timeout or an
  expired session returns you to the page you were on. When that page was Containers, it failed with "Too many
  re-renders" (React error #301 in a production build), and reloading did not help. The same happened whenever
  the container list could not be loaded, for example while an environment's agent was disconnected. The page now
  loads and shows its own load-error banner in that case.
- **Large uploads into a container on a remote-agent environment work.** Uploading a file over 8 MiB into a
  container directory on an environment reached through the agent failed with HTTP 500, because McHarbor tried to
  hold the whole upload in memory instead of streaming it to the agent. It now streams. A failed upload now shows
  the server's own reason, with a Details action carrying the error code, HTTP status and request ID, instead of a
  bare status code. The fix is in a part of McHarbor every plugin links against, so every plugin is rebuilt again:
  update McHarbor before its plugins.
- **Backups stored on another disk no longer fill the system disk.** Every archive was also kept under
  `<data directory>/backups/containers` unless a plan turned that off, and nothing removed archives from one-off
  backups, failed runs or a run that died while writing. The hourly backup sweep now removes copies every
  destination holds from plans that do not keep one and from one-off runs, archives of failed or cancelled runs
  seven days after they ended (Retry upload then reports the archive gone), and run folders older than a day that
  no run refers to. Turn "Keep a copy on this server" off on existing plans to free their earlier copies.
- **The Processes tab no longer crashes for a container with nothing to list.** A container with an init system
  but no services, or with no processes Docker can list, sent an empty list as `null`, and the tab failed with
  "Cannot read properties of null (reading 'length')". McHarbor now returns empty lists, and the tab shows them as
  empty.

## [2026.11.02] - 2026-11-07

Test builds of McHarbor, agents and plugins can now be offered, through switches that are all off by default.
Update McHarbor before its plugins: every plugin is rebuilt for this release. A browser UI on another origin, or
a plain-http proxy that rewrites Host, also needs its origin in `ALLOWED_ORIGINS`.

### Breaking

- **Cross-site writes are refused on every route.** A `POST`, `PUT`, `PATCH` or `DELETE` that a browser marks as
  cross-site, or sends with a foreign `Origin`, now gets a 403. Clients that send neither header, such as the CLI,
  bearer tokens, agents and webhooks, are not affected, and the SAML assertion consumer stays open. Add the origin
  of a UI on a sibling host, or of a plain-http proxy that rewrites Host, to `ALLOWED_ORIGINS`.
- **Update McHarbor before its plugins.** All bundled plugins in the catalog are rebuilt for this code. An older
  McHarbor cannot load them and does not refuse them when it installs them, so do not update or repair a plugin on an
  older host. After the update, McHarbor repairs its installed plugins from the catalog on boot.

### Added

- **Prerelease channels for McHarbor, agents and plugins.** Test builds written with a `-` suffix, such as
  `2026.11.03-rc.1`, sort below their final version and are offered only through five switches that are all
  off on every install: **Include prereleases** and **Also install prereleases automatically** under
  **Settings → Updates → McHarbor**, **Include agent prereleases** and **Also update agents to prereleases
  automatically** under **Agents**, and **Offer plugin prereleases** in the Plugin Store header, with a
  per-plugin override in each plugin's details. They are read and saved with `GET` and `PUT
  /api/updates/channels` (a partial body, needing `updates.view` and `updates.manage`). On a prerelease host a
  manual update must name an explicit version, and you cannot go back to an older McHarbor afterwards.
- **A plugin or an agent can return from a prerelease to stable.** A plugin's **Return to stable** runs a
  read-only check first and refuses when the prerelease ran a database migration the stable build lacks
  (`plugins.manage`). An agent's return needs both `updates.manage` and `environments.manage` and pins the
  agent: no update reaches it, security updates included, until **Release pin**. The CLI gains `settings channels
  show|set`, `plugin channel`, `plugin return`, `agent return` and `agent unpin`.

### Changed

- **Plugins declare a minimum McHarbor version instead of the one release they were built for.**
  Catalog entries carry `min_mcharbor`, taken from the plugin's `mcharbor:` range, in place of
  `built_for`. A new McHarbor build or release no longer refuses or reinstalls a plugin whose build
  has not changed. A plugin must still be rebuilt when a package it links, a backend dependency or
  the Go toolchain changes; until then it shows as **Needs repair** with the load error.
- **Version order is one shared rule, and the plugin catalog is format v2.** Go, the CLI, the frontend and
  `catalog_entry.py` read the same cases, so a prerelease sorts below its final everywhere and `agentAtLeast`
  no longer reads `2026.11.03-rc.1` as `2026.11.0`. Catalog entries hold up to two versions, the newest stable
  first, and `versions[0]` no longer means what a host installs. A plugin floor in `mcharbor:` may carry a `-`
  suffix, so every plugin is rebuilt once. A guard test fails on a version comparator that is missing from
  `src/contracts/versionorder/sites.yaml`.

## [2026.11.01] - 2026-11-05

Catalogs and agent releases now come from GitHub, and VM and LXC backups stage their files in the
agent's data directory. Nothing breaks, but a host that may only reach www.mcharbor.eu now also
needs outbound HTTPS to `raw.githubusercontent.com`.

### Added

- **Native installs can update themselves.** On a `.deb`, `.rpm` or tarball install running as
  root, **Settings → Updates → McHarbor → Update now** and automatic installs download that kind's
  package from the GitHub release, check it against the release's `SHA256SUMS`, and install it from
  a transient systemd unit (`mcharbor-native-update-<timestamp>`), so the restart cannot interrupt
  it. The log stays in `<DATA_DIR>/updates/native/install.log`. A sandboxed install
  (`--no-run-as-root`), a host without `systemd-run` and Alpine still upgrade by hand. Only amd64
  packages are published.
- **A backup plan can skip keeping its own copy.** Container backup plans have a **Keep a copy on
  this server** switch, on by default. Off, the archive under `<DATA_DIR>/backups/containers/<run>/`
  is deleted once every destination holds it, which stops that folder from growing with every run.
  Restore, download and migration then fetch the archive back from a destination first, so they
  depend on that destination being reachable and take as long as the download. A run with a failed
  destination keeps its copy. Adds migration 135.

### Changed

- **A version bump no longer breaks plugins that link the agent package.** The bundled agent
  version is read from `VERSION` instead of a constant in `core/agent`, so moving to a new release
  stops changing that package's fingerprint. This one change needs a rebuilt plugin catalog.
- **Catalogs come from the McHarbor-Catalog repository.** The default agent release source, the
  built-in **McHarbor Apps** and **McHarbor Plugins** catalogs and the compute plugin's **McHarbor VM
  Images** catalog read
  `https://raw.githubusercontent.com/therealmcsparrow/McHarbor-Catalog/main/{Agents,Apps,Plugins,Images}/`
  instead of `https://www.mcharbor.eu/catalog/…`. The built-in app and plugin catalog rows are
  repaired on the first start. A saved agent release source that names the old mcharbor.eu agent
  catalog, in any form, is read as the new address, so Settings → Updates → Agent releases needs no
  edit. Plugin download links point at the same repository; installed plugins are not reinstalled.
  The VM image catalog follows once the compute plugin is updated.
- **VM and LXC backups stage in the agent's data directory.** A backup now copies disks and
  archives into `<MCHARBOR_DATA_DIR>/backups/tmp/vm` and `…/ct` on the agent's host
  (`/var/lib/mcharbor-agent/backups/tmp/` by default), and a restore downloads into a `restore-<run>`
  folder there, instead of `.backups` under `/var/lib/mcharbor/compute/{vm,ct}`. That disk needs room
  for a full copy of the largest disk being backed up. When it is not the disk the VM's storage is
  on, a restore copies the rebuilt disk into place instead of moving it, which takes longer. Takes
  effect once the agent is updated to 2026.11.01; the old `.backups` folders are left behind and can
  be deleted.

### Fixed

- **AI provider plugins report what the provider said.** A refused request now logs and shows
  the provider's own explanation instead of only a status or a generic sentence, in every provider
  plugin. Authentication failures stay a plain "authentication failed", because a provider can echo
  part of the key. MiniMax and Ollama now also name a rate limit as one, so the host answers with
  its own rate-limit message. This needs each plugin's new build from the catalog.
- **A URL can no longer be saved as the agent image repository.** It made every release's image
  download fail with `invalid reference format`. Saving one is now refused, and one already saved
  goes back to `ghcr.io/therealmcsparrow/mcharbor-agent`, so pull an affected release again.
- **The AI assistant chat no longer sends tool names Anthropic refuses.** Chat failed with a 500 on
  every message while the connection check and an incident's **Explain this** worked, because
  Anthropic refused the assistant's dotted tool names. Tools now go out as `containers__list`, and audit entries and
  pending actions keep the registered name.
- **Plugins only ask for repair when they fail to load.** A new McHarbor release no longer marks a
  working plugin as "Needs repair" or switches it off because the catalog has no build for that
  release yet. The state now comes from the plugin load at startup, and clears by itself on hosts
  already showing it. A plugin that really fails to load shows the load error instead.
- **An LXC incremental backup survives a backup folder on another disk.** The run's copy of the
  incremental listing is written beside the listing instead of in the backup folder, so recording
  it never crosses filesystems, and a failed run no longer leaves it behind.

## [2026.10.02] - 2026-10-22

A patch over 2026.10.01. Nothing breaks and no setting needs to change. Agent hosts that cannot
report host stats show **No disk data** until they are updated to the 2026.10.02 agent.

### Added

- **Host filesystem status.** `GET /api/metrics/host/fs?env=` (`host.view`) returns the disk
  reading of an environment's host, its state, and the warning and critical thresholds in use.

### Fixed

- **A full disk is detected.** Disk alerts read the filesystem under the host without asking
  Docker, so a full disk is no longer invisible. Three default rules are created on first start:
  a warning at 85% for five minutes, a critical at 95% at once, and **Host disk data missing**
  when there is no usable reading for ten minutes. They reach the in-app inbox and push, and every
  enabled channel is attached at minimum severity Critical. Each default is created once, so a
  rule you delete stays deleted. Find them under Settings → Monitoring → Alerts.
- **A critical alert is sent once while the disk is full.** A firing alert is delivered before its
  state is saved, and the state is held in memory. Before, an alert whose state could not be
  saved was sent again on every evaluation, or never fired at all.
- **A disk nobody can read is shown as unknown.** The environment card, the environments table,
  and the Host tab show a grey **No disk data** line instead of a bar; the dashboard counts the
  hosts without disk data. A disk McHarbor cannot read on that kind of connection reads **Not
  monitored**. A bar is never green without a reading.
- **An agent host reports its own disk.** The host filesystem of an agent environment is read
  through the agent. It could show McHarbor's own disk.
- **A filesystem already past its red line is reported.** The days-until-full forecast reports 0,
  not nothing.
- **Docker disk alerts work when the driver reports no capacity.** The host filesystem's total is
  used instead, and the alert context says which source was used.
- **Temporary archives are cleaned up.** The agent removes its own orphaned archives older than ten
  minutes from the OS temporary directory when it starts, from the 2026.10.02 build. McHarbor does
  the same for backup archives in its backup folder.

## [2026.10.01] - 2026-10-21

This compares McHarbor 2026.10.01 with the 2.0.8 release of 2026-07-26. It lists what an
operator coming from 2.0.8 gets, loses or must act on. Fixes to features that did not exist in
2.0.8 are part of those features here, not separate entries.

### Breaking

- **Kubernetes clusters refuse a kubeconfig that runs a program or reads a host file.** A
  kubeconfig with an exec plugin, an auth provider, a token file, a client certificate or key
  file, a CA file, or a proxy URL is refused when you save it. A cluster stored that way shows
  **Credentials refused** and is not connected. Inline `-data` fields and static tokens still
  work. Convert each kubeconfig with `kubectl config view --minify --flatten --raw`, and replace
  any exec login with a token; the Kubernetes documentation has the steps. The change ships in
  the Kubernetes plugin, so update it from the Plugin Store.
- **Kubernetes addresses must answer as Kubernetes API servers.** Before McHarbor reads a
  cluster, it checks `/version`. An address that answers in any other way shows **Not a
  Kubernetes API**. Link-local and cloud-metadata addresses are refused and show **Cluster
  unreachable**. Loopback and private addresses still work.

- **Kubernetes cluster connections ignore `HTTP_PROXY` and `HTTPS_PROXY`.** The address check
  runs on the connection McHarbor opens, and through a proxy it would only see the proxy. A
  setup that reaches a cluster only through a proxy shows **Cluster unreachable** until the
  McHarbor host has a direct route to the API server. The change ships in the Kubernetes
  plugin, so update it from the Plugin Store.
- **Catalog indexes are no longer read from loopback.** An App Store catalog, a plugin catalog
  or a plugin icon served from `localhost` or `127.0.0.1` is refused, and so is **Test
  catalog** against one. Serve the catalog on a LAN address or a hostname. Plugin tarball
  downloads and registry lookups still accept loopback.
- **A redirect from `https` to `http` is refused** when McHarbor fetches a catalog, a plugin, a
  compute image catalog or an image download. Publish the final `https` URL.
- **The SQL Query workflow node refuses table-valued functions.** `json_each`, `json_tree` and
  `pragma_*` functions in a `FROM` clause now end on the node's `error` port. The node reads
  only the five workflow tables; see the [utility nodes](.documentation/workflows/nodes/utility/README.md).
- **The LDAP plugin no longer accepts `ldapi://` URLs.** A directory reached over a Unix socket
  must be reached over `ldap://` or `ldaps://`. The change ships in the LDAP plugin; update it
  from the Plugin Store.
- **The agent refuses loopback image sources.** A compute image downloaded from a mirror on
  `127.0.0.1` fails; use the host's LAN address. This needs an agent built with the change.

### Added

#### Plugins

- **A plugin platform.** Plugins ship a Go backend, a React frontend, migrations, i18n bundles,
  dashboard widgets, workflow nodes, report types, alert sources and CLI commands, and hook into
  the sidebar, topbar, menus and page tabs. They are signed tarballs installed from the Plugin
  Store, which reads the McHarbor catalog or catalogs you add. 68 first-party plugins ship with
  this release.
- **A Plugin Store** with categories, plugin dependencies installed and removed automatically,
  an explicit consent step for unsigned plugins, **Update all**, and a listing of the nodes and
  widgets a plugin contributes before it is installed.
- **Plugins repair themselves after an upgrade.** The first boot of a new release reinstalls
  each plugin built for the release, keeping its configuration, enabled state and role grants.
  A plugin that cannot be fetched is disabled and marked **Needs repair** instead of failing
  the upgrade.
- **Plugins declare what host pages need from them** under `contributes.capabilities`: runbook
  steps, picker lists, search sources and palette actions, estate counts on environment cards,
  email channels, document export, lifecycle subjects and directory sign-in. Each surface
  disappears cleanly when its plugin is removed.
- **Plugin commands in the CLI.** Six roots (`kvm`, `lxc`, `compute`, `swarm`, `k8s`, `report`)
  reach every plugin object from a terminal, under the same confirmation rules and permission
  keys as the interface.

#### Compute: virtual machines and system containers

- **Three compute plugins.** Compute Foundation (`addon-compute`) owns storage pools (directory,
  ZFS, btrfs, LVM), host networks (bridged, NAT, external and macvlan), guest images and a
  per-host capability probe. Virtual Machines (`addon-kvm`) runs KVM guests and System
  Containers (`addon-lxc`) runs full-system LXC guests. The remote agent supervises them
  directly through QEMU/QMP, libcontainer, netlink and cgroup v2, with no libvirt or LXD in the
  path.
- **Virtual machines:**
  - **Consoles:** VNC and SPICE consoles, with SPICE display profiles and a `.vv` file for
    `remote-viewer`. Single-use console tickets, power controls beside the console, and guest
    resize to the window.
  - **Vault secrets in the create wizard:** the cloud-init password and SSH keys can be taken
    by name from the secret vault (`secrets.view` in the machine's environment, besides
    `vm.manage`), read on the server as the creating user. It is a one-time copy — cloud-init
    applies it on the first boot only — and the secret's usage list shows the machine as
    **Copied once**. Plugins reach the vault through a new `secrets.read` host handle.
  - **Snapshots, clones and templates:** snapshots shown as a tree, filesystem-consistent
    through the guest agent. Full and linked clones, and templates you create machines from.
  - **Hardware:** changes on a running machine (disks, discs, network interfaces, resizable
    memory, processor hotplug), plus hugepages, NUMA placement, per-disk I/O limits, host
    directory shares over virtiofs, a virtual security key, and PCI/USB passthrough.
  - **Migration:** cold and live migration between hosts.
  - **Imports and disk tools:** third-party disk imports that run on the host, and disk
    diagnostics through `qemu-img`.
  - **Backups:** scheduled, encrypted and incremental, with retention that never breaks a
    restore chain.
  - **Visibility:** a Logs tab, guest addresses and OS details from the guest agent, and a
    state of its own for a machine paused by a disk error or a guest panic. Metrics charts open
    with the last hour of stored samples.
- **System containers:**
  - **Day to day:** console and root shell, live statistics, and CPU, memory and process
    limits that apply without a restart.
  - **Copies:** snapshots and clones.
  - **Backups:** scheduled, encrypted and incremental, with recreation of a deleted container
    from its backup.
- **A compute host page** with Overview, Settings, Tests and Logs tabs, configurable storage
  locations per host, a catalog of 49 guest images with distribution logos and an
  operating-system filter.

#### Docker, stacks and environments

- **A secrets vault** (**Security → Secrets**). A value is stored once, encrypted, referenced
  as `${secret:NAME}` from stacks, containers and workflows, and substituted server-side. File
  mode delivers it as a read-only file under `/run/secrets` instead of an environment variable.
- **Containers:**
  - **Detail page:** a redesigned page with health and uptime graphs, GPU details and a
    configuration editor.
  - **Actions:** per-container **Recreate**, and a debug shell for distroless and scratch
    containers (`containers.debug_shell`).
  - **Devices and logs:** a host device picker for device mappings, and server-side log search
    with a timeline view.
- **Container backups:** a Backups overview page, a pause window, per-file restore and failure
  details on a failed run. Storage locations show their capacity.
- **An app catalog of more than 1,300 applications** with editable and remote trusted or untrusted catalogs
  and image-availability checks.
- **Agents:**
  - **Health and connection:** health and uptime history, and an Agent Log card. The agent
    pins McHarbor's root certificate (`MCHARBOR_PIN`) instead of skipping TLS verification, and
    the Environments list shows whether each agent's channel is encrypted.
  - **Offline buffering:** events, stats and logs are buffered while the agent is offline and
    replayed on reconnect.
  - **Stats:** the agent pushes its container stats in batches instead of being polled per
    container.
  - **Releases and installs:** an agent release store under **Settings → Updates → Agents**,
    and prerequisite checks and installs over SSH when you add an environment.
- **The host behind an environment:**
  - **Updates:** host OS updates with a schedule, streamed output and per-environment options
    (new packages, skip unavailable, remove unused).
  - **Services and logs:** systemd services management for native agents, and host log
    streaming.
  - **Details and editing:** the host's IP address is shown, and environments are editable
    after creation.
  - **Estate counts:** environment cards also show virtual machines, system containers and
    Swarm services.
- **McHarbor's own host** has its own keys (`host_self.view`, `host_self.manage`,
  `host_self.reboot`) and its own Host OS and Services pages under Settings.

#### Automation

- **Runbooks.** Ordered steps attached to an alert, a container, a stack, an environment or a
  plugin object. Each step is an instruction to tick off, a read-only diagnostic, or an action
  that runs under the operator's own permissions. Runs record who did what and where they
  stopped. Runbooks can run unattended as service principals, can be exported as JSON, PDF or
  Word, and can take steps that plugins contribute.
- **Drift detection in the reconciler.** It watches containers, stacks, whole environments and
  plugin objects (virtual machines, system containers, Swarm, Kubernetes). It can observe,
  propose a reviewable plan or enforce within limits, and can take its desired state from Git.
  A drift report page, a dashboard widget and a **Desired state drifted** alert condition
  follow it.
- **Incidents** gather the evidence around a failing container, virtual machine, system
  container, pod or service into one timeline. They come with an optional AI narrative that you
  enable per environment, and detectors for memory growth, nightly restarts and failures after a
  deploy. A refusal from a narrative that is switched off links to that environment's narration
  settings, and a settings dialog that fails to load shows the error with a retry.
- **ITSM ticketing.** Alerts open, update and resolve tickets through a durable outbox, and the
  ITSM's status flows back. Plugins cover PagerDuty, Alertmanager-compatible receivers, Zammad,
  GLPI, iTop, OTRS/Znuny/OTOBO and Request Tracker, with matching workflow nodes and a trigger.
- **GitOps:**
  - **Promotions:** a promotion deploys the promoted commit's compose file as a stack.
  - **Previews:** pull-request preview environments with a TTL, a concurrency cap and reliable
    teardown.
  - **Webhook secrets:** managed in the interface and in the CLI.
- **Workflows:**
  - **New nodes:** container backup, host exec, SSH, SQL, FTP, GraphQL, parsers, rate limit,
    try/catch, metric triggers, file watch, and send-communication through any channel plugin.
  - **Plugin pick lists:** a node can offer a pick list of a plugin's own objects.
- **Alerts:** plugin alert sources, failed-login alerts, message templates with a variable
  reference and live preview, and new conditions for capacity, drift, instance exports and API
  key age. Schedules can be edited instead of only created and deleted.

#### Observability and reporting

- **Prometheus metrics and OpenTelemetry tracing for McHarbor itself.** `GET /api/metrics`
  needs `metrics.scrape`, and a Grafana dashboard ships with it. Traces run through the agent to
  the Docker daemon, and there are database query and agent call timings.
- **Capacity forecasting and idle resources.** A dated forecast is given only when the data
  supports one, with a `capacity_days` alert condition.
- **Reporting (Reporting plugin).** A Report Studio with search, scheduled documents, and
  cross-platform facets (inventory, capacity, protection, health, exposure, cost) answered by
  Docker and each platform plugin. Built-in report types now cover incidents, drift, disaster
  recovery, HA, ITSM, approvals, secrets hygiene, workflows, webhooks, compliance and runbooks.
- **Dashboard:**
  - **Page head:** a live estate summary across every environment you may read.
  - **Widgets:** fleet health, needs attention, update queue, vulnerability summary, snapshot
    status, port map, restart tracker, storage breakdown, top consumers, container age and
    states, workload heatmap, alert summary, metric chart and more.
  - **Downloaded widgets:** signed widgets you install from a catalog.

#### Access, security and governance

- **Role-based access control.** A permission catalog, roles and role presets, environment,
  stack and owner scopes, temporary elevations with approval, and an impact preview before a
  role change. Denied controls render disabled and name the missing key.
- **Attribute-based policies** layered on roles, for host and plugin resources. The editor has
  a reference panel and a policy simulator.
- **Governance:**
  - **Approvals:** approval rules for destructive actions.
  - **Emergency access:** break-glass access, behind the account password.
  - **Visibility:** an **Effective access** view, plus role templates, API key rotation and bulk
    user actions.
- **A tamper-evident audit log.** Hash-chained, write-once, signed exports, a verify action,
  per-severity retention, a Denials tab and an AI actions tab. Rows keep the names of entities
  that were later deleted and record the API key and node that made each change.
- **Accounts:**
  - **Sign-in security:** rebuilt MFA, an option to require it, a password policy, idle logout,
    and password reset by email.
  - **Directories:** SCIM provisioning with a dry run, a setup wizard for identity providers,
    and LDAP sign-in from the login page.
- **API keys** carry their own permission list and can be created by approving
  `mcharbor login --device` in the browser.
- **Compliance:**
  - **Evidence:** a compliance report (JSON, Word, PDF), and compliance packs that give
    evidence against the CIS Docker Benchmark with SOC 2 and ISO 27001 mappings.
  - **Attestations:** signed-off review records (`compliance.attest`).
- **Support:** a redacted support bundle, diagnostics, a state inventory, a pre-upgrade check
  and a security posture panel under **Settings → System → About**.
- **Licensing:** a licence key with a banner. Nothing is ever switched off.

#### Data, backup and availability

- **Database backends beside SQLite:** PostgreSQL, MySQL/MariaDB and Microsoft SQL Server/Azure
  SQL. **Settings → System → Database** copies an install between backends, or to another file
  or server, and runs a database health check with safe remedies.
- **Instance backup and restore.** One encrypted `.mchx` file holds the whole control plane. It
  can be scheduled, copied to several storage locations and checked with restore rehearsals.
  Restore comes in three modes, and `mcharbor restore --local` works for an instance whose
  interface will not start.
- **High availability.** Active/passive with a database-held fence, a nodes page with
  **Make active**, **Drain** and **Resume**, and readiness checks. Active/active relays agent
  sessions between nodes. A shared plugin store, and `docker-compose.ha.yml` with secrets read
  from files.

#### CLI, packaging and integrations

- **`mcharbor`, a command-line client** that covers environments, agents, containers (`exec`,
  `logs -f`), images, volumes, networks, stacks, backups, GitOps, users, roles, policies,
  audit, plugins, apps, settings and support. It has fixed exit codes, table, JSON, YAML and TSV
  output, and a `tui`. It downloads from your McHarbor and is built into the agent binary.
- **Native Linux packages** (`.deb`, `.rpm`, tarball) running under systemd, beside the
  container.
- **Terraform** resources for workflows and plugins, data sources for the inventory, a Helm
  chart, Kubernetes manifests, reverse-proxy examples and SBOMs with cosign signatures in the
  release workflow.

#### Interface

- **An on-call view for phones** at `/oncall`, installable as an app, with Web Push
  notifications.
- **A command palette** that searches and acts across the host and installed plugins.
- **Table views saved per user:** columns, widths, alignment and named filters, with shipped
  default layouts and **Select all N matching**.
- **Custom branding** with four logo slots, theme plugins and packs, and Google Fonts.
- **Shared controls:** a shared dialog for a failed row's full error, a readable schedule
  builder for every schedule, and notification search and filters.
- **A rewritten documentation set** under `.documentation/`.
- **A What's new button** under **Settings → System → About** that reopens the release
  highlights.
- **Mounts in the container configuration editor.** Add, change and remove host-path, volume
  and tmpfs mounts, behind a warning that saving recreates the container and moves no data.
  The secret-files mount at `/run/secrets` is never editable, and is shown only to someone who
  reveals the container's values (`containers.manage`, audit-logged).
- **The Trivy and Grype plugins bring their own binary.** When none is on McHarbor's `PATH`
  (a native install), the plugin downloads a pinned release (Trivy 0.75.0, Grype 0.120.0) into
  its own install folder, refuses it unless its SHA-256 matches the pin, and the binary is
  removed with the plugin. This needs outbound access to `github.com` once per install; a
  binary already on `PATH` always wins.
- **A native install runs as root by default.** Any local storage path works without a
  systemd drop-in. `install.sh --no-run-as-root` (the same flag on the distribution wrappers,
  or `MCHARBOR_RUN_AS_ROOT=0` for a package) runs it as the `mcharbor` account inside a
  filesystem sandbox instead; a later install keeps that choice, and `--run-as-root` undoes
  it.
- **Install missing compute packages from the capability panel.** A missing QEMU, `qemu-img`,
  OVMF or `swtpm` row has an **Install** button (`compute.manage`) when the host's agent can
  install it: the agent picks the packages from its own table and runs `apt-get` or `dnf` as
  root, McHarbor sends only the row's name, and a failure shows the package manager's
  output. Needs the new agent build; also `mcharbor compute environment install`. The
  `addon-compute` and `addon-swarm` plugins must be updated with it.
- **Host logs sort and follow.** The environment's host log has **Newest first** / **Oldest
  first** and a **Live** switch that re-reads it every 5 seconds.
- **Exposed ports can be removed** in the configuration editor. A port the image declares, or
  one a port mapping uses, stays and says why.
- **A healthcheck can be tested before you save it.** **Test** in a container's healthcheck
  section runs the command once inside the running container, the way Docker does, and shows
  healthy or unhealthy with the exit code, the time it took and the output. It needs
  `containers.manage` and is recorded in exec history.

### Changed

- **The official VM image catalog moved to `https://www.mcharbor.eu/catalog/images/index.json`.**
  The "McHarbor VM Images" source under **Settings → Catalogs** follows on its own after the
  compute plugin is updated, and keeps its on or off setting. AlmaLinux 9 cloud images (x86_64
  and aarch64) join the catalog.
- **Breaking — capabilities moved into plugins.** Kubernetes, Docker Swarm, reporting, every
  external storage provider, every communication channel, every external identity provider,
  the vulnerability scanners, log forwarders, snapshot providers and AI providers are no longer
  in the core. Install the matching plugin from the Plugin Store to keep each one.
- **Breaking — removed.** Podman environments, blueprints (use the App Store and stack
  templates), the topbar help button and its help registry, the built-in storage providers and
  email-server settings, and seven routes nothing called.
- **Breaking — HTTPS by default.** A local certificate authority signs the server certificate
  on first boot, and the main listener serves TLS on `8735`; plain HTTP stays on `8705`. TLS 1.3
  is the default floor, and `TLS_MIN_VERSION=1.2` allows older clients.
- **Breaking — every mutating route needs a permission key,** and API keys carry an explicit
  permission list.
- **Breaking — McHarbor's own containers and host need `host_self.manage`.** Exec, terminals,
  file writes, lifecycle actions, recreate and remove on McHarbor's containers now need it.
  So do creating containers or stacks on McHarbor's environment with host-level access (host
  binds, the Docker socket, privileged options), and saving a workflow that acts on McHarbor's
  containers.
- **Breaking — credentials are masked unless revealed.** Container inspect, image inspect and
  history, stack compose text and env vars, and VM cloud-init return `••••••••` for
  credential-looking values. Revealing needs the `manage` key and is audited. Image export now
  needs `images.manage`.
- **Breaking — everyone is signed out once after upgrading,** because sessions are now stored
  hashed. API keys are unaffected.
- **Breaking — stack routes act on the stack's own environment,** whatever `?env=` says.
- **Breaking — compose runs no longer inherit McHarbor's environment.** They get an allow-list
  plus the stack's own variables.
- **Breaking — the Files tab protects McHarbor's data.** McHarbor's data directory, secrets and
  `/proc` need `system.manage`.
- **Breaking — forwarding headers count only from `MCHARBOR_TRUSTED_PROXY_CIDRS`.** Behind a
  reverse proxy, set it.
- **Breaking — exporting the audit log needs `audit.export`.**
- **Breaking — a fresh install needs a one-time setup token** from the McHarbor log
  (`docker logs mcharbor`, or `journalctl -u mcharbor` on a native install) before the first
  account can be created. The native installers print it when they finish.
- **Breaking — a licence seat is an active environment,** reached through an agent or directly.
  An agent environment used to cost two seats (the agent claimed its own on top of McHarbor's),
  and McHarbor itself counted as one more. Agents no longer run a licence check-in: a
  `MCHARBOR_LICENSE_KEY` set on an agent is ignored with a warning, and
  `MCHARBOR_LICENSE_SERVER` on an agent is gone. Updating an agent hands back the seat it held.
- **Breaking — agents install and update only from McHarbor,** never from GitHub or a registry
  directly.
- **Breaking — an unrecognised `MCHARBOR_DB_DRIVER` stops the start** instead of falling back
  to SQLite.
- **Breaking — the container image is Debian-based** (`debian:bookworm-slim`), and Alpine is
  not supported as a host.
- **No environment is created for you.** A fresh install starts with an empty Environments
  page instead of a detected `Local` environment.
- **Plugins come from the catalog, not the image.** The image shrinks from 3.4 GB to about
  760 MB.
- **Calendar versioning.** McHarbor, the agent and every plugin use `yyyy.MM.<sequential>`,
  with a separate `BUILD` stamp. The agent shares the app's version.
- **Environment metrics come from the host.** CPU and memory history is the host's own reading,
  and network and disk history is the host's total traffic and disk I/O over its physical
  interfaces and disks, in bytes per second. So the charts include virtual machines, Kubernetes
  and the host itself, and fill for a host with no containers. The Disk Usage tile is now
  **Disk I/O**. The local environment reads the host through a read-only `/proc` mount in
  `docker-compose.yml`, and an agent host needs the 2026.10.01 agent.
- **The standalone agent image is built on Alpine 3.22,** up from 3.20.
- **Live stats and events are shared per environment,** not taken once per open tab. Host and
  activity pages reuse slow figures briefly.
- **Self-update runs on a schedule and waits for work to finish.** **Settings → Updates →
  McHarbor** sets when to check and an install window. An install waits while a backup or
  restore runs. The hourly *Check interval* setting is gone.
- **A flatter interface.** Flat surfaces, full-width detail pages, a page head with icon, title
  and identity chips, and pinned tabs. Modals no longer close on an outside click, every number
  field has a stepper, and create actions are primary buttons. Settings and Security are
  reorganised; Themes is now **Customization**.
- **The environment installer** offers Socket or Agent connection types, and Manual or
  Automatic (SSH) deploys.
- **Workflows:**
  - **Send Email:** sends through an email-capable channel and honours its own "To".
  - **Image scans:** the scan node lists the scanners you actually have.
  - **Per-provider send nodes:** these now run as Send Message on the provider's plugin.
- **Container detail:** the Backup tabs are renamed **Backup** and **Backup list**, and detail
  tabs no longer drag to reorder.
- **Toolchain:** built with Go 1.27.2 and Node 26.
- **Frontend toolchain: Vite+.** The frontend now builds, tests, lints and formats through Vite+
  (`vite-plus`): Oxlint replaces ESLint, oxfmt replaces Prettier, and `vite` resolves to the
  Vite+ core. The whole frontend, the widgets, the workflow nodes and every plugin frontend were
  reformatted once, and every plugin bundle was rebuilt from that source. Linting is now
  type-aware and includes the React Compiler and full accessibility rule sets. Contributors run
  `npm run lint` and `npm run format`; nothing changes for operators.
- **Accessibility.** Status messages, option groups and progress bars use native elements that
  screen readers announce (`output`, `fieldset`, `progress`). Inputs are tied to their labels,
  disabled controls stay reachable by keyboard for their tooltip, and dialogs no longer steal
  focus with `autoFocus` but focus their first field on open.

### Fixed

- **The update check offers a rebuild of the version you run.** It compared versions only, so
  a newer build of the same version was never offered. It now compares the version, then the
  build stamp, which it reads from a `BUILD` file attached to the GitHub release. A release
  without that file is compared on version alone. The banner, the notification and the
  automatic install name a rebuild as `<version>+<build>`, so each rebuild is announced and
  installed once. A release you dismissed before this change may show its banner once more.
- **The AI assistant follows the page you are on.** It kept the first value it saw on a page,
  such as a container's state, and did not pick up later changes. It now reads the current
  context.
- **A table page could freeze the browser tab.** A table whose column list was rebuilt on every
  render (for example, columns computed inline) re-rendered without end once a column was sorted,
  until the tab ran out of memory. The table now keeps its saved layout stable, so sorting
  settles.
- **Crashes on AVX-512 CPUs.** On some CPUs with AVX-512 (seen on an AMD Ryzen 7 8745HS),
  Go's garbage collector corrupts its own heap, so McHarbor, the agent and Docker's containerd
  crashed every few minutes, and each containerd crash stopped every container. McHarbor, the
  agent and both images now start with `GODEBUG=cpu.avx512f=off,cpu.avx512vl=off`. On such a
  CPU the native installers and agent installs also add the same setting to `containerd` and
  `docker` as systemd drop-ins. Docker is not restarted for you, so the drop-in takes effect at
  its next restart. Existing agents need a reinstall to get the new unit.
- **A container shell ends when its shell exits,** locally and through an agent.
- **The Terminal tab honours the chosen shell, user and working directory.**
- **A Docker error through a remote agent shows the daemon's own message,** not a JSON parse
  error.
- **Host logs arrive.** They timed out on every environment, and large log files are read from
  the end.
- **A missing volume, image or network answers 404,** not 500.
- **The current session is recognised** on the account routes, so "revoke other sessions" no
  longer revokes your own.
- **Changing an environment's stack owner changes one stack,** not every stack of that name.
- **Saving the self-update settings no longer stops the update checker.**
- **Metrics are no longer written for an environment that does not exist.**
- **Agent stability:** unexplained disconnects, a reconnect backoff that never reset, a
  host-terminal waiter that could hang, and noisy stats polling.
- **The binary agent install wrote a systemd unit without the binary,** because the download's
  `HEAD` probe was refused.
- **Failed Git syncs appear in the deployment history,** and a Git credential that cannot be
  decrypted is an error instead of being sent as the password.
- **A drift check no longer reports an unreachable host's containers as missing,** and a
  desired state with no environment can be edited.
- **Workflow conditions:** extra branches of a Condition node are evaluated, and the
  greater-than, less-than, greater-or-equal, less-or-equal and starts-with operators work.
- **App catalog placeholders expand inside environment values.**
- **TrueNAS storage authenticates.**
- **An encrypted backup upload no longer hangs** when the destination stops reading.
- **Audit entries are no longer lost** to `SQLITE_BUSY`.
- **The interface:**
  - **Tables:** a saved rows-per-page choice survives a reload.
  - **Menus and headers:** the user menu no longer paints behind sticky table headers, and a
    page's header actions no longer leak onto the next page.
  - **Tooltips:** icon-only buttons show their name, and native tooltips are replaced.
  - **Scrolling:** the Workflows, Custom Nodes, GitOps and Runbooks pages scroll.
- **Smaller fixes:**
  - **Sign-in:** first-admin setup, a login race and logout bounce-back on a fresh install.
  - **Stacks and images:** a stack list failure for a stack with no containers, and image ID
    unescaping in detail routes.
  - **Noise:** notifications about McHarbor's own container, and Docker event noise from
    health-check execs.
  - **Settings:** several settings and email-configuration save errors.
- **The native installers print the setup token.** `install.sh` from the tarball and the
  `install-debian.sh` / `install-fedora.sh` wrappers read it from the journal after the service
  starts, and the installer's Setup token hint names `journalctl -u mcharbor` for a native
  install instead of only `docker logs mcharbor`.
- **Native installs pin the data encryption key.** `install.sh` and the .deb/.rpm postinstall
  write `ENCRYPTION_KEY` to `/etc/mcharbor/encryption-key.env` (root-only), reusing the key
  McHarbor already generated, so the "data encryption key was generated into DATA_DIR" warning
  clears without re-encrypting anything. Back that file up.
- **Restart and backup-key install work on native installs.** They restart McHarbor through
  systemd instead of looking for a Docker container; the backup key is kept under
  `/var/lib/mcharbor/secrets/`, and a replaced key is kept beside it.
- **Diagnostics no longer claims the database came from a newer McHarbor** after an upgrade
  across the migration squash. The retired migration names left in the ledger were counted as
  unknown; the check, the pre-upgrade report and the support bundle now skip them.
- **An agent release is a version and a build, and every build is kept.** A newer build of a
  version already stored is offered for download and stored beside it; before, a rebuilt release
  could never be fetched. A download you start becomes the target once it verifies, and the
  previous target stays stored, so **Make … the target** on its row goes back to it. The agents
  table shows which agents are outdated as soon as the target changes. A failed download marks
  only its own row. **Releases to keep** now counts builds. `mcharbor agent releases target` and
  `delete` take `--build`, and `delete` needs it when a version holds more than one build.
- **You can pick an agent build, not only a version.** **Other versions and builds** lists the
  last five builds of every version, the latest version included; before, it offered only older
  versions, one build each. Pulling a build fetches exactly that build, and one older than the
  newest is **Pinned**: checks leave it in place until you pull another build of the version.
  `mcharbor agent releases pull <version> --build <stamp>` and `?build=` on the pull route do the
  same.
- **A recreated container keeps its backups and restores.** Plans and runs pointed at the old
  container id after a `docker compose up` or a configuration restore until someone opened the
  Backups page. McHarbor now moves them to the new container as Docker reports it, on every
  environment with **Track container events** on; elsewhere the Backups page and **Re-link stale
  containers** still do it.
- **Edit in the Networks list opens the editor.** The pencil in the actions column opened the
  network's read-only page; it now opens it in edit mode. It is disabled for built-in networks and
  needs `networks.manage`, as on the network's page.
- **Restore from file lets you choose what to restore.** It used to restore the whole archive the
  moment it was uploaded. Now **Read backup** stores and opens the archive, then the usual restore
  dialog offers its layers and files, with the key filled in. A wrong key is refused before
  anything is kept. Scripts that want the old one-shot restore keep
  `POST /api/containers/{id}/backups/restore-upload`; the new step is `…/backups/upload`.
- **The wizard's login works on cloud images.** The agent wrote the cloud-init seed but never
  attached it, so no cloud image ever ran its user-data; it is now a read-only CD-ROM until the
  machine has booted with it once. The account also no longer joins a `sudo` group, which RHEL-
  family images such as AlmaLinux do not have and which stopped the account being created. Update
  the agent; a machine that never booted with its seed gets it on its next start.
- **A host without the SPICE module no longer fails every SPICE guest.** On Debian and Ubuntu,
  QEMU's SPICE support is the separate `qemu-system-modules-spice` package, but the agent took
  SPICE as present and guests stopped with "never opened its monitor socket". It now tests by
  starting QEMU with SPICE once; without it, SPICE shows as unavailable and guests start with VNC.
- **Image downloads no longer fail with "gzip: invalid checksum".** The agent asked mirrors for
  gzip and unpacked it silently; a CDN that compressed a disk image on the fly (AlmaLinux's) broke
  the download at the end. It now asks for the plain file, which also restores the progress total.
- **A failed agent release check retries after 15 minutes,** and McHarbor checks at start-up
  when the last check failed, instead of leaving the catalog unread until the next day.
- **Update agents now** reports how many agents were queued instead of failing with "Cannot
  read properties of undefined (reading 'started')".
- **On a native install, ordinary containers are no longer locked as McHarbor's own.**
- **macvlan networks on a native install** list the host's interfaces, and an agent that does
  not answer is named as the reason instead of "from inside its container".
- **A refused network names the field:** subnet, gateway, IP range or auxiliary address,
  instead of "invalid request body".
- **The app catalog moved to `https://www.mcharbor.eu/catalog/apps/index.json`;** an install
  on the old address moves by itself.
- **Adding a catalog that is already configured is refused,** naming the existing one, instead
  of reporting a catalog that never appears.
- **Plugin icons from a remote catalog load,** fetched and cached by McHarbor.
- **A long app install no longer jumps back to the first step** of the install dialog.
- **Typing in a code editor inside a dialog keeps the focus** on the editor.
- **A fresh install no longer lists Trivy and Grype as "Plugin removed".**
- **A native install reads native instructions.** The local storage guide and path field say
  any host path works, or, on an install made with `--no-run-as-root`, name the
  `ReadWritePaths=` drop-in and the `mcharbor` user, instead of a container mount; HTTPS,
  the backup encryption row and the scanner list say what applies on the host. **Update now** is
  not offered (a native install upgrades with the package manager or a newer tarball, and
  automatic install says it has no effect), and the time zone follows the host: the picker is
  disabled and a save is refused before anything is stored, where it used to save the setting
  and then fail looking for a container.
- **Container configuration can be restored.** Every restore that included configuration was
  refused as "not supported", because the restore route never got the component that recreates
  the container. It now recreates it with the restored settings, and the dialog warns "This
  recreates the container" first. A full restore of a backup that holds configuration and the
  filesystem layer was refused with a 400; it now restores configuration first and then writes
  the filesystem layer into the recreated container.
- **Restoring a folder restores what is in it.** A folder ticked inside a mount restored
  nothing, because its key named the archive file instead of the mount. The files and folders
  under a ticked folder now show as ticked, and **Restored items** marks everything a restored
  folder, mount or layer covered instead of calling it "Not included". A restore run's size
  reads "—" instead of "0 B".
- **The Plugin Store offers Update for a newer build from a remote catalog.** A plugin rebuilt
  at the same version was offered only from a local catalog, because the remote reader dropped
  the build stamp.
- **The backup name is the first field** of a container's backup settings.
- **The "This machine is running" banner is gone** from a virtual machine's settings; the
  locked fields already say it.

### Security

- **A security policy.** [SECURITY.md](SECURITY.md) says how to report a vulnerability
  (`security@mcsparrow.eu`), that only the latest release is supported, and the response
  targets: acknowledgement within 3 working days, a first assessment within 10, and a fix with
  coordinated disclosure within 90 days.
- **The SQL Query workflow node reads only the workflow tables.** The earlier table allow-list
  could be bypassed with comma joins, quoted names, comments, `"main".` prefixes and
  `pragma_table_info`. The node now has SQLite describe how a query would run and refuses one
  that opens any table outside `workflows`, `workflow_runs`, `workflow_metrics`, `workflow_kv`
  and `workflow_link_messages`, any other schema, or any virtual table. A refusal reports a
  fixed reason and keeps the detail in the log. Names given to a `WITH` query now work.
- **Outbound fetches of operator or catalog URLs check the address they connect to.** Loopback,
  link-local, unspecified, multicast and cloud metadata addresses are refused after DNS, as are
  IPv6 forms that encode one (NAT64, 6to4, Teredo, ISATAP, IPv4-compatible), and each redirect
  is checked again. Private ranges stay allowed. This covers:
  - **Host catalogs:** the App Store index, the plugin index and icons, the plugin tarball
    download, registry metadata lookups and **Test catalog**, through a shared `core/egress`
    package. A proxy from the environment is still used, after McHarbor checks the target.
  - **Compute:** the image catalog index in the Compute Foundation plugin, and image, checksum
    and signature downloads on the agent.
  - **Kubernetes:** the cluster address check also refuses the embedded forms above and no longer
    consults the proxy environment.
  - **SMTP, LDAP, syslog and Samba:** the SMTP relay, LDAP server, syslog collector and SMB
    server each check the resolved address on every connection. Loopback and private ranges stay
    allowed, since a relay, directory or collector on the same host or LAN is an ordinary setup,
    and Unix sockets are refused.
  - **Alertmanager webhook:** the receiver URL check refuses the embedded forms and the
    `100.100.100.200` and `fd00:ec2::/32` metadata addresses.
- **Sessions:**
  - **Storage:** sessions are stored as a SHA-256 hash, and session ids are 32 random bytes.
  - **Throttling and lockout:** login throttling works behind a reverse proxy, with a
    per-address lockout across usernames.
  - **Step-up:** step-up re-authentication is throttled and counts toward lockout.
- **Two-factor authentication can be required** for administrators or everyone.
- **Every mutating route is permission-gated,** permission denials are audited, and a grant on
  one environment cannot be used against another.
- **Credentials stay out of responses.**
  - **Masking:** credential-looking values are masked in container and image inspect, image
    history, stack compose and env vars, Swarm service env and VM cloud-init, with audited
    reveals.
  - **Connection details:** these go only to `environments.manage` holders.
  - **Channels:** fields a plugin marks secret are withheld.
- **McHarbor's own keys are protected.** `MCHARBOR_SECRET`, `ENCRYPTION_KEY`, `MCHARBOR_DB_DSN`
  and the backup key:
  - **Never shown:** they are never revealed through inspect, compose or the Files tab.
  - **Out of reach:** they are removed from McHarbor's process environment after start and
    kept out of compose runs and self-update helpers.
  - **From files:** each can be read from a file (`_FILE` variables), so it appears in no
    `docker inspect` output.
- **McHarbor's own containers and host are protected** from `containers.manage` holders. A
  container with access to the host on McHarbor's environment needs `host_self.manage`, and
  refusals are audited.
- **Encryption at rest everywhere:**
  - **Existing values:** values stored in plaintext before are encrypted on first boot, and
    writes fail rather than store plaintext.
  - **Credentials and secrets:** snapshot provider credentials are encrypted and no longer
    returned, and the secrets vault uses AES-256-GCM.
  - **Reconciler state:** desired states are encrypted, and proposals keep no live environment
    values.
- **Protected settings:** TLS keys and push keys can only be written through their own routes.
- **The GitOps pull-request webhook verifies an HMAC signature** over the raw body against a
  per-repository secret, and an approval is always recorded as the user who made it.
- **Reading workflows needs `workflows.view`.**
- **API keys need `account.self.manage`** on self-service account routes.
- **HTTPS by default with a local CA,** and agents pin it rather than skip verification.
- **A Content-Security-Policy** covers everything McHarbor serves.
- **A tamper-evident audit log:** hash-chained, write-once and signed on export.
- **Plugins:**
  - **Signatures:** plugins are signed and verified before install, and an unsigned plugin
    needs explicit consent.
  - **Routes and slugs:** every plugin route takes the permission its manifest declares, and
    the slug `host` is reserved.
- **McHarbor reports unsafe defaults at boot,** naming each variable that fixes them.
- **Image scanners are pinned.** The container image ships Trivy 0.75.0 and Grype 0.120.0, each
  checked against its SHA-256 at build time, instead of an unpinned install script. The release
  workflow pins its SBOM action to a commit.
- **Kubernetes error text is filtered.** A cluster's error body is not copied into a response,
  except the API server's own `Status` message from an address that has passed the version
  check.

---

Versions before 2026.10.01 are in [CHANGELOG-archive.md](CHANGELOG-archive.md).
