# Stack Deploy

Starts the workflow when a stack deploy starts, succeeds or fails.

## When To Use It

Use it to react to deploys from anywhere: post in chat when a stack is deployed, open a ticket when a deploy fails, or snapshot data when one starts. Every deploy path fires it: the stack's Up, Restart, Update and Reinstall actions, a stack created with auto-start, a Git redeploy and a redeploy after a build.

The same node is where a stack's deploy hook workflow starts. A workflow chosen as a before or after hook under Stack → Deploy hooks begins at its first enabled Stack Deploy node, and the phase and filters are ignored for that run. A workflow that is also active would additionally run from the event itself, so use a separate workflow when you only want the hook.

## Requirements

None beyond the workflow being active. A hook workflow that deploys the stack it belongs to is refused, so a hook cannot loop.

## Port Behavior

- Output `output`: `msg.payload` is `{ phase, deployId, stackId, stack, environmentId, action, actor, composeHash, errorCode, hook }` and `msg.topic` is `stack-deploy-trigger`. `action` is one of `create`, `up`, `update`, `reinstall`, `restart`, `git_redeploy`, `webhook_redeploy`. `errorCode` is set only on a failed or refused deploy. `hook` is `before` or `after` when a hook started the run.

## Configuration Guide

- `Phase` (select): `started` (the before-hook passed and compose is about to run), `deployed` or `failed` (compose failed, or a before-hook refused the deploy).
- `Stack name` (text, optional): Only this stack. A pattern such as `web-*` covers a family. Empty accepts every stack.
- `Environment` (select, optional): Only stacks in this environment. Empty accepts every environment.

Runs start only on the workflow-trigger leader, like every other trigger.
