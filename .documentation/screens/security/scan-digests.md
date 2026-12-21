# Scan digests

`/security/scans/digests` · Security → Scan digests

A scan digest sends a summary of your vulnerability scans to the notification channels you
choose, on a schedule, so nobody has to open McHarbor to see where things stand. It reads the
latest completed scan of each image; it does not start scans.

## What a digest holds

| Field | Meaning |
|---|---|
| Name | Up to 120 characters |
| Environments | The environments it covers. Empty means all of them |
| Channels | One or more communication channels (Settings → Communications) that are enabled |
| Lowest severity | `critical`, `high` (the default), `medium` or `low`; findings below it are left out |
| Content | **New since the last digest**, **Totals per severity**, **Top images** (default 10, at most 100) and **Fixable findings only** |
| Schedule | Hourly, daily or weekly in the readable builder, or an advanced cron expression. At most one run every 15 minutes anywhere in the next seven days; the server refuses anything tighter, and a schedule that never fires |
| Send even when there is nothing to report | Off by default: an empty digest is skipped and only recorded |
| Active | An inactive digest never runs and shows no next run |

"New since the last digest" counts a finding when the image's latest scan finished after the
previous run and no earlier completed scan of that image, from before that run, already
reported the same advisory on the same package. A digest that has never run measures from the
moment it was created.

A failed run does not move that window. A digest that reached no channel keeps the previous
run time as its start, so the next run still carries the findings the failed one would have;
only a run that reached at least one channel, or had nothing to report, moves it forward. The
last result always records the attempt and when it ran.

## The list

Each row shows the schedule in words, its scope, how many channels it goes to, the next run
and what the last run did: *Sent to N channels*, *Nothing to report*, *Failed* or *Not run
yet*. A run that failed, or reached only some channels, has an icon beside the result; open it
for the full message. The schedule runs on the server's time zone.

## How it is sent

One node runs the digests: the cluster leader. Each due run is claimed once, so two nodes never
send the same digest twice. The message goes through the same dispatcher as every other
notification, once per channel; one channel that is down does not stop the others, and its error
is recorded against that channel. The text is plain, with `- ` bullets, so it reads the same in
chat and in e-mail. The body is cut to what each channel's type accepts: 1,900 characters for Discord and any type
McHarbor has no limit for (the strictest chat limit is 2,000), 2,900 for Slack, 3,900 for Telegram,
WhatsApp and ntfy, 6,000 for Microsoft Teams and 20,000 for e-mail (SMTP, Exchange and Gmail). A digest sent to
several channels is cut once per distinct limit. Whole lines are dropped from the end, a section left with
no rows loses its header too, and the last line reads "…and N more findings in McHarbor", where N
counts each hidden finding once even when it is also inside a dropped top-image row. A run is written to the audit log as `scans.digest_sent`.

Nothing is sent in demo mode.

## Permissions

| Action | Permission |
|---|---|
| See the list and the channel picker | `scans.digests.manage`, granted globally: a digest reveals environments and channels across the install |
| Create, change or delete a digest | `scans.digests.manage`, granted globally |
| Cover an environment | `scans.view` on it; covering all environments needs a global `scans.view`. A save that asks for more is refused with `err.scan_digest.scope_forbidden` |

`scans.digests.manage` was added to every role and role preset that held `scans.manage` when it
shipped. Creating, changing and deleting a digest are audited as `create`, `update` and `delete`
on `scan_digest`.

## Related

- [Security: actions](actions.md)
- [`mcharbor scan digest`](../../cli/README.md)
