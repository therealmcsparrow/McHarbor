# Image builds from Git

**Deliver → Image builds** · `/builds`

A build definition names a Git repository and ref, a Dockerfile (or Railpack or Nixpacks), and a destination
repository. A run fetches the commit, sends its build context to a **builder
environment**, builds the image there, tags it, and pushes the tags to the registry.
Runs start manually, on a schedule, or from a push webhook, and each keeps its commit,
its pushed digest, and a redacted log.

Permission keys on this page: `builds.view`, `builds.manage`, `builds.delete`,
`secrets.reveal`.

## Permissions

All three build keys are **environment-scoped**; the environment is the builder.

| Key | What it unlocks |
|---|---|
| `builds.view` | List definitions and builders, read runs and their logs. A list is filtered to builders you hold this key on. |
| `builds.manage` | Create and edit definitions, flag or unflag builders, run, cancel, generate or clear a webhook secret. |
| `builds.delete` | Delete a definition with its whole history, and prune a builder's build cache. |
| `secrets.reveal` | Required **on the builder environment** to save a definition that references a secret (see [Secrets](#secrets)). |

Create and update check `builds.manage` on the builder the body names, as well as on the
request's own environment, so moving a definition to another builder needs the key there
too. A control you lack the key for renders disabled with a tooltip naming it.

## Builders

An environment can run builds only after it is **flagged as a builder** (**Builders**
button on the page, one **Use `<name>` as a builder** toggle per environment). Nothing is
flagged implicitly, the McHarbor host included. Unflagging a builder that still has
definitions leaves them in place, but their runs are refused with *That environment is not
flagged as a builder* until it is flagged again.

Builds use only plain Docker API calls (build, push, cache prune), so they work on an
agent environment as well.

**Prune build cache** (`builds.delete`) removes unused build cache on the builder after a
confirmation. The next build of each image starts without it and takes longer. The API
route takes `?all=true` to remove cache still referenced by an image too.

## What a definition configures

| Field | Default | Rule |
|---|---|---|
| Name | | Required, 1 to 100 characters, unique. |
| Builder environment | | Required, must be flagged as a builder. |
| Git repository URL | | `https://` or `http://` only, up to 500 characters, **no credentials in the URL**. `file://` and `ssh` are refused. |
| Branch, tag or commit | `main` | Branch, tag or full 40-character SHA; no `..`, no spaces. A SHA-pinned definition ignores every webhook push. |
| Git username | empty | Optional. When a token is set and this is empty, `mcharbor` is sent. |
| Git token | empty | A `${secret:NAME}` reference, never the token. Leave empty for a public repository. |
| Context path | `.` | Relative path inside the repository. Absolute paths and anything leaving the repository are refused. |
| Build with | Dockerfile | `dockerfile`, `railpack` or `nixpacks`; see [Buildpacks](#buildpacks). Railpack and Nixpacks need no Dockerfile in the repository, hide the Dockerfile path and build stage, and Railpack builds one platform. |
| Allow network during planning | off | Buildpacks only. Lets the planning helper reach the network; Railpack requires it. See [Buildpacks](#buildpacks). |
| Dockerfile path | `Dockerfile` | Only for a Dockerfile build. Relative to the **context path** (it is looked up inside the context directory); it must stay inside the repository, and a missing file fails the run with *the Dockerfile was not found in the build context*. |
| Build stage | empty | Optional `--target` stage name. |
| Build arguments | none | `KEY=value` lines, at most 100, value up to 4096 characters. See [Secrets](#secrets). |
| Target platforms | builder's own | Up to **eight** `os/arch` or `os/arch/variant` entries. Two or more build one manifest list and need *Push to the registry* on; see [Multi-platform builds](#multi-platform-builds). |
| Destination repository | | `host/path` without tag or digest, for example `registry.example.com/team/app`. |
| Tags | | One template per line, 1 to 10. Placeholders below. |
| Push to the registry | on | Off leaves the image on the builder only. |
| Build without cache | off | Passes `no-cache` to the builder. |
| Run on a schedule | off | Needs a schedule. |
| Schedule | empty | Five-field cron, entered through the readable schedule field. |
| Redeploy stacks that use this image | off | After a successful, pushed build, every managed Compose stack (any environment) whose compose file has an `image:` naming the destination repository, with any tag or digest, is pulled and recreated. Each stack is re-checked: the definition's **creator** must hold `stacks.manage` on that stack, otherwise it is skipped and reported (`not_permitted`). A stack that runs McHarbor itself is never redeployed. The switch is disabled without `stacks.manage`. Images named through variables are not matched. |

### Tag templates

| Placeholder | Renders |
|---|---|
| `{{commit}}` | The full commit SHA. |
| `{{short_commit}}` | The first 7 characters of the SHA. |
| `{{date}}` | The UTC date as `YYYYMMDD`. |
| `{{ref}}` | The ref with `refs/heads/` or `refs/tags/` removed and anything not allowed in a tag replaced by `-` (`feature/login` becomes `feature-login`). |

Literal text may hold letters, digits, `_`, `.` and `-`. An unknown placeholder, unbalanced
braces, or a template that renders to an invalid Docker tag is refused **at save time**,
checked against sample values, not on the night it runs. Duplicate results are pushed once.

The destination registry's stored login is used for the push, and the same login is offered
to the builder so a private base image on that registry pulls.

## Buildpacks

A definition can **Build with** Railpack or Nixpacks instead of a Dockerfile. Both read the repository, detect its
language and write the build plan; the same build and push flow then runs, so tags, the registry login, the SBOM,
redeploys and the run log work as for a Dockerfile build. Nothing about permissions changes: `builds.manage` saves the
definition and starts the run.

How a run goes:

1. The source is fetched and staged into a scratch Docker volume on the builder environment. This uses only the Docker
   API, so planning works on a remote agent environment with no new agent message. The volume is removed when the
   run ends; a janitor also removes any `mcharbor-buildpack-*` volume that carries McHarbor's helper label, is older
   than an hour and is mounted by no container (a crashed run leaves one).
2. A helper container runs the pinned tool against that volume: a read-only root, every capability dropped, no
   privilege escalation, 1 GiB of memory, 256 processes and a memory-backed `/tmp`.
3. The plan joins the build context and the build runs. The run log names what was detected, for example
   `Detected: node`, the resolved packages, the plan steps and the start command.

| | Railpack | Nixpacks |
|---|---|---|
| Version | v0.46.1 | v1.41.0 (upstream is in maintenance mode) |
| Pinned as | `ghcr.io/railwayapp/railpack-frontend` by index digest `sha256:b496b103…59ef` (amd64 and arm64); its image carries the `railpack` CLI, and the same image is the BuildKit frontend | A helper image built on the builder from `alpine:3.22` by digest plus the release tarball, whose sha256 is checked for amd64 and arm64 |
| Plan step | `railpack prepare`; it downloads Mise, so it **needs the planning network** (a transient failure, exit 75, is retried once) | `nixpacks build --out --no-cache` and `nixpacks plan`; works with no network |
| Build | `docker buildx` with the Railpack frontend, selected by the `BUILDKIT_SYNTAX` build argument; the image is pushed | The generated `.nixpacks/Dockerfile` through the normal Dockerfile build (the plan's safe variables are written into the Dockerfile as `ARG` defaults, never passed as build arguments or into a process environment, and reserved or unsafe ones such as `DOCKER_HOST`, `PATH` or `LD_PRELOAD` are dropped and named in the log; `--no-cache` leaves out the cache mounts that the daemon's classic builder cannot run) |
| Builder | A local-socket builder, or an agent builder on agent 2026.12.03 build 202612200130 or newer: an agent reserves `BUILDKIT_*` build arguments except `BUILDKIT_SYNTAX` set to exactly the pinned Railpack frontend, and an older agent is refused at save and at run | Local-socket, agent or remote daemon, as for a Dockerfile build |
| Platforms and push | One platform, push on | One or several (several need push and buildx, as below); push optional |

**Allow network during planning.** Planning runs the tool over files from your repository, so the helper starts with
no network. Railpack cannot plan offline (it fetches its Mise tooling from GitHub, which was tested: with the network
off it exits 75), so a Railpack definition cannot be saved without turning this switch on, and Nixpacks plans offline
and leaves it off unless you need it. The helper is isolated and read-only, but it still handles untrusted repository
input with outbound network access: use a dedicated builder environment. The switch is `planNetwork` in the API and
`--plan-network` in the CLI. The Docker daemon API cannot run BuildKit frontends without a client session, which is why
Railpack goes through buildx.

Your own build arguments reach `docker buildx` (the Railpack and multi-platform routes) through its process
environment, on purpose: a value on the command line would show in the process list. For that reason those routes
refuse a reserved name (`PATH`, `DOCKER_*`, `LD_*`, `HTTPS_PROXY`, `SSL_CERT_FILE` and the like), when saving and again
when the run starts.

The builder environment needs to reach `ghcr.io` and `github.com` for Railpack, `docker.io` plus `github.com` for the
first Nixpacks run. An offline builder loads the pinned images by hand instead (`docker load`); a missing image fails
the run with the pull error. Build arguments reach the build but not the planning step, so keep configuration in the
repository's `railpack.json` or `nixpacks.toml`. If the tool fails, the run fails with the tool's own message (for
Railpack its error log), shown in the history behind **Why the build failed**.

## Multi-platform builds

One platform builds through the Docker API as before. Two or more run `docker buildx build` and push a manifest
list, so they require a push and a builder that can run buildx. The save is refused otherwise, with
`err.build.multi_platform_needs_push`, `err.build.multi_platform_unsupported` or `err.build.multi_platform_connection`.
The list is the builder-field **Target platforms** in the editor, `platforms` in the API and `--platforms` in the CLI.

| Builder | What it needs |
|---|---|
| The McHarbor host (local socket) | `docker buildx`. The McHarbor image installs `docker-buildx-plugin`. A host that runs McHarbor natively needs it installed too. |
| An agent environment | An agent of version 2026.12.01, build 202612041711 or later, that reports `buildx`. The container agent image includes `docker-cli-buildx`; a native agent needs the buildx plugin on its host. |

- The build context reaches an agent through a one-time download token served by `GET /api/builds/internal/agent-context/{transferId}`.
  The agent unpacks it inside a rooted directory and refuses links that leave it.
- Registry logins: the destination's stored login is used for the push. Logins for the registries named in the
  Dockerfile's `FROM` lines are added only when the definition's **creator** holds `registry.view` globally with no
  deny; otherwise those base images pull anonymously.
- A multi-platform build passes argument values through the docker process environment, so names such as `PATH`,
  `HOME`, `HTTP_PROXY`, `EXPERIMENTAL_BUILDKIT_SOURCE_POLICY` and anything starting `LD_`, `DYLD_`, `DOCKER_`,
  `BUILDX_`, `BUILDKIT_`, `XDG_` or `OTEL_` are refused as build argument names.
- In an active/active cluster the context file stays on the node that started the run. The one-time token is in the
  shared database, so the agent may fetch it from any node; another node streams it from the issuing node over a
  signed node-to-node hop ([active/active](../settings/system/high-availability/active-active.md#multi-platform-build-contexts)).
  If the issuing node is down, the fetch answers `err.build.context_node_down` and the run fails. The token is spent
  before the relay starts, so a relay that fails partway also fails the run; start the build again.

## Triggers

| Trigger | Starts when | Recorded as |
|---|---|---|
| Manual | **Run** in the table, or `mcharbor build run` | `manual` |
| Schedule | The cron expression matches the current minute. Evaluated once a minute, on the HA leader only, never in demo mode. | `schedule` |
| Webhook | A verified push to the definition's ref | `webhook` |

A definition runs **one build at a time**: a trigger that arrives while one runs is
answered with *A build of this definition is already running* (a webhook delivery gets a
200 with `started: false`). At most two builds run at once on a server. A run is bounded
to 60 minutes.

### Webhook

`POST /api/webhooks/builds/{id}` is mounted without a session. It is authenticated by an
HMAC-SHA256 over the raw body, checked in constant time against the definition's own
encrypted secret before the payload is read.

- **Generate secret** (`POST /api/builds/{id}/webhook-secret`, `builds.manage`) returns the
  secret **once**, as `whsec_...`, with the payload path. Calling it again rotates it and the
  previous value stops verifying. Encryption must be configured.
- **Clear** (`DELETE` on the same path) removes it; every later delivery is refused. A
  definition with no secret refuses all deliveries.
- GitHub and Gitea send `X-Hub-Signature-256` or `X-Gitea-Signature`. GitLab sends the
  secret token as `X-Gitlab-Token`.
- A bad signature, a missing secret, an unknown id all answer 401 *The webhook delivery was
  refused*, so a prober learns nothing from the difference. A body over 1 MiB answers 400
  with the same message.
- Every delivery is remembered for 24 hours under its forge delivery id (`X-GitHub-Delivery`,
  `X-Gitea-Delivery` or `X-Gitlab-Event-UUID`) and under a digest of its signed body. A delivery
  seen again, including a replay with the id header removed, answers 409 *This webhook delivery
  was already received* and starts nothing.
- A push payload's commit (`after` for GitHub and Gitea, `checkout_sha` for GitLab) is pinned:
  the build checks out that commit rather than the ref's current head, so a burst of pushes
  builds each one reproducibly. A payload with no commit, or the all-zero commit of a branch
  deletion, builds the ref head.
- A `ping` event answers 200 with `started: false`. A push whose ref is not the
  definition's ref answers 200 with a reason such as `ref refs/heads/dev is not main`.

## Secrets

A credential is never stored in a definition. The Git token and any build argument value
may be a `${secret:NAME}` reference to the secrets vault; `NAME` is upper case letters,
digits and `_`, starting with a letter, up to 64 characters.

- **Environment scope only.** A build resolves references against secrets scoped to its
  **builder environment**. A name with no secret in that environment is refused; it does
  not fall through to a global secret. The run fails with
  `a build reads only secrets scoped to its builder environment: no secret NAME is scoped to <env>`.
- **`secrets.reveal` to save.** Creating or updating a definition that references a secret
  requires `secrets.reveal` on the builder environment, because a definition lets its
  author make a build read the vault. `builds.manage` alone is refused with a 403.
- **`secrets.use` for a new reference.** A save that adds or changes a vault reference also
  needs `secrets.use` at that secret's scope, and records the link for the definition and
  the field (`gitToken`, or `buildArg:<KEY>`). Without it the save answers 403
  `err.build.secret_reference_denied`, naming the field and the secret. An unchanged
  reference saves for anyone holding `builds.manage`. A run resolves only recorded
  references, so a reference typed in any other way fails the run with
  `<field> references the vault secret NAME, which is not approved here`. Definitions
  saved before this check were recorded once on upgrade; see
  [Saving a reference needs `secrets.use`](../screens/security/secrets.md#saving-a-reference-needs-secretsuse).
- **Secret-named arguments must be references.** A build argument whose name contains
  `PASSWORD`, `TOKEN`, `SECRET`, `KEY` or `CREDENTIAL` (any case) with a literal value is
  refused: `looks like a credential, so its value must be a ${secret:NAME} reference`.
  An empty value is allowed.
- **Log redaction.** Every value resolved from the vault is registered with the run's log
  before use and replaced with `[redacted]` in the in-memory buffer, in every periodic save
  and in the stored log, including a value the daemon split across two stream messages.
  Credentials in a Git error message are scrubbed the same way. Redaction matches the
  plaintext, so a secret that is transformed (base64, a substring) before being echoed is
  not recognised: do not print secrets from a Dockerfile.

## Git fetch and egress

The fetch runs **on the McHarbor server**, shallow (depth 1), with no worktree: the build
context is read straight from the commit. It is bounded to 5 minutes and 512 MiB, and the
context tarball to 512 MiB and 50,000 files.

Fetches are guarded against server-side request forgery. The repository host is resolved
once and every connection, redirects and proxy hops included, is checked at dial time:

| Destination | Result |
|---|---|
| Loopback (`127.0.0.0/8`, `::1`), link-local (`169.254.0.0/16`, `fe80::/10`), cloud metadata addresses, unspecified and multicast | Always refused |
| Private ranges (RFC1918, ULA, CGNAT) | Refused when the repository's own host is public, so a redirect cannot pivot into your network; reachable when the repository host itself resolves private, the normal self-hosted Git server |
| Anything named in `MCHARBOR_GIT_EGRESS_ALLOW` | Allowed, whatever the rows above say |

`MCHARBOR_GIT_EGRESS_ALLOW` is set on the McHarbor server as a comma-separated list of
hosts, IPs or CIDRs (`git.lan, 10.0.4.0/24`). It is the operator's explicit opt-in, for
example for a Git server on `127.0.0.1`. A refused fetch fails the run with *the repository
host resolves to an address Git fetches may not reach*.

**Through a proxy.** When `HTTPS_PROXY` or `HTTP_PROXY` applies to the fetch, McHarbor resolves
the repository host itself, checks every address it returns, and asks the proxy to tunnel to the
checked IP address, never to the name, so a proxy cannot resolve the host to somewhere else.
The proxy's own address is checked as well: loopback and private addresses are accepted, because
that is where proxies run, but a metadata, link-local or multicast proxy address is refused unless it is
named in `MCHARBOR_GIT_EGRESS_ALLOW`.

## Runs

Each run records its status (`queued`, `running`, `succeeded`, `failed`, `cancelled`),
trigger, ref, **commit SHA**, pushed image refs and **digest**, error, and times. The log
keeps the last 1 MiB and is polled from a byte offset while the run is active.

**Cancel** (`builds.manage`) stops a run at once on the server running it, or at its next
progress write (about two seconds) when another node holds it. A run with no progress for
5 minutes is closed as *the build was interrupted: the server running it stopped*. A failed
run's message is behind the status error icon in the history.

After a successful push the run also generates an SBOM of the first pushed tag through the
SBOM machinery of [Security → SBOM](../sbom/README.md) and records its id (`sbomId`). An SBOM
that cannot be generated, for example because no scanner can produce one, never fails the build:
the reason is recorded in `sbomError` and the log.

It also writes an **SPDX 2.3** SBOM of the same tag with Syft (`anchore/syft` v1.57.2, pinned by
digest), whatever the installed scanners support. The image is saved on the builder environment
through the Docker API and copied into a Syft container created there with no network, every
capability dropped and nothing mounted; Syft reads only that copy and the document is copied back
out. The builder pulls the pinned Syft image the first time (an air-gapped builder needs it
pre-pulled). The document is stored beside the CycloneDX one, so `GET /api/scans/sbom/document?format=spdx`
(`scans.view`) serves it, and the run records its id in `spdxSbomId` or the reason in
`spdxSbomError`. Like the CycloneDX step, it never fails the build. With *Redeploy stacks* on, each stack's
outcome (`redeployed`, `skipped` with `not_permitted`, `skipped` with `permission_check_failed`
when the `stacks.manage` check itself could not run, or `failed` with the message) is kept
in the run's `redeploys` and printed in the log. A redeploy acts as the user who **created the
definition**; their user id is stored with it. When that user was deleted or deactivated, or the
definition predates the stored id and no user matches, no stack is redeployed: each is recorded
as `skipped` with the reason `creator_unavailable` and a warning is logged.
The **History** dialog of a definition shows, above each run's log, whether an SBOM was stored
(with a **View SBOM** link and **Download CycloneDX** / **Download SPDX** for each stored format,
all gated by `scans.view`) or why none was, each failure behind its error icon, and a **Stack
redeploys** list with each stack's outcome and reason. `mcharbor build history` prints the same as
the SBOM, SPDX and REDEPLOYS columns.

Deleting a definition cancels its active run and removes the definition and all its runs.
Images already pushed stay in the registry. Builds do not run in demo mode.

## API routes

All under `/api`. Routes naming a builder or a resource pin the environment to it, so a
grant on one environment does not apply to another.

| Route | Permission |
|---|---|
| `GET /builds`, `GET /builds/{id}`, `GET /builds/{id}/runs` | `builds.view` |
| `POST /builds`, `PUT /builds/{id}` | `builds.manage` (+ `secrets.reveal` for a secret reference) |
| `DELETE /builds/{id}` | `builds.delete` |
| `POST /builds/{id}/run` | `builds.manage` |
| `POST /builds/{id}/webhook-secret`, `DELETE /builds/{id}/webhook-secret` | `builds.manage` |
| `GET /builds/runs/{runId}`, `GET /builds/runs/{runId}/log?offset=` | `builds.view` |
| `POST /builds/runs/{runId}/cancel` | `builds.manage` |
| `GET /builds/builders` | `builds.view` |
| `PUT /builds/builders/{envId}`, `DELETE /builds/builders/{envId}` | `builds.manage` |
| `POST /builds/builders/{envId}/prune-cache` | `builds.delete` |
| `POST /webhooks/builds/{id}` | none; HMAC, see above |

## CLI

`mcharbor build` (alias `builds`). Definitions are created in the interface; the CLI runs
and inspects them and can switch stack redeploy.

| Command | Permission | Notes |
|---|---|---|
| `build list` | `builds.view` | Definitions with last run and status. |
| `build run <definition-id>` | `builds.manage` | Queues a run and returns its run id. |
| `build history <definition-id>` | `builds.view` | Runs, newest first. |
| `build logs <run-id> [--follow]` | `builds.view` | Prints the log; `--follow` polls until the run finishes (use `--timeout 0`). |
| `build cancel <run-id>` | `builds.manage` | Disruptive; asks for confirmation (`--yes`). |
| `build set <definition-id> --redeploy-stacks[=bool] --platforms a,b --builder dockerfile\|railpack\|nixpacks --plan-network[=bool]` | `builds.manage` | Reads the definition, changes the named settings and saves it; with no flag it exits 2. `--platforms ""` clears the list. `build list` shows a BUILDER column. |
| `build delete <definition-id>` | `builds.delete` | Irreversible; `--confirm <id>`. |

Builder flags and cache prune are interface and API only.

## Audit

| Action | Severity | When |
|---|---|---|
| `build.create`, `build.update` | info | Definition saved. |
| `build.delete` | warning | Definition and history deleted. |
| `build.run` | info | Manual run, or a scheduled or webhook run (recorded as `system`). |
| `build.cancel` | warning | Run cancelled. |
| `build.builder.flag` | warning | Environment allowed to run builds. |
| `build.builder.unflag` | info | Builder flag removed. |
| `build.cache.prune` | warning | Cache pruned, with entries and bytes reclaimed. |
| `build.webhook_secret.generated` | warning | Secret minted or rotated. |
| `build.webhook_secret.cleared` | info | Secret removed. |

## In this folder

| Page | What it covers |
|---|---|
| [Troubleshooting](./troubleshooting.md) | The refusals and failures an operator sees, and what to change |

## Related

- [GitOps](../gitops/README.md): deploying what a build pushes
- [Container update policies](../settings/updates/containers/README.md): moving containers to the new tag
