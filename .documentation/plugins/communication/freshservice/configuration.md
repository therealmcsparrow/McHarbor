# Freshservice: Configuration

Everything this plugin asks for, as the plugin itself declares it.

## Before you start

- A Freshservice account reachable from McHarbor over `https://`.
- An **agent** for McHarbor with a role that can create, edit and resolve tickets in the target
  group. Its API key is under **Profile Settings → Your API Key**.
- Optional: admin rights in Freshservice to build a Workflow Automator, for status coming back
  without polling.

## Fields

| Field | Type | Required | Default | What it is |
|---|---|---|---|---|
| `name` | string | Yes | — | Channel name shown in McHarbor. |
| `instance_url` | string | Yes | — | Base URL of the account, for example `https://acme.freshservice.com`. Must be `https://`, with no credentials, query or fragment. |
| `api_key` | secret | Yes | — | API key of the McHarbor agent, sent as the Basic user name with `X` as the password. |
| `requester_email` | string | Yes | — | Requester the tickets are raised for. Freshservice creates it when unknown. |
| `default_assignment_group` | string | No | — | Shown as **Group ID**: the numeric id of the group new tickets go to. |
| `category` | string | No | — | Ticket category set on create. |
| `source_id` | int | No | `2` | Ticket source. `2` is Portal; use the id of a custom *Monitoring* source if you made one. |
| `correlation_mode` | string | No | `tag` | `tag` or `custom_field`. How McHarbor finds the ticket of an alert. |
| `correlation_field` | string | When `custom_field` | — | Name of a single-line text ticket field, matching `^[a-z][a-z0-9_]{0,63}$`. |
| `resolve_fields` | string | No | — | JSON object merged into the resolve request, for fields the account requires when resolving, for example `{"custom_fields":{"resolution_code":"Monitoring"}}`. `status`, `tags` and `id` are refused. |
| `ack_status_ids` | string | No | — | Comma-separated custom status ids that mean acknowledged; a ticket in one still counts as live for dedup. |
| `cancel_status_ids` | string | No | — | Comma-separated custom status ids that mean cancelled. |
| `update_on_repeat` | bool | No | `true` | When the alert fires again while its ticket is live, add a private note. |
| `reopen_window_minutes` | int | No | `0` | 0 to 1440. A firing within this many minutes of the ticket being resolved reopens it instead of creating a new one. |
| `poll_interval_minutes` | int | No | `5` | 0 to 60. `0` means webhook only. |
| `severity_map` | string | No | — | JSON object overriding `priority`, `urgency` and `impact` per severity. |

Secrets are encrypted with the host's AES-256-GCM service before they are written, and the API
never returns them once saved. Editing an existing channel leaves a stored secret in place
unless you replace it. The key never appears in an error message, a log line or an audit
field; a Freshservice error that echoes it is redacted.

## Setting it up

### In Freshservice

1. Create the agent **McHarbor Integration** with a role that can create, edit and resolve tickets
   in the target group, then sign in as it and copy **Your API Key**.
2. Note the group id from the URL under **Admin → Groups**.
3. Open **Admin → Field Manager → Ticket fields** and note every field marked *Required when
   resolving*.
4. Optional: create a source named *Monitoring* under **Admin → Sources**.

### In McHarbor

1. Add a channel of type Freshservice, fill in the fields above, and press **Test connection**.
   It lists any required-on-resolve field that **Extra fields on resolve** does not cover, and
   says so when the account does not accept the tag filter.
2. If the tag filter is not accepted, add a single-line text ticket field `mcharbor_key` in
   Freshservice and set **Correlation** to *Custom ticket field*.
3. Save, open the channel again and create the inbound URL; copy the URL and the secret, which
   are shown once.

### Back in Freshservice

1. Open **Admin → Workflow Automator → New Workflow → Ticket**. The event is *Ticket is updated*
   with *Status is changed* or *Agent is changed*; the condition is *Tags contains* `mcharbor`.
2. Add the action **Trigger Webhook**: POST, the McHarbor URL, JSON encoding, **Requires
   authentication** with user name `mcharbor` and the secret as the password, and the advanced
   content from [Status coming back](./README.md#status-coming-back). Activate it.
3. Fire a test alert, set the ticket to *Pending*, and check the Tickets tab shows
   *Acknowledged*. The placeholder names (`{{ticket.status}}`, `{{ticket.agent.name}}`,
   `{{ticket.tags}}`) are the ones Freshservice's placeholder picker offers; if your account
   renders the status as a number, the plugin accepts that too.
