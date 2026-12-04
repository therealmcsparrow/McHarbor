# Podman environments

McHarbor manages a Podman host through Podman's Docker-compatible API. The environment keeps its
connection type (`socket`, `tcp`, `tls`, `ssh` or `agent`); Podman is a **runtime** attribute of it.
Pods and Kubernetes YAML are managed by the Podman add-on, see [Pods and Kubernetes YAML](./pods/README.md); quadlets on an agent host by the same add-on, see [Quadlets](./quadlets/README.md).

## Connecting

| Connection | What to set |
|---|---|
| Local socket | Leave the socket path empty on a `socket` environment whose runtime is `podman` to search, in order, `/run/podman/podman.sock`, `/var/run/podman/podman.sock`, `$XDG_RUNTIME_DIR/podman/podman.sock`, `/run/user/<uid of the McHarbor process>/podman/podman.sock` and every `/run/user/*/podman/podman.sock`; the first that exists is used, and `/run/podman/podman.sock` when none does. Mount the socket into the McHarbor container. |
| TCP / TLS / SSH | The usual fields, pointing at a `podman system service` endpoint. |
| Agent | Start the agent with `DOCKER_HOST` set to the Podman socket. The agent proxies the API unchanged, and McHarbor reads the runtime itself each time the agent connects (see Runtime detection). |

`GET /api/environments/detect-socket` (`environments.view`) lists the sockets found on the McHarbor host, Docker's and Podman's, each with its runtime, so the environment form can offer them. The implicit local `default` connection, used when no environment is selected, still looks for a Docker socket only: a Podman host has to be an environment of its own.

A rootless socket needs `systemctl --user enable --now podman.socket` and `loginctl enable-linger <user>`
to survive logout.

## Runtime detection

**Test connection** (`POST /api/environments/{id}/test`, key `environments.manage`) reads `/version`: a component
whose name contains Podman (or a platform name that does) marks the environment `podman`, anything else `docker`;
`/info` supplies the rootless flag (the `name=rootless` security option, which rootless Docker publishes too). The
test report gets a `runtime` step: `runtime: podman` or `runtime: docker`, or a warning `runtime could not be
identified` when `/version` fails, in which case the stored values stay as they were. A failed `/info` only loses the
rootless flag.

The result is stored on the environment (columns `runtime`, `runtime_rootless` and `runtime_version`, default
`docker`, `0` and empty) and the environment record and list return it as `runtime`, `runtimeRootless`,
`runtimeVersion` and `capabilities`. A test therefore corrects a wrong hint in either direction.

An **agent** environment learns its runtime without Test connection: each time the agent connects, McHarbor reads
`/version` and `/info` through the agent transport and stores the same three columns. A failed read leaves the stored
values alone and is logged.

The create and edit environment dialogs have a **Container runtime** selector (Auto-detect, Docker, Podman) for
socket, TCP, TLS and SSH environments; agent environments do not show it. An environment can be created or updated
with `runtime` set to `docker`, `podman` or `auto`. `docker` and `podman` are stored as a hint (a `podman` hint is
what makes an empty socket path search for Podman's socket before the first test). On create, `auto` or empty stores
nothing. On update, an explicit `auto` clears the stored runtime so the next test or agent connect detects it again,
and an omitted or empty value leaves it unchanged. Any other value is refused with 400
`err.env.invalid_runtime` (`Invalid container runtime; must be one of: auto, docker, podman`). The environment page
shows a **Podman** badge, and a **Rootless** badge when applicable.

## What is turned off

| Capability | Podman | Where it shows |
|---|---|---|
| `swarm` | off | The Swarm section of the Docker info tab and of the environment's Docker tab reads "Swarm is not available on Podman environments." |
| `buildCachePrune` | off | The Builder cache prune button is disabled; the reason is "Podman has no build cache to prune." |

The capability set comes from the runtime (`capabilities` on the environment); the interface reads the flags and never
branches on the runtime name. An unknown runtime gets Docker's full set, so a new value cannot take a feature away.

## Compose and stacks

Stacks run `docker compose` against the environment's socket, so the Docker CLI and compose plugin must exist on the
McHarbor image or the agent host. Before a stack operation on a Podman environment run from the McHarbor host,
McHarbor runs `docker compose version`; when it fails the operation is refused with `err.stack.compose_cli_missing`,
a translated message that names `docker-cli` and `docker-compose-plugin`. An agent environment runs compose on the
agent host; when the agent reports that it has no compose CLI, the operation is refused with
`err.stack.agent_compose_cli_missing`, and an agent too old to report it is not preflighted. Verified against Podman 6.2.1 (API 1.44): `docker compose up` and `down` over
`DOCKER_HOST=tcp://...` work. `podman-compose` is not supported. There is no BuildKit: a `build:` service uses
Podman's classic builder. Swarm keys such as `deploy:` are ignored.

## Reports

The Reporting plugin's environment inventory names the engine as `Podman <version> (rootless)` for a Podman
environment, and the ad-hoc `environments` source has a `runtime` column.

## Terminal

Exec attach accepts both Docker's `101 Switching Protocols` and a `200` raw-stream answer.

## CLI

`mcharbor env list` shows a RUNTIME column and `mcharbor env get` shows the runtime and the rootless flag. The CLI cannot set the runtime; use the environment form or the API.
