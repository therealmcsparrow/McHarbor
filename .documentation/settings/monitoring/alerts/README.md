# Alerts

**Settings → Monitoring → Alerts** · `?tab=alerts`

Rules that watch metrics and container state, and where they deliver.

## Permissions

| Key | What it unlocks |
|---|---|
| `alerts.view` | See rules and history |
| `alerts.manage` | Create and change rules; also acknowledge a firing alert |
| `alerts.acknowledge` | Acknowledge a firing alert and nothing else |
| `alerts.delete` | Delete a rule |

Acknowledging marks one firing state (an environment and a subject) as seen, which stops
cooldown re-notification. `alerts.acknowledge` exists so a phone, an integration or an
on-call role can do this without being able to edit, test or delete rules. On upgrade every
role, role preset, API key and deny policy that held `alerts.manage` also got
`alerts.acknowledge`, and a per-user grant or deny on `alerts.manage` was copied with the
same scope and expiry, so nobody lost the ability and nobody who was denied gained it.

A deny written after the upgrade needs no copy: acknowledging is refused with 403 whenever
`alerts.manage` is explicitly denied for the caller, by a per-user deny override (matched on the
`?env=` environment and on the environment named in the request body, and ignored once it has
expired) or by a matching deny policy while policy evaluation (rbac v3) is on. That includes a
user who holds only `alerts.acknowledge`. Holding `alerts.acknowledge` or `alerts.manage` with no
deny on `alerts.manage` still acknowledges.

A section you lack the key for renders **disabled with a tooltip naming it**, rather than
opening onto an empty panel.

## What it governs

- What to watch: CPU, memory, disk, container down, image update, or updates an update policy is not applying, plus any condition a plugin contributes.
- How long it must hold before firing, and how often the rule may speak.
- Where a triggered alert goes: the in-app inbox, and any configured communication channel.

## The two fields that separate a useful alert from a pager that cries wolf

**Evaluation window** ("how much history is averaged before the threshold is compared")
and **Sustained for** ("the condition must hold this long before the alert fires", or
**Immediately**).

A CPU spike averaged over 30 seconds and sustained for 5 minutes is a problem; the same
spike evaluated instantaneously is a garbage-collection pause.

## Destinations

At least one is required before the rule saves. **In-app notifications** always works and
needs no plugin; external delivery needs a
[communication channel](../../integrations/communications/README.md).

With no channels configured the section says so and keeps going: "You can still send alerts
to the in-app notification center."

Destinations that have since been deleted are reported rather than silently dropped:
"2 destinations no longer exist and are ignored."

## When the disk is full

McHarbor reads a host's disk without asking Docker, so the disk check still runs when the disk
is full. On first start McHarbor creates three default rules for every environment. They are
ordinary rules: edit, disable or delete them.

| Rule | Severity | Fires when | Sustained for |
|---|---|---|---|
| **Host disk usage warning** | Warning | The host filesystem is at 85% or more | 5 minutes |
| **Host disk usage critical** | Critical | The host filesystem is at 95% or more | Immediately |
| **Host disk data missing** | Warning | McHarbor has no usable disk reading for the host | 10 minutes |

The rules notify in-app and by push, and send a recovery notice. Each enabled communication
channel is attached at a minimum severity of Critical, so only the critical rule reaches a
channel by default. To send the warning rules to a channel too, set that destination's minimum
severity to Warning. The defaults are created once: a rule you delete stays deleted.

A firing alert is delivered before its state is saved. A full disk therefore does not stop the
notification. If the saved state cannot be written, the alert may notify once more after a
restart.

A host whose disk cannot be read is never reported as healthy. The **Host disk data missing**
rule fires instead, and it counts from the last good reading.

## History

"Every time a rule fired or resolved, and whether delivery succeeded." Delivery success is
recorded separately from firing: a rule that fires and fails to deliver looks identical to
a working one until you read this tab.

## Tickets

A destination that is a ticketing channel opens a ticket in the ITSM instead of sending a
message, notes repeat firings on it, and resolves it on recovery. Someone acknowledging the
ticket in the ITSM silences repeat notifications until the alert recovers. The **Tickets**
tab lists every ticket McHarbor opened, its state on both sides, and why a delivery stopped.

## In this folder

| Page | What it covers |
|---|---|
| [Reference](./reference.md) | Every setting, its default, and what changing it costs |
| [Tickets](./tickets/README.md) | The ticket lifecycle, link states, retries, status coming back, the inbound route |

## Related

- [Integrations → Communications](../../integrations/communications/README.md): external delivery
- [Tickets](./tickets/README.md): alerts as ITSM tickets
- [Notifications](../../../screens/notifications/README.md): the in-app inbox
- [Data retention](../data-retention/README.md): how long history is kept
