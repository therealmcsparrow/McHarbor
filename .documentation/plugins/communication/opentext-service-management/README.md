# OpenText Service Management

Opens, comments on and resolves OpenText Service Management (formerly Micro Focus SMAX)
**Incidents** for McHarbor alerts, and reads their status back. Everything goes through the
**Case Exchange REST API** (`/rest/<tenant>/ces`) as an integration user; the plugin never uses
the EMS bulk API, so the integration user needs no agent rights.

- **Slug** `comm-opentext-sm`, **version** 2026.12.01, **channel type** `opentext_sm`
- **Host range** `>=2026.12.01`
- **Covers** OpenText Core Service Management (SaaS) and customer-managed OpenText Service
  Management / SMAX installations: the REST paths are the same, only the host differs
- **Where it appears** Settings → Integrations → Communications, as a channel type; its
  incidents are listed under Settings → Monitoring → Alerts → Tickets
- **Gated by** `communications.view` to see channels, `communications.manage` to add or change
  one or to create its inbound URL, and `channels.use_comm_opentext_sm` (global) to route events
  through this channel; the Tickets tab needs `alerts.view` and acting on it `alerts.manage`

## Prerequisites

A tenant administrator does these once:

1. A person for McHarbor with a login, used by nobody interactively.
2. That person has the **Integration user** role plus a role that can create and update
   incidents for the service you will use.
3. An **External System** record under Integration Management, named for example `McHarbor`,
   whose **Authorized User** is the person from step 1. CES accepts a call only from the
   Authorized User of the `system` it names.
4. The numeric ID of the **actual service** new incidents are registered for.
5. The **completion code** value to use when McHarbor resolves an incident. It is a per-tenant
   value; copy it from Studio.

Menu names in the setup guide follow the 24.x interface and may differ in your release.

## Fields

| Field | Key | Required | Meaning |
|---|---|---|---|
| Channel name | `name` | Yes | Shown wherever the channel is listed. |
| Instance URL | `instance_url` | Yes | The bare tenant host, `https://` only. No path (`/saw`, `/rest`), credentials, query or fragment. |
| Tenant ID | `tenant_id` | Yes | The numeric `TENANTID` in the browser address bar after sign-in. |
| Integration user | `username` | Yes | Login of the Authorized User of the external system. |
| Password | `password` | Yes | Stored encrypted; blank on edit keeps the stored value. |
| External system name | `external_system` | Yes | The External System record's name. |
| Service ID | `service_id` | Yes | Numeric ID sent as `RegisteredForActualService`, which OpenText requires. |
| Service desk group ID | `default_assignment_group` | No | Numeric ID sent as `ServiceDeskGroup` on new incidents. |
| Completion code | `completion_code` | Yes | `CompletionCode` sent on resolve. |
| Resolve phase | `resolve_phase` | No | `Review` (default) lets an agent confirm; `Close` finishes the incident. |
| Comment on repeat | `update_on_repeat` | No | Add a comment when the alert fires again while its incident is open. |
| Poll interval (minutes) | `poll_interval_minutes` | No | 0 turns polling off (webhook only); 1 to 60; default 5. |
| Dedup lookback (hours) | `dedup_lookback_hours` | No | How far back Open searches for an incident it may already have created; 1 to 168; default 24. |
| Severity map (JSON) | `severity_map` | No | Overrides `ImpactScope` and `Urgency` per severity. |

## How it works

- **Login and session.** McHarbor posts `{"login","password"}` to
  `/auth/authentication-endpoint/authenticate/token?TENANTID=<id>`; the response body is the
  token, sent on every later call as the `SMAX_AUTH_TOKEN` and `LWSSO_COOKIE_KEY` cookies. The
  token is cached in memory for 20 minutes, keyed by a hash of host, tenant and user, never with
  the password. A rejected session, or an HTML login page answered with status 200, drops the
  token, logs in once and retries once; HTML is never decoded as JSON. Concurrent polls share
  one login.
- **Open never duplicates.** Case Exchange stamps every record with `ExternalSystem` and
  `ExternalId`. McHarbor writes `mch-` plus 40 hex characters (a SHA-256 of the alert's key) into
  `ExternalId`. CES cannot filter by it, so Open lists the external system's records changed
  inside the **Dedup lookback** (200 per page, at most 5 pages) and matches client-side. A match
  that is already resolved, closed or cancelled is ignored, so a flapping alert gets a fresh
  incident. A retry after a lost response therefore finds the incident it created.
- **A 200 can still be a refusal.** When `completion_status` is `FAILED` (a missing service ID, a
  bad enum value) the call is a permanent error carrying the vendor's own message, never an
  incident without an id.
- **Open** creates an Incident with `DisplayLabel`, an HTML `Description`,
  `ImpactScope`, `Urgency`, `RegisteredForActualService` and the optional `ServiceDeskGroup`.
  `Priority` is never sent: the tenant derives it from impact and urgency. **Update** appends a
  comment and nothing else, so an agent's edits are never overwritten. **Resolve** sets
  `PhaseId` to the resolve phase with `CompletionCode` and a `Solution`, plus a comment.
- **HTML is escaped.** Every alert string placed in `Description`, `Solution` or a comment is
  HTML-escaped, and a link is emitted only when it parses as `https`.
- **Plain notifications** (a workflow notify node, a backup outcome) open an ordinary incident
  under a random key, so two of them never merge.
- **Test is read-only.** It validates the fields, always logs in afresh (so the password in the
  form is what is proven) and reads the external system's records changed since now, which is
  an empty set, so the Authorized User binding is exercised without copying any incident data.
- **HTTPS only, no redirects.** Redirects are refused, and the instance address may not be a
  cloud metadata, link-local, multicast or unspecified address.
- **Reopen is not offered.** Reopening a closed incident through CES is not documented and phase
  rules usually forbid `Close` back to a work phase, so the channel has no reopen window: every
  firing after a close opens a new incident.

## Severity

| McHarbor | `ImpactScope` | `Urgency` |
|---|---|---|
| `critical` | `MultipleUsers` | `TotalLossOfService` |
| `warning` | `SingleUser` | `SevereDisruption` |
| `info` | `SingleUser` | `NoDisruption` |

`severity_map` overrides a severity, for example
`{"critical":{"ImpactScope":"Enterprise","Urgency":"TotalLossOfService"}}`. `ImpactScope` is
`SingleUser`, `MultipleUsers`, `SiteOrDepartment` or `Enterprise`; `Urgency` is `NoDisruption`,
`SlightDisruption`, `SevereDisruption` or `TotalLossOfService`. Anything else is refused.

## Status coming back

`Status` and `PhaseId` decide, in this order; the `RequestStatus` and `IncidentStatus` prefixes
are stripped, so either form maps.

| Vendor value | Tickets tab |
|---|---|
| `Status` Rejected | Cancelled |
| `PhaseId` Close | Closed |
| `PhaseId` Review, or `Status` Complete | Resolved |
| `PhaseId` FirstLineSupport or Escalate; `Status` InProgress, Pending, Suspended, PendingVendor | Acknowledged |
| `PhaseId` Log or Classify, `Status` Ready, anything unknown | Open |

- **Polling.** Each open incident is read with `GET /rest/<tenant>/ces/<id>`, at most four at a
  time, every poll interval. An incident that no longer exists is left out of a batch and
  reported as not found when that incident is polled alone.
- **Webhook.** OpenText has no signed webhook. An Integration Studio rule on Incident update runs
  *Execute Rest*, a POST to the channel's inbound URL with a fixed header
  `X-McHarbor-Secret: <the channel's inbound secret>`, compared in constant time; an unset
  secret rejects everything. The setup guide shows the JSON body
  (`Id`, `Status`, `PhaseId`, `ExternalId`, `Assignee`, `Solution`, `LastUpdateTime`). The body
  carries no send time, so there is no replay window; a replayed status sets the same state
  again, and a status for an unknown incident is dropped by the host. Rotate the secret whenever
  an administrator leaves. The `${entity.…}` placeholders are the plugin's best reading of
  Integration Studio and should be checked against your release.

## Capabilities it advertises

| Capability | Set | Meaning |
|---|---|---|
| `EncryptedCredentials` | Yes | The password is stored encrypted and decrypted only at call time. |
| `SupportsRichAttachments` | No | Structured cards beyond title and message. |
| `SupportsFileAttachments` | No | Files cannot ride along with an incident. |
| Incident lifecycle | Yes | Open, Update and Resolve, an inbound webhook, and polling. |

## What goes wrong

| Symptom | Cause | Fix |
|---|---|---|
| "…is not the Authorized User of external system" | The login is not the Authorized User of the External System, or the system name differs | Set the Authorized User, or fix the name; press Test connection |
| "session was rejected twice after a fresh login" | The user's roles do not allow the Case Exchange API | Give the integration user the Integration user role |
| "login refused for the integration user" | Wrong user, password or tenant ID | Correct the three fields; Test always logs in afresh |
| "OpenText Service Management refused the incident: …" | HTTP 200 with `completion_status` `FAILED`, such as a missing or wrong **Service ID** or an unknown enum | Read the quoted vendor message and correct the field |
| Resolve is refused | The tenant's phase rules reject the jump to `Review` or `Close`, or the completion code is not one of the tenant's values | Copy the completion code from Studio; try `Review`; ask your administrator about the phase transitions |
| "answered with a redirect" | The instance URL is not the final host | Use the address the browser ends up on |
| Webhook answers 401 | `X-McHarbor-Secret` missing, wrong or rotated | Re-copy the secret into the rule's header |
| A new incident for every firing | Dedup lookback shorter than the gap between firings, or the previous incident already resolved | Raise the lookback; this is intended after a close |

## Related

- [Communication channels](../README.md): the family, and what the host does with it
- [Tickets](../../../settings/monitoring/alerts/tickets/README.md): how a ticket follows an alert
- [Communications](../../../settings/integrations/communications/README.md): channels and the inbound URL
- [Plugin catalog](../../catalog.md): every shipped plugin
