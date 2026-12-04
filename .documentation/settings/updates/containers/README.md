# Containers

**Settings → Updates → Containers** · `?tab=updates-containers`

Policies that check for and apply new container images on a schedule.

## Permissions

| Key | What it unlocks |
|---|---|
| `updates.view` | See policies, their history and the runner switch |
| `updates.manage` | Create and change policies, turn the runner on or off, **Run now**, **Apply anyway** on a held-back update, and create, rotate and delete registry webhooks |

A section you lack the key for renders **disabled with a tooltip naming it**, rather than
opening onto an empty panel.

## What it governs

- Which containers and images a policy matches, by selection or by glob.
- When it checks, how it decides an update exists, and whether it restarts afterwards.

## Update strategies

| Strategy | Decides an update exists when |
|---|---|
| **Latest tag** | The registry's digest for the container's own tag differs from the running one |
| **Image digest** | The same check: a rebuilt `:1.2.3` that was silently republished is caught |
| **Semantic versioning** | A higher tag of the same shape and major version exists in the registry; otherwise as the two above |

*Latest tag* and *Image digest* both follow new builds of the tag the container already
runs, and neither changes the tag. Semver is the one that moves a container to a different
tag, and it will not cross a major version (see [Semver tag moves](#semver-tag-moves)).

## Auto-restart

Pulling an image changes nothing about a running container. Without **auto-restart**, the
policy leaves a newer image on disk and the old one still running. That is a legitimate choice when
you want to control the restart yourself, and a common source of "the update did not work"
when it is not.

## The runner and its master switch

A policy runs on its schedule only while **Run policies on their schedule** is on. The
switch is **off by default**, so policies stored before the runner existed do not begin
replacing containers the moment McHarbor is upgraded. Changing it is audited at warning
(`container_update.runner`).

- **Off**: no policy runs by itself. **Run now** on a single policy still works, because
  pressing it is a decision for that run.
- The runner checks schedules once a minute, on the HA leader only, and never in demo mode.
- If the server started without the runner wired, the page reads *The update runner is not
  active on this server, so nothing runs until it is restarted.* and Run now answers 503
  *The container update runner is not active on this server*.

**Run now** (`POST /api/updates/{id}/run`) starts one run in the background and returns at
once. A run of that policy already in progress is reported as *This policy is already
running*, not as an error. The outcome appears in the policy's run history.

## Registry webhooks and pull events

A webhook makes a registry push queue a check at once, so the schedule is only the fallback.
**Registry webhooks** on this page lists them; **Add webhook** takes a name and a registry
kind. The secret (and for Docker Hub the whole URL) is shown **once** in a reveal dialog and
stored encrypted; **Rotate** replaces it and the old one stops working at once, **Delete**
removes the URL. Create, rotate and delete need `updates.manage` and are audited at warning
(`container_update.webhook_create`, `container_update.webhook_rotate`,
`container_update.webhook_delete`); the list needs `updates.view`.

| Kind | Endpoint and authentication |
|---|---|
| `generic` | `POST /api/webhooks/updates/{id}`. Header `X-Mcharbor-Timestamp` (Unix seconds or RFC 3339) is required. Either HMAC-SHA256 of `<timestamp>.<raw body>` in `X-Hub-Signature-256` or `X-Mcharbor-Signature`, or the secret in `X-Mcharbor-Token`. Body `{"image": "repo:tag"}` (or `repository` and `tag`) |
| `dockerhub` | The secret is the `?token=` of the URL, because Docker Hub cannot sign or set headers. Treat the URL as the secret |
| `github` | GitHub `package` or `registry_package` events for container packages, signed with the secret in `X-Hub-Signature-256` |
| `harbor` | `PUSH_ARTIFACT` events, the secret in the webhook's Auth header field (`Authorization`) |

Every authentication failure answers the same 401 *The webhook delivery was refused*, before
the payload is read.

After authentication, a delivery must be recent. The time is read from the delivery itself:
`X-Mcharbor-Timestamp` for `generic`, `push_data.pushed_at` for `dockerhub`, `occur_at` for
`harbor`, and the newest `created_at` or `updated_at` of the package version for `github`. A
delivery older than 12 hours, or more than 1 hour ahead of the server clock, is refused with
400 `err.update.webhook_stale`. A `generic` delivery with no timestamp is refused the same
way. The other kinds are let through when their payload carries no time, which is the case for
a ping, and a ping starts nothing.

A delivery already received is refused with 409 *That delivery was already received*. Its id
is a SHA-256 digest of what the signature covers (the timestamp and body for `generic`, the
body for the other kinds); the sender's own id headers, such as `X-Delivery-Id`, are ignored
because they are not signed. Ids are pruned after 24 hours.

**Breaking for existing `generic` senders.** A sender that did not send
`X-Mcharbor-Timestamp`, or that signed only the body, is now refused. Send the current time in
the header and sign `<timestamp>.<body>`. A sender that signs with `X-Mcharbor-Token` still
needs the timestamp header, but the token does not cover it.

### Scoping a webhook

A new webhook may start any enabled policy on any environment. **Scope** limits it:
the webhook row's edit-scope button (**Edit the scope of …**) lists **Policies** and
**Environments**; nothing selected on an axis means no limit on that axis. A delivery then
runs only the selected policies, and only on the selected environments, still limited to the
containers using the pushed image. The scope is part of the debounce key, so two webhooks
scoped differently do not swallow each other's events for one image.

`PUT /api/updates/webhooks/{webhookId}/scope` (body `policyIds`, `environmentIds`) needs
`updates.manage` and is audited at warning as `container_update.webhook_scope`. `POST
/api/updates/webhooks` accepts the same two lists. At most 100 ids per list; an id that does
not exist is refused with 400 `err.update.webhook_scope_invalid`.

CLI: `mcharbor container updates webhook create <name> --policy <id> --env-scope <id>`
(both repeatable) and `mcharbor container updates webhook scope <webhook-id>`.

A verified push starts a scoped run of every enabled policy, limited to the containers whose
image repository equals the pushed one (`nginx`, `library/nginx` and `docker.io/library/nginx`
are one repository; a tag must match unless the policy follows semver tags). The same
conditions as the schedule apply: the master switch must be on, the HA leader runs it, and
demo mode does nothing. A repeat of the same repository and tag within two minutes is
debounced, and a run of that policy already in progress absorbs the event. A scoped run that
finds no container records nothing on the policy. History rows read `webhook` as the trigger.

Docker **image pull** events on any environment do the same, scoped to the environment that
pulled, so an agent environment is never swept because another one pulled. History rows read
`pull` as the trigger.

## What a run does

For every active environment the runner lists the containers the policy matches (name by
list or glob, image by glob) and handles up to four at a time. For each one it:

1. **Checks the registry** for a newer image (below). A container already current records
   nothing.
2. **Applies the hold time**, then **the vulnerability gate** ([Safety gates](#safety-gates)).
3. **Applies the update.** With auto-restart on, the container is recreated from the new
   image with its configuration unchanged. With it off, the image is only pulled, and the
   history says *New image pulled; the container was not restarted*.

Each container is bounded to five minutes. An environment whose containers cannot be listed
is logged and passed over; it does not fail the run. A run is recorded as `failure` when any
container failed.

### Containers a policy never touches

- **Protected containers**: McHarbor's own containers and the connected agent are never
  offered to a policy, whatever it matches.
- Containers whose image is an image ID (`sha256:...`) or **pinned by digest**
  (`repo@sha256:...`): the operator fixed those on purpose.
- Containers on an environment in [maintenance](../../../maintenance/README.md): the run
  skips that environment, and the next run after maintenance picks its containers up.

### Semver tag moves

Under **Semantic versioning** the runner lists the repository's tags from its registry,
using the stored registry login for that host (anonymous when none matches), and moves the
container to the highest tag with the **same shape** and the **same major version**. Shape
means the `v` prefix, the number of numeric components, and the suffix.

| Running | Moves to | Never moves to |
|---|---|---|
| `1.4-alpine` | `1.6-alpine` | `2.0-alpine`, `1.6`, `1.6-bookworm` |
| `v1.2.3` | `v1.2.9`, `v1.4.0` | `1.4.0` (no `v`), `v2.0.0` |
| `16` | nothing: a one-component tag is all major | |

A tag not of the form `[v]N[.N[.N]][-suffix]` is not a candidate. When no newer tag exists,
a new build of the current tag is still taken. The history row reads *Moved to `<image>`*.
When the registry will not list tags, the row records *The registry check failed* with the
cause.

## Safety gates

Two checks run before a policy changes a container, set per policy under **Edit update
safety** (`updates.manage`). Both default to off.

| Gate | Field | What it does |
|---|---|---|
| **Hold new images for (hours)** | `minImageAgeHours`, 0 to 720 | An image is applied only once McHarbor has known it this long. The clock starts the first time this policy records that exact digest. 0 applies it at once. |
| **Vulnerability gate** | `scanGate` | Scans the candidate image with the default scanner and compares it with the running image's newest scan (scanning that one first when there is none). |

The vulnerability gate has three levels: *No vulnerability check* (`off`), *Refuse new
critical vulnerabilities* (`no_new_critical`) and *Refuse new critical or high
vulnerabilities* (`no_new_high`). It refuses only what the update **adds**, so a container
that is already vulnerable may move to an image that is no worse. **A failed scan holds the
update too**, and so does having no scanner, rather than letting it through.

A held update is recorded as *Held back*, does not count as a failure, and is looked at
again on the next run.

## History and Apply anyway

Each policy has a **Run history**: environment, container, old and new image digests, a
status (*Applied*, *Failed*, *Held back*, *Rolled back*) and a reason.

| Reason | Meaning |
|---|---|
| Updated to the new image | Applied and restarted |
| New image pulled; the container was not restarted | Applied with auto-restart off |
| New image held until `<time>` | Inside the hold time |
| Refused by the vulnerability gate: critical a to b, high c to d | The candidate adds vulnerabilities |
| Held back because the vulnerability scan failed | The scan did not complete |
| The registry check failed | Registry or tag listing failed |
| Applying the update failed | The pull or recreate failed |
| Moved to `<image>` | A semver tag move |
| Applied past the checks by `<user>` | An override |

On a *Held back* row, **Apply anyway** (`updates.manage`, after a confirmation) installs the
container's newest image **past every gate**, recreating the container if the policy
restarts containers. It is audited at warning (`container_update.override`) with the user
as actor. It answers 409 when the row was not held back (*Only an update a check held back
can be applied anyway*), or when the container is already current or no longer exists (*The
container is already on the newest image or no longer exists*).

## Audit

| Action | Severity | When |
|---|---|---|
| `container_update.runner` | warning | The master switch changed |
| `container_update.run` | info | Run now started a run |
| `container_update.apply` | info | A run applied an update (actor `system`) |
| `container_update.override` | warning | Apply anyway |
| `container_update.webhook_create`, `container_update.webhook_rotate`, `container_update.webhook_delete` | warning | A registry webhook was created, its secret rotated, or it was removed |

## CLI

`mcharbor container updates` (alias `update-policies`). Reading needs `updates.view`;
everything else needs `updates.manage`.

| Command | Notes |
|---|---|
| `list` | Policies with hold time, scan gate, last run and status |
| `set <policy-id> [--min-age H] [--scan-gate S] [--strategy S]` | Sends only the flags passed. Gate is `off`, `no_new_critical` or `no_new_high`; strategy is `latest`, `digest` or `semver` |
| `run <policy-id>` | Run now; disruptive, asks unless `--yes` |
| `history <policy-id>` | Recorded outcomes, newest first |
| `apply <policy-id> <history-id>` | Apply anyway; disruptive, asks unless `--yes` |
| `runner [on\|off]` | Shows the master switch, or sets it; `on` asks unless `--yes` |
| `webhook list` | The registry webhooks and their last delivery |
| `webhook create <name> [--kind K]` | Prints the secret once; kind is `generic` (default), `dockerhub`, `github` or `harbor` |
| `webhook rotate <id>` | Prints a new secret; disruptive, asks unless `--yes` |
| `webhook delete <id>` | Irreversible; name the id with `--confirm` |

## Where a policy fights something else

An auto-update policy and a [reconciler](../../../screens/reconciler/README.md) declaration
pinning an image will undo each other. So will a policy and a GitOps pipeline deploying a
pinned tag. Pick one owner per container.

## In this folder

| Page | What it covers |
|---|---|
| [Reference](./reference.md) | Every setting, its default, and what changing it costs |

## Related

- [Agents](../agents/README.md) and [McHarbor](../mcharbor/README.md): the other two update audiences
- [Containers](../../../screens/containers/README.md): the per-container Updates tab
- [Maintenance mode](../../../maintenance/README.md): holds policy runs for an environment
- [Reconciler](../../../screens/reconciler/README.md): the other thing that decides what a container runs
