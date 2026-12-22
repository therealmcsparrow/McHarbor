# Agent Token Storage

Where the agent reads its token from, how it seals a token it was given in its environment, and
what that does and does not protect.

The agent token (`agt_…`) is the agent's only credential. Until now it had to sit in
`MCHARBOR_AGENT_TOKEN` for the life of the install: in the systemd unit, the container's
environment, a compose file or a shell history. Each of those is a place tokens leak from
(`docker inspect`, `docker compose config`, `systemctl show`, `/proc/<pid>/environ`, a
backup of `/etc`). The agent now reads the token from a file or a systemd credential, and
seals a token it found in its environment so the variable can be removed.

## Where the token comes from

At start the agent takes the first of these that is present:

| Order | Source | Set up by |
|---|---|---|
| 1 | The file named by `MCHARBOR_AGENT_TOKEN_FILE` | You. A missing or unreadable file stops the agent; it does not fall through |
| 2 | `/run/secrets/mcharbor_agent_token` | A Docker or Compose secret called `mcharbor_agent_token`, or the install script's container path |
| 3 | `$CREDENTIALS_DIRECTORY/mcharbor_agent_token` | systemd `LoadCredential=` or `LoadCredentialEncrypted=`; the install script's binary path |
| 4 | The seal, `$MCHARBOR_DATA_DIR/token.sealed` | The agent itself, or `mcharbor-agent token seal` |
| 5 | `MCHARBOR_AGENT_TOKEN` | Older installs. Deprecated, still supported |

A source that is present but broken (an empty secret file, a seal that no longer opens with no
`MCHARBOR_AGENT_TOKEN` to fall back on) stops the agent with a message naming it, rather than
silently trying an older token.

The start log names the source and a fingerprint, never the token:

```text
level=INFO msg="agent token loaded" source="systemd credential" fingerprint=sha256:1a2b3c4d5e6f
```

The fingerprint is the first 12 hex digits of the token's SHA-256.

## Moving an existing install off `MCHARBOR_AGENT_TOKEN`

Nothing has to be done for an existing install to keep working. An agent that still gets its
token from `MCHARBOR_AGENT_TOKEN` logs a deprecation warning at start, and after its first
successful connection it seals the token into its data directory and logs:

```text
level=WARN msg="the agent token is now sealed; remove MCHARBOR_AGENT_TOKEN from the agent's unit, compose file or docker run command" scheme=aes-gcm
```

From then on the variable can be removed. While it is still set and matches the seal, the agent
uses the seal and warns `MCHARBOR_AGENT_TOKEN is set but not used` at each start.

If `MCHARBOR_AGENT_TOKEN` is set to a **different** token than the seal holds, what happens
depends on whether the seal has seen it. Every seal records the SHA-256 of the tokens it replaced
(up to 16). A variable holding one of those is stale: the seal wins, and the agent warns
`MCHARBOR_AGENT_TOKEN holds a token the seal has replaced`. Any other value is new to the seal
(a regenerated token pasted into the unit or compose file): the variable wins and replaces the seal
once it authenticates. That keeps the old way of rotating a token working, without a forgotten
variable undoing a `token seal`.

On **Windows** the seal uses Windows data protection: it opens only for the account that made it, on that
machine. Moving the agent to another account needs `MCHARBOR_AGENT_TOKEN` once, or `token seal` as that
account.

A container install only keeps its seal across a recreate when `/var/lib/mcharbor-agent` is a
volume. Without one the seal is lost with the container, and the agent seals the variable
again on the next start, so the variable cannot be removed.

Re-running the install script is the other way off the variable: it writes the token as a
systemd credential, or seals it into the container's data directory (see below).

## What the install paths do

| Path | Token hand-over |
|---|---|
| Install script, binary, systemd 250+ with `systemd-creds` | `systemd-creds encrypt` into `/etc/mcharbor-agent/agent-token.cred`, read through `LoadCredentialEncrypted=mcharbor_agent_token:…` |
| Install script, binary, systemd 247 to 249 | A `0600` root file `/etc/mcharbor-agent/agent-token`, read through `LoadCredential=mcharbor_agent_token:…` |
| Install script, binary, no systemd | `mcharbor-agent token seal --stdin` into the data directory, then the agent starts with no token in its environment |
| Install script, container | The image itself seals the token into `$MCHARBOR_DATA_DIR` (the directory the agent container mounts), reading it on stdin; a second run checks with `token status`, through the same mount and user mapping, that the seal opens. Nothing is written on the host outside that directory |
| SSH deploy, binary or container | The same as the install script. The deploy script, which carries the token, is sent over SSH on stdin, not as the remote command, so it is not in any process's arguments on the host |
| The served agent or image predates this, or a step fails | `MCHARBOR_AGENT_TOKEN`, as before. The script probes the agent with `mcharbor-agent token help` first, and every write is checked, so a failure falls back rather than stopping the install |

The systemd unit is created `0600` before anything is written into it, on every path. Where it
still carries `Environment=MCHARBOR_AGENT_TOKEN=`, mind that `systemctl show mcharbor-agent` prints
a unit's environment to any user who asks, whatever the file's mode.

The encrypted credential is written with `--tpm2-pcrs=` (no PCR binding), so a firmware or Secure
Boot change does not lock the agent out, and is decrypted back once before the unit uses it. On a host
with a TPM and systemd 252 (Debian 12) such a credential never opens again, so McHarbor then encrypts
it with the host key alone (`--with-key=host`). `mcharbor-agent token seal` makes the same check, and
uses its own encryption when neither form opens.

The **Docker** and **Binary** snippets in the **Add environment** dialog hand the token to
`mcharbor-agent token seal --stdin` before the agent starts, and the **Compose** snippet mounts it as a
secret file, so it is in no container environment or unit file. They need an agent from this release or
newer. An agent McHarbor provisions itself still gets `MCHARBOR_AGENT_TOKEN` and seals it on its first
connection as described above.

### A Compose secret by hand

```yaml
services:
  mcharbor-agent:
    image: mcharbor-agent:current
    secrets:
      - mcharbor_agent_token
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock
      - mcharbor-agent-data:/var/lib/mcharbor-agent
secrets:
  mcharbor_agent_token:
    file: ./mcharbor_agent_token
volumes:
  mcharbor-agent-data:
```

`./mcharbor_agent_token` holds the token on one line; make it `chmod 600`. Plain `docker compose`
bind-mounts that file, so the token is still a file on the host, just not in the container's
environment.

## The seal

`$MCHARBOR_DATA_DIR/token.sealed` (default `/var/lib/mcharbor-agent/token.sealed`), mode `0600`,
owned by the user the agent runs as. It is written atomically (temporary file, `fsync`, rename).
The seal is opened without following a symlink and checked on the open file: the agent refuses a
seal that is not a regular file or is owned by another user, refuses one in a data directory that
another user owns or that group or others can write, and resets a seal that group or others can
read back to `0600`, with a warning.

Two schemes, chosen when the seal is written:

| Scheme | Used when | What opens it |
|---|---|---|
| `systemd-creds` | A native agent, running as root, on a systemd host with `systemd-creds` | `systemd-creds decrypt`: the host key in `/var/lib/systemd/credential.secret`, plus the TPM2 when the host has one |
| `dpapi` | A Windows agent | Windows data protection, for the Windows account that made the seal, on the same machine. Run `token seal` as the account the agent runs as |
| `aes-gcm` | Everything else, including every container install | AES-256-GCM under a key derived (HKDF-SHA256) from a random 32-byte salt stored inside the seal, plus `/etc/machine-id` on a native agent |

If `systemd-creds encrypt` fails, the agent falls back to `aes-gcm`. The agent's own
`systemd-creds` seal also binds no PCRs. A container agent never binds the machine id: inside a
container `/etc/machine-id` belongs to the image, and an agent update could change it. Nor does a
native agent whose machine id is not 32 hex digits (`uninitialized` on a first boot, an empty
file): `token status` shows `machine-bound false` then. Seals written before the salt moved inside
the seal keep their `token.salt` file, which still works and is removed at the next seal.

### What the seal protects, and what it does not

The agent has to open the seal unattended, so anything that can act as the agent's user on that
host (root, in practice) can open it too. Be clear about what that leaves:

- **It does protect** against the token turning up in `docker inspect`, `docker compose config`,
  `systemctl show`, the process environment, a shell history, or a copy of the unit file or
  compose file. Those are where agent tokens are realistically leaked from.
- **It does protect**, for a machine-bound `aes-gcm` seal on a native agent, against the seal being
  copied to another machine and used there: without that machine's id it does not open. The
  machine id is not a secret (any local user can read it), so this stops a stray copy, not someone
  who also has the id. With the
  `systemd-creds` scheme and a TPM2 the same holds, and a copy of the whole disk does not open
  it either.
- **It does not protect** against root on the agent host. On a container install, or for a seal
  that is not machine-bound, the protection is the file's permissions and nothing more: treat
  `token.sealed` as the token.
- **It does not protect** the plain file the install script writes for `LoadCredential=`. That is
  a root-only file, which is better than a unit's environment, but it is not encrypted.

Agent tokens are scoped to one environment and can be regenerated at any time, which invalidates
the old one. That is the real mitigation for a token taken from a compromised host.

### When the seal stops opening

An `aes-gcm` seal on a native agent stops opening if `/etc/machine-id` changes, for example on a
cloned virtual machine. A `systemd-creds` seal stops opening if the host key or the TPM2 is
reset. Either way the agent says so at start. Set `MCHARBOR_AGENT_TOKEN` once and restart (the
agent re-seals after it connects), or seal the token directly:

```bash
sudo mcharbor-agent token seal --stdin < token.txt
```

A host whose `LoadCredentialEncrypted=` credential no longer decrypts does not start the unit at
all; re-run the install script.

## The `token` command

Run on the agent host, as the user the agent runs as (root for every install path McHarbor
offers). None of these contacts McHarbor, and none prints the token.

| Command | What it does |
|---|---|
| `mcharbor-agent token status` | The install kind; the seal's path, mode, scheme, whether it is machine-bound and whether it opens; whether `systemd-creds` is usable; and the source the agent would use at start, as seen from this shell. Exit 0 when a token would be found, 1 when not |
| `mcharbor-agent token seal --stdin` | Seals the token read from standard input. It warns that a `MCHARBOR_AGENT_TOKEN` the seal did not replace, left in the unit (`Environment=`), compose file or `docker run`, overrides the seal at start |
| `mcharbor-agent token seal` | Seals the token from the first configured source other than the seal: the token file, the secret, the credential, or `MCHARBOR_AGENT_TOKEN` |
| `mcharbor-agent token forget --yes` | Removes the seal (and an old separate `token.salt`). Without `--yes` it refuses (exit 2) |
| `mcharbor-agent token help` | The usage text |

Every command takes `--data-dir DIR`, defaulting to `MCHARBOR_DATA_DIR` and then
`/var/lib/mcharbor-agent`. On a container install, run them inside the container:
`docker exec mcharbor-agent mcharbor-agent token status`.

`token status` run from a shell cannot see a systemd credential: those are only given to the
service. It says so. Run on a host whose agent is a container, it reads the host's data directory,
not the container's volume, and says where to look instead.

Child processes the agent starts (Compose, buildx, host shells, capability installs) never inherit
`MCHARBOR_AGENT_TOKEN`, `MCHARBOR_AGENT_TOKEN_FILE` or `CREDENTIALS_DIRECTORY`.

## Rotating a token

**Rotate token** on the environment's agent card, or `mcharbor agent rotate-token <environment-id>`, gives a
connected agent a new token over its own connection. Nobody sees the token and the agent stays connected.
McHarbor accepts the old and the new token until the agent has stored the new one in its seal; if the answer
is lost, the agent's next sign-in decides which one stays. A token still in a unit, secret file or variable is
then stale and loses to the seal, so nothing has to be edited on the host. It needs:

- An agent of this release or newer that is connected.
- For a container agent, a volume on `/var/lib/mcharbor-agent`, or the token would be lost with the container.

An agent that is offline or lost its token needs a new one by hand: **Regenerate token** in McHarbor (the old one
stops working at once), then any of these:

- Re-run the install script (it writes a new credential, or a new seal for a container).
- `sudo mcharbor-agent token seal --stdin` with the new token, then restart the agent.
- Put the new token in `MCHARBOR_AGENT_TOKEN` and restart; the agent replaces the seal once it
  authenticates.
