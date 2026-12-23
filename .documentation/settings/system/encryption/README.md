# Encryption

**Security → Management → Encryption** · `/security?tab=encryption`

How McHarbor seals the secrets it stores, how to rotate the keys, and how to change the
master key.

## What the key ring is

McHarbor seals tokens, vault values and credentials before it writes them to the database.
Since this release it does so with a key ring:

- The **master key** is the key you already configure, read from the first of
  `/run/secrets/mcharbor_master_key`, `MCHARBOR_MASTER_KEY_FILE`, `ENCRYPTION_KEY_FILE`,
  `ENCRYPTION_KEY` (deprecated, warned about at every start) and the generated
  `DATA_DIR/.encryption_key`; see [Root secrets as Docker secrets](../../../getting-started/deployment/docker-secrets/README.md).
  It no longer seals your values. It wraps the data keys.
- **Data keys** live in the database, wrapped by the master key. Exactly one is active. New
  values are sealed with it. Old data keys stay in the ring, so backups and secret history
  taken before a rotation still open.
- A separate **fingerprint key**, also stored wrapped, replaces the master key for the
  fingerprints of agent tokens and SCIM bearer tokens. It does not change when you rotate a
  data key.
- Every sealed value names its key. Values in the old format (`enc:v1:`) keep working and are
  re-sealed in the background by a re-encryption run.
- A vault value is bound to its secret. Copying its ciphertext to another secret makes it
  fail to open.
- Re-encryption is resumable. It records its progress, so a restart or crash resumes where it
  stopped, and a value stays readable at every moment of the run.

The database configuration (`dbconfig`) is read before the database opens, so it stays sealed
with the master key and never uses a data key.

To keep the master key off the disk altogether, see [Vault seal](../vault-seal/README.md).

## Permissions

| Key | What it unlocks |
|---|---|
| `settings.view` | Read the encryption status (`GET /api/encryption/status`) |
| `encryption.rotate` | Rotate the data key, start a re-encryption, switch to the key ring |

`encryption.rotate` is global scope. Administrators hold it through the wildcard grant, and the
built-in role **Security** holds it together with `settings.view`. No role preset includes it, so
grant it to a custom role where you want it. A control you lack
the key for renders disabled with a tooltip naming it.

## Upgrading to the key ring

What happens at the first start of this release depends on the install.

| Install | What McHarbor does |
|---|---|
| **Fresh install** (no users, environments or secrets yet) | Creates the key ring at first start. Nothing to decide. |
| **Existing install** | Keeps running in the old format. Nothing is written in the new one until an admin switches. Security → Management → Encryption shows **Switch to the new key format**. Rotation and re-encryption stay unavailable until then. |

An existing install offers two choices. Both need `encryption.rotate`.

- **Back up and switch** (recommended). McHarbor writes an instance backup named
  "pre-key-ring upgrade", then creates the key ring. If the backup fails, nothing is
  switched and the error is shown.
  - The backup is sealed with the stored key of an instance-backup schedule. McHarbor tries
    every schedule's key, enabled schedules first, then the oldest.
  - When no schedule key works, the dialog asks for a backup passphrase, twice, at least 12
    characters. McHarbor does not store it. Keep it: without it the backup cannot be opened.
  - The backup lands in the normal instance-backup list with trigger `manual` and no
    schedule, so no retention rule deletes it, on this host or at a storage location.
- **Switch without a backup**. A confirmation says that a downgrade then has no way back.

### Where the pre-switch backup is

The local copy is always in the instance-backup list (Settings → System → Instance backup),
in the export directory under the data directory. Once the local backup succeeded and the key
ring was created, the switch job copies it off the host as a separate step (the switch card
reads "Copying the backup … to its storage locations" meanwhile), through the same upload a
scheduled backup uses:

| The backup was sealed with | It is copied to |
|---|---|
| A schedule's stored key | Every storage location of that schedule |
| Your passphrase | Every storage location of the oldest enabled schedule |
| Your passphrase, and no enabled schedule has a storage location | Nowhere: it stays on this host only, and the panel says so |

The remote object is `mcharbor-instance/<file name>`, the same key a scheduled copy uses. A
failed copy never undoes or blocks the switch: the key ring already exists. The switch card
lists each location as **Copied to …** or **Copy to … failed**, with the reason behind the
error icon; `mcharbor encryption status` shows the same in its **BACKUP COPIES** column. The
switch itself is audited as `encryption.switch` when the ring is created, and the copy as a
second entry, `encryption.switch_backup_copy`, when the copy step finishes (at warning
severity when a location refused it). A node that lost the race to create the ring still
copies and audits its backup. The export's row in the instance-backup list shows the
per-location result too. A storage location's error is stored with credentials and tokens cut
out and every URL query string replaced by `?[REDACTED]` (a presigned URL signs there), here and
for scheduled backups alike; the host, path and status stay readable. A backup that stayed local, or whose copies failed, should be copied off the host
by hand before you rely on it for a downgrade.

The switch runs as a job on the node you used, and its progress is stored, so every node shows it
and it survives a restart. The result stays on the page for a week. If McHarbor stops in the
middle, the page says **The switch was cut off** about two minutes later, with what that means: nothing
was switched and you start again, or the key ring is active and you copy the backup off the
host yourself. `mcharbor encryption status` shows it as `interrupted`.

In a cluster any node can do the switch. If two nodes race, one ring wins, and the other node
reports **Another node created the key ring first**. When the backup was written while the
ring appeared, the status page says the backup is not a pre-switch copy.

### Going back to the old version

An older McHarbor cannot read the new format. The pre-switch backup lists the key-ring
migrations, so an older version refuses to restore it. To go back:

1. Restore the pre-switch backup on the new version.
2. Switch to the old image.

Keep the old master key with every old backup. A backup taken while a master-key change was
under way needs the previous key as well (see below).

### Audit exports and filter digests

The fingerprint key is new. Audit export signatures and audit-trail filter digests made
before the upgrade cannot be reproduced after it. Nothing verifies old ones. Re-export if you
need a signature from the new key.

## The Encryption panel

The panel shows:

| Part | Content |
|---|---|
| Status | Whether the key ring is loaded, the active data key, the master key source (environment variable `ENCRYPTION_KEY`; key file, which covers `/run/secrets/mcharbor_master_key`, `MCHARBOR_MASTER_KEY_FILE` and `ENCRYPTION_KEY_FILE`; or key file in the data directory) and, when the ring is not loaded, why (`pending_switch` or `key_check_failed`). |
| Key ring | Each key's id, kind (data key or fingerprint key), state (`active`, `retiring`, `retired`) and its created, activated and retired dates. The wrapped key itself is never shown or returned. |
| Re-encryption | The latest run: reason (rotation, started by an operator, follow-up, master key change), done of total values, start and finish time, the number of values that failed and the first failing column. |
| Plugin values | How many plugin values could not be converted yet, and how many tables were skipped. |
| Master key | **Change master key**, or the change that waits for a restart and the servers that still have to follow. Absent while the vault seal is on. |
| Previous master key | Whether `ENCRYPTION_KEY_PREVIOUS` is set or McHarbor keeps the previous key itself, whether it is still needed and why. |
| Old-style fingerprints | Agent and SCIM tokens still matched with the pre-ring fingerprint. |
| Actions | **Rotate data key**, **Start re-encryption**, and the two switch buttons while the switch is pending. |

### Key file warning

When the master key is the generated file in the data directory, the panel warns that a copy
of the data directory, or of a backup of it, is a copy of the key and of everything it
protects. To move the key:

1. Copy the key file to a place outside the data directory: mount it as the Docker secret
   `/run/secrets/mcharbor_master_key`, or put it in a root-only folder.
2. For a folder, set `MCHARBOR_MASTER_KEY_FILE` (or `ENCRYPTION_KEY_FILE`) to that path. The
   Docker secret needs no variable.
3. Restart McHarbor.
4. Delete the old file in the data directory.

The warning shows only for the data-directory source. A cluster keeps its existing readiness
rule on the key.

## Rotate the data key

Press **Rotate data key** and confirm. McHarbor:

1. Creates a new data key and makes it active. New writes use it at once.
2. Marks the previous key `retiring`.
3. Starts a re-encryption run that re-seals every stored value under another key.

A value that fails is logged by table and row, never by content, skipped, and counted. The
run reports the first failing column. Fix the cause, then press **Start re-encryption**.

A `retiring` key becomes `retired` only after a sweep finds no value under it and a second
sweep, at least 10 minutes later, still finds none. A retired key is kept in the ring and is
never deleted, so old backups and secret history still open. A key is not retired while any
known value still uses it.

Two nodes that rotate at the same moment cannot both win: the database allows one active key
per kind.

### Refusals (HTTP 409)

| Code | When |
|---|---|
| `err.encryption.pending_switch` | The install has not switched yet. |
| `err.encryption.run_active` | A re-encryption run is in progress. |
| `err.encryption.no_ring` | This node has no key ring loaded. |
| `err.encryption.rotation_race` | Another node rotated first. |

A rotate that answers `200` with `complete: false` committed the new key, and a later step
failed. Do not rotate again: the run is retried.

The switch route adds `err.encryption.not_pending_switch`, `already_switched`,
`switch_running` and `backup_unavailable` (all 409), and
`err.encryption.backup_passphrase_required` and `backup_passphrase_invalid` (400).

## Change the master key

Use this when the master key itself may have leaked. Press **Change master key** under
**Security → Management → Encryption** and confirm with your password or a code. It needs
`encryption.rotate` and a signed-in person; an API key is refused. Take an instance backup first:
backups made before the change still need the old key.

**With the vault seal on**, this card is not there. The seal replaces the master key itself, with
**Replace the master key** in its own panel; see [Vault seal](../vault-seal/README.md).

What happens depends on where the key is:

| Master key source | What McHarbor does |
|---|---|
| Key file in the data directory, one server | Replaces the file and moves the stored data at once. No restart. |
| Environment variable, secret or key file elsewhere, or several servers | Makes the new key, shows it **once**, and prepares the stored data. You put the key in place and restart. |

In the second case the old key keeps working until the restart, and **Cancel the change** drops the
new key as long as no server runs on it. If you lost the new key, cancel and start again. The panel
says where the key goes, and lists which servers already use it. Servers may restart one after the
other. A server that is offline when you start has to be accepted in the dialog: give it the new key
before it starts again.

McHarbor keeps the old master key itself, sealed under the new one, so
`ENCRYPTION_KEY_PREVIOUS` is not needed. It is deleted once nothing stored needs it. When every
running server uses the new key, McHarbor also makes a new data key and re-encrypts the stored
values.

If McHarbor stops halfway, start it again. Before the key file was replaced it starts on the old key
and drops the change; after that it starts on the new key and finishes it.

The refusals (409) are `err.encryption.master_pending`, `master_no_pending`, `master_in_use`
(a server already runs on the new key), `master_previous_in_use` (values still need an earlier key),
`master_nodes_offline`, `master_seal_on`, `master_demo` and `master_busy`, besides those of a
rotation.

### Without the interface

1. On every node, keep the old key and add it as `ENCRYPTION_KEY_PREVIOUS` or
   `ENCRYPTION_KEY_PREVIOUS_FILE`, in the same format as `ENCRYPTION_KEY`. Setting both is
   refused.
2. Set the new key as `ENCRYPTION_KEY` or `ENCRYPTION_KEY_FILE` on every node.
3. Restart every node together.

At start, McHarbor re-wraps the data keys with the new master key, in one transaction. It
re-seals the database configuration, accepts the cluster key check once under the old key, and
starts a re-encryption run for the old-format values. It audits `encryption.master_rewrap`
(`encryption.master_change` when the first ring is created in the same start), at warning
severity.

Keep `ENCRYPTION_KEY_PREVIOUS` until the panel says **Not needed any more**. The panel lists
what still needs it:

| Reason | Meaning |
|---|---|
| `v1_values` | A value in the old format that the new master key cannot open. The first blocking column is shown. |
| `legacy_fingerprints` | An agent or SCIM token still matched with the old fingerprint. It moves the next time it is used, and at start. |
| `database_config` | The database configuration is still sealed with the previous key. |
| `key_ring` | A data key is still wrapped by the previous master. |

On an install that has not switched yet, nothing re-seals the old values, so the previous key
stays needed until you switch and the first run finishes.

Once a key ring exists, a wrong master key refuses to start McHarbor. The message names
`ENCRYPTION_KEY(_FILE)` and `ENCRYPTION_KEY_PREVIOUS(_FILE)`, and nothing is written. An
install without a ring (one still waiting for the switch) keeps the old behaviour: the key
check failure is logged and McHarbor starts, with the switch unavailable on that node. A
missing or empty key file, bad base64 and a wrong length are refused in every case, without
quoting the key.

A backup taken while a master-key change was under way needs the previous key to restore.

## Clusters

Upgrade every node together: stop all nodes, upgrade, start. The new format is written from
the first start. A node that still runs the old version cannot read it, and a node still on
the old master key after another node re-wrapped keeps its old ring and fails its reload.

Nodes reload the ring when they meet an unknown key and every 30 seconds. A node still waiting
for the switch also loads the ring when an agent token or SCIM bearer does not match, so a token
issued on the node that switched works everywhere at once.

Stop the other nodes before a full or migration instance restore. McHarbor refuses either while
another node's heartbeat is current, or while the cluster status cannot be read, because that
node's background work, the re-encryption run included, would keep writing into the restored
database. `mcharbor restore --local`, run with every node stopped, is the offline override and
does not check the cluster.

## Instance backup and restore

A backup carries the master key material and the data key rows. A full restore brings both
back together. A selective restore leaves the target's key rows alone, opens copied values
with the backup's own ring, and re-seals them with the target's active data key. See
[Restore](../instance-backup/restore.md).

A restore pauses the re-encryption run and the 30-second ring reload for as long as it runs
and until McHarbor restarts. A batch whose run no longer exists after the restore is rolled
back, so the run never writes into the restored data.

## Limits

- **Plugins.** Plugin values are found by discovery: McHarbor re-encrypts any text cell in a
  `plugin_*` table that starts with an old-format or non-active key marker. A value embedded
  inside a larger JSON cell is re-encrypted only when the plugin declares where it is, with an
  [`encrypted-columns`](../../../development/contracts/capabilities.md#encrypted-columns)
  capability naming the column and the JSON paths; the rest of the cell is kept as written.
  An undeclared embedded value, or a declared one in a disabled plugin, is not converted. The
  panel counts the cells it could not convert, and a retiring key is not retired while any
  cell, declared or not, still names it. New plugin writes use the active key without a plugin
  change. No bundled plugin stores a sealed value inside JSON today.
- **A user value that itself starts with `enc:v1:`** is never re-sealed.
- **Error details.** The redaction that strips ciphertext from error details recognises the
  old format only. New-format ciphertext is not secret, and a stricter redaction waits for
  the next full plugin rebuild.
- **Retired keys are never deleted.**
- **No automatic rotation.** Rotation is always started by a person.

## Audit

Every action below is audited at warning severity, except a switch with a backup, which is
`info`.

| Action | When |
|---|---|
| `encryption.rotate` | A data key was rotated |
| `encryption.reencrypt` | A run was started, and when a run finished (with counts) |
| `encryption.switch` | The install switched to the key ring |
| `encryption.switch_backup_copy` | Where the pre-switch backup was copied, per storage location (warning when a location refused it) |
| `encryption.master_rewrap` | The data keys were re-wrapped with a new master key |
| `encryption.master_prepare` | A new master key was made on the Encryption page |
| `encryption.master_cancel` | That change was cancelled and the old key stays |
| `encryption.master_changed` | Every running server uses the new master key |
| `encryption.master_change` | The first ring was created during a master-key change |

No key material appears in the status response, the audit details, the logs or the support
bundle.

## Command line

`mcharbor encryption status|rotate|reencrypt|switch`. See the
[CLI reference row](../../../cli/README.md). `status` needs `settings.view`; the others need
`encryption.rotate`. `rotate` asks for confirmation unless you pass `--yes`.
`switch --no-backup` is irreversible and needs `--confirm key-ring`;
`switch --passphrase-file F` supplies the backup passphrase.

## Routes

| Route | Key |
|---|---|
| `GET /api/encryption/status` | `settings.view` |
| `POST /api/encryption/rotate` | `encryption.rotate` |
| `POST /api/encryption/reencrypt` | `encryption.rotate` |
| `POST /api/encryption/master-key` | `encryption.rotate` and a step-up window (body `{ acceptOffline? }`) |
| `DELETE /api/encryption/master-key` | `encryption.rotate` and a step-up window |
| `POST /api/encryption/switch` | `encryption.rotate` (body `{ withBackup, passphrase? }`) |

## Related

- [Instance backup](../instance-backup/README.md)
- [Supportability](../support/README.md): the pre-upgrade check and the encryption-key warning
- [High availability](../high-availability/README.md)
