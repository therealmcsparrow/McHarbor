# Containers: Reference

| Setting | Default | What it does |
|---|---|---|
| **Policy name** | — | Your label, such as "Nightly updates" |
| **Schedule (cron)** | — | When to check, read in the configured time zone |
| **Containers** | — | A picked list, a glob like `nginx*`, or **All containers** |
| **Image match** | `*` | A glob over image names, such as `nginx:*` |
| **Update strategy** | Latest tag | Latest tag, Semantic versioning, or Image digest |
| **Auto-restart containers after update** | Off | Restart once the image is pulled |
| **Status** | Enabled | Enabled or Disabled |
| **Hold new images for (hours)** (`minImageAgeHours`) | 0 | 0 to 720. An image is applied only once McHarbor has known its digest this long; 0 applies at once. Under **Edit update safety** |
| **Vulnerability gate** (`scanGate`) | No vulnerability check | `off`, `no_new_critical` or `no_new_high`. Refuses a candidate whose scan adds vulnerabilities at that level over the running image; a failed scan also holds the update |

An invalid value is refused: *The hold time must be between 0 and 720 hours*, *The
vulnerability gate must be off, no new critical, or no new critical or high*, *The strategy
must be latest, digest or semver*, *The schedule is not a valid five-field cron expression*.

## Runner and per-policy actions

| Control | Default | What it does |
|---|---|---|
| **Run policies on their schedule** (`GET`/`PUT /api/updates/runner`, `updates.view` / `updates.manage`) | Off | The master switch. Off means no policy runs by itself; **Run now** still works. Reports `attached: false` when the server started without the runner |
| **Run now** (`POST /api/updates/{id}/run`, `updates.manage`) | n/a | Starts one run at once, whatever the switch says. 503 when the runner is not active |
| **Run history** (`GET /api/updates/{id}/history`, `updates.view`) | n/a | One row per container that had a newer image: status, reason, environment, old and new digest |
| **Apply anyway** (`POST /api/updates/{id}/history/{historyId}/apply`, `updates.manage`) | n/a | Applies a held-back update past every gate; audited at warning |

Policy routes name the environment of the policy, so the environment is pinned to it.
Never matched, whatever the policy says: McHarbor's own containers, the connected agent,
digest-pinned images, and an environment in maintenance.

**Apply to all containers** is described precisely: "The policy follows the host:
containers added later are included automatically."

A pattern that currently matches nothing is badged **Not found** rather than silently
accepted, so a typo is visible at the point you make it.

## When something does not behave

| Symptom | Usual cause | Fix |
|---|---|---|
| The image updated but nothing changed | Auto-restart is off | The container still runs the old image until it is recreated |
| A container keeps reverting | A reconciler declaration pins the image | Pick one owner per container |
| A pattern matches nothing | Typo, or the containers are on another environment | The **Not found** badge shows it at the point you type it |
| Nothing runs on schedule | The master switch is off (the default), or the runner is not active | Turn on **Run policies on their schedule**; a message says when the runner is not attached |
| A registry push does nothing | The master switch is off, the delivery was refused (wrong secret, 401) or replayed (409), stale (400: a `generic` delivery needs a signed `X-Mcharbor-Timestamp` no older than 12 hours), outside the webhook's scope, the image matches no container, or the same push came within two minutes | Check the webhook's last delivery status; the response says `runner off` or `debounced` |
| A new image was not applied | It is inside the hold time, or the vulnerability gate or its scan held it | Read the history reason; **Apply anyway** overrides it |
| A semver policy never changes the tag | One-component tag, a different shape or suffix, or the next tag is a new major | See Semver tag moves in the section page |
| An environment is skipped | It is in maintenance | The next run after maintenance picks it up |
| Updates run at the wrong time | The configured time zone | Cron is read in the time zone from Settings → General |

## Related

- [Containers](./README.md): what the section is for
- [Settings](../../README.md): the other groups
