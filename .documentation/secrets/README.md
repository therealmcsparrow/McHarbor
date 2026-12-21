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
- To restore, McHarbor tries the stored key that matches the archive's key id. On a fresh
  instance, or after the key was lost, type the passphrase in the restore dialog, or choose
  **Skip sealed volumes**: the next deploy recreates them from the vault.
- A wrong passphrase or a damaged archive writes nothing.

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

Not built yet: setting up the TPM folder from the panel and showing whether the agent verified
the setup. Today the folder is prepared with the host script that ships with the agent.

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
