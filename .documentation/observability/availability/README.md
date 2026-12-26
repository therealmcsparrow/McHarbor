# Availability history

McHarbor records how long each container, each environment and each plugin subject (a
Kubernetes pod) was **up**, **degraded**, **down** or **not observed**, and answers "was it up
last week" from that record. The history is a list of spans — one row per stretch of time in
one state — so a container that stays up writes one row, not one per minute.

| Where | What you see |
|---|---|
| Container → **Overview** | The **Availability history** card: a strip, the **Available** and **Healthy** figures and the window picker (24 hours, 7 days, 30 days, 90 days) |
| Environment → **Overview** | The **Environment availability** card, the same shape, fed by the connection state |
| Dashboard → **Status History** widget | This environment's last 7 days as a strip, and its subjects with the least available first |
| Settings → **Data retention** → **Availability history** | How many days of closed spans are kept |
| `mcharbor availability uptime` / `timeline` / `types` | The same figures from the CLI, and the subject types an environment answers for |
| Reporting → **Availability** report | A **Measured availability** section, and the `int_availability` source in the ad-hoc studio |

## The four statuses

| Status | Container | Environment | Kubernetes pod |
|---|---|---|---|
| `up` | Running: `healthy` with a passing healthcheck, `starting` during its start period, `running` with no healthcheck; all three count as up | Direct: the daemon answered the reconcile's list. Agent: connected, keepalive fresh, round trip under 2 s | Running and Ready |
| `degraded` | Running but `unhealthy` | Agent connected but the keepalive is overdue (`agent_stale`), the link is slow (`agent_slow`) or Docker did not answer through it (`docker_unreachable`) | Running but not Ready (`NotReady`), or a container in `CrashLoopBackOff` |
| `down` | Stopped, exited, paused or restarting | Direct: the daemon did not answer (`unreachable`). Agent: no node of the cluster holds its connection, after it had connected (`offline`) | Pending, Failed or Terminating |
| `unknown` | McHarbor was not running (`monitoring_gap`), or its environment could not be listed (`environment_unreachable`) | An agent that has never connected (`never_connected`) | The pod's phase is Unknown; its cluster cannot be read (`cluster_unreachable`) or is switched off (`cluster_inactive`); or the plugin is disabled or uninstalled (`source_unavailable`) |

The word in brackets is the span's **detail**, shown in the strip's hover text. A pod's detail
is its own phase or reason, shown as Kubernetes reports it.

A pod that finished its work (`Succeeded`, a completed job) is not a serving subject; its span
is closed when it is no longer listed. A removed container's span is closed and nothing is
opened, so it shows as **Gone** in the subjects list.

## How the figures are computed

- **Uptime** is `up + degraded` over `up + degraded + down`: running, even if degraded. The API
  calls it `availabilityPercent`.
- **Availability** is `up` over the same: running and healthy. The API calls it `healthPercent`.
- **Not observed** time is counted but left out of both, so a stretch McHarbor was not
  watching lowers how much the figure covers and never raises it. When a window has only
  unknown time, both figures are empty rather than 0 or 100.
- A span still open runs to now.
- The strip cuts the window into equal buckets (24 for a day, 28 for a week, 30 for a month,
  45 for 90 days). A bucket shows the **worst** status inside it: `down`, then `degraded`,
  then `unknown`, then `up`. `unknown` is drawn faint; a bucket before the subject's history
  began is a dashed outline and reads **Not tracked yet**.
- Time before the subject's history began is **untracked**: neither observed nor unknown. When
  part of the window is untracked, the card says **Tracking since** with the first moment of
  history in the window, and how much of the window the figures cover. Both figures are a share
  of observed time only.

A container is tracked by its **name**, not its id, so a compose recreate continues the same
history. A late event about the container a recreate replaced is ignored, and so is the
container compose renames to `<first 12 characters of its id>_<name>` while it recreates: it
opens no subject, and a span it opened earlier is closed by the next reconcile.

A container's first span starts when Docker started it (`State.StartedAt`), not when McHarbor
first listed it, as long as that start lies after the subject's last recorded span. The same
holds when a container comes back running after an `unknown` stretch: the unknown span ends at
its start. The back-dated stretch is plain `running`: McHarbor did not see the health then, so
the health the list reports now (`healthy`, `starting`, `unhealthy`) is recorded from now on. A
subject whose history already has an open known span is never back-dated.

Every span boundary is stored to the nanosecond (rows written before that, with whole seconds,
are read and ordered by their time, not their text), and events can arrive out of order. A report
older than the subject's current span, or at the same instant with a different status, does
not change it: a restart whose `die` and `start` fall inside one second is recorded in the
right order whichever arrives first. A `kill` with a signal that does not stop the container
(`docker kill -s HUP`) is recorded as down until the next reconcile, at most a minute later,
sees the container running again.

## Where the data comes from

| Feed | Covers | When |
|---|---|---|
| Container events | start, restart, unpause, die, stop, kill, pause, destroy and every `health_status` change, from the event stream the activity collector already reads | As they happen |
| Reconcile | Every active environment's connection state and container list; closes the span of a container that disappeared | Every minute, on the cluster leader only |
| Plugins | Subjects a plugin declares under an `availability-source` capability; `addon-kubernetes` reports pods as `k8s_pod` | The plugin's own schedule; Kubernetes polls every minute |

The reconcile is what makes the record survive missed events: a container that started while
McHarbor was restarting, or an event lost during a reconnect, is corrected within a minute.
After McHarbor itself was down for more than two minutes, every open span is closed at the last
reconcile and an `unknown` span covers the gap.

**On a cluster** the reconcile runs on one node, the holder of the `availability_reconcile`
lease. An agent connected to another node is read through the cluster-wide agent lease and its
containers are listed through that node, so it is never recorded offline because it dialled a
different node. If the lease itself cannot be read, the environment is left as last recorded
rather than guessed. Plugin reports are recorded only on the lease holder too; the other nodes'
pollers skip their poll.

A Kubernetes cluster reports its pods only when it is linked to an environment (the cluster's
**Environment** field), because every span belongs to an environment. A pod's id in the history
is `<cluster id>/<pod uid>`, and each cluster reconciles only its own pods, so two clusters linked
to one environment never close each other's. Pods are listed page by page to the end, so a
cluster of any size is recorded and reconciled whole; a list that fails part way marks the
cluster's pods `unknown` instead of closing the ones on pages it did not read.

A cluster that cannot be read, or is switched off, has its pods marked `unknown`. Every poll the
plugin also reports which clusters are still linked to which environment; the pods of a cluster
that was deleted, unlinked, or relinked to another environment are closed in the old one. When the
plugin is disabled or uninstalled, the reconcile marks every pod `unknown` (`source_unavailable`)
within a minute, and any pod span no complete list has confirmed for **10 minutes** becomes
`unknown` (`stale`), so a source that stops reporting without saying so never keeps counting as up.

## SLA targets

**SLA targets** in the sidebar sets what a container, an environment or a plugin subject (a pod, a
deployment, a virtual machine, an LXC container, a Swarm service) is promised, and shows how much
disruption that still allows. A target is a percentage above 0 and up to 100, for **uptime**,
**availability** or both. A container's Overview shows the same under its availability strip, and so do the pages of a virtual
machine, an LXC container, a pod and a deployment. The pod page sets the default for all pods.

- **Default targets** apply to every subject of a type in the environment that has no target of its
  own. A pod gets a new identity when it is replaced, so give pods a default rather than a target each.
- A subject's own target replaces its type's default as a whole: a figure left empty there has no target.
- Saving with both figures empty removes the target.

The **allowance** is `(100 - target)%` of the last 30 UTC days, today included: 99.9% allows 43
minutes. Uptime uses it up with `down` time, availability with `down` and `degraded` time. Time
nobody observed is never used, and a subject with no observed time has no verdict. The list puts what
is closest to its limit first. A subject that is gone is left out unless it has a target of its own.

A target is not shown to the public unless you switch it on for a
[status page](../../status-pages/README.md). Reports print targets over the report's own period, see
[built-in reports](../../reporting/reports/README.md).

## Permissions

| Key | Scope | Gates |
|---|---|---|
| `availability.view` | environment | Every read: the cards, the widget, `uptime`, `timeline`, `subjects`, `subject-types` |
| The plugin's own key (`kubernetes.view` for pods) | environment | Reading that plugin's subjects, in addition to `availability.view` |
| `availability.manage` | environment | Setting and removing SLA targets; a plugin subject also needs the plugin's own view key |
| `settings.view` | global | Reading the retention |
| `settings.manage` | global | Changing the retention |

`availability.view` was added to every role and role preset that held `containers.view` when
this feature arrived, and `availability.manage` to every one that held `containers.manage`. A viewer without it sees the card with the key that would unlock it.

## Retention

Closed spans older than the retention are deleted once an hour by the cluster leader, 5 000 rows
at a time. An open span is current state and is never deleted, however old. The default is
**90 days**; the setting accepts **7 to 730**. It is stored as the setting
`availability.retention_days`; a value written past the bounds by hand is held to them.

## API

Every read needs `?env=` and answers for that environment only.

| Route | Parameters | Returns |
|---|---|---|
| `GET /api/availability/uptime` | `subject_type`, `subject_id`, `window` (`24h`, `7d`, `30d`, `90d`) or `from` and `to` (RFC 3339, at most a year) | `availabilityPercent`, `healthPercent`, seconds per status, `observedSeconds` (up, degraded and down: what the percentages are a share of), `untrackedSeconds` (the elapsed window no span covers), `trackedSince` (the first moment a span covers in the window; an `unknown` span counts as tracked, not as observed), `transitions`, `firstSeen` |
| `GET /api/availability/timeline` | the same, plus `buckets` (1 to 365, default 90) | `buckets[]` with `from`, `to`, `status`, `detail` |
| `GET /api/availability/subjects` | optional `subject_type`, `page`, `per_page` (at most 100) | Each subject's current status and its 24 h, 7 d and 30 d availability |
| `GET /api/availability/subject-types` | — | The types the caller may read here, with the label a plugin declared |
| `GET /api/availability/sla` | optional `subject_type`, `subject_id`; `days` (1 to 366, default 30) or `from` and `to`; `page`, `per_page` (at most 500) | Each subject with `uptime` and `availability`: `target`, `percent`, `allowedSeconds`, `usedSeconds`, `met`; `source` is `subject`, `type` or empty |
| `GET /api/availability/sla/targets` | optional `subject_type` | The targets as set; an empty `subjectId` is a type's default |
| `PUT /api/availability/sla/targets` | `subject_type`, `subject_id` (empty for the default); body `{ "uptimeTarget": 99.9, "availabilityTarget": null }` | Audited as `availability.sla.set` |
| `DELETE /api/availability/sla/targets` | the same | Audited as `availability.sla.clear` |
| `GET /api/availability/settings` | — | `retentionDays` |
| `PUT /api/availability/settings` | `{ "retentionDays": 120 }` | Audited as `availability.settings.update` |

`subject_type` is `container` (the container name as `subject_id`), `environment` (the
environment id) or a type a loaded plugin declares. A type no loaded plugin declares is refused
with `err.availability.subject_type`, so an uninstalled plugin's history is not readable.

## For plugin authors

A plugin declares the subject type it reports:

```yaml
contributes:
  capabilities:
    - kind: availability-source
      subject_type: k8s_pod
      label_key: availability.pod
      i18n_ns: kubernetes
      permission: kubernetes.view
```

`permission` must be a key the plugin adds. The plugin then type-asserts this interface,
declared in its own code, on `host.Lifecycle`:

```go
type availabilityRecorder interface {
	AvailabilityActive() bool
	RecordAvailability(ctx context.Context, environmentID, subjectType, subjectID, subjectName, groupKey, status, detail string, at time.Time) error
	ReconcileAvailability(ctx context.Context, environmentID, subjectType, scope string, present []string, at time.Time) error
	MarkAvailabilityUnknown(ctx context.Context, environmentID, subjectType, scope, detail string, at time.Time) error
	ReconcileAvailabilityScopes(ctx context.Context, subjectType string, live map[string][]string, at time.Time) error
}
```

Only builtin types cross, so no shared package changes and no built plugin is affected. The
host stamps the calling plugin's slug and refuses a subject type that plugin did not declare,
a host type (`container`, `environment`), or a status outside the four.

- `AvailabilityActive` is false on every node but the reconcile lease holder; poll only when it
  is true.
- `scope` is a subject-id prefix the plugin owns, ending in `/` (Kubernetes uses
  `<cluster id>/`). `ReconcileAvailability` closes only the open spans inside it that are not
  in `present`, and confirms the rest; `MarkAvailabilityUnknown` turns only those spans
  `unknown`, for a source the plugin cannot read.
- `ReconcileAvailabilityScopes` takes the full set of scopes the plugin still reports, per
  environment, and closes the open spans under any other; send it every poll, empty when nothing
  is linked.
- A span not confirmed by `ReconcileAvailability` for 10 minutes turns `unknown` (`stale`).

## What goes wrong

| Symptom | Cause |
|---|---|
| The card says **Requires the availability.view permission** | The role has no `availability.view` in this environment |
| **No availability history recorded yet** | The subject has never been seen; the first reconcile opens a span within a minute |
| A long faint stretch in the strip | McHarbor was not running, or the environment could not be listed |
| No pods in the Status History widget | The Kubernetes cluster is not linked to this environment, or the viewer lacks `kubernetes.view` |
| `err.availability.retention` | The retention is outside 7 to 730 days |
