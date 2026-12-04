# Freshservice

Opens, notes and resolves Freshservice incident tickets for McHarbor alerts, and reads ticket
status back. Writes go through the **Freshservice REST API v2** (`/api/v2/tickets`) with an
agent's API key; status comes back through a **Workflow Automator** *Trigger Webhook* action,
or by polling the ticket.

- **Slug** `comm-freshservice`, **version** 2026.12.01, **channel type** `freshservice`
- **Host range** `>=2026.12.01`
- **Covers** Freshservice SaaS accounts on any regional data centre, at
  `https://<domain>.freshservice.com` or a custom domain
- **Where it appears** Settings → Integrations → Communications, as a channel type; its
  tickets are listed under Settings → Monitoring → Alerts → Tickets
- **Gated by** `communications.view` to see channels, `communications.manage` to add or
  change one or to create its inbound URL, and `channels.use_comm_freshservice` (global) to
  route events through this channel

## How it works

- **API key, Basic auth.** Every call is `Authorization: Basic` with the API key as the
  user name and `X` as the password. The key belongs to an agent; use a dedicated agent
  whose role can create, edit and resolve tickets in the target group.
- **The correlation key is a tag.** Freshservice has no dedup field, so every ticket McHarbor
  opens is tagged `mcharbor` and `mchk<16 hex>`, a SHA-256 of the alert's key. In
  **Custom ticket field** mode the same token is written to the field named in **Custom field
  name** instead of relying on the tag filter; the `mcharbor` tag stays either way because the
  status workflow matches on it.
- **Open never duplicates.** Before creating, McHarbor runs
  `GET /api/v2/tickets/filter` for the token on a ticket that is Open (2), Pending (3) or in a
  status listed under **Custom status IDs meaning acknowledged**. A hit is reused, so a retry
  after a lost response finds the ticket it already created. The token is `[a-z0-9]` only, so
  no alert text ever enters the query.
- **A failed search never creates.** A 400 from the filter is reported to the operator with
  advice to switch **Correlation** to *Custom ticket field*; McHarbor does not fall through to
  creating a ticket, because that would open one per firing.
- **Reopen window.** When **Reopen window (minutes)** is above 0, a firing with no live ticket
  looks for a resolved one with the same token updated inside the window, sets it back to Open
  and adds a private note instead of creating a new ticket.
- **Open** creates an Incident with `subject`, an HTML `description`, `email` (the requester),
  `priority`, `urgency`, `impact`, `status` 2, `source`, the optional `group_id` and
  `category`, and the tags. **Update** (an alert firing again while its ticket is live, when
  **Add a private note on repeat firing** is on) adds a **private** note, which agents see and
  the requester is never emailed. **Resolve** writes the recovery note first and then
  `PUT /api/v2/tickets/{id}` with `status` 4, merged with **Extra fields on resolve**. The note
  comes first so the reason survives when a mandatory field rejects the status change.
- **Tags are never PUT.** Freshservice replaces tags on update, so the plugin never sends
  `tags` after creation.
- **HTML is escaped.** Every alert string placed in `description` or a note is HTML-escaped;
  the only markup is the plugin's own `<p>`, `<br>` and `<a>`, and a link is emitted only when
  it parses as `https`.
- **Plain notifications** (a workflow notify node, a backup outcome) open an ordinary ticket
  under a random key, so two of them never merge.
- **Test never creates anything.** It calls `GET /api/v2/agents/me` to prove the key, runs the
  dedup filter on a token no ticket carries to prove the account accepts it, and reads
  `GET /api/v2/ticket_form_fields` to check the custom field exists (custom-field mode) and to
  list fields marked *required for closure* that **Extra fields on resolve** does not cover.
  The requester is not probed: Freshservice creates an unknown requester when a ticket is
  created.
- **HTTPS only, no redirects.** The helpdesk URL must be an absolute `https://` address with no
  credentials, query or fragment. Redirects are refused, and the instance address may not be
  a cloud metadata, link-local, multicast or unspecified address.

## Severity

| McHarbor | `priority` | `urgency` | `impact` |
|---|---|---|---|
| `critical` | 4 (Urgent) | 3 (High) | 3 (High) |
| `warning` | 3 (High) | 2 (Medium) | 2 (Medium) |
| `info` | 1 (Low) | 1 (Low) | 1 (Low) |

`severity_map` overrides any of the three, for example
`{"critical":{"priority":4,"urgency":3,"impact":3}}`. Priority is 1 to 4, urgency and impact 1 to 3.

## Status coming back

| Freshservice `status` | Tickets tab |
|---|---|
| `2` Open | Open |
| `3` Pending | Acknowledged |
| `4` Resolved | Resolved |
| `5` Closed | Closed |
| an id in **Custom status IDs meaning cancelled** | Cancelled |
| any other custom status id | Acknowledged |

The webhook also accepts the names `Open`, `Pending`, `Resolved` and `Closed`, in any case.

- **Webhook.** A Workflow Automator *Trigger Webhook* action posts JSON to the channel's inbound
  URL with **Requires authentication** set to a user name and password: the user name is
  `mcharbor` and the password is the channel's inbound secret, compared in constant time.
  Freshservice does not sign deliveries, so that password plus the unguessable URL is the whole
  authentication. The expected body is
  `{"ticket_id":"{{ticket.id}}","status":"{{ticket.status}}","agent":"{{ticket.agent.name}}","tags":"{{ticket.tags}}"}`.
  A delivery whose tag list is present and lacks `mcharbor` is ignored. Freshservice retries a
  failed delivery four times, at 3, 5, 9 and 17 minutes, and allows 1,000 webhook calls an hour.
- **Polling.** Each open ticket is read with `GET /api/v2/tickets/{id}`, at most four at a time,
  every *Poll interval*. The rate limit is **per account and shared with every integration**, so
  polling stops early, returning what it has, when `X-RateLimit-Remaining` falls below 10. A
  ticket that answers 404 reads as **Cancelled**, "deleted in Freshservice". `0` turns polling
  off.

## Capabilities it advertises

| Capability | Set | Meaning |
|---|---|---|
| `EncryptedCredentials` | Yes | The API key is stored encrypted and decrypted only at call time. |
| `SupportsRichAttachments` | No | Structured cards or blocks beyond title and message. |
| `SupportsFileAttachments` | No | Files cannot ride along with a ticket. |
| Incident lifecycle | Yes | Open, Update and Resolve, an inbound webhook, and polling. |

## In this folder

| Page | What it covers |
|---|---|
| [Configuration](./configuration.md) | Prerequisites, every field, and the setup order in Freshservice and McHarbor |
| [Troubleshooting](./troubleshooting.md) | Symptoms, causes and fixes |

## Related

- [Communication channels](../README.md): the family, and what the host does with it
- [Tickets](../../../settings/monitoring/alerts/tickets/README.md): how a ticket follows an alert
- [Communications](../../../settings/integrations/communications/README.md): channels and the inbound URL
- [Plugin catalog](../../catalog.md): every shipped plugin
