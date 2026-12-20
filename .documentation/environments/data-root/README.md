# Data root (Storage defaults)

The data root is one folder on an environment's host. New stacks, App Store apps and
containers that use the default keep their data under it. It is a per-environment setting.
With no root set, nothing changes: every workload keeps today's paths.

Moving the data of existing workloads to a new root is a separate, gated operation:
[moving workloads](move.md).

## Where to find it

Open the environment and choose the **Automation** tab. The **Storage defaults** card sits
between the maintenance card and the automation settings.

## What it covers

Only environments McHarbor can check a folder on:

- an **agent** environment whose agent reports data-root support (Linux agents on the
  release that carries it);
- the **local socket** environment.

`tcp`, `tls` and `ssh` environments cannot check a folder on the host. The card shows the
field disabled with the reason. The reason comes from `GET` as `supported: false` with
`reason` set to `connection_type`, `agent_offline` or `agent_unsupported`.

## Fields

| Field | Meaning |
|---|---|
| **Data root** (`dataRoot`) | Absolute path of a folder that already exists on the host. McHarbor never creates the root. Saving an empty path clears the root. The stored value is the **resolved** path, with symlinks followed. |
| **Keep old copies for (hours)** (`graceHours`) | 0 to 720, default 24. How long an old copy is kept after a move, once the 30-minute health window has passed. 0 deletes it at the next sweep. See [moving workloads](move.md). |
| `suggestedRoot`, `suggestedPlatform` | Read only. What the agent suggested at connect (see NAS suggestion). Never stored as the root by itself. |
| `appliedRoot`, `appliedAt`, `lastErrorCode` | Read only. What the agent confirmed. The card shows **Applied on the host**, **Not applied on the host yet** or **No data root set**. |
| `moveRunning` | Read only. While true, a move is moving workloads and the root cannot change. |

## Routes

Mounted under `/api/data-root/{envId}`. Every route pins the environment in the path to the
permission check.

| Method and path | Permission | What it does |
|---|---|---|
| `GET /api/data-root/{envId}` | `environments.view` | Returns root, grace hours, suggestion, applied state, `supported` and `reason`. |
| `PUT /api/data-root/{envId}` | `environments.manage`, granted globally | Validates, stores the resolved path, pushes it to the agent, audits. Body: `dataRoot`, optional `graceHours`, optional `acknowledgeWarnings`. |
| `POST /api/data-root/{envId}/validate` | `environments.manage`, granted globally | Runs every check, returns each finding, stores nothing. Body: `dataRoot`. |

A grant of `environments.manage` on one environment only is not enough: `PUT` and `validate`
answer 403. The path decides where every later workload on that host writes, so the grant
must be global. In the UI the **Save** and **Check path** buttons render disabled and name
the missing permission.

`PUT` writes one audit row, `environment.data_root.changed`, at `warning` severity, with the
old and new `dataRoot` and `graceHours`. A `PUT` that changes nothing writes no row.

A failed push to the agent does not fail the `PUT`. The root stays stored, the card shows
**Not applied on the host yet** with the last error, and the agent receives the root again
when it reconnects. Clearing a root works while the agent is offline.

All writes are refused in demo mode (`err.data_root.demo_mode`).

## Command line

`mcharbor env data-root` reads and sets the same root over the routes above.

| Command | What it does |
|---|---|
| `mcharbor env data-root get <env-id>` | Shows the root, grace hours, suggestion, applied state and, where unsupported, the reason. Needs `environments.view`. |
| `mcharbor env data-root validate <env-id> <path>` | Runs every host check and prints errors and warnings. Stores nothing. Exits 1 when a check fails. |
| `mcharbor env data-root set <env-id> <path>` | Validates, then stores the root. |

`validate` and `set` need `environments.manage` granted globally. `set` takes:

- `--grace-hours <0-720>`: how long an old copy is kept. The stored value is kept when omitted.
- `--acknowledge-warnings`: accept the validation's warnings. Without it, warnings are printed
  and the command stops with exit 2 before any change.
- `--yes`: skip the confirmation, which `set` always asks for because it is disruptive.

The plugins that move data add read-only status commands: `mcharbor compute data-root status --env <env> [--move <id>]`, `mcharbor podman data-root list --env <env>` and `mcharbor podman data-root health --env <env> --ref pod:<name>`. The stop, start, repoint and apply steps stay with the host move, which owns their gates and audit trail.

Exit code 1 means a check failed or the request was refused; exit code 2 means a usage
problem, including unacknowledged warnings or a `--grace-hours` outside 0 to 720.

An empty path clears the root: `mcharbor env data-root set <env-id> "" --yes`. Clearing skips
validation, as there is nothing to check.

## Validation

Every check runs on the host, on the resolved path. The response lists `errors` (the root is
refused) and `warnings` (the root can be used after the admin acknowledges them).

### Refused

- **Not absolute.** The path must start with `/`, contain no `..` segment, have no control
  characters and be at most 512 bytes.
- **System locations.** A path that equals, sits inside or sits above any of these is
  refused: `/`, `/etc`, `/proc`, `/sys`, `/boot`, `/root`, `/dev`, `/run`, `/var/run`,
  `/usr`, `/bin`, `/sbin`, `/lib`, `/lib32`, `/lib64`, `/libx32`, `/var/lib/docker`,
  `/run/docker`, `/run/containerd`, `/run/podman`, `/var/lib/containerd`,
  `/var/lib/containers`, `/mnt/.ix-apps`, `/mnt/user/system`, `/volume*/@docker`,
  `/var/lib/vz`, `/var/lib/pve-cluster`, plus the agent's own data and compose folders.
  "Above" is deliberate: a root of `/var` would let a stack named `run` land in `/var/run`.
  The check runs on the typed path and again on the resolved one, so a symlink into `/etc`
  is refused too.
- **Missing** (a component of the path does not exist) and **not a folder**.
- **A symlink loop** in the path.
- **Not writable.** The agent creates and removes a probe file inside the root.
- **Not mounted in the agent** (container agents only). See Limits.

Nothing is stored when a check refuses. `PUT` answers 400 with the validation in `data`.

### Warnings and acknowledgement

These do not refuse the root:

- the root is not owned by root, or is writable by everyone;
- a folder above it is not owned by root or is writable by others (a sticky folder such as
  `/tmp`-style is not flagged);
- the root is on a network filesystem (NFS, SMB, FUSE and similar).

`PUT` answers 409 `err.data_root.warnings_not_acknowledged` until the request carries
`acknowledgeWarnings: true`. In the card, a warning shows a checkbox, **I understand these
warnings and want to use this folder anyway**. Many NAS shares trigger the ownership
warnings on purpose, for example Unraid shares owned by `nobody:users`.

**Synology.** DSM controls shared folders with its own permissions. Do not `chmod` or
`chown` the folder to clear a warning: that breaks DSM's permissions. Create the folder as a
shared folder in DSM instead. The card shows this note on Synology hosts.

## NAS suggestion

At connect, the agent reads a few files on the host and reports a platform and, where the
vendor has a convention, a suggested root. The suggestion is only ever a folder that already
exists. It is shown on the card as **Use suggestion**, which only fills the field. You still
check and save it, so it passes validation and is audited.

| Platform | Detected by | Suggested root |
|---|---|---|
| Unraid | `/etc/unraid-version` | `DOCKER_APP_CONFIG_PATH` from `/boot/config/docker.cfg`, else `/mnt/user/appdata`, resolved |
| TrueNAS SCALE | `/data/manifest.json` and `/usr/local/bin/freenas-debug` | `/mnt/<apps pool>/mcharbor` when it exists |
| Synology DSM | `/usr/syno` or `/etc.defaults/VERSION` | `/volumeN/docker` on the lowest-numbered volume that has it |
| QNAP | `/etc/config/uLinux.conf` | none, platform only |
| Proxmox VE | `/etc/pve` or `/usr/bin/pveversion` | none, platform only |
| OpenMediaVault | `/etc/openmediavault/config.xml` | none, platform only |
| Debian, Ubuntu | `/etc/debian_version` | none, platform only |

The NAS markers are checked before Debian, because SCALE, Proxmox and OpenMediaVault all
ship Debian. On SCALE the agent reads the apps pool from the `/mnt/.ix-apps` mount. Without
it, a single existing `/mnt/*/mcharbor` is used and two are never guessed.

An agent can also take its starting root from the `MCHARBOR_DATA_ROOT` environment variable.
A root saved in McHarbor replaces it.

## How workloads use the root

The root is a default, not a rule. A workload that names its own paths keeps them, and a
workload that already exists stays where it is when the root is set or changed.

- **Stacks.** A stack created while a root is set is pinned to `<root>/<stack>`, and that
  folder holds the stack's whole directory: its compose files, its `.env` and its build
  context. Compose runs with that folder as the project directory, so a relative bind such as
  `./config` lands at `<root>/<stack>/config`. A stack created before the root was set keeps
  no pinned folder and deploys exactly as before. An agent too old to take a project
  directory refuses a pinned stack instead of binding data into its own compose folder.
- **App Store.** With a root set, an app's default data folders move from
  `/opt/appdata/<app>/<sub>` to `<root>/<stack>/<service>/<sub>`, and `{{appDataPath}}`
  becomes `<root>/<stack>/<service>`. Only volume rows left on **Use default** move. A path
  you edited stays. A template path that names another app's folder (a share between apps)
  is left alone and reported. With no root, the generated compose file is unchanged.
- **Containers.** A create request can carry `defaultBinds` (`sub`, `target`, optional
  `readOnly`). The server mounts `<root>/<container>/<sub>` at `target`, creates the folder
  on the host and labels the container `com.mcharbor.data-root`. A request with default
  binds and no root answers 400 `err.data_root.missing`. Explicit binds are untouched.

Each top-level folder name under the root belongs to one workload. A second workload asking
for a live name answers 409 `err.data_root.name_taken`. A name released by an earlier
workload of the same kind is reused, so a reinstalled app finds its data. Removing a
workload never deletes its folder. `compute` and names starting with `.mcharbor` are
reserved.

- **Plugins.** A plugin that declares a `data-root-participant` can follow the root. The Podman
  plugin pre-fills the data folder of a pod or quadlet form with `<root>/<pod>/<container>/…` while
  **Use default** is on; a host path still needs `host_self.manage`. The Compute plugin keeps its
  VM, container-disk and image folders under `<root>/compute`. Both can take part in a
  [move](move.md#plugin-workloads).

## What does not move

Changing or clearing the root changes the default for workloads created **afterwards**.
It does not move anything:

- existing stacks keep their pinned folder, and legacy stacks keep their old paths;
- existing containers keep their binds;
- no file on disk is copied, moved or deleted.

To move existing data to the new root, use a move: see [moving workloads](move.md). Named
Docker volumes are never affected.

**Kubernetes is separate.** A cluster is not a McHarbor environment, so this setting does not
apply to it and a move does not include it. A cluster has its own data root, checked on a
node and used by the deployment template: see [Deploy and the data root](../../kubernetes/deploy.md).

## Limits

- **Containerized agent: the mount check is a best guess.** The agent must see the root at
  the same path as the host (`-v <root>:<root>`), so binds and project directory agree. The
  agent reads its own mount table and checks that the path sits on a bind mount whose source
  matches. It cannot see where that mount comes from on the host, so a same-named folder
  elsewhere still passes.
- **NAS detection is blind in a container agent.** A container sees few of the host's marker
  files, so it may report no platform or suggestion.
- **TCP, TLS and SSH environments are unsupported.**
- **Linux only.** Other agents report no data-root support.
- **Ownership checks read mode bits only.** An ACL that grants wide write access is not seen.

## Error codes

Responses carry the code in `code`, translated by `Accept-Language`. A failed check also
returns the findings in `data`.

| Code | Meaning |
|---|---|
| `err.data_root.unsupported` | The environment cannot take a root: an agent without data-root support, a non-Linux agent, or a `tcp`/`tls`/`ssh` connection. Answers 409 at once, with no timeout. |
| `err.data_root.invalid_path` | Longer than 512 bytes, or contains control characters. |
| `err.data_root.not_absolute` | Not absolute, or contains a `..` segment. |
| `err.data_root.denied_path` | Equals, contains or sits inside a system location. |
| `err.data_root.not_root_owned` | The root is not owned by root. Reported as a warning. |
| `err.data_root.world_writable` | The root is writable by everyone. Reported as a warning. |
| `err.data_root.ancestor_unsafe` | A folder above the root is not owned by root or is writable by others. Reported as a warning. |
| `err.data_root.not_directory` | The path exists but is not a folder. |
| `err.data_root.missing` | The path does not exist, or a container create used `defaultBinds` with no root set. |
| `err.data_root.not_writable` | The agent could not write a probe file in the root. |
| `err.data_root.not_mounted_in_agent` | The container agent does not see this path as a bind mount at the same path. |
| `err.data_root.symlink_in_path` | The path loops through symlinks or has an empty link. |
| `err.data_root.network_filesystem` | The root is on NFS, SMB or FUSE. Reported as a warning. |
| `err.data_root.warnings_not_acknowledged` | `PUT` passed with warnings and `acknowledgeWarnings` was not true. 409. |
| `err.data_root.invalid_grace` | `graceHours` outside 0 to 720. 400. |
| `err.data_root.name_taken` | Another live workload holds that folder name under the root. 409. |
| `err.data_root.reserved_name` | The folder name is reserved by McHarbor. |
| `err.data_root.move_running` | A move is moving workloads on the environment, so the root cannot change. 409. |
| `err.data_root.demo_mode` | Demo mode refuses data-root writes and validation. |
| `err.data_root.agent_offline` | The environment's agent is not connected, so nothing can be checked. 409. |
| `err.data_root.apply_failed` | The agent did not confirm the root. It is saved and shown as not applied. |
| `err.data_root.agent_failed` | The agent could not complete the request, or reported an error code this version does not know. |
| `err.data_root.cancelled` | The agent stopped the request because it was cancelled. |
| `err.data_root.save_failed`, `err.data_root.load_failed`, `err.data_root.allocate_failed` | Storing, reading or reserving a folder failed. The cause is in `detail` for signed-in users. |
| `err.data_root.target_exists`, `err.data_root.no_space`, `err.data_root.checksum_mismatch`, `err.data_root.old_copy_changed`, `err.data_root.in_use`, `err.data_root.root_mismatch` and the move codes | Raised by moves. See [moving workloads](move.md#error-codes-added-by-moves). |
