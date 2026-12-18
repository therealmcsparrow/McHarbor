# Stack Manage

Deploy, start, stop or remove a compose stack

## What This Node Does

One node that replaces 4 former nodes. The `action` field selects the behaviour; only the fields that apply to the chosen value are shown.

## Port Behavior

- Input `input`: Receives the incoming msg on this port.
- Output `output`: Primary success path.
- Output `error`: Failure path used when the node returns an error.

## Configuration Guide

- `Environment` (environment-select, required)
- `Action` (select, required)
- `Stack Name` (stack-select, custom value allowed for new deployments, required)
- `Compose Source` (select) — shown when `{"action": "deploy"}`
- `Compose Content` (textarea) — shown when `{"action": "deploy", "compose_source": "inline"}`
- `Compose Path` (text) — shown when `{"action": "deploy", "compose_source": "file"}`
- `Remove Volumes` (toggle) — shown when `{"action": ["down", "remove"]}`

## How `deploy` Runs

`deploy` hands the compose file to the stacks module, which creates the stack or updates it and runs `up -d`, as it does for any deploy. The stack therefore shows in Stacks (marked as managed by workflows), the deploy fires the Stack Deploy trigger and the stack's before and after hooks, and a hook workflow that deploys its own stack is refused. Stack names are unique across environments, because every Stacks route and permission check addresses a stack by name alone. A name that already exists in **another** environment is refused (`err.stack.in_other_environment`, six languages) and the `error` port's payload names the environment where it lives; nothing is created, redeployed or taken down in either environment, and no second stack of that name is ever recorded. To move a stack, remove it from the old environment first (Stacks → Delete, or `mcharbor stack rm`). A stack of that name in the same environment that an operator or another pipeline manages is not taken over either: the node leaves it alone, runs nothing and reports it on its `error` port (`ErrStackNotOwned`). Redeploying a stack this node created, in its own environment, works as before. A workflow that used to deploy one name to two environments needs two names. Deploys that workflow runs started by a hook or a deploy event make of one stack are capped at three in ten minutes.

## Migration From The Old Nodes

| Old node | Rewritten to |
|---|---|
| `stack-deploy` | `action: deploy` |
| `compose-up` | `action: up` |
| `compose-down` | `action: down` |
| `stack-remove` | `action: remove` |

Saved workflows that still reference an old key keep running: the backend rewrites the action to `stack-manage` at execution time. Open the workflow and accept the migration prompt to persist the rewrite.

## Backend Binding

This frontend node is bound to the workflow action key `stack-manage` in `src/backend/modules/workflows/service.go` (router in `merged_nodes.go`).
Category: `action`.
