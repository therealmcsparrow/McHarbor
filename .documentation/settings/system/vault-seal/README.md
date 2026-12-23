# Vault seal

**Security → Management → Encryption** · `/security?tab=encryption`

With the vault seal on, the master key is never stored in plain form. After every restart someone (or a file you
place) must unseal McHarbor before it can use stored secrets. The seal is optional and off by default.

## What it protects against

- A copy of the data directory, a disk, a VM snapshot or the database: none of them holds a usable key.
- An instance backup made while the seal is on: it holds no master key either.
- `ENCRYPTION_KEY` leaking through `docker inspect`, a compose file or CI logs: it is no longer needed.

It does **not** protect against someone with root on a running, unsealed host, a hijacked administrator session, or
secrets already handed to a container. The session secret (`MCHARBOR_SECRET`), the HTTPS key in `DATA_DIR/tls/`, the
container backup key file and the database connection string stay outside the seal, because McHarbor runs while sealed.

## Permissions

| Key | What it unlocks |
|---|---|
| `settings.view` | Read the seal's configuration (`GET /api/seal/config`) |
| `seal.manage` | Every change, together with a step-up window (password or one-time code) |

Unsealing itself needs no permission: the passphrase, share or recovery key is the proof.

## Turning it on

**Turn on the seal** asks what people open it with:

- **One passphrase** of at least 15 characters.
- **Key shares, one per person**: 2 to 10 shares, of which a number you choose (at least 2) is needed. Each holder
  enters their own share.

McHarbor then makes a new master key that exists only inside the seal, removes `DATA_DIR/.encryption_key`, and
encrypts all secrets again under a new data key. The **recovery key** and the shares are shown once.

If `ENCRYPTION_KEY` or `ENCRYPTION_KEY_FILE` is set, remove it yourself; the panel warns until you do. It then opens
nothing current, only backups from before the seal.

**If every credential is lost, every stored secret is lost.** Keep the recovery key apart from the passphrase.

## While McHarbor is sealed

| Works | Refused with `503 err.seal.vault_sealed` | Waits for the unseal |
|---|---|---|
| The interface, metrics, and actions on containers, images, volumes and networks | Deploys that use a secret, reveals, registry pulls with a password, saving a credential, opening a workflow | GitOps, scheduled backups, workflow triggers, SCIM polling, audit log forwarding, licence check-in |
| Agents McHarbor already knew, and the licence status | Sign-in with a one-time code or single sign-on (`err.seal.sign_in_sealed`) | Alert and push notifications (up to 500 channel messages are kept in memory; a restart loses them) |
| Sign-in with a password | Signed webhooks and SCIM requests, with `Retry-After` | |

An agent whose token you typed yourself, or that never connected since the upgrade, connects again after the unseal.
A workflow that is running when you choose **Seal now** fails at its next step that needs a secret.

## Unsealing

- **In the browser:** `/unseal`, linked from the banner and the sign-in page.
- **On the command line:** `mcharbor unseal`, `mcharbor unseal --share`, `mcharbor unseal --recovery`, each with
  `--stdin` for a script. No API key is needed.
- **By file**, for an unattended restart: see below.

From the tenth wrong attempt in a row, the next one has to wait 1 minute, then 2, 4 and so on up to an hour. A
signed-in user with `seal.manage` is not held up by that.

### Unsealing by file

Under **Auto-unseal keys**, **Add a key** shows one line once. Save it as a file, and either set
`MCHARBOR_UNSEAL_FILE` to its path or mount it as `/run/secrets/mcharbor_unseal`. Make one key per node, so you can
revoke them separately. The seal is then only as safe as the place the file is kept.

McHarbor refuses the file, stays sealed and says why in the panel when the file is inside the data directory, can be
read by everyone, belongs to another user than McHarbor or root, comes from an older seal, or was revoked. Docker
Swarm and Kubernetes mount secrets readable by everyone unless you set the mode:

```yaml
# Docker Swarm
services:
  mcharbor:
    secrets:
      - source: mcharbor_unseal
        mode: 0400
```

```yaml
# Kubernetes; with a non-root user, set fsGroup and use defaultMode 0440
volumes:
  - name: unseal
    secret:
      secretName: mcharbor-unseal
      defaultMode: 0400
```

With a file-based secret in plain Docker Compose, run `chmod 0400` on the file itself. On Windows the access check is
not made; restrict the file yourself.

## Changing it

| Action | What it does |
|---|---|
| **Change passphrase** | A new passphrase for the same master key |
| **Reissue shares** | New shares, or a switch between shares and a passphrase. The old ones stop working |
| **Replace the master key** | A new master key and new credentials for everyone, auto-unseal files included, and all secrets encrypted again. Use it when an old credential and a database copy may have leaked |
| **Seal now** | Drops the key on every node |
| **Reset credentials** | A new passphrase and recovery key without the old ones, from an unsealed node. Every administrator is notified. It can be turned off under **Settings** in the panel |
| **Turn off the seal** | Writes the master key back to the data directory. On a shared database the key is also shown once, for `ENCRYPTION_KEY_FILE` on the other nodes |

While the seal is off, the master key is changed on the same page with **Change master key**; see
[Encryption](../encryption/README.md#change-the-master-key).

These need the passphrase or the recovery key (**Seal now** and **Reset credentials** do not). With shares, **Ask the
share holders** opens a request of 15 minutes; when enough holders entered their share on `/unseal`, the administrator
who asked can make one change. They stay in the web interface, because an API key cannot hold a step-up window.

## Several nodes

**Beta:** the seal is not yet tested with several servers behind a load balancer. Try your own failover before you rely on it.

Every running node must have this version before you turn the seal on. A change on one node reaches the others within
a few seconds.

- **Restarted nodes, automatic (default):** an unsealed node passes the key to a restarted one, encrypted for that
  process only. Someone who has both `MCHARBOR_SECRET` and write access to the database could obtain the key this way.
- **Restarted nodes, pairing code:** the sealed node shows a code on `/unseal`; an administrator enters it under
  **Nodes → Hand over the key**.
- Shares can be entered on any node. An administrator who asked the holders for approval must make the change on the
  node that asked, so use a load balancer with sticky sessions for that.

## Backups

An instance export made with the seal on holds no key. Restoring all of it gives an instance that starts sealed and
opens with a credential **that was valid when the export was made**. Restoring single categories from it
asks for one of those credentials too (passphrase, recovery key or enough key shares), because their values are sealed
with a key only it opens. It is used for that one restore, in memory, and never stored; the values are sealed again
under this instance's own key, and this instance's seal is left as it is. On the command line:
`mcharbor restore --local` with `--seal-passphrase-file`, `--seal-recovery-key-file` or `--seal-shares-file`. Restoring an export from an install without the seal turns the seal off.

## When everything is lost

Try, in this order: the recovery key, **Reset credentials** on a node that is still unsealed, an auto-unseal file, the
spare shares. If none is left, stop McHarbor, copy the database and the data directory, and run
(with the same database settings McHarbor starts with):

```bash
docker run --rm -it -v <mcharbor-data-volume>:/app/data <mcharbor-image> \
  /app/mcharbor seal-reset --i-understand-data-loss
```

It asks you to type `RESET`, then destroys every stored credential, deletes two-factor enrolments, empties sealed
workflows and sets them inactive, and starts over with a new key and the seal off. Vault secrets stay listed and are
unreadable until you give each a new value. Containers, stacks without secrets, images, users and history are untouched.

## Audit

Every change, unseal, refused attempt, handover and accepted share is written to the audit log under `seal.*`. No
passphrase, share or key is ever logged.
