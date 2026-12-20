# Stacks: Actions

Everything you can do to a stack (deploy, up, down, stop, restart, edit, remove, prune
services and wire up a webhook) and the permission each one needs. Prune services is the
one worth knowing: deleting a service from the Compose file leaves its container running.

| Action | Gated by | What it does |
|---|---|---|
| **Deploy stack** | `stacks.manage` | Name, optional description, and the `docker-compose.yml`. Validated before deployment |
| **Up** | `stacks.manage` | Deploy or start the stack |
| **Down** | `stacks.manage` | Stop and remove its containers |
| **Stop** | `stacks.manage` | Stop without removing |
| **Restart** | `stacks.manage` | Restart its services |
| **Edit** | `stacks.manage` | Open and save the Compose file, which redeploys |
| **Remove** | `stacks.delete` | Delete the stack |
| **Prune services** | `stacks.manage` | Remove containers for services no longer in the Compose file |
| **Add webhook** | `stacks.manage` | URL, optional HMAC secret, and the events that fire it |
| **Test webhook** | `stacks.manage` | Delivers a real request and reports success or failure |
| **Save policy** (Autoscaling tab) | `stacks.autoscale.manage` | One service's replica bounds, targets and cooldowns. Off until switched on; refused for a service with `container_name` or a fixed host port. See [Autoscaling](./autoscaling.md) |
| **Save sleep policy** (Sleep tab) | `stacks.sleep.manage` | Sleep after N minutes without requests, the hold time and the wake address. Off until switched on; refused for McHarbor's own stack, without the ingress plugin or a route, and without a wake address. Turning it off wakes a sleeping stack first. See [Sleep](./sleep.md) |
| **Wake now** (Sleep tab) | `stacks.sleep.manage` | Starts a sleeping stack with `compose start`, gives its routes back and answers once it is up. Recorded as **Wake** on the history and audited |
| **Cancel deploy** (deploy output panel) | `stacks.manage` | Stops a running deploy after a confirmation. Compose is stopped where it is, so the stack may be half updated; deploy again to finish. Recorded as **Cancelled** on the history and audited. See [Deploy output](#deploy-output) |
| **Save deploy hooks** | `stacks.hooks.manage`, `workflows.view` and `workflows.run` | The workflow to run before a deploy (with its timeout and what a failure means) and the one to start after. See [Deploy hooks](./deploy-hooks.md) |

## Deploy output

While a deploy runs, the stack page shows its output as Compose prints it, with **Cancel
deploy**. A dropped connection picks up where it stopped. The panel stays after the deploy
ends, with how it ended (a failure behind **View the error**), until you close it. Only the
newest 256 KiB of output is kept, and a finished deploy's output for 15 minutes. On an agent
older than 2026.12.03 build 202612201530 the output appears when each Compose command ends
instead of live; cancel works on every agent that runs Compose.

## Prune services is the one to know about

Delete a service from the Compose file and redeploy, and its container is left behind:
running, unmanaged, and absent from the file. **Prune services** is what clears those.

## Webhook events

A stack webhook fires on **Up**, **Down**, **Stop**, **Restart**, **Deploy** or
**Update**. This is the one webhook surface in the product with a signing secret, so it is
the one to use when a receiver must verify origin.

## Confirmation

Destructive actions confirm first and say how many items they will affect. A confirmation
that names a consequence ("this cannot be undone", "all its data") is quoting the
product, not padding.

## Related

- [Stacks](./README.md): what the screen is and what it shows
- [Fields](./fields.md): the inputs these actions read
- [Troubleshooting](./troubleshooting.md): when an action does not do what you expect
