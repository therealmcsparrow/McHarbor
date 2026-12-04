# MCP server

McHarbor serves its AI tools to outside AI agents (Claude Code and any other client that speaks the Model
Context Protocol) over one HTTP endpoint. The agent acts through an **API key**, with that key's permissions.
A tool that only reads runs at once; a tool that changes something is **held** until a person approves it in the
McHarbor interface.

The endpoint is **off until it is switched on**, and it needs no AI provider connection: the agent brings its own model.

## Endpoint

| Route | Gate | Purpose |
|---|---|---|
| `POST /api/mcp` | `ai_assistant.mcp` | One JSON-RPC 2.0 message per request. A notification (no `id`) answers `202 Accepted` with no body. |
| `GET /api/mcp` | `ai_assistant.mcp` | Answers `405` with `Allow: POST`; the server pushes nothing, so there is no stream to open. |

Methods understood: `initialize`, `ping`, `tools/list`, `tools/call`. Anything else answers JSON-RPC error `-32601`.
Protocol revisions spoken: `2025-06-18`, `2025-03-26`, `2024-11-05`; an unknown requested revision is answered with
the newest. A request body is capped at 1 MiB. A malformed body answers `-32700`, a bad `id` or a missing
`jsonrpc: "2.0"` or method `-32600`, a `tools/call` without a name or with an unknown tool `-32602`.

### Authentication

Only an API key is accepted. A browser session cookie is refused with `err.mcp.api_key_required` ("The MCP
endpoint only accepts an API key, not a browser session"), so another site cannot drive the endpoint through a
signed-in operator's browser. Create the key under *Settings → API keys* and give it `ai_assistant.mcp` plus the
keys of the tools the agent should reach.

```bash
claude mcp add --transport http mcharbor https://<host>/api/mcp --header "Authorization: Bearer <api-key>"
```

`mcharbor mcp config` prints this line for the current context; it never prints the key.

### What the agent can call

`tools/list` returns the AI assistant's tool catalogue filtered to what the key's user may use right now: a tool whose
permission keys are not held (in the pinned environment, when there is one) is not listed. Each tool is authorised
again when it is called, so `ai_assistant.mcp` only opens the door. A tool that changes state or requires consent has
`(Held for approval in McHarbor before it runs.)` appended to its description. One extra tool,
`mcharbor.action_status`, takes an `id` and returns the status and (once run) the result of an action *that key*
proposed; it cannot read another key's actions.

### Environment fence

- `?env=<environment id>` on the endpoint URL pins every tool to that environment. A tool call whose `env_id`
  argument names a different environment is refused: "the env_id argument names another environment than the
  endpoint's ?env=".
- A key limited to some environments is **fenced**: a call that names no environment, by `?env=` or `env_id`,
  is refused ("this key is limited to some environments; name one with ?env= or env_id") instead of falling back
  to the owner's global grants.

Both refusals come back as a tool result with `isError: true`, which the agent reads, not as a protocol error.

### Rate limit

120 `POST` requests per minute per key. The next answers HTTP 429 with `err.mcp.rate_limited` ("Too many MCP calls
from this key; wait a minute and try again"). The counter is in memory and resets on restart.

## Held actions

A tool that is not read-only (or that requires consent) is not run. The call is turned into a preview, stored as a
pending action and answered with "Held for approval as action `<id>`" and the plan. The agent polls it with
`mcharbor.action_status`; status is `pending`, then `approved` and the result, `denied`, `expired` or `failed`.

| Rule | Value |
|---|---|
| Waiting actions per user | 50. Past that the call is refused: "too many actions are already waiting for approval; ask for them to be decided first". |
| Lifetime | 24 hours; an older action is no longer listed and an approval answers it as no longer waiting. |
| Refused before approval | A preview that fails is stored as `failed` and answered "the action was refused before approval: <reason>". |

### Approving

Under *Settings → AI*, the **MCP server** card, with the switch on, **Waiting for approval** lists each action with its
tool and time. **Deny** and **Approve and run** both need `ai_assistant.act` (disabled with the key named when you lack
it). Approve opens a confirmation, "Run `<tool>` for the agent?": "The agent asked McHarbor to do this. It runs with
your permissions once you approve." Toasts: *Action approved and run*, *Action denied*, *Could not run the approved
action*, *Could not deny the action*.

| Route | Gate | Purpose |
|---|---|---|
| `GET /api/mcp/actions` | `ai_assistant.act` | The signed-in user's held actions, newest first. |
| `POST /api/mcp/actions/{id}/approve` | `ai_assistant.act` | Approve and run. |
| `POST /api/mcp/actions/{id}/deny` | `ai_assistant.act` | Deny. |

**Approvals are session-only.** All three routes, and the switch, refuse an API key with `err.mcp.session_required`
("Approving agent actions and switching the MCP endpoint need a signed-in session, not an API key"), so a key holding
`ai_assistant.act` cannot approve its own actions. The refusal covers **every** API key, including one minted by
`mcharbor login --device`: the server cannot tell a person at a terminal from an agent holding the same kind of
credential, so the decision is made in a signed-in browser session. You see and decide only actions proposed by
**your own** keys.
Approval re-checks the proposing key: if the key was revoked, no longer holds the tool's permissions in that
environment, or is fenced while the action has no environment, nothing runs and the answer is
`err.mcp.key_no_longer_allows` ("The API key that asked for this action no longer allows it, so it was not run").
A decision is one conditional update, so two approvals cannot run the action twice; the second answers
`err.mcp.action_not_waiting` (409, "That action is no longer waiting for approval"). An unknown id, or another
user's action, is `err.mcp.action_not_found` (404).

## The switch

| Route | Gate | Purpose |
|---|---|---|
| `GET /api/ai-assistant/mcp/settings` | `ai_assistant.view` or `ai_assistant.manage` | `{ "enabled": bool }`; a missing row means off. |
| `PUT /api/ai-assistant/mcp/settings` | `ai_assistant.manage` (session only) | Body `{ "enabled": bool }`. |

The switch is the toggle on the *MCP server* card in *Settings → AI*; the card shows the connection command and the
waiting actions only while it is on. It is stored as the setting `ai_mcp_enabled`, and the AI assistant's own kill
switch does not affect it. With it off, `POST /api/mcp` answers 503 `err.mcp.disabled` ("The MCP endpoint is switched
off. Turn it on under Settings, AI, MCP"). Other errors: `err.mcp.settings_failed` ("Could not save the MCP setting"),
`err.mcp.action_failed` ("The held action could not be completed").

## Permissions

| Key | Scope | Gates |
|---|---|---|
| `ai_assistant.mcp` | global | A key reaching `/api/mcp`. Each tool still needs its own keys. |
| `ai_assistant.act` | global | Listing, approving and denying held actions (also the assistant chat's own consent). |
| `ai_assistant.manage` | global | Switching the endpoint on or off. |
| `ai_assistant.view` | global | Reading the switch. |

## Audit

| Action | Severity | When |
|---|---|---|
| `ai.mcp.call` | `info`; `warning` when the tool answered an error | Every `tools/call`; entity is the tool name, with the environment from `?env=`. |
| `ai.mcp.settings` | `warning` | The switch changed; details say on or off. |
| `ai.mcp.approve` | `warning` | A held action approved; details carry its status. |
| `ai.mcp.deny` | `info` | A held action denied. |

## CLI

| Command | Permission | Purpose |
|---|---|---|
| `mcharbor mcp config [--url-only]` | none beyond a configured context | Print the endpoint and the `claude mcp add` line. |
| `mcharbor mcp status` | `ai_assistant.view` or `ai_assistant.manage` | Whether the endpoint is on. |
The CLI signs in only with an API key (`mcharbor login` stores one, `mcharbor login --device` mints one), and the
switch and the held-action routes refuse every key. So switching the endpoint, listing held actions, and approving or
denying them are done on the *MCP server* card in *Settings → AI*, not from the CLI. `mcharbor mcp on`, `off`,
`actions`, `approve` and `deny` are kept only to say so: they send no request and exit 4 with
`err.mcp.session_required` and a pointer to that card, and they no longer appear in `mcharbor mcp --help`.
