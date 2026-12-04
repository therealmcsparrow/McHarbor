# TOPdesk: Configuration

All fields live on the channel form (Settings → Integrations → Communications). Names must
match TOPdesk exactly, apart from letter case.

## Connection

| Field | Key | Notes |
|---|---|---|
| Channel name | `name` | Shown in McHarbor only. |
| TOPdesk URL | `instance_url` | Required. `https://` only, without `/tas`. |
| API account login name | `login_name` | Required. May not contain a colon. |
| Application token | `application_token` | Required. Shown once in TOPdesk; stored encrypted. Leave blank when editing to keep it. |

The API account needs a permission group with *REST API → Read* and *Use application tokens →
Write*, plus Read, Create and Edit on 1st and 2nd line incidents.

## Incident fields

| Field | Key | Notes |
|---|---|---|
| Caller e-mail | `caller_email` | A person with the Caller checkbox. Blank uses the caller name as an unregistered caller. |
| Caller name | `caller_name` | Default `McHarbor`, at most 109 characters when sent. |
| Operator group ID | `default_assignment_group` | UUID. The one reference sent by id. |
| Entry type, Call type, Category, Subcategory | `entry_type`, `call_type`, `category`, `subcategory` | Names, up to 100 characters each. |
| Closure code | `closure_code` | Set when McHarbor closes an incident. |
| Processing status on resolve / reopen | `resolved_status`, `reopen_status` | Names. |
| Acknowledged processing status | `ack_status` | Optional; reaching it marks the alert acknowledged. |
| Hide McHarbor actions from the caller | `action_invisible_for_caller` | Default on. |

## Lifecycle

| Field | Key | Notes |
|---|---|---|
| Add an action when the alert fires again | `update_on_repeat` | Default on. |
| Reopen window (minutes) | `reopen_window_minutes` | 0 to 1440, default 0 (always a new incident). |
| Poll interval (minutes) | `poll_interval_minutes` | 0 to 60, default 5. 0 means action sequence only. |
| Severity map (JSON) | `severity_map` | Impact, urgency and priority names per `critical`, `warning` and `info`. |

The inbound webhook secret is not a field: McHarbor generates it when you rotate the inbound URL.
