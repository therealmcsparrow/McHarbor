# Podman pods and Kubernetes YAML

Manages Podman pods and Kubernetes YAML on a Podman environment. The plugin talks to the
environment's own libpod API, directly or through the environment's agent, so it stores nothing and
needs no credentials of its own. Quadlets are on their own page, [Quadlets](../quadlets/README.md).

- **Slug** `addon-podman`, **version** 2026.12.02
- **Host range** `>=2026.12.01`
- **Where it appears** a top-level sidebar entry, **Podman**, at `/plugins/addon-podman`; the page is titled **Podman pods**
- **Gated by** `podman.pods.view`, `podman.pods.manage`, `podman.pods.delete`, `podman.kube.manage` and `podman.kube.delete`
  (`podman.quadlets.manage` gates the quadlet routes)
- **Host keys it also asks about** `host_self.manage` (a play that reaches the host) and `containers.manage`
  (env values in generated YAML), declared under `consumes_permissions`
- **Scope** every route is per environment: pass `?env=<environmentId>`. Every key has scope `env`

## Before you install

- The environment must run **Podman 4.0 or later** with its REST API enabled
  (`podman system service`, or the `podman.socket` systemd unit).
- McHarbor must reach that API as a **unix socket** (`unix:///run/podman/podman.sock` for rootful,
  `$XDG_RUNTIME_DIR/podman/podman.sock` for rootless) or as a **plain TCP** endpoint (`tcp://host:port`).
- Or through a **remote agent**: start the agent on the Podman host. The agent must report a Podman API socket
  (`podman_socket`, rootful `/run/podman/podman.sock` or the agent user's `$XDG_RUNTIME_DIR/podman/podman.sock`)
  and be at or above the Podman build floor. Without the socket every route answers `podman.agent_no_socket`
  (409), below the floor `podman.agent_outdated`, and with the agent disconnected `podman.agent_offline`.
  A McHarbor that gives the plugin no agent bridge answers `podman.agent_unsupported`.
- SSH and TLS connections answer `podman.transport_unsupported` (409).

## How it decides an environment is Podman

Before every operation the plugin calls `GET /v4.0.0/libpod/_ping` on the environment's engine.

| Answer | Result |
|---|---|
| 200 | Podman. The page shows the `Libpod-API-Version` header, for example "Podman API 5.2.0" |
| 404 | A Docker engine. The page shows "This environment runs Docker, not Podman" and nothing else is sent |
| Agent environment | The same ping, sent as a `podman_request` agent message to the agent host's socket |

`GET /api/podman/status` returns `{ podman, apiVersion?, reason? }`; `reason` is one of
`podman.not_podman`, `podman.agent_unsupported`, `podman.agent_outdated`, `podman.agent_no_socket`,
`podman.agent_offline` or `podman.transport_unsupported`.

On an agent environment the host checks the `podman_socket` capability and the build floor before it sends
anything; the ping then tells Podman from Docker the same way.

### Accepted risk on an agent environment

An agent `podman_request` runs against the agent host's Podman socket, which is root on that host for a rootful
socket. The message carries no user identity, so the agent cannot judge who asked: the host's agent route
holds every call to a fixed libpod allow-list (ping, pods, kube play, down and generate) and a size limit, and
the host-access check on Kubernetes YAML (below) runs in the plugin before the message is sent.

## Pods

The table lists every pod with its status (`Running`, `Degraded`, `Exited`, `Paused` and so on),
"`<running>` of `<total>` running", its container names and its creation time. The row actions are:

| Action | Key | Confirmation |
|---|---|---|
| Start, Pause, Unpause | `podman.pods.manage` | None |
| Stop, Restart, Kill | `podman.pods.manage` | A dialog naming the pod. Kill sends SIGKILL to every container |
| Generate YAML | `podman.pods.view` | None. Opens the YAML Podman generates for the pod (`podman generate kube`). Without `containers.manage` on the environment, every env `value` and every Secret or ConfigMap value is shown as `••••••••` |
| Remove | `podman.pods.delete` | A dialog, with **Also stop and remove running containers** (`?force=true`) |

A pod name or ID must match `^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`; anything else is refused with
`podman.invalid_pod` (400) before a request reaches Podman. A pod Podman does not know answers
`podman.pod_not_found` (404) with Podman's own message as the cause.

## Kubernetes YAML

- **Play YAML** (`podman.kube.manage`) runs `podman kube play` on the pasted manifest and starts what it
  creates. **Replace pods with the same name** adds `replace=true`. Images are pulled first, so a play
  may take minutes; the plugin waits up to 10 minutes.
- **Tear down YAML** (`podman.kube.delete`) runs `podman kube down` with the same manifest.
  **Also remove the volumes the YAML created** adds `force=true`.
- The YAML must be non-empty and at most 1 MiB (`podman.invalid_yaml`, 400).

### Host access needs `host_self.manage`

Before a play is sent, the plugin reads every document in the YAML. If any of these is present, the play
is refused with `podman.host_access_required` (403) unless the caller holds `host_self.manage` globally,
the key the host's own container create asks for:

- `privileged`, `allowPrivilegeEscalation`, `hostPID`, `hostNetwork`, `hostIPC` or `hostProcess` set to true
  (`yes`, `on` and `y` count, as Podman reads them)
- a `hostPath` volume, `volumeDevices`, or a `podman.io/device` resource
- `capabilities.add` with any capability
- a `seccompProfile` or `appArmorProfile` of type `Unconfined` or `Localhost`, a `seLinuxOptions.type`,
  or `procMount: Unmasked`
- the annotation forms of the same settings (seccomp, AppArmor, `io.podman.annotations.privileged`,
  `io.podman.annotations.volumes-from`) and a claim annotated `volume.podman.io/device`

Keys match without regard to case. The message names the fields, for example
`(spec.containers[0].securityContext.privileged)`, and `data` carries
`{ permission: "host_self.manage", target: "host_access", reasons: [...] }`. The refusal is audited as
`plugin.podman.kube.refused`. The host asks this only on the environment McHarbor itself runs on; the
plugin cannot tell which environment that is, so it asks on every one. YAML the plugin cannot parse is
refused with `podman.yaml_unparsable` (400).

`podman.kube.manage` alone still lets a caller start any workload that reaches no host resource.

## Routes

| Method and path | Key | Audit action |
|---|---|---|
| `GET /api/podman/status` | `podman.pods.view` | — |
| `GET /api/podman/pods` | `podman.pods.view` | — |
| `GET /api/podman/pods/{id}` | `podman.pods.view` | — |
| `POST /api/podman/pods/{id}/{action}` (`start`, `stop`, `restart`, `pause`, `unpause`, `kill`) | `podman.pods.manage` | `plugin.podman.pod.action` |
| `DELETE /api/podman/pods/{id}` | `podman.pods.delete` | `plugin.podman.pod.removed` (warning) |
| `GET /api/podman/kube/generate/{name}` returns `{ yaml, redacted }` | `podman.pods.view` (`containers.manage` for values) | — |
| `POST /api/podman/kube/play` body `{ yaml, replace? }` | `podman.kube.manage` | `plugin.podman.kube.played` (warning) |
| `POST /api/podman/kube/down` body `{ yaml, force? }` | `podman.kube.delete` | `plugin.podman.kube.torn_down` (warning) |

## Elsewhere in the product

- **Dashboard and environment cards**: an estate source counts pods per environment, shown as
  "running/total" under **Podman pods**. A Docker environment shows no tile.
- **Ctrl+K**: pods appear under **Podman pods**; a hit opens the page filtered to that pod.
- **Reports**: pods are rows of the shared `inventory` facet, platform `podman`, kind `pod`. The
  caller's own `podman.pods.view` grant on the environment is checked before anything is read.
- **CLI**: `mcharbor podman status`, `podman pods list|get|action|rm`, `podman kube generate|play|down`,
  `podman quadlets list|get|put|rm|action` and `podman data-root list|health` (the data-root commands also need the global
  `data_root.move`). `kube play` and `kube down` take the YAML as `--kube-yaml "$(cat app.yaml)"`, or `--data <file>` holding
  `{"yaml": "..."}`, for example `jq -Rs '{yaml: .}' app.yaml > app.json`. `pods rm` takes `--remove-containers` and `kube down`
  takes `--remove-volumes`.

## Not in this version

- SSH and TLS connections, as above.

## Troubleshooting

| Symptom | Cause | Fix |
|---|---|---|
| "This environment runs Docker, not Podman" on a Podman host | The environment points at a Docker socket, or at Podman's Docker-compatible socket through a proxy that only forwards `/v1.x` paths | Point the environment at the Podman socket itself |
| "The agent host has no Podman API socket" | The agent found no socket when it connected | `systemctl enable --now podman.socket` on the host, then reconnect the agent |
| "This environment’s agent is too old for Podman" | The agent is below the Podman build floor | Update the agent |
| "The Podman API could not be reached" (502) | The socket is not mounted into the McHarbor container, or the service is not running | Check `systemctl status podman.socket` and the container's volume mounts |
| Play fails with Podman's message, for example an image pull error | Podman refused the manifest | The message under the toast is Podman's own; fix the YAML and play again |
| Play refused with `podman.host_access_required` | The YAML reaches the host (see *Host access needs `host_self.manage`*) | Remove the named fields, or ask someone holding `host_self.manage` to play it |
| Generated YAML shows `••••••••` for values | You lack `containers.manage` on the environment | Ask for that key; the names and `valueFrom` references are still shown |
