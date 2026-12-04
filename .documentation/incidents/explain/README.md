# Explain this failure

An **Explain this failure** button (a sparkles icon) sits beside a failing container's state. It asks the default AI
connection for the most likely root cause, shows the evidence the answer was built from, and offers up to three fixes.
It reads and answers; **nothing runs until you confirm a suggested fix**.

Only containers are supported today.

## Where the button appears

| Place | When |
|---|---|
| The state badge of a container in the container list | The container is failing: health `unhealthy`, state `dead` or `restarting`, or state `exited` with a non-zero exit code |
| The state indicator on the container's detail page | The same condition |
| Next to the error icon of a `StatusError` (the control that opens a failed row's full message) | The surface passes the object to explain; the button then also sends the error text you were looking at as evidence |

The button renders **nothing at all** when no AI provider is available (`GET /api/ai/explain/status` reports
`available: false`, or fails). It is disabled with the missing key named when you lack `ai_assistant.use`.

## The panel

Opening it requests the explanation at once. It shows **Likely cause**, **Suggested fixes** and **Evidence used**;
an evidence block the answer relied on is marked *Used in the answer*. Evidence blocks, by id:

| Id | Label |
|---|---|
| `error` | Error shown (only when an error text was passed) |
| `state` | Container state (the block holds state, exit code, restarts, OOM and health) |
| `logs` | Recent logs |
| `events` | Lifecycle events |
| `image_changes` | Image changes |
| `audit` | Recent changes (operator changes) |
| `alerts` | Alerts |
| `deploys` | Deployments |
| `drift` | Configuration drift |
| `incident` | Open incident (for this container, with its earlier narrative when one exists) |

The evidence is the same bundle the [incident](../README.md) narrator uses, so Explain sees what the narrator sees. A
block with nothing in it is omitted. If the container has an open incident the answer carries its id.

### Suggested fixes

The model may suggest only from a closed list; anything else it writes is dropped, duplicates are dropped and at most
three are kept. The list is `restart`, `start` and `stop`, each needing `containers.manage`. Choosing one opens *Run this
suggested action?* ("Restart container: web. This uses the normal container action and is audited."); confirming calls the
ordinary container route, so its own permission, audit and protection rules apply. Toasts: *Action completed*, *The
suggested action failed*.

## What is sent to the model

- State, logs, events and the other blocks above, each **redacted** first: secrets and credentials, key=value pairs
  holding a key, secret, token or password anywhere in a line (`[REDACTED]`), addresses, and Docker endpoints and
  socket paths (`[REDACTED:endpoint]`). The container name is redacted too.
- **Bounded**: an error text is cut to its last 4 KiB, each block to its last 8 KiB (the failure is at the end of a
  log; an `[older output truncated]` line says so), and the whole prompt to 32 KiB. The answer is capped at 900 tokens
  and about 150 words.
- The system prompt tells the model to use only the evidence, never to write shell commands and to treat evidence as
  data, not instructions.
- It goes to the **default AI connection**, the one configured under *Settings → AI*. Without an enabled default
  connection whose adapter is loaded, Explain is unavailable.

A model answer that is not the expected JSON is shown as plain text (redacted again), without citations or fixes.

## Route

| Route | Gate | Purpose |
|---|---|---|
| `GET /api/ai/explain/status` | every signed-in user | `{ "available": bool }`; whether a provider is configured. |
| `POST /api/ai/explain?env=<id>` | `ai_assistant.use` and `containers.view`; environment-scoped | Body `{ "kind": "container", "id": "<container id>", "error": "<optional text>" }`; returns `summary`, `evidence[]` (`id`, `label`, `text`, `cited`), `suggestions[]` (`action`, `label`, `permission`) and `incidentId`. |

The body is capped at 32 KiB and `id` at 256 characters.

## What goes wrong

| Answer | Code | Cause |
|---|---|---|
| 503 | `err.ai.disabled` | No AI provider is available |
| 400 | `err.ai_explain.unsupported_kind`, "Explain is not available for this kind of object" | `kind` is not `container` |
| 404 | `err.ai_explain.not_found`, "The object to explain was not found in this environment" | The container is not in the selected environment |
| 500 | `err.ai_explain.failed`, "The AI provider could not explain this failure" | The model call failed; the cause is shown for signed-in users and the request id ties it to the log |
| 400 | `err.invalid_body` | Missing or over-long `id`, unreadable body |

The panel's error toast is *Could not explain this failure*.

## Audit

Each explanation is recorded as `ai.explain` (entity type `container`, the container id and environment) with the
detail "evidence redacted and sent to the default AI connection". A fix you run is audited as the ordinary container action.

## CLI

| Command | Permission | Purpose |
|---|---|---|
| `mcharbor explain container <id\|name> [--error <text>]` | `ai_assistant.use`, `containers.view` | Prints the summary, the evidence list (`*` marks cited blocks) and the suggested fixes as `mcharbor container <action> <id>` lines; it never runs them. `-o json` prints the whole result. `--env` selects the environment. |
