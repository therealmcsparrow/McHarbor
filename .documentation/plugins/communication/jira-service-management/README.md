# Jira Service Management

Plugin `comm-jira-service-management`, channel type `jira_service_management`. It raises a Jira Service Management request or a JSM Operations alert from a McHarbor alert, adds an internal comment when the alert repeats, resolves it on recovery and syncs the status back.

Permission: `channels.use_comm_jira_service_management` (global) is required to route alert, workflow or backup events to the channel. The plugin also needs the host scopes `notification.adapter.register`, `encryption.handle.read` and `audit.emit`.

## Modes and deployments

| Mode | Deployment | What it uses |
|---|---|---|
| `request` (default) | Cloud and Data Center | `/rest/servicedeskapi/request` to create and comment, the Jira platform transitions API (`/rest/api/2`) to resolve |
| `alerts` | Cloud only | JSM Operations Alerts API at `https://api.atlassian.com/jsm/ops/api/{cloudId}/v1/alerts` |

Alerts mode with Data Center is refused when the channel is saved.

Authentication: Cloud uses Basic `email:API token`; Data Center uses a personal access token sent as a Bearer token. The token is encrypted at rest and never returned. The Site URL must be `https://`, without credentials or a query; redirects are refused and addresses such as cloud metadata endpoints are not reachable.

## Fields

| Field | Meaning |
|---|---|
| Channel name, Site URL | Name and `https://<site>.atlassian.net` or the Data Center base URL |
| Deployment, Mode | `cloud` or `datacenter`; `request` or `alerts` |
| Account email | Cloud only |
| API token or PAT | Required; leave blank when editing to keep the saved value |
| Service desk ID, Request type ID, Project key | Request mode; the project key is used in the dedup JQL |
| Raise on behalf of | Optional customer for new requests |
| Resolve transition name | Exact agent transition name, default `Resolve` |
| Resolution | Default `Done`; empty when the transition screen has no Resolution field |
| Resolutions that mean cancelled | Default `Won't Do,Declined,Cancelled,Duplicate` |
| Send priority | Default on; the Priority field must be on the request type form |
| Cloud ID, Responder team ID | Alerts mode; Test connection reports the Cloud ID when empty |
| Comment on repeat firing | Default on |
| Reopen window | Not supported in request mode (treated as 0; Test connection says so) |
| Poll interval | Minutes, default 5; 0 turns polling off |
| Severity map override | JSON such as `{"critical":{"priority":"Blocker","alert":"P2"}}` |
| Require signed webhooks | Default on |

## Mappings

| McHarbor severity | Request priority | Alert priority |
|---|---|---|
| `critical` | `Highest` | `P1` |
| `warning` | `Medium` | `P3` |
| `info` | `Low` | `P5` |

| Jira value | McHarbor state |
|---|---|
| status category `new` | open |
| status category `indeterminate` | acknowledged |
| status category `done` with a cancel resolution | cancelled |
| status category `done` | resolved |
| alert open, not acknowledged | open |
| alert acknowledged or snoozed | acknowledged |
| alert closed | closed |

## De-duplication

Request mode puts a token `mchk<16 hex>` in the summary and in a label. Before creating, the plugin searches for it with JQL (label or summary, status category not Done), so a request whose label step failed is found again and re-labelled instead of duplicated. Alerts mode relies on the JSM `alias`; the create is asynchronous, so a ref may be `alias:<alias>` until the alert id exists, and resolve looks the id up by alias.

## Inbound status

Three options, strongest first:

1. Jira admin webhook (Cloud) with a secret: `X-Hub-Signature: sha256=<HMAC of the raw body>`. JQL `labels = mcharbor`, event Issue updated.
2. Header token: Automation "Send web request" (Cloud or Data Center) or the Ops Webhook integration with the header `X-McHarbor-Token` set to the secret. Automation custom data: `{"issue": {{issue.toJson}}}`.
3. With Require signed webhooks off, the URL token from the host alone. This is weaker.

Issues without the `mcharbor` label are ignored. The outgoing Ops Webhook integration needs a Premium or Enterprise plan. Without a webhook the plugin polls (request mode: one `key in (...)` search per 50 requests; a key missing from Jira is reported cancelled).

## Command line

Three read-only commands, each naming one Jira Service Management channel by id. They need the **Route alerts to Jira Service Management** permission (`channels.use_comm_jira_service_management`), which McHarbor checks again before it hands the plugin the channel's settings. Nothing is created in Jira.

| Command | What it shows |
|---|---|
| `mcharbor jsm test --channel <id>` | Runs the same check as Test connection. |
| `mcharbor jsm detect-cloud-id --channel <id>` | The site's Cloud ID, the one saved on the channel, and whether they match. Jira Cloud only; alerts mode needs it. |
| `mcharbor jsm transitions --channel <id> --issue <key>` | The transitions available from the issue's current status. `RESOLVE` marks the one whose name matches **Resolve transition name**. |

On a McHarbor older than this plugin version the commands answer `jsm.host_too_old`: the host cannot hand a plugin a channel's settings yet.

## Troubleshooting

- `Jira has no transition "..." from the current status`: the message lists the available names; set Resolve transition name to one of them.
- `priority is not on the request type form`: add Priority to the form or turn off Send priority.
- Resolve is refused with a Resolution error: the plugin retries once without the Resolution; clear the Resolution field if the screen has none.
- `alias not yet processed`: the alert create is still being processed; the delivery is retried.
- `cloud_id is empty`: run Test connection once and paste the reported Cloud ID.
