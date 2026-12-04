# Convert to Compose

Turns running containers into one Compose project. You read the generated file first; nothing changes until you
**adopt** it, which creates a stack from the file and recreates the containers under it.

## Starting it

On `/containers`, select one or more containers and choose **Convert to Compose** in the batch bar (it needs
`containers.view`). A McHarbor container is left out of the selection, because recreating it would stop McHarbor.
At most 50 containers go into one project.

## The Convert to Compose dialog

| Part | What it shows |
|---|---|
| **Compose file** | The generated YAML, with shared networks and named volumes declared once |
| Variables | "Stored as stack variables instead of in the file: `<names>`": credential-looking environment values. Only names are shown, never values |
| **What to review** | One line per thing the conversion changed or could not express, with an *Information* or *Warning* severity. "Everything was expressed in the file." when there is none |
| **Stack name** | Lowercase letters, digits, `-` and `_`, starting with a letter or digit, up to 63 characters |
| **Save stack only** (`stacks.manage`) | Saves the stack and its file and leaves the containers running as they are |
| **Adopt as stack** | Opens the confirmation below |

### Adopt as stack

The confirmation reads "This creates the stack `<name>` and recreates the container under it. The original is renamed
and stopped first and put back if the stack fails to start. Volumes are never removed." The button is disabled with
the missing key named unless you hold both `stacks.manage` and `containers.manage`.

What happens, in order:

1. The stack record, its compose file and its variables are saved.
2. Each original container is renamed to `<name>-precompose-<first 6 characters of its id>` and, if it was running,
   stopped.
3. `compose up -d` starts the stack.
4. The originals are removed. If one cannot be removed it is listed as a leftover and stays stopped under its temporary
   name; the toast is "Stack `<name>` created, but `<n>` replaced containers could not be removed: `<names>`".
5. If any step before 4 fails, the stack is brought down and its record deleted, the originals get their names back and
   those that were running are started again. Volumes are never removed.

Success toast: "Stack `<name>` created and the containers recreated under it". After **Save stack only**: "Stack `<name>`
saved without touching the containers".

## What is carried over

Each container becomes a service named after it (lowercased, other characters replaced by `-`, made unique). The file
carries the image, container name, hostname, command and entrypoint, user, working directory, TTY and stdin, stop signal
and grace period, labels, health check, environment, ports, `expose`, mounts and volumes, `tmpfs`, networks with aliases
and fixed addresses, restart policy, capabilities, `privileged`, read-only root, devices and GPU requests, DNS and extra
hosts, log driver and options, resource limits (CPU, memory, pids, ulimits, shared memory), namespaces and `sysctls`.

Left out because the image already provides them: environment entries, labels, command, entrypoint, user, working
directory, stop signal and health check that equal the image's own. Runtime labels (`com.docker.compose.*`,
`com.docker.stack.*`, `com.docker.swarm.*`, `desktop.docker.io/*`) and McHarbor's secret-reference label are dropped.

Named volumes and user-defined networks are declared `external: true`, so removing the stack never deletes them.
Secret references (`${secret:NAME}`) are kept as references; a container that received them as files keeps that mode on
the stack.

### Credentials stay out of the file

An environment value the redaction policy treats as credential-like never appears in the YAML. The service references
`${NAME}`, and the value is stored as the stack's variable when you adopt. The preview returns only the names; the
values are masked.

## What is noted

| Note | Severity | Meaning |
|---|---|---|
| `anonymous_volume` | Warning | An anonymous volume keeps its generated name and is declared existing, so its data moves with the container |
| `external_volumes` | Information | Named volumes declared existing; removing the stack never deletes them |
| `external_networks` | Information | Networks declared existing |
| `default_bridge` | Information | The service stays on the default bridge: containers reach each other by IP, not by name |
| `default_bridge_dropped` | Warning | It was also on the default bridge, which Compose cannot join next to other networks; that attachment is dropped |
| `auto_remove` | Warning | The auto-remove setting cannot be expressed and is dropped |
| `links_dropped` | Warning | Legacy links to containers outside the project are dropped |
| `publish_all_ports` | Warning | Randomly assigned host ports are not kept |
| `unsupported_resources` | Warning | Resource settings with no Compose equivalent are dropped; the detail lists them |
| `unsupported_mount` | Warning | A mount of an unsupported type is dropped |
| `secret_mount` | Information | The managed secret-files mount is not copied; the stack provides it again |
| `already_compose` | Warning | The container already belongs to a Compose project, so it cannot be adopted |
| `env_variables` | Information | Credential-looking values are stored as stack variables |
| `network_mode_ports` | Warning | Published ports are ignored in that network mode and are not copied |

## Routes

Both are environment-scoped (the `env` query parameter).

| Route | Gate | Purpose |
|---|---|---|
| `POST /api/compose-convert/preview` | `containers.view` | Body `{ "containerIds": [...] }`. Returns `yaml`, `services`, `variableNames`, `variables` (names mapped to a mask), `secretFileMode`, `notes`, `containerNames`. Changes nothing; the response is not cached. |
| `POST /api/compose-convert/adopt` | `stacks.manage` and `containers.manage` | Body `{ "containerIds": [...], "stackName": "...", "dryRun": false }`. Returns `stackName`, `dryRun`, `services`, `notes`, `leftovers`. |

## What goes wrong

| Answer | Code and message | Cause |
|---|---|---|
| 400 | `err.composegen.no_containers`, "Choose at least one container to convert" | No ids |
| 400 | `err.composegen.too_many`, "A single Compose project takes at most 50 containers" | More than 50 |
| 400 | `err.composegen.self`, "A McHarbor container cannot be converted, because recreating it would stop McHarbor" | The selection holds McHarbor |
| 400 | `err.stack.name_required` | The stack name fails the pattern above |
| 404 | container not found | An id is not in the environment |
| 409 | `err.composegen.in_project`, "A container that already belongs to a Compose project cannot be adopted again" | Adopt only; the container carries a `com.docker.compose.project` label |
| 500 | `err.composegen.generate_failed`, "The Compose file could not be generated" | Preview failed; the cause is shown |
| 500 | `err.composegen.adopt_failed`, "The stack could not be created from the generated Compose file" | Saving the stack failed, for instance the name is taken |
| 500 | `err.composegen.recreate_failed`, "The stack failed to start, so the original containers were put back" | `compose up` failed; the rollback above ran. The failed start's cause is shown |

The dialog's toast title is "Could not adopt the containers". A rollback step that itself fails (a rename or restart) is
logged and that container is left under its temporary name.

## Audit

Adopting records `adopt_as_stack` (entity type `stack`, severity `warning`) with "converted containers: `<services>`";
**Save stack only** records `create`. The preview is not audited.

## CLI

| Command | Permission | Purpose |
|---|---|---|
| `mcharbor container to-compose <id\|name>...` | `containers.view` | Prints the Compose file to stdout and the notes (`severity: code [service]: detail`) to stderr. `-o json` prints the whole preview. |
| `... --adopt --stack-name <name>` | `stacks.manage`, `containers.manage` | Create the stack and recreate the containers; irreversible, confirms with the stack name (`--confirm <name>`). |
| `... --adopt --stack-name <name> --dry-run` | `stacks.manage`, `containers.manage` | Save the stack and file only. |

`--dry-run` and `--stack-name` are refused without `--adopt`, and `--adopt` needs `--stack-name`. A dry run leaves the
stack saved, so adopting the same containers afterwards needs another name, or the saved stack removed first.
The dry-run route is the adopt route, so it is gated by both keys even though the dialog's **Save stack only** button
shows only `stacks.manage`.
