# ServiceNow

Opens, notes and resolves ServiceNow incidents for McHarbor alerts, or sends them to **Event
Management**, and reads the state back. Writes go through the **Table API**
(`/api/now/table/incident`) in `incident` mode and `POST /api/global/em/jsonv2` in `event` mode.
State comes back through an **after-update Business Rule** that you create in ServiceNow, or by
polling.

- **Slug** `comm-servicenow`, **version** 2026.12.02, **channel type** `servicenow`
- **Host range** `>=2026.12.03`
- **Covers** ServiceNow instances at `https://<name>.service-now.com`, Washington DC and later
- **Where it appears** Settings → Integrations → Communications, as a channel type; its
  incidents are listed under Settings → Monitoring → Alerts → Tickets
- **Gated by** `communications.view` to see channels, `communications.manage` to add or change
  one or to create its inbound URL, `alerts.view` and `alerts.manage` for the alert side, and
  `channels.use_comm_servicenow` (global) to route events through this channel

## Modes

| Mode | API | Licence | Dedup |
|---|---|---|---|
| `incident` (default) | Table API on `incident` | any ITSM licence | `correlation_id` on the incident |
| `event` | Event Management JSONv2 | ITOM | native: the same `message_key` binds to the same alert; severity `0` clears it |

In `event` mode the call is asynchronous and returns no alert, so the link's reference is
`em:<message_key>` and polling resolves it to the `em_alert` record. ServiceNow's own alert
management rules decide whether an incident is raised from the alert.

## How it works

- **Authentication.** `basic` sends an integration user's name and password. `oauth` uses the
  client-credentials grant against `/oauth_token.do`; the token is kept in plugin memory only,
  refreshed 60 seconds before it expires, and renewed once if the instance answers 401. OAuth
  needs the system property `glide.oauth.inbound.client.credential.grant_type.enabled=true` and
  is not available on developer instances.
- **The correlation key.** `Open` writes `correlation_id` and `correlation_display` =
  `McHarbor`. A key made only of letters, digits and `:_.-` and up to 100 characters is used as
  it is; any other key is replaced by `mchk` plus a SHA-256 hex digest, because `^` joins
  clauses in an encoded query and a `javascript:` value is evaluated by the instance.
- **Open never duplicates.** Before creating, McHarbor queries
  `correlation_id=<key>^correlation_display=McHarbor^active=true` and reuses a hit, so a retry
  after a lost response finds the incident it already created. When **Reopen window (minutes)**
  is above 0 the query also matches a resolved incident (`state=6`) whose `resolved_at` is inside
  the window; that incident is set back to In Progress with a work note instead of a new one
  being created.
- **A dropped correlation field is reported.** If the integration user cannot write
  `correlation_id`, ServiceNow answers 201 with the field empty. McHarbor re-reads it from the
  response and parks the link with a message that names the incident number and the field.
- **Update** adds a **work note**, which is internal and never emailed to the caller, when
  **Add a work note on repeat firing** is on.
- **Resolve** sets `state` 6 with `close_code` and `close_notes`, which the instance makes
  mandatory. A rejection (400) keeps ServiceNow's own message and names `close_code`; it is not
  retried.
- **Priority is never written.** ServiceNow computes it from impact and urgency.
- **Plain notifications** open an ordinary incident under a random key, so two never merge.
- **Test never creates anything.** It reads one incident, reads the length of
  `task.correlation_id` from `sys_dictionary` (fails below 100), and checks that **Resolution
  code** is an active `close_code` choice. A 403 on those two metadata tables is ignored, so the
  integration user needs no admin role. In `event` mode it reads `em_event` only.
- **HTTPS only, no redirects.** **Instance URL** must be `https://<host>` with no path,
  credentials, query or fragment. Redirects are refused, and the address may not be a cloud
  metadata, link-local, multicast or unspecified address.

## Fields

| Field | Key | Notes |
|---|---|---|
| Channel name | `name` | Required |
| Instance URL | `instance_url` | Required; `https://acme.service-now.com` |
| Mode | `mode` | `incident` (default) or `event` |
| Authentication | `auth_type` | `basic` (default) or `oauth` |
| Integration user, Password | `username`, `password` | Basic; the password is encrypted at rest |
| OAuth client ID, secret | `client_id`, `client_secret` | OAuth; the secret is encrypted at rest |
| Caller | `caller_id` | `sys_id` or `user_name`; required on most tenants (incident mode) |
| Assignment group sys_id | `default_assignment_group` | Optional (incident mode) |
| Category | `category` | Default `software` (incident mode) |
| Resolution code | `close_code` | Default `Solution provided`; must be an active choice; no `^` |
| Event source | `event_source` | Default `McHarbor` (event mode) |
| Add a work note on repeat firing | `update_on_repeat` | Default on |
| Reopen window (minutes) | `reopen_window_minutes` | 0 to 1440; 0 always creates a new incident |
| Poll interval (minutes) | `poll_interval_minutes` | 0 to 60; default 5; 0 means webhook only |
| Severity map override (JSON) | `severity_map` | See below |
| Require HMAC-signed webhooks | `verify_signature` | Default on |

The inbound webhook secret is created by the host (`_webhook_secret`) and is never a field.

## Severity

| McHarbor | Incident mode: `impact` / `urgency` | Event mode: `severity` |
|---|---|---|
| `critical` | 1 / 1 (P1) | 1 (Critical) |
| `warning` | 2 / 2 (P3) | 4 (Warning) |
| `info` | 3 / 3 (P5) | 5 (OK) |
| resolved | resolve path | 0 (Clear) |

An override is JSON, merged over these defaults, for example
`{"critical":{"impact":"1","urgency":"2"},"warning":{"severity":"3"}}`. The keys are `critical`,
`warning` and `info`; `impact` and `urgency` are `1` to `3`, `severity` is `1` to `5`, all as strings.

## State mapping

| ServiceNow | Reported as |
|---|---|
| incident `state` 1 | `open` |
| incident `state` 2 or 3 | `acknowledged` |
| incident `state` 6 | `resolved` |
| incident `state` 7 | `closed` |
| incident `state` 8, or a `sys_id` that no longer exists | `cancelled` |
| any other `state` value | `open` |
| `em_alert` open, not acknowledged | `open` |
| `em_alert` open, acknowledged | `acknowledged` |
| `em_alert` closed | `closed` |

Polling reads incidents in chunks of 50 `sys_id` values with `sys_idIN...`, and alerts with
`message_keyIN...` newest first, keeping the first row per key. An alert that does not exist yet
is skipped, because the event call is asynchronous. Once an alert rule has raised an incident,
the link's number becomes the incident number.

## Two-way sync with a Business Rule

ServiceNow has no signed outbound webhook, so the admin creates one. Save the channel, open it
again, rotate the inbound secret and copy the URL and the secret. In ServiceNow add the system
properties `x_mcharbor.webhook_url` (string) and `x_mcharbor.webhook_secret` (type `password2`),
then create a Business Rule on **Incident**, When **after**, **Update** and **Advanced**, with the
condition `current.state.changes() && current.correlation_display == 'McHarbor'` and this script:

```javascript
(function executeRule(current, previous) {
  var url = gs.getProperty('x_mcharbor.webhook_url');
  var secret = gs.getProperty('x_mcharbor.webhook_secret');
  var body = JSON.stringify({
    sys_id: current.getUniqueValue(), number: current.getValue('number'), state: current.getValue('state'),
    correlation_id: current.getValue('correlation_id'), assigned_to: current.assigned_to.user_name.toString(),
    close_notes: current.getValue('close_notes'), sys_updated_on: current.getValue('sys_updated_on')
  });
  var ts = Math.floor(new GlideDateTime().getNumericValue() / 1000).toString();
  var key = GlideStringUtil.base64Encode(secret);
  var sig = new GlideCertificateEncryption().generateMac(key, 'HmacSHA256', ts + '.' + body);
  var r = new sn_ws.RESTMessageV2();
  r.setEndpoint(url);
  r.setHttpMethod('POST');
  r.setRequestHeader('Content-Type', 'application/json');
  r.setRequestHeader('X-McHarbor-Timestamp', ts);
  r.setRequestHeader('X-McHarbor-Signature', sig);
  r.setRequestBody(body);
  r.executeAsync();
})(current, previous);
```

The request carries `X-McHarbor-Timestamp` (Unix seconds) and `X-McHarbor-Signature`, the base64
of HMAC-SHA256 over `timestamp.body`. McHarbor compares it in constant time and rejects a
timestamp more than five minutes from its own clock, so a captured request cannot be replayed.
Whether `generateMac` expects the base64 of the secret or the secret itself has not been
confirmed on a live instance; if signatures are rejected, try passing the raw secret as `key`.

A Flow Designer flow (trigger **Incident updated**, a REST step to the URL) works only with
**Require HMAC-signed webhooks** off, which leaves the URL token as the single check.

Set the integration user's **Time zone** to GMT. `sys_updated_on` is rendered in that user's time
zone and McHarbor reads it as UTC.

## Command line

Three read-only commands, each naming one ServiceNow channel by id. They need the **Route alerts to ServiceNow** permission (`channels.use_comm_servicenow`), which McHarbor checks again before it hands the plugin the channel's settings. Nothing is written to the instance.

| Command | What it shows |
|---|---|
| `mcharbor servicenow test --channel <id>` | Runs the same check as Test connection. |
| `mcharbor servicenow probe --channel <id>` | The length of `task.correlation_id` and whether it fits McHarbor's keys, and whether the configured `close_code` is an active Resolution code. A value is empty when the integration user may not read `sys_dictionary` or `sys_choice`. |
| `mcharbor servicenow incidents --channel <id> [--limit 50]` | The active incidents whose correlation display is McHarbor, newest first, with their state in McHarbor's terms. Incident mode only; at most 200. |

The incident list reads the instance, not McHarbor's ticket links. On a McHarbor older than this plugin version the commands answer `servicenow.host_too_old`.

## Troubleshooting

| Symptom | Cause |
|---|---|
| 401, "rejected the credentials" | Wrong user or password, or the OAuth client; for OAuth check the system property above |
| 403, "denied the operation" | The integration user lacks `itil` (or `evt_mgmt_integration` in event mode) or an ACL blocks the table |
| Resolve is parked and names `close_code` | **Resolution code** is not an active choice on this instance; fix it under System Definition → Choice Lists |
| Park message "did not store correlation_id" | An ACL blocks write on `incident.correlation_id`; grant it, or repeats create duplicates |
| Test reports a correlation length below 100 | The tenant shortened `task.correlation_id` |
| OAuth fails on a developer instance | The client-credentials grant is not available there; use basic |
| Webhook answers 401 | Wrong secret, a clock more than five minutes off, or the script is not signing |
| Statuses lag | No Business Rule; polling runs every **Poll interval (minutes)** |
| Event mode raises no incident | Create an Alert Management Rule for source `McHarbor` |
