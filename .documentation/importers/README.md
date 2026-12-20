# Importers: Portainer, Dockge and Arcane

Moves stacks from another tool into McHarbor in one sitting. Every stack is shown for review,
credentials go into the vault, and nothing is started until you deploy it.

Open it under **Docker → Import stacks** (`/stacks/import`), or use `mcharbor import`.

## Sources

| Source | How it is read | Versions |
|---|---|---|
| Dockge | Finds the `louislam/dockge` container on the environment, takes the stacks folder from `--stacksDir`, `DOCKGE_STACKS_DIR` or `/opt/stacks`, and maps it to the host folder of its mount. Reads `<stacks>/<name>/` with `compose.yaml`, `docker-compose.yaml`, `docker-compose.yml` or `compose.yml`, the stack's `.env`, and the shared `global.env` at the root | 1.x |
| Arcane | Finds the `getarcaneapp/manager` (or older `getarcaneapp/arcane`) container. Roots come from `ARCANE_PROJECTS_DIRECTORY` (3.x), `PROJECTS_DIRECTORY` (2.x) or `/app/data/projects`, plus `ARCANE_PROJECTS_DIRECTORIES`; the depth from `ARCANE_PROJECT_SCAN_MAX_DEPTH` (1 when unset, at most 5). Override files (`compose.override.yml`/`.yaml`) are merged and named in the review, and `COMPOSE_FILE` in `.env` takes precedence over file names | 2.x, 3.x |
| Portainer API | `X-API-Key` access token against `/api/system/version` (or `/api/status`), `/api/endpoints`, `/api/stacks`, `/api/stacks/{id}/file` and `/api/registries` | 2.x |
| Portainer backup | An uploaded `.tar.gz` or `.tar.gz.encrypted` backup, read as a stream. The database (`portainer.db`) is read with bbolt, read-only; compose files come from `compose/<id>/` and its `v<N>` or commit sub-folders | 2.x, before and after 2.19 |

A version the importer knows to be unsupported (Dockge 2, Arcane 1 or 4, Portainer 1 or 3) is refused
with `err.importer.unsupported_version`. When a Dockge or Arcane image carries no version (`latest` and no
OCI version label), the scan goes ahead with a "version could not be read" warning.

When the Dockge or Arcane container is gone, tick **Read the folder directly** and give the host folders.
Every folder scan, detected or given, is recorded in the audit log as `import.host_path_read` with the
paths it read.

Folders are read through two short-lived helpers on the environment, both binding the folder read-only:
one lists the allow-listed files with `find` (symlinks are not followed), the other serves each file
through the archive endpoint. Nothing is extracted on the host, and it works over the remote agent.

## The review

Each stack shows a state: **Ready**, **Warning**, **Blocked**, **Skipped**, **Imported** or **Failed**.
A blocked item cannot be imported until its finding is resolved or the item is skipped. A failed item
keeps the server's message behind its error button.

**Review** opens one item:

- **Stack name**: the original project name by default, so `compose up` adopts the containers the old
  tool started and named volumes (`<project>_data`) keep their data. Renaming warns about that.
- **Target environment**: the environment the folder was read from, for Dockge and Arcane. Portainer
  stacks show their Portainer environment name and need a target chosen.
- **Findings**: a fixed container name, published host ports, privileged mode, host networking, a build
  context, `env_file` paths (only `.env` is imported), `configs`/`secrets` files, `extends`, a name that
  McHarbor already manages (blocking), and more. Nothing is dropped silently.
- **Bind mounts**: each relative bind (`./data`) with its host folder, its size, and how many running
  containers of the old stack still use it. Choose per mount:
  - **Keep at the original folder** (default when the folder is known): the bind is rewritten to the
    absolute path. The folder stays shared with the old tool until you remove it there.
  - **Copy into the data root**: the data is copied into the stack's folder under McHarbor's data root
    when you import. Needs a data root on the target environment, the same environment the stack was
    read from, a folder inside the stack folder, and the old stack stopped (the import refuses while its
    containers run).
  - **Start empty**: the bind stays relative and the stack gets a new, empty folder.
- **Git source** (Portainer Git stacks): the repository, reference and file path. **Plain compose**
  imports the current file and records the repository in the stack description; later Git changes are
  not followed. **GitOps source** is shown but not available in this release.
- **Environment**: the `.env` table of the stack `.env` import. Credential-looking values are masked and
  ticked for the vault under `<STACK>_<KEY>`; a name that is taken gets `_IMPORTED` appended by default.
- **Registry password**: Portainer's API never returns registry passwords, so every API registry asks for
  its password. A backup of an unencrypted database carries them.

Swarm and Kubernetes stacks are listed with the reason they are skipped: importing one needs the Swarm
or Kubernetes plugin to accept a stack, which no plugin offers yet.

## Applying and deploying

**Import approved items** creates each approved stack stopped, imports its environment through the stack
`.env` import (vault rows included), copies data where asked, and creates registries with their password
as a vault secret `REGISTRY_<NAME>_PASSWORD` linked to the registry. Each stack is all or nothing: if the
environment import or the copy fails, the stack is removed again and the vault secrets the import made are
removed with it.

Nothing is started. Each imported row offers **Deploy** (a confirm, then the stack's own deploy route);
**Deploy all imported stacks** deploys them one after the other.

**Discard import** deletes the session's staged files and credentials. Imported stacks stay.

## Permissions

| Action | Key |
|---|---|
| Every import route and the page | `imports.manage` (scope environment; no preset grants it) |
| Seeing or changing a session | `imports.manage` on the environment the session was read from; a Portainer session belongs to no environment and needs the global grant. Sessions of other environments are not listed and read as not found |
| Importing a stack | also `stacks.manage` on the target environment |
| Vault rows | also `secrets.manage` and `secrets.use` on the target environment |
| Importing a registry | also `registry.manage` and `secrets.manage` |
| Deploying an imported stack | `stacks.manage` (the stack deploy route) |

## Routes

| Route | What it does |
|---|---|
| `GET /api/imports/detect/{kind}?env=` | Finds the Dockge or Arcane container and reports its version and host folders |
| `POST /api/imports/scan/{dockge\|arcane}?env=` | Reads the folders into a session (`roots`, `depth`, `hostFolder`) |
| `POST /api/imports/scan/portainer` | Reads a Portainer API (`url`, `token`, `caPem`) |
| `POST /api/imports/scan/portainer-backup` | Multipart upload: `file`, `password`, `secretKey` |
| `GET /api/imports`, `GET /api/imports/{id}` | Sessions, and one session with its items |
| `PUT /api/imports/{id}/items/{itemId}` | Saves one item's review |
| `POST /api/imports/{id}/apply` | Imports the approved items (`items` limits it) |
| `DELETE /api/imports/{id}` | Discards the session |

Audit actions: `import.scanned` (source kind and counts, never the URL, token or paths, severity
warning), `import.host_path_read`, `import.applied` (per item, with the vaulted secret names) and
`import.discarded`.

## Limits and secrets

- Upload at most 256 MiB; the archive at most 1 GiB unpacked and 50,000 entries; 1 MiB per compose or
  env file and 512 MiB for the database; a backup scan stops after 30 seconds.
- At most 500 stacks and 64 MiB of stack files per import.
- Archive entries are never extracted: names are cleaned, a name with `..` is dropped, links and devices
  are ignored, and only `portainer.db`, `portainer.edb` and compose and env files under `compose/<id>/`
  are kept, accepting a leading `/` and one wrapper folder.
- The Portainer address goes through McHarbor's outbound guard: loopback, link-local and cloud metadata
  addresses are refused, TLS is verified (against your CA when given), and at most two redirects are
  followed, never to another host or another scheme.
- The Portainer database is never opened inside the McHarbor server; that isolation is the safety net.
  A short-lived child process of the same binary first runs a check that picks the page size and meta
  pages the way bbolt does and walks every tree behind them (in range, reached once, bounded depth and
  total work, keys inside their pages), then reads the store with bbolt. The check turns most damaged or
  hostile files into a clean refusal, but it is a filter, not a guarantee: anything it misses can at most
  crash or stall the child. At most two children run at once, and a third upload is refused with
  `err.importer.busy` to retry later. Each child has a 20-second
  limit, a cap on its answer, no inherited environment, and on Linux its own process group and an
  address-space limit. A child that crashes, hangs or answers garbage is reported as
  `err.importer.database_corrupt`.
- A data copy runs in one helper container with a 10-minute limit. A very large folder fails and the stack is
  discarded, so import it in pieces or copy the data by hand.
- A folder scan pulls the pinned busybox helper image when the environment does not have it; an offline host
  needs it loaded by hand, as for volume browsing.
- A copied bind into a nested folder (`./data/db`) gets its missing parent folders, created inside the
  stack's data folder only.
- The access token, the backup password and the Portainer secret key are used for the one scan and never
  stored or logged. The CLI reads them from standard input or a file, never from an argument.
- Staged compose files, env text and registry passwords are encrypted at rest; a session expires 24 hours
  after its last change and is then deleted, and an upload left behind by a crash is removed after an hour.

## Encrypted backups

A backup made with a password uses one of three formats, all read: the current `AES256-GCM` (Argon2id),
the FIPS variant (`FIPS-AES256-GCM`, PBKDF2) and the older one without a header. A wrong password is
reported as `err.importer.wrong_password` for all three.

A backup of an **encrypted Portainer database** (`portainer.edb`) needs the content of the secret file
Portainer was started with (`--secret-key-name`); without it the scan is refused with
`err.importer.encrypted_store`, which points at the API import instead. A backup holding both
`portainer.db` and `portainer.edb` is refused as inconsistent.

## What goes wrong

| Message code | Meaning |
|---|---|
| `err.importer.tool_not_found` | No Dockge or Arcane container on the environment; give the folder |
| `err.importer.path_refused` | The folder is relative, `/`, or under `/proc`, `/sys`, `/dev` or `/etc`, or the stacks folder is not on a mount |
| `err.importer.unsupported_version` | The tool's version is not one the importer reads |
| `err.importer.portainer_auth` | Portainer refused the token |
| `err.importer.portainer_destination` | The address is not http(s), carries credentials, or resolves to a refused address |
| `err.importer.password_required`, `err.importer.wrong_password` | The backup is encrypted, or the password is wrong |
| `err.importer.archive_too_large`, `err.importer.archive_too_many_entries` | The archive exceeds its caps |
| `err.importer.database_corrupt` | The Portainer database could not be read |
| `err.importer.item_blocked` | Apply found a blocking finding on the item |
| `err.importer.env_import_failed`, `err.importer.copy_failed` | The stack was removed again; the detail names the cause |
| `err.importer.copy_needs_stop` | Stop the old stack in the old tool, then import again |
| `err.importer.busy` | Two backups are already being read; try again in a minute |

## CLI

```bash
mcharbor import scan dockge --env homelab
mcharbor import scan arcane --env homelab --root /srv/projects --depth 2
mcharbor import scan portainer https://portainer.lan:9443 --token-stdin < token.txt
mcharbor import scan portainer-backup backup.tar.gz.encrypted --password-stdin --secret-key-file key.txt < pw.txt
mcharbor import list
mcharbor import show <session>
mcharbor import apply <session> [--stack <name>...]
mcharbor import discard <session> --confirm <session>
mcharbor stack up <name>
```

`apply` uses the choices saved in the review; change them in the web UI. Pass the `--env` a Dockge or
Arcane session was read from to `list`, `show`, `apply` and `discard`.
