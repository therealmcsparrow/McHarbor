# Maintenance mode

Maintenance mode marks one environment as being worked on. McHarbor stops raising noise about it, and
optionally moves VMs and Swarm services off the host first.

## What changes while an environment is in maintenance

| Area | Effect |
|---|---|
| Alerts | Rules are not evaluated for that environment. Alerts that were already firing keep their state and send no recovery message; evaluation resumes when maintenance ends. Host-wide rules (no environment) are unaffected. |
| Auto-heal | Containers of that environment are not restarted. |
| Container update policies | A policy run skips that environment's containers. The next run after maintenance picks them up. |
| Interface | A banner names the selected environment on every page. Environment detail → **Automation** shows the maintenance card. |

Maintenance never stops, pauses or changes a container by itself.

## Starting and ending

Environment detail → **Automation** → **Maintenance mode** → **Start maintenance**.

| Field | Meaning |
|---|---|
| Reason | Free text, up to 500 characters. Shown in the banner and put on the change ticket. |
| Ends at (optional) | A future time. A background job ends maintenance by itself within 30 seconds of it. Empty means it stays until ended. |
| Drain first | Once the flag is set, asks every installed plugin that can move workloads to do so, as you. The response carries the drain report. |

Starting maintenance on an environment already in maintenance updates its reason and end time.

## Scheduled windows

**Add window** takes a name, a schedule (the readable builder or advanced cron, in server UTC), a length in
minutes (1 to 10080) and a reason. When the schedule matches, the window starts maintenance and ends it after its
length. A window never fires twice in a minute and leaves an environment that is already in maintenance alone.
The window dialog's **Drain before maintenance** switch makes the window drain when it opens, as the operator who
created it. The creator is re-checked at the moment the window fires: if they no longer hold
`environments.maintenance` on that environment (or the account is gone), maintenance still starts but without the
drain, the history row records `the window's creator no longer holds environments.maintenance, so the drain was
skipped`, and the start is audited as a warning. The list shows **Drains first** on such a window. An existing
window created before this option has no recorded creator and never drains. A window's drain is restored when the
window ends, like any other.

## Drain

A plugin declares a `maintenance-drain` capability (see
[Plugin capabilities](../development/contracts/capabilities.md)) with a `plan` and a `drain` route, and optionally a
`restore` route (POST, same rules: declared, no placeholders, not public, gated by the plugin's own key). The host
calls them as the operator who started maintenance, so the plugin's own permission keys apply. The preview in the start
dialog and `env maintenance plan` list what each plugin would move. After a drain the card shows what moved and
what could not, each failed row's reason behind its error icon. **Run drain again** repeats it.

When maintenance ends (turned off, timed end or a window's end) and the entry ran a drain, the host calls every
declaring plugin's `restore` route as the operator who ran the drain, and the ending request shows what was restored.
A restore that fails is reported (failed rows behind the error icon) and audited as `maintenance_restore`, and never
keeps the environment in maintenance. The restore runs while the flag is still set, so alerts stay quiet while nodes
come back, and only when the entry ran a drain. The operator a drain ran as (id and name) is stored on the
maintenance state, so a timed or scheduled end, which has no caller, calls the restore routes as that same operator.
Each declaring plugin's restore is bounded to 2 minutes.

Shipped drains:

- **Swarm services** (`swarm_service`): sets the environment's node to drain, so the Swarm scheduler reschedules its
  tasks. Services in global mode, and every service when no other node is ready and active, are reported as not
  moved. A manager that is the last reachable one is refused. McHarbor marks a node it drained with the node label
  `io.mcharbor.maintenance-drain`; when maintenance ends the restore sets the node back to active only if it is
  still draining and carries that label, so a node an operator drained by hand is left as it is.

## History

Every period is recorded in a history table (one row per start to end), so a post-incident review can see what
happened after the flag is gone. A period records the environment (name kept even if the environment is later
deleted), start and end, reason, who started and ended it (`system` for a timed end or a window), how it began, and
the outcome of the drain and the restore.

| Field | Meaning |
|---|---|
| `source` | `manual` (no end time), `timed` (started with an end time, or given one later) or `window` (a scheduled window) |
| `drained`, `moved`, `failed` | Whether a drain ran, and the counts of the latest drain |
| `restored`, `restoreFailed` | What the plugins undid when the period ended |
| `drainNote` | Why a window's requested drain was skipped |
| `endedAt` | `null` while the period is running |

`GET /api/maintenance/history` returns `{ items, total }`, newest first. Query: `from` and `to` (RFC 3339; a period
is kept when it overlaps them, an open period counts as running up to now), `env` to narrow to one environment, and
`page` and `per_page` (default 25, maximum 1000). A malformed time answers 400 `err.maintenance.invalid_range`
(`The from and to filters must be RFC 3339 date-times`). The route is gated in the handler: only environments on which
the caller holds `environments.view` are included. History is an API and CLI feature; the environment page shows the
current state, not the history table.

## ITSM change ticket

When an enabled notification channel's plugin can open tickets, starting maintenance opens a change event on it
(dedup key `maintenance:<environment id>:<start time>`) and ending maintenance resolves it. With no such channel
nothing is sent.

## Permissions

| Key | Scope | Gates |
|---|---|---|
| `environments.maintenance` | environment | Start, end, drain, add and delete windows |
| `environments.view` | environment | Read an environment's state and windows; the list shows only environments the caller may view |

## Routes

| Route | Key |
|---|---|
| `GET /api/maintenance` | `environments.view` per environment |
| `GET /api/maintenance/history` | `environments.view` per environment (`from`, `to`, `env`, `page`, `per_page`) |
| `GET /api/maintenance/{envId}` | `environments.view` |
| `PUT /api/maintenance/{envId}` | `environments.maintenance` (body `reason`, `until`, `drain`) |
| `DELETE /api/maintenance/{envId}` | `environments.maintenance` |
| `GET /api/maintenance/{envId}/drain-plan` | `environments.maintenance` |
| `POST /api/maintenance/{envId}/drain` | `environments.maintenance` |
| `GET /api/maintenance/{envId}/windows` | `environments.view` |
| `POST /api/maintenance/{envId}/windows` | `environments.maintenance` (body `name`, `cron`, `durationMinutes`, `reason`, `enabled`, `drain`) |
| `DELETE /api/maintenance/{envId}/windows/{windowId}` | `environments.maintenance` |

Every start, end, drain and window change is written to the audit log (`maintenance_enter`, `maintenance_exit`,
`maintenance_drain`, `maintenance_restore`, `maintenance_window_create`, `maintenance_window_delete`); automatic ends and scheduled starts
are attributed to `system`. A scheduled start whose drain was skipped, or whose drain left rows that could not move, is
a warning; the details name the operator the drain ran as and the counts.

## Errors

| Status | Code | Message |
|---|---|---|
| 404 | `err.maintenance.env_not_found` | That environment was not found |
| 400 | `err.maintenance.invalid_until` | The end time must be a future date and time |
| 400 | `err.maintenance.invalid_cron` | The schedule is not a valid five-field cron expression |
| 400 | `err.maintenance.invalid_duration` | The window length must be between 1 and 10080 minutes |
| 400 | `err.maintenance.reason_too_long` | The reason must be 500 characters or fewer |
| 400 | `err.maintenance.invalid_range` | The from and to filters must be RFC 3339 date-times |
| 404 | `err.maintenance.not_active` | This environment is not in maintenance (ending, or re-running a drain) |
| 404 | `err.maintenance.window_not_found` | That maintenance window was not found |
| 500 | `err.maintenance.drain_failed`, `err.maintenance.save_failed` | The drain could not be run; Could not save the maintenance setting |

## CLI

| Command | Key |
|---|---|
| `mcharbor env maintenance on <env-id> [--reason <text>] [--until <RFC 3339 or 90m, 4h>] [--drain]` | `environments.maintenance` (`--drain` asks for confirmation) |
| `mcharbor env maintenance off <env-id>` | `environments.maintenance` |
| `mcharbor env maintenance show <env-id>` | `environments.view` |
| `mcharbor env maintenance list` | `environments.view` |
| `mcharbor env maintenance plan <env-id>` | `environments.maintenance` |
| `mcharbor env maintenance history [--env <id>] [--from <RFC 3339>] [--to <RFC 3339>]` | `environments.view` |

Windows are managed in the interface. See the [CLI page](../cli/README.md).
