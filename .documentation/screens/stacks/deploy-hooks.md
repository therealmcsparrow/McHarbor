# Stacks: Deploy hooks

A stack can run a workflow before it deploys and another after. The before-deploy hook can
stop the deploy. Both are set on the stack's **Deploy hooks** tab, which a managed stack has.

## What counts as a deploy

Every action that runs Compose to bring a stack up fires the hooks and the deploy events:

| Action | Where it comes from |
|---|---|
| `create` | A stack created with **Start** ticked |
| `up` | Up, a secret rotation that redeploys the stack, a Compose conversion, an App Store install |
| `update` | Update (pull and recreate) |
| `reinstall` | Reinstall (force recreate) |
| `restart` | Restart |
| `git_redeploy` | A GitOps run that deploys a stack it owns |
| `webhook_redeploy` | The redeploy of the stacks that use an image after a build |

Down, Stop, Remove and a data-root move are not deploys and do not fire hooks. A stack
McHarbor only discovered has no record to hang a hook on, so it has none.

## Before deploy

Pick a workflow, how long to wait, and what a failure means:

| Setting | Meaning |
|---|---|
| **Workflow** | Runs before compose. The deploy waits for it to finish |
| **Timeout (minutes)** | 5 unless set, at most 60. Stored in seconds; the server refuses anything outside 1 to 3600 seconds, and the command line takes a duration such as `90s` |
| **If the workflow fails or times out** | **Refuse the deploy** (the default) stops it. **Warn and continue** deploys anyway and the deploy history records a warning |

A refused deploy has the code `err.stack.deploy_refused_by_hook`, a message that names the workflow,
and data that carries the workflow's id and name and the run id. The stack page shows the reason
through the error button, with a link to the workflow's runs. A workflow that no longer exists, or
cannot start, counts as a failure. The wait is the hook's own timeout; a hook that outlives it is
recorded as `timeout`, one that fails as `failed`.

## Running in the background

A hook can take longer than a request may, so a stack **with a before-deploy hook** answers Up,
Update, Reinstall and Restart with `202 Accepted` and the deploy's history id, and runs the hook and
the deploy in the background, as the person who asked. The stack page follows the deploy's history
row: **Running before-deploy hook…** while the hook runs, then nothing when it succeeded, or the
reason through the error button when it was refused or failed. A stack without a before-deploy hook
deploys inside the request as before. Whether a hook failure refuses the deploy or only warns is
decided when the hook ends, and a deploy whose context ended meanwhile never runs compose, in warn
mode either.

`mcharbor stack up` and `stack restart` wait for such a deploy by default and exit non-zero when it is
refused or fails; `--no-wait` returns at once with the deploy id.

## After deploy

Pick a workflow and when it starts: when the deploy **succeeds**, when it **fails**, or **always**.
It starts in the background and the deploy does not wait for it. Its run id is recorded on the
deploy history.

## What the workflow receives

The workflow starts at its first enabled **Stack Deploy** trigger node (see
[Trigger nodes](../../workflows/nodes/triggers/README.md)), or at its Link In nodes when it has no
such node. It receives `{ phase, deployId, stackId, stack, environmentId, action, actor,
composeHash, errorCode, hook }`. `hook` is `before` or `after`. The run acts as the system, with
the person who deployed named in `actor`.

The deploy events also fire the **Stack Deploy** trigger for any active workflow whose phase
(started, deployed or failed), stack name (a pattern such as `web-*`) and environment match,
whether or not a hook is set.

## Loops

A hook workflow that deploys the stack it belongs to would start another hook, and so on. A deploy
started from inside a stack's own hook run is refused with `err.stack.deploy_hook_recursion` and is
recorded as refused in the history.

A loop can also run through two stacks whose workflows deploy each other. A stack may be deployed by
workflow runs that a hook or a deploy event started (the Stack Deploy trigger) at most three times in
ten minutes; the next one is refused with the same code, recorded and audited as
`stack.deploy_refused_by_hook`. The count follows the run inside McHarbor: a workflow that deploys
through an HTTP call to the API is not recognised as automated and is not counted.

A deploy of a stack while another deploy of it waits on its before-hook is refused with its own code,
`err.stack.deploy_in_progress` (409); try again when the first has finished.

If McHarbor cannot read the history that this count comes from, the deploy is refused with
`err.stack.deploy_loop_check_failed` (503) rather than let through, and the cause is in the server log.

The workflow **Stack Manage** node's `deploy` action goes through the same path, so its deploys fire
the events and hooks. Stack names are unique across environments, so a name that already exists in
another environment is refused (`err.stack.in_other_environment`, naming that environment) with
nothing created or taken down, and a stack that an operator manages under that name in the same
environment is left alone and reported on the node's error port. To move a stack, remove it from
its environment first (Stacks → Delete, or `mcharbor stack rm`).

## Deploy history

The tab lists the stack's latest 25 deploys: when, action, who, status, and the before and after hook
runs with a link to the workflow's runs. Statuses are *Running before-deploy hook*, *Deploying*,
*Succeeded*, *Failed* and *Refused by hook*. A warning marks a deploy that went ahead after a failed
hook in warn mode.

## Permissions and audit

| What | Needs |
|---|---|
| See the hooks and the history | `stacks.view` on the stack |
| Set the hooks | `stacks.hooks.manage` on the stack, `workflows.view` to pick from the workflow list and `workflows.run`, because the hook runs the workflow as the system on every deploy. The server checks all three; without `workflows.run` the save is refused (403, `err.stack.hooks_need_workflows_run`) and the form is disabled with the reason |

`stacks.hooks.manage` was added to every role and preset that holds both `stacks.manage` and
`workflows.run`; a role with only one of them did not get it. Setting a hook
writes `stack.hooks_update` to the audit log, and a deploy a hook refused writes
`stack.deploy_refused_by_hook`.

## Without the workflows module

When this McHarbor has no workflows module, the tab says hooks are unavailable, the controls are
disabled and every deploy runs as if no hook were set.

## Command line

`mcharbor stack hooks get <stack>` and `mcharbor stack hooks set <stack> ...` read and change the
same settings. See [the CLI reference](../../cli/reference/mcharbor_stack_hooks.md).

## Related

- [Stacks](./README.md): what the screen is and what it shows
- [Troubleshooting](./troubleshooting.md): when a deploy is refused
