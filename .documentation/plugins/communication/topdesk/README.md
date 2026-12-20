# TOPdesk

Opens, updates and closes TOPdesk incidents for McHarbor alerts, and reads their status back.
Writes go through the operator-side **Incident Management API** (`/tas/api/incidents`) with an
API account and its application token; status comes back from a TOPdesk **action sequence**
(Action Management), or by polling the incident.

- **Slug** `comm-topdesk`, **version** 2026.12.01, **channel type** `topdesk`
- **Host range** `>=2026.12.01`
- **Covers** TOPdesk SaaS (`https://<tenant>.topdesk.net`) and on-premises releases whose
  REST API supports FIQL queries (API 3.4.0 or newer)
- **Where it appears** Settings → Integrations → Communications, as a channel type; its
  incidents are listed under Settings → Monitoring → Alerts → Tickets
- **Gated by** `communications.view` to see channels, `communications.manage` to add or
  change one or to create its inbound URL, and `channels.use_comm_topdesk` (global) to
  route events through this channel

## How it works

- **API account, Basic auth.** Every call is `Authorization: Basic` with the API account's login
  name and an application token. Only operator endpoints are used; the `/requester/...`
  endpoints are never called, because only operators may set `externalNumber`, `closed`,
  `closureCode` and `processingStatus`.
- **The correlation key is the external number.** TOPdesk has no alert dedup, so every incident
  McHarbor opens carries `mch-` plus 56 hex characters of a SHA-256 of the alert's key in the
  operator-only `externalNumber` field (always exactly 60 characters).
- **Open never duplicates.** Before creating, McHarbor searches for an open incident with that
  external number (`externalNumber=="mch-…";closed==false`). A hit, including one in a `206`
  partial page, is reused, so a retry after a lost response finds the incident it already created.
  If the tenant answers 400 to a FIQL query on `externalNumber`, McHarbor lists recent open
  incidents and matches the external number itself.
- **Reopen window.** When **Reopen window (minutes)** is above 0, a firing with no open incident
  looks for a closed one with the same external number whose `closedDate` is inside the window,
  reopens it and adds an action instead of creating a new incident.
- **Open** creates an incident with `briefDescription` (cut to 80 characters), an HTML `request`,
  the caller, the optional operator group, entry type, call type, category, subcategory, and the
  impact, urgency and priority from the severity map. **Update** (an alert firing again, when
  **Add an action on repeat firing** is on) appends an action, hidden from the caller by default.
  **Resolve** sets `completed` and `closed`, the closure code and the processing status.
- **Names, not ids.** Everything except the operator group is sent by name, so a tenant's UUIDs
  never enter McHarbor configuration.
- **HTML is escaped.** Every alert string placed in `request` or an action is HTML-escaped and
  line breaks become `<br>`; nothing else is rendered.
- **A 404 is not always a deleted incident.** TOPdesk also answers 404 when a body names an id or
  name that does not exist. On create that is reported as a configuration problem; on update or
  resolve the incident is read again, and the link is orphaned only if that read is 404 too.
- **Resolving an incident already closed** succeeds: when TOPdesk rejects the close, McHarbor
  reads the incident and treats `closed: true` as done.
- **Plain notifications** (a workflow notify node, a backup outcome) open an ordinary incident
  under a key made from the title, body and the minute, so a retry inside the minute lands on
  the same incident.
- **Test never creates anything.** It reads one incident to prove the URL, the account and the
  REST API permission, looks up the operator group, and checks that every configured closure
  code, processing status, entry type, call type, category, subcategory, impact, urgency and
  priority name exists. A wrong name is reported by field and value, never by listing the
  tenant's own names.
- **HTTPS only, no redirects.** The URL must be an absolute `https://` address with no
  credentials, query or fragment (a trailing `/tas` is dropped). Redirects are refused, and the
  address may not be a cloud metadata, link-local, multicast or unspecified address. Private and
  loopback addresses stay allowed for on-premises installs.

## Severity

TOPdesk searchlist names are tenant-defined and often Dutch, so by default nothing is sent and
TOPdesk applies its own defaults. Fill **Severity map (JSON)** to send names:

```json
{"critical":{"impact":"Organisation","urgency":"High","priority":"P1"},
 "warning":{"impact":"Department","urgency":"Medium","priority":"P2"},
 "info":{"impact":"Person","urgency":"Low","priority":"P4"}}
```

An empty name is omitted. Unknown severities or fields are refused, and Test checks every name.

## Status coming back

The first matching row wins.

| TOPdesk incident | Tickets tab |
|---|---|
| `archivingReason` set | Cancelled |
| `closed` is true | Closed |
| `completed` is true, `closed` false | Resolved |
| `operator.status` is `operator` (a person) | Acknowledged, assignee is the operator name |
| `processingStatus.name` equals **Acknowledged processing status** | Acknowledged |
| anything else, including an operator group | Open |

TOPdesk fills `operator` with the operator group when an incident is created, so only a person
counts as acknowledging. A deleted incident reads as Cancelled when polling.

## Action sequence

TOPdesk cannot sign requests, so the setup guide uses a static secret header.

1. In the saved channel, rotate the inbound webhook secret and copy the URL and secret. They are
   shown once.
2. In TOPdesk, create an action sequence with one HTTP step: `POST`, the inbound URL, header
   `X-McHarbor-Secret` with the secret, header `Content-Type: application/json`, and the body
   `{"number":"${_card.number}"}`.
3. Create an event trigger on incidents for when a card is modified, limited to incidents whose
   external number starts with `mch-`, and let it run the sequence.

The secret is compared in constant time. The only value McHarbor trusts from the body is the
incident number, and only as a lookup key: it reads the incident back through the API, so a
forged body can trigger a re-read and nothing else. Set **Poll interval** to 0 when the
sequence is the only source.

See [configuration](./configuration.md) and [troubleshooting](./troubleshooting.md).

## Command line

Two read-only commands, each naming one TOPdesk channel by id. They need the **Route alerts to TOPdesk** permission (`channels.use_comm_topdesk`), which McHarbor checks again before it hands the plugin the channel's settings. Nothing is written to TOPdesk.

| Command | What it shows |
|---|---|
| `mcharbor topdesk test --channel <id>` | Runs the same check as Test connection: read access and every configured name. |
| `mcharbor topdesk incidents --channel <id> [--limit 50]` | The open incidents whose external number McHarbor set, newest first, with the TOPdesk processing status and McHarbor's state. Searched among the newest 1000 open incidents; at most 200 listed. |

Rotating the inbound webhook secret writes the channel, so it stays on the channel form. On a McHarbor older than this plugin version the commands answer `topdesk.host_too_old`.
