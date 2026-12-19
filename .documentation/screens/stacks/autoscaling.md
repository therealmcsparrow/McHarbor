# Stacks: Autoscaling

A managed stack's **Autoscaling** tab keeps each service between a minimum and a maximum number of
replicas by CPU, memory and request rate. Every service is **off** until you turn it on and save a
policy for it. A stack McHarbor only discovered has no tab.

## A policy

| Setting | Meaning |
|---|---|
| **Autoscaling** switch | Turns the policy on. An enabled policy needs at least one target |
| **Minimum replicas** | At least 1, never above the maximum. The service is brought back up to it at once if it falls below |
| **Maximum replicas** | At most 50. The service is brought back down to it at once if it rises above |
| **CPU target** | Docker's figure per replica, where 100 is one fully used core. 0 leaves CPU out |
| **Memory target** | Percent of the container's memory limit, per replica. 0 leaves memory out |
| **Requests per second per replica** | Read from the ingress proxy. 0 leaves it out |
| **Scale-up cooldown** | Minutes to wait after any scale before scaling up again. 1 minute unless set |
| **Scale-down cooldown** | Minutes to wait after any scale before scaling down again. 5 minutes unless set |

Cooldowns are stored in seconds, between 10 seconds and 24 hours. Any combination of the three targets
works.

## How it decides

The cluster's leader looks at every enabled policy every 30 seconds. Other nodes do nothing, so two
nodes never scale one service against each other.

For each target with a reading, the replicas it asks for are `ceil(replicas × value ÷ target)`.

- **Up.** When any target asks for more replicas than there are, the service scales up to the largest
  ask, after the scale-up cooldown.
- **Down.** Only when **every** configured target has a reading and none of them asks for the current
  count or more, the service scales down to the largest ask, after the scale-down cooldown. Because the
  ask already assumes the load moves to the remaining replicas, a scale-down never lands straight back
  in a scale-up. A target that cannot be read (no ingress plugin, no proxy installed, no sample yet)
  blocks a scale-down but never a scale-up.
- **Tolerance.** A reading within 10% of its target asks for no change, so a number that wobbles around the
  target does not scale the service back and forth. It also blocks a scale-down that another idle target would allow.
- **Bounds.** The answer is always inside the minimum and maximum.
- **Fresh readings.** CPU and memory are averaged over the last 90 seconds, but never reach back past the last
  scale: after a scale the loop waits for readings of the new replica count.
- **A stopped stack** is never started: with no running replica there is nothing to scale.
- **A sleeping stack** ([Sleep](./sleep.md)) pauses its policies ("Paused while the stack is asleep"); when it wakes,
  each autoscaled service is put back to its minimum, and scales up from there.

CPU and memory come from the same samples the metrics history keeps, averaged over the last 90
seconds across the running replicas. A service whose container has no memory limit reads its memory
against the host's memory. The request rate comes from the `ingress-metrics` capability of an
installed ingress plugin: the proxy's request counter for the hostnames whose routes point at the
service, differenced between two checks and divided by the replicas. A hostname shared by routes to
several services counts its requests toward each. A counter that went down (the proxy restarted)
sets a new baseline and reads as unknown for that check.

## Services that cannot be autoscaled

A service is **refused**, with the reason on its card, when it:

- sets `container_name` (every replica would claim one name),
- publishes a fixed host port such as `"8080:80"` or uses `network_mode: host` (one replica holds the
  port). A bare container port (`"80"`) or a host range (`"8000-8010:80"`) is fine,
- or belongs to the stack that runs McHarbor itself (every one of its services shows as refused, and the loop
  records that once instead of retrying each check).

The server answers a policy that enables such a service with `err.autoscaler.container_name`,
`err.autoscaler.fixed_ports` or `err.autoscaler.self` (409). Turning a policy off is always allowed.

## A scale is not a deploy

A scale runs `docker compose up -d --no-deps --no-recreate --scale <service>=<n> <service>`: the
compose file is untouched and no other service is recreated. So it:

- runs **no before or after deploy hook** and does not count toward the loop guards of hook and event
  workflows,
- does fire the `stacks.scaled` event on the hook bus (stack, service, from, to, actor, reason) for
  workflows and plugins that want to follow it,
- is recorded on the stack's **history** with the action **Scale**, the actor `autoscaler` (or the
  person who asked) and a note such as `web 2 -> 4: cpu 140% against a target of 70%`,
- and is written to the audit log as `stack.autoscale`. Saving or removing a policy is audited as
  `stack.autoscale_policy_update` and `stack.autoscale_policy_delete`.

A scale and a deploy of the same stack never overlap, through the busy flag a deploy already holds while it
waits on its before-hook. A scale is skipped, with the decision "A deploy is running", while a deploy runs or
waits, and tried again on the next check without starting a cooldown. A deploy is refused as "in progress"
while a scale runs.

A deploy of the whole stack (Up, Update, Restart) runs compose without `--scale`, which returns every
service to the replica count its compose file asks for. The loop sees that on its next check and scales
again, after the cooldown.

## Load balancing through the ingress proxy

With the ingress plugin installed, the loop puts every replica of an enabled service on the ingress
network under one shared name and points the proxy routes that targeted one of them at that name, so
Caddy load-balances across all replicas and a replica that starts later joins at once. The name is
qualified with the stack (`<service>.<stack>.svc`) because the ingress network is shared by every
stack. A deploy recreates the containers, so McHarbor re-registers the replicas the moment the stack is
deployed, and the plugin re-joins them on every route change too. If a request-rate target is set and the environment's controller is too old to count requests per host (it was installed
before the image was pinned), the card says "Request-rate metrics need a controller upgrade" and the target is ignored
until the controller is upgraded from the Ingress page. If the proxy cannot be told, the card shows the
reason behind its error button and the log has a warning; an environment with no proxy installed shows nothing.
Turning a policy off, or removing it, gives the routes back to a single replica, because with no autoscaler left
nothing would keep the shared name's members attached. A route you point at the service by hand keeps working; one that names a single replica
container is rewritten the first time the service is checked. The change is applied with the proxy's own
validate-and-reload, and a rejected configuration puts the old targets back. The call acts as the
person who last saved the policy, so the plugin's permission (`ingress.manage`) is judged for them: if
they lose it, the service still scales by CPU and memory but is not re-registered with the proxy.

## Permissions

| Action | Needs |
|---|---|
| See the tab and the policies | `stacks.view` on the stack |
| Save or remove a policy | `stacks.autoscale.manage` on the stack |

`stacks.autoscale.manage` is its own key because a policy lets McHarbor start and stop containers
unattended. It is added to the role presets that hold `stacks.manage`; custom roles need it granted.
Without it the Save button is disabled and names the key.

## From the command line

```bash
mcharbor stack autoscale get shop
mcharbor stack autoscale set shop web --min 2 --max 10 --cpu 70 --on
mcharbor stack autoscale set shop web --rps 200 --down-cooldown 10m
mcharbor stack autoscale set shop web --off
```

Only the flags you pass change. See the [CLI reference](../../cli/README.md).
