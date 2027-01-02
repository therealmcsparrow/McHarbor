# Breaking changes

What can stop working, or needs you to do something, per McHarbor version and build. McHarbor shows this list
before an update. The full release notes are in [CHANGELOG.md](CHANGELOG.md).

A heading without a build covers every build of that version. "None." means there is nothing to do.

## 2027.01.01 (build 202701021430)

### McHarbor

- **Update McHarbor before you restart it, if you use one of these plugins:** Compute, Virtual Machines, LXC, Kubernetes, Docker
  Swarm, Podman, Ingress, Tunnel, Reporting or Loki. Their new builds need this McHarbor. An older one fetches them at its next
  restart, and they then do not load.

### Agent

None.

## 2027.01.01 (build 202701020318)

### McHarbor

- **The Lifecycle Log needs the permission `lifecycle.view`.** Roles with `events.view` get it on the first start. An API
  key with a limited list of permissions needs it to read `/api/lifecycle`; without it the list is empty.

### Agent

None.

## 2026.12.05 (build 202701011234)

### McHarbor

None.

### Agent

None.

## 2026.12.05 (build 202612301520)

### McHarbor

None.

### Agent

None.

## 2026.12.05 (build 202612300356)

### McHarbor

None.

### Agent

None.

## 2026.12.05 (build 202612292106)

### McHarbor

- **Workflow conditions that always passed now compare.** A Condition, Filter or Assert node whose operator or field
  you never changed passed every time. It now uses what the form shows: field `payload`, operator `==`. Open workflows
  with such a node, check its settings and save it, or a workflow can take another path.

### Agent

None.

## 2026.12.05 (build 202612291558)

### McHarbor

- **Automatic updates wait when a release has breaking changes,** for McHarbor and for agents. You get one notification
  per release. Read and confirm the changes under Settings → Updates; the update then runs in the next install window.
  An automatic update also waits when McHarbor cannot reach `raw.githubusercontent.com` or `github.com` for the list.

### Agent

None.

## 2026.12.05 (build 202612291247)

### McHarbor

None.

### Agent

None.

## 2026.12.05 (build 202612282327)

### McHarbor

- **Access policies now apply to stacks.** A deny policy on a stack permission, also one without a resource type,
  removes access to stacks, and an allow policy gives it. Read your policies before you upgrade.
- **Access checks are stricter for scripts and API keys.** Name the environment in every API call (`?env=`), and give
  a key every environment and permission its script needs. Removing a stack together with its container needs
  `stacks.delete` on that stack, and `host_self.manage` when the stack runs McHarbor.
- **Reports made with a limited API key must name an environment.** Such a key can no longer make, read or schedule a
  report over all environments.
- **API keys need the plugin permissions themselves.** Plugins no longer look at the owner of the key only. This works
  once you update LXC, KVM, Podman, Compute, Tunnel, Loki, Swarm, Ingress, SIEM and Syslog in the Plugin Store.
- **Saved schedules stay idle until you save them once.** Open each one under Automation → Schedules, check
  its host and save it. From then on it really runs.
- **Kubernetes permissions follow the environment.** A permission given for one environment reaches only the clusters
  linked to it. Link your clusters under Kubernetes → Clusters.
- **Update policies and update settings need `updates.manage` for the whole installation.** A role assigned for one
  environment can no longer change them.
- **More requests may wait for approval,** because the rule of the environment a stack or migration belongs to applies.

### Agent

None.

## 2026.12.04 (build 202612272354)

### McHarbor

- **Functions for the host are gone where McHarbor runs as a Docker container:** host updates and reboot, services,
  terminal and logs, and Restart McHarbor. Saved host update checks and planned reboots no longer run there. Native
  installs keep them.

### Agent

- **Functions for the host are gone where the agent runs as a Docker container:** host updates and reboot, services,
  terminal and logs. Install the agent natively on hosts where you need them.

## 2026.12.04 (build 202612271501)

### McHarbor

None.

### Agent

None.

## 2026.12.04 (build 202612261149)

### McHarbor

- **Trivy and Grype are no longer in the McHarbor image.** Their plugins download the scanner from `github.com` when
  McHarbor first starts, about 50 MB each. Without internet access, put the program on McHarbor's `PATH`. A script that
  runs `docker exec <mcharbor> trivy` needs its own copy.

### Agent

None.

## 2026.12.03

### McHarbor

- **Per-user deny overrides now refuse everywhere.** A user with a deny on a permission loses access wherever that
  permission is checked, also on routes that accept another permission instead. Review the overrides under Access review
  before you upgrade.
- **Editing an API key needs a step-up.** A key can edit other keys only when it signs its own requests, and
  `mcharbor api-key update --require-signed` is removed.
- **Prereleases never install by themselves.** Both options for automatic prereleases are gone, with their fields on
  `PUT /api/updates/channels`; sending one answers 400.
- **All plugins and agents must be updated together with McHarbor.** Shells into a container with a sealed mount open
  as `65534:65534`. Container backups skip sealed volumes until a backup passphrase is set.
- **The Compose examples and the Helm chart read the session secret and master key from files.** Write the values from
  your `.env` into those files before you switch to a new example; a missing file stops `docker compose up`.
- **The high-availability template renames its master key secret** to `mcharbor_master_key`. Rename the file and its
  entry in `ha.env` before you recreate the containers.
- **Importing Portainer Swarm and Kubernetes stacks** needs Docker Swarm 2026.12.04 and Kubernetes 2026.12.02 or newer.
- **Saving an environment's SSH access with an existing vault secret** now needs `secrets.use` on that secret.

### Agent

- **Update the agents together with McHarbor.** Sealed secret mounts need an agent of this version.

## 2026.12.02

### McHarbor

- **Upgrade every cluster node together.** Stop all nodes, upgrade, start. There is no mixed-version mode.
- **The new encryption key format cannot be read by an older McHarbor.** Existing installs keep the old format until an
  admin switches under Settings → System → Security. After that there is no way back without the backup made there.
- **Podman, Compute and Swarm need newer plugin builds:** 2026.12.04, 2026.12.03 and 2026.12.02.
- **Saving a `${secret:NAME}` reference needs `secrets.use` on that secret,** and only recorded references resolve.
  References stored before the upgrade are recorded once. One whose secret did not exist then is refused until you
  save the stack, workflow or build again.
- **A deploy from Git uses only the vault secrets its stack allows.** Allow each new reference on the stack's Git tab.
- **Moving a GitOps stack to another environment** needs the old copy removed first.
- **`DELETE /api/secrets/{id}?force=true` no longer deletes past a live reference** for everyone. Forcing needs
  `secrets.manage_global`.
- **Linking a stack variable to a vault secret with a different value is refused** unless you accept the difference.
- **A full instance restore in a cluster** needs the other nodes stopped first.
- **Audit export signatures made before the upgrade cannot be reproduced after it.**

### Agent

- **Checking and moving a data root needs an agent of this version.** An older agent keeps working without it.

## 2026.12.01

### McHarbor

- **A deny policy now wins over an allow policy of equal priority.** To keep an allow, raise its priority above the deny.
- **Generic update webhooks must send a signed timestamp** in `X-Mcharbor-Timestamp`, and sign `<timestamp>.<body>`.
- **A SOCKS proxy no longer carries Git traffic.** Point those hosts at an HTTP proxy first.
- **Git fetches refuse loopback, link-local and metadata addresses,** and private ranges unless the repository's own
  host is private. Allow a host with `MCHARBOR_GIT_EGRESS_ALLOW`.
- **Using a vault secret in a system container or virtual machine needs `secrets.reveal`** as well as `secrets.view`.
- **Every plugin is repaired from the catalog on the first start.** A host that cannot reach the catalog keeps its
  plugins offline until it can.

### Agent

- **New container backups can only be restored by an agent of this version or newer.** Older backups keep restoring.
