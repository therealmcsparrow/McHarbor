# Podman quadlets

The **Quadlets** tab of the Podman page (`/plugins/addon-podman?view=quadlets`) lists, writes, removes,
starts and stops quadlet unit files on an agent host. systemd's quadlet generator turns each file into a
service; the plugin writes the file, reloads systemd and drives the service with `systemctl`.

- **Plugin** `addon-podman` 2026.12.02, host range `>=2026.12.01`
- **Gated by** `podman.pods.view` (the list) and `podman.quadlets.manage` (read, write, remove, start, stop).
  Both have scope `env`; pass `?env=<environmentId>`
- **Host key it also asks about** `host_self.manage`, held globally, for a unit that reaches the host
- **Kinds** `.container`, `.pod` and `.kube` only. A name matches
  `^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,99}\.(container|pod|kube)$` (`podman.invalid_quadlet_name`, 400)

## Agent requirements

- An **agent** environment. A socket or TCP environment has no host file system to write to and shows
  "Quadlets are unit files on the host, so they need an agent environment" (`podman.quadlets_need_agent`).
- An agent at or above the Podman build floor (`PodmanAgentMinBuild`); an older one answers
  `podman.agent_outdated`. Quadlets do **not** need the Podman API socket: an agent that reported no
  `podman_socket` still reaches them, since quadlets are files and `systemctl`, not libpod calls.
- A **native** agent on a host running **systemd**. The agent does not report systemd at its handshake, so
  it is checked by the agent itself: a containerised agent, or a host without systemd, answers
  `podman.quadlets_unsupported` ("This agent cannot manage quadlets. They need a native agent on a host
  running systemd.") and the tab shows that instead of a list.
- A root agent manages `/etc/containers/systemd` with the system manager. A non-root agent manages its own
  `~/.config/containers/systemd` (or `$XDG_CONFIG_HOME/containers/systemd`) with `systemctl --user`, and the
  page says the units are rootless.

## What the host-access guard refuses

Before a write reaches the agent, the plugin reads the unit. A unit it cannot read is refused with
`podman.invalid_quadlet` (400) whatever the caller holds: an unknown section, a missing `[Container]`,
`[Pod]` or `[Kube]` section, a `.container` without `Image=` or a `.kube` without `Yaml=`, `ServiceName=`,
a line that is not a section, comment or `key=value`, a key name split across a continuation, a comment
inside a continued value, a `Pod=` that does not name a `.pod` file, or more than 64 KiB.

A unit whose service would be a host unit McHarbor treats as critical is refused with
`podman.quadlet_reserved_name` (400) whoever asks, before the agent is contacted: `sshd`, `ssh`, `dbus`,
`dbus-broker`, `polkit`, `NetworkManager`, `getty`, `cron`, `auditd`, `rsyslog`, `firewalld`, `nftables`,
`docker`, `containerd`, `podman`, `cloud-init` and similar, plus any name starting with `systemd-`, `dbus-`
or `mcharbor` (the McHarbor agent among them), matched without case. A `.pod` makes `<name>-pod.service`,
so `sshd.pod` is not refused.

Everything below needs `host_self.manage` globally; without it the write is refused with
`podman.quadlet_host_access_required` (403), the message names each field and line, `data` carries
`{ permission: "host_self.manage", target: "host_access", reasons: [...] }`, and the refusal is audited as
`plugin.podman.quadlet.refused` (warning).

- Any key not on the plugin's list, including `PodmanArgs`, `Privileged`, `AddCapability`, `AddDevice`,
  `SecurityLabelDisable`, `EnvironmentFile`, every `[Service]` command (`ExecStartPre` and the rest),
  `[Service] User=` and `[Install] Alias=`. A key Podman adds later is refused until it is reviewed.
- A `Volume` or `Mount` with a host path source (absolute, relative, `~` or a specifier), or a `Mount` of
  type `bind`, `glob` or `devpts`.
- `Network` or `UserNS` set to `host`, `ns:<path>` or `container:<name>`, in any case.
- `Network=slirp4netns:` with `allow_host_loopback` set to anything but `false`, and `Network=pasta:` with an
  option that reaches the host's loopback: `-T`, `-U`, `--tcp-ns`, `--udp-ns`, `--map-host-loopback` or
  `--map-gw`, in any abbreviation pasta accepts, or `--`. Plain `pasta` and `bridge` are allowed.
- `LogOpt=path=...`, in any case: it points the `k8s-file` log at a host file.
- A value of `Volume`, `Mount`, `Network`, `UserNS` or `LogOpt` that holds a quote, a backslash, a `%`
  specifier or whitespace. The plugin refuses these rather than unquote them, so it never has to agree with
  systemd and Podman about what the rewritten value is; ordinary units do not quote these keys.
- A `[Unit]` dependency (`Wants`, `Requires`, `Requisite`, `BindsTo`, `PartOf`, `Upholds`, `Conflicts`,
  `OnFailure`, `OnSuccess`, `PropagatesReloadTo`, `ReloadPropagatedFrom`, `JoinsNamespaceOf`) or an
  `[Install]` `RequiredBy` / `UpheldBy` that names any unit other than the unit's own service, a service
  generated from another `.container`, `.pod` or `.kube` in the same directory (`<name>.service`,
  `<name>-pod.service`), or, for `Wants` and `Requires`, `network-online.target`. The plugin lists the
  directory once, only when such a dependency is present; if the listing fails the write fails with it.
  `After` and `Before` only order units and are allowed. Quadlet adds the dependencies for `Network=x.network`
  and `Volume=x.volume` itself, so they need no `[Unit]` line.
- A `.container` whose `Pod=` names a pod that carries host access. The plugin reads that `.pod` through the
  agent and runs the same guard on it; each finding is named as `Container.Pod (line n): <pod> <field>`. A
  pod that does not exist or is malformed refuses the write with `podman.quadlet_pod_unusable` (400) whatever
  the caller holds, and a failed read fails the write with `podman.quadlet_failed`.

A continued value (a line ending in `\`) is checked both as systemd joins it, with a space, and without one.

## Shadowing a host unit

The generator writes its services to `/run/systemd/generator`, which systemd reads before
`/usr/lib/systemd/system`, so a unit named after a host service replaces it. At write time the agent asks
`systemctl show --property=LoadState,FragmentPath,SourcePath -- <service>` (with `--user` for a rootless
agent). If the service exists (loaded, masked or broken) and its `SourcePath` is not a quadlet file directly
in the managed directory, the write is refused with `podman.quadlet_shadows_host_unit` (403), `data`
`{ permission: "host_self.manage", target: "host_unit", reasons: ["<service>"] }`, and audited as
`plugin.podman.quadlet.refused` (warning). Rewriting a unit this directory already generated is allowed. A
caller holding `host_self.manage` globally may replace the unit: the plugin tells the agent so. If systemd
does not answer, the write fails with `podman.quadlet_failed` rather than guessing.

## Accepted risk

Quadlet operations run as **root on the agent host** (or as the agent user, rootless). The agent message
carries no user identity, so the agent cannot tell who asked: every content check above runs in the plugin,
before the message is sent, and the host's agent route only bounds the operation, the unit name and the
size, plus the shadow check above. Anyone holding `podman.quadlets.manage` on an environment can start or
stop any unit in the quadlet directory, including one an administrator wrote. Grant it as you would host
administration on that environment.

## Routes

| Method and path | Key | Audit action |
|---|---|---|
| `GET /api/podman/quadlets` returns `{ available, reason?, rootless, units }` | `podman.pods.view` | — |
| `GET /api/podman/quadlets/{name}` returns `{ name, content }` | `podman.quadlets.manage` | `plugin.podman.quadlet.read` (warning): a unit's `Environment` lines may hold secrets |
| `PUT /api/podman/quadlets/{name}` body `{ content }` | `podman.quadlets.manage` (+ `host_self.manage` as above) | `plugin.podman.quadlet.written` (warning) |
| `DELETE /api/podman/quadlets/{name}` | `podman.quadlets.manage` | `plugin.podman.quadlet.removed` (warning) |
| `POST /api/podman/quadlets/{name}/{action}` (`start`, `stop`) | `podman.quadlets.manage` | `plugin.podman.quadlet.action`; a stop is warning |

A write reloads systemd. A remove stops the service first (best effort), deletes the file and reloads.

## Troubleshooting

| Symptom | Cause | Fix |
|---|---|---|
| "This agent cannot manage quadlets" | The agent runs in a container, or the host has no systemd | Install the native agent on the host |
| Save refused with `podman.quadlet_host_access_required` | The unit reaches the host; the message names the fields | Remove the named fields, or ask someone holding `host_self.manage` to save it |
| Save refused with `podman.invalid_quadlet` | The unit is malformed for its kind | Fix the line the cause names |
| Save refused with `podman.quadlet_reserved_name` | The service name is a critical host unit | Rename the file |
| Save refused with `podman.quadlet_shadows_host_unit` | A host unit of that service name already exists | Rename the file, or ask someone holding `host_self.manage` |
| Save refused with `podman.quadlet_pod_unusable` | `Pod=` names a `.pod` that is missing or malformed | Create or fix the `.pod` quadlet first |

## Command line

| Command | Route | Permission |
|---|---|---|
| `mcharbor podman quadlets list --env <env>` | `GET /api/podman/quadlets` | `podman.pods.view` |
| `mcharbor podman quadlets get <name> --env <env>` | `GET /api/podman/quadlets/{name}` | `podman.quadlets.manage` |
| `mcharbor podman quadlets put <name> --env <env> --content "$(cat web.container)"` | `PUT /api/podman/quadlets/{name}` | `podman.quadlets.manage` |
| `mcharbor podman quadlets rm <name> --env <env>` | `DELETE /api/podman/quadlets/{name}` | `podman.quadlets.manage` |
| `mcharbor podman quadlets action <name> start\|stop --env <env>` | `POST /api/podman/quadlets/{name}/{action}` | `podman.quadlets.manage` |

`rm` asks you to type the unit name; `action` asks for confirmation (`--yes` skips it). `put` also takes a JSON `--data`
file holding `{"content": "..."}`. The same refusals as the editor apply.
