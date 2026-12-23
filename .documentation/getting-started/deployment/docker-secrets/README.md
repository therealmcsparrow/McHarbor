# Root secrets as Docker secrets

McHarbor runs on four root secrets: the master key that unseals every encrypted value in the
database, the session secret that signs sessions and node-to-node calls, the connection string
of an external database, and the backup key. Each one is read from a file under
`/run/secrets/` before any environment variable. An environment variable still works, but it is
part of the container's configuration (every `docker inspect` and anything with socket access
shows it, and so does `/proc/1/environ`), so McHarbor logs a deprecation warning at every start
that uses one.

Nothing changes for an install that does not mount these files: it starts exactly as before,
with the same key.

## Where each secret is read from

The first source that is set wins. A file under `/run/secrets/` that does not exist is skipped.

| Secret | 1. Docker secret | 2. Path variable | 3. Path variable | 4. Variable (deprecated) | 5. Fallback |
|---|---|---|---|---|---|
| Master key | `/run/secrets/mcharbor_master_key` | `MCHARBOR_MASTER_KEY_FILE` | `ENCRYPTION_KEY_FILE` | `ENCRYPTION_KEY` | generated `$DATA_DIR/.encryption_key` |
| Session secret | `/run/secrets/mcharbor_secret` | `MCHARBOR_SECRET_FILE` | — | `MCHARBOR_SECRET` | generated `$DATA_DIR/.secret` |
| Database connection string | `/run/secrets/mcharbor_db_dsn` | `MCHARBOR_DB_DSN_FILE` | — | `MCHARBOR_DB_DSN` | none (SQLite needs none) |
| Backup key | `/run/secrets/mcharbor_backup_key` (`BACKUP_ENCRYPTION_KEY_FILE`, which defaults to this path) | — | — | none | no backup encryption |

`MCHARBOR_MASTER_KEY_FILE` is for a mount somewhere other than `/run/secrets/`, such as a
Kubernetes secret volume at another path. It is a path, not a secret.

### Key format

The master-key file (`/run/secrets/mcharbor_master_key` or the file `MCHARBOR_MASTER_KEY_FILE`
names) takes 32 bytes in any of three forms: base64 of 32 bytes, 64 hex characters, or the 32 raw
bytes. Surrounding whitespace is trimmed. This is the rule the backup key has always used.
`ENCRYPTION_KEY` and `ENCRYPTION_KEY_FILE` keep their old rule, base64 only, so an existing value
opens the same data it always has.

### When McHarbor refuses to start

| Situation | Why |
|---|---|
| A file under `/run/secrets/` exists but cannot be read, or is empty | It was mounted on purpose; starting with a generated key instead would seal new data under a key no other node has |
| A `_FILE` variable names a file that is missing, unreadable or empty | Same reason |
| A variable and its own `_FILE` form are both set (`ENCRYPTION_KEY` and `ENCRYPTION_KEY_FILE`) | Unchanged from earlier releases |
| Two sources are set and hold **different** values, for example `/run/secrets/mcharbor_master_key` and `ENCRYPTION_KEY` | McHarbor could not tell which key sealed the data. The log names both sources: `ENCRYPTION_KEY: /run/secrets/mcharbor_master_key and ENCRYPTION_KEY hold different values, keep one` |
| `/run/secrets/mcharbor_master_key` holds something that is not a 32-byte key | `master key from /run/secrets/mcharbor_master_key: key must be 32 raw bytes, 64 hex characters, or base64-encoded 32 bytes` |

Two sources that hold the **same** value are fine. The master key is compared as bytes, so a
base64 file and a hex variable for one key agree. This is what lets you add the file before you
remove the variable.

When the master key is not the one the database was written with, the existing key check stops
the start as it always has (see [Encryption](../../../settings/system/encryption/README.md)). To replace
the master key, let McHarbor make the new one first:
[Change the master key](../../../settings/system/encryption/README.md#change-the-master-key).

## The deprecation warning

At every start, once per variable:

```
level=WARN msg="a root secret is set through an environment variable, which is deprecated: every docker inspect and /proc/1/environ shows it; mount it as a Docker secret file instead" variable=ENCRYPTION_KEY secret_file=/run/secrets/mcharbor_master_key
```

It names the variable and the file that replaces it, never the value. It is logged for
`ENCRYPTION_KEY`, `MCHARBOR_SECRET` (only when you set it; the secret McHarbor generates into the
data directory never warns) and `MCHARBOR_DB_DSN`. A variable still warns
when a secret file holding the same value wins over it, until you remove it.

The backup key is read only from its file. A backup-key variable left over from an older
compose file is ignored, and the start logs a warning saying so.

## Moving an existing install off environment variables

Do this on every node of a cluster, with the same files.

1. Write each value into a file under `secrets/` next to your compose file. Keep the exact value
   you run with today:

   ```bash
   mkdir -p secrets
   printf '%s' "$ENCRYPTION_KEY" > secrets/mcharbor_master_key
   printf '%s' "$MCHARBOR_SECRET" > secrets/mcharbor_secret
   printf '%s' "$MCHARBOR_DB_DSN" > secrets/mcharbor_db_dsn      # external database only
   chown 1000:1000 secrets/*
   chmod 0400 secrets/*
   ```

   An install that never set `ENCRYPTION_KEY` uses the key McHarbor generated in the data
   directory; copy that file instead: `cp <data volume>/.encryption_key secrets/mcharbor_master_key`.
   The raw 32 bytes are accepted as they are.

2. Mount them in the McHarbor service:

   ```yaml
   services:
     mcharbor:
       secrets:
         - source: mcharbor_master_key
           target: mcharbor_master_key
           mode: 0400
         - source: mcharbor_secret
           target: mcharbor_secret
           mode: 0400

   secrets:
     mcharbor_master_key:
       file: ./secrets/mcharbor_master_key
     mcharbor_secret:
       file: ./secrets/mcharbor_secret
   ```

3. Restart (`docker compose up -d`). Because the file and the variable hold the same value,
   McHarbor starts and the log still shows the deprecation warning for the variable.
4. Remove `ENCRYPTION_KEY`, `MCHARBOR_SECRET` and `MCHARBOR_DB_DSN` from the service's
   `environment:` and from any `.env` file, and restart again. The warnings are gone.
   The Encryption panel under **Security → Management → Encryption** now shows the master key source as a key file.
5. Keep a copy of `secrets/mcharbor_master_key` wherever you keep other production secrets. A
   data volume restored without it is a database of values nothing can read.

An install that used the generated `$DATA_DIR/.encryption_key` stops reading it once the secret
file is mounted. McHarbor does not delete it. Once the install has started on the secret file,
removing the copy from the data directory is up to you; a copy of the data volume is then no
longer a copy of the key.

An install that set `ENCRYPTION_KEY_FILE` to a secret under another name, such as
`/run/secrets/mcharbor_encryption_key` from an older HA template, keeps working without a warning,
since it is a file. The HA template now mounts the key as `mcharbor_master_key`; see
[High availability](../../../settings/system/high-availability/README.md#shared-keys-as-docker-secrets)
for the rename.

## Kubernetes and Swarm

Under Swarm and Kubernetes a secret is held in memory (tmpfs) and never touches the node's disk.
Mount the Kubernetes secret at `/run/secrets/mcharbor_master_key`, or anywhere else and set
`MCHARBOR_MASTER_KEY_FILE` to that path.
The Helm chart in `deploy/helm/mcharbor` and the manifests rendered from it already do this:
see [Kubernetes](../kubernetes.md).

## Native installs

The deb, rpm and tarball installers keep the master key in `/etc/mcharbor/master.key` and set
`MCHARBOR_MASTER_KEY_FILE` to it; an upgrade moves an older install's `ENCRYPTION_KEY` there.
See [Native Linux install](../../installation/native-linux.md#4-configuration).

## Limits

- **Plain Docker Compose stores the file on the host.** `secrets: { file: ./secrets/... }` bind-mounts
  a host file read-only into the container. The key is out of the container's configuration and
  out of the data volume, but it is still a plaintext file on the host. Root on the host can read
  it; McHarbor must read it unattended, so nothing can prevent that.
- **The HTTPS certificate and key** stay in `$DATA_DIR/tls/`, replaced through the settings page or
  `mcharbor tls upload`. No variable has ever carried them or their path, so there is nothing to
  move out of the environment.
- **Docker client certificates** for a TCP daemon are read by the Docker client from the
  directory `DOCKER_CERT_PATH` names (`ca.pem`, `cert.pem`, `key.pem`). The variable is a path, not
  a secret. To keep the files out of the data volume, mount them as Docker secrets with the targets
  `ca.pem`, `cert.pem` and `key.pem` and set `DOCKER_CERT_PATH=/run/secrets`.
- **The remote agent** still takes `MCHARBOR_AGENT_TOKEN` as a variable.

## Related

- [Configuration → Secrets](../../configuration/README.md#secrets)
- [Encryption](../../../settings/system/encryption/README.md)
- [High availability → Shared keys as Docker secrets](../../../settings/system/high-availability/README.md#shared-keys-as-docker-secrets)
- [Compose](../compose.md)
