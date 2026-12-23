# Sealed secret mounts

A secret that a stack or container receives as a **file** (secret file mode) is kept in a
sealed volume. This page covers what sealed means, who can open one, what a backup does with
it, and where an environment keeps it. The vault itself is described in
[Secrets](../screens/security/secrets.md).

## What sealed means

- The files are mode `0400`, the volume root is `0700`, both owned by root. A process in the
  container that does not run as root cannot read them.
- The volume is named after its **owner**: the stack id or the container id, never a name. A
  stack deleted and created again under the same name does not get the old volume, and a
  sealed volume without an owner label is refused by every deploy.
- McHarbor does not list the files in a sealed volume. The volume list shows a lock, with its
  size and owner.
- No container, stack or pod start depends on McHarbor, its database or the agent. Only a
  create or recreate that McHarbor itself starts is refused, when the sealed storage is
  missing.

## Reading the files

A stack's Environment tab and a container's Environment tab show **View sealed files** when it
has a sealed mount. The dialog lists names and sizes, and shows one file when you ask.

- Needs `secrets.mount.view` in the environment, and a fresh password or authentication-code
  check (a step-up window, the same one a secret reveal uses).
- An API key is always refused with `err.auth.sudo_required`: the CLI's `secrets mount ls` and
  `secrets mount cat` show that refusal and print nothing.
- Every view, refusal and rate-limit hit is written to the audit log before any content is
  returned. A user may view 60 files an hour.

## Shells and the file browser

A container shell opens as the unprivileged user `65534:65534` when the container has a sealed
mount, so it cannot read the secret files. The terminal says so. **Open root shell** needs
`secrets.mount.view` and a step-up, and is audited as `secret_mount_root_shell`. The file
browser runs as the same user, so writes and reads of sealed paths fail there; use View sealed
files.

## Backups

Container backups capture a sealed volume only **encrypted**, with AES-256-GCM under a key
derived (Argon2id) from the **backup passphrase**. The salt, parameters and key id travel in the
archive header.

- Set the passphrase under **Security, Secrets, Settings, Sealed backup passphrase**
  (`secrets.backup_key.manage`, with a step-up). Setting a new one keeps the older ones, so
  older backups still restore.
- Without a passphrase the sealed row in a backup's options is locked, with the reason one click
  away, and a scheduled backup skips the sealed mount instead of failing.
- To restore, type the passphrase in the restore dialog, or choose **Skip sealed volumes**: the
  next deploy recreates them from the vault. Leaving the passphrase empty uses the stored key that
  matches the archive's key id, and only for a caller with `secrets.mount.view` in the target
  environment and a live step-up window; anyone else, and every API key, is refused
  (`403 err.auth.sudo_required` or `err.rbac.permission_denied`). The stored key exists so
  scheduled backups run unattended, not so an archive downloaded from one container can be
  uploaded into another and opened there.
- That check runs when the restore is asked for, before anything is written. The restore's audit
  row says how the sealed volumes were opened (`sealed_unlock=typed`, `stored` or `skipped`); a
  refusal is audited as `backup.restore_sealed_denied`. A workflow's restore node has no step-up,
  so a restore it runs that selects a sealed volume is refused unless the volume is left out.
- A wrong passphrase or a damaged archive writes nothing.
- A storage snapshot taken of a whole dataset (a snapshot target such as `/var/lib/docker`, or a
  dataset prefix) contains the sealed volumes inside it **unencrypted** when the environment uses
  plain volumes. Only snapshot targets that name a sealed volume are refused, and a backup never
  reads a sealed volume from a snapshot. Use the TPM-protected folder, which sits outside Docker's
  volume directory, if dataset snapshots must not carry secrets.

## Where an environment keeps sealed volumes

**Environment, Access, Sealed secret storage** (`secrets.sealed_storage.manage`, with a step-up)
chooses the mode:

| Mode | Where the files are | Needs |
|---|---|---|
| Plain volumes (default) | Docker volumes on the host, readable only by root | Nothing |
| TPM-protected folder | A folder unlocked by the host's TPM2 | A Linux host that is not Docker Desktop |

Switching marks every sealed volume in the environment for recreation at its next deploy; the
panel says so. If the TPM folder is locked or missing when a deploy, auto-update, rollback or
scheduled restart needs it, McHarbor refuses and **never falls back to plain storage**. The
alert "sealed secret storage not available" is raised while it is missing.

The TPM folder must be `/var/lib/mcharbor-sealed`, for the mode change as for setup and verify: a host
has one sealed folder, because the setup names its unlock and mount lines for it (`400 err.sealed.storage_mode_invalid` otherwise). A folder prepared by hand
somewhere else has to be moved there first: mount the encrypted disk at the new folder, update the
host's mount configuration to match, and only then choose the TPM-protected folder.

In TPM mode a deploy empties the volume's folder before it writes the files, with McHarbor's pinned
helper image (busybox) rather than the stack's own image, so an image without a shell (distroless)
deploys too. When the host has that image neither loaded nor reachable to pull, the clear falls back
to the stack's own image, and a deploy of an image without a shell is then refused.

In TPM mode the files sit in a folder under `/var/lib/mcharbor-sealed` that outlives its Docker
volume, so McHarbor deletes it too: removing a stack, or a recreate that moves a container to its
id-named volume, deletes the old volume's folder once the volume is gone. A volume a container still
held at that moment stays; while the TPM folder is mounted, McHarbor removes sealed volumes that no
container has mounted for an hour and deletes every folder no sealed volume binds any more. A stack
taken down for longer than that gets its volume back from the vault at its next deploy through
McHarbor; a `docker compose up` run by hand on the host does not recreate it.

### Setting up TPM encryption through the agent

**Beta:** the TPM-protected folder is not yet tested on a real server with a TPM. Try it on a test server first. Plain sealed
volumes are not beta.

On an environment with a **native agent** on a systemd host with a TPM2 device, **Set up TPM
encryption** in the panel prepares the folder for you (`secrets.sealed_storage.manage`, with a
step-up window). Setup:

- shows the folder (`/var/lib/mcharbor-sealed`, the only one accepted) and asks for a size from 1 to 64 GiB, and asks you to confirm, because it formats a
  new encrypted disk file on the host;
- runs the same script that ships with the agent: a LUKS2 disk file unlocked by the TPM, mounted at
  the folder before Docker starts, with a marker file inside;
- needs systemd 252 or later on the host (Debian 12, Ubuntu 24.04 and newer) for `systemd-cryptenroll`;
- refuses a second setup while one runs (`409 err.sealed.setup_busy`), refuses a folder that holds
  other data, and is audited before the agent runs (`sealed_storage_setup`);
- verifies the result and stores it, but does **not** switch the mode: choose the TPM-protected
  folder afterwards.

The button is disabled, with the reason, when the environment has no native agent (a containerised
or relayed agent, or an older one, cannot run it) or the host has no TPM2.

**Verify** (permission only, no step-up, API keys allowed) checks the folder again. The panel then
shows one of three states:

| State | Meaning |
|---|---|
| Verified by the agent | The agent confirmed the TPM2 device, the open encrypted disk, the TPM key slot, the mount, that it mounts before Docker and the marker file |
| Set up manually, not verified | Only the marker file was seen through a helper container, as when you ran the script by hand or the agent is not native |
| Verification failed | A check failed; the error icon lists which |

A verification of another folder than the current one is not shown. A failed verification does not
block a deploy; only a missing sealed root does.

## Moving to another environment

[Environment migration](../environments/migrate/README.md) never copies a sealed volume. A stack's
sealed volume is left out of the plan with the note "This sealed secret volume is not copied";
deploying the stack on the new host recreates it from the vault. A standalone container with a
sealed volume is listed under **Not moved** ("Mounts a sealed secret volume"), because the
container mover refuses one and nothing would recreate it: deploy it again on the new host.

## What sealing does not cover

- **Deploy rights are close to host root.** Anyone who may deploy a stack or create a container
  can bind-mount Docker's volume directory or the sealed root, or define a volume whose
  `driver_opts` point there, and read the files without the sealed checks. Grant deploy rights
  only to people you would trust with the files.
- **Host root and the Docker socket are out of scope.** A user with root on the host, or with
  access to the Docker socket, reads sealed volumes directly. Sealing protects the files from
  McHarbor users and from the container's own unprivileged processes, not from the host.

## Permissions

| Key | Scope | Covers |
|---|---|---|
| `secrets.mount.view` | Environment, can be elevated | View sealed files, open a root shell on a container with a sealed mount |
| `secrets.backup_key.manage` | Global | Read the backup key's metadata, set a new passphrase |
| `secrets.sealed_storage.manage` | Global | Read and change an environment's sealed storage mode |

The three views of metadata (backup key status, sealed storage status) need no step-up and work
with an API key; everything that reveals content or changes state needs the step-up and refuses
an API key.

## From a terminal

| Command | Needs |
|---|---|
| `mcharbor secrets mount ls <owner>` | `secrets.mount.view`, step-up (refused for an API key) |
| `mcharbor secrets mount cat <owner> <path>` | `secrets.mount.view`, step-up (refused for an API key) |
| `mcharbor secrets backup-key status` | `secrets.backup_key.manage` |
| `mcharbor secrets backup-key set [--passphrase-stdin] [--key-id ID]` | `secrets.backup_key.manage`, step-up (refused for an API key) |
| `mcharbor secrets sealed-storage status` (with `--env`) | `secrets.sealed_storage.manage` |
| `mcharbor secrets sealed-storage set <plain\|tpm>` (with `--env`) | `secrets.sealed_storage.manage`, step-up (refused for an API key) |

## Reports

The Secrets Hygiene report has an operational section, **Sealed volumes per environment**, with
the number of sealed volumes and the at-rest mode of each environment. It reads counts and modes
only. The mode needs `secrets.sealed_storage.manage` and reads "Not readable" without it.

## Related

- [Secrets vault API](../api/endpoints/secrets.md)
- [Backup encryption](../backup/README.md)
- [Command-line client](../cli/README.md)
