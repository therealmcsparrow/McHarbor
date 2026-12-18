# Stacks: Sleep (scale-to-zero)

A managed stack's **Sleep** tab stops the stack after a set time without requests through the ingress
proxy, and starts it again on the next request. It is **off** until you turn it on. A stack McHarbor only
discovered has no tab.

## What a visitor sees

While the stack is asleep, every route that points at one of its containers asks McHarbor's wake handler
first. The first request starts the stack, once, however many arrive together.

- **A browser** (a request whose `Accept` header names `text/html`) gets a page titled
  "Starting &lt;stack&gt;…" in the visitor's language, with status `503`, `Retry-After` and
  `Cache-Control: no-store`. The page reloads itself every 3 seconds; once the stack is up the reload is
  passed straight to it. A stack that comes up within 2 seconds is served without the page.
- **Anything else** (an API call, a webhook, a health check) is held until the stack is up and then passed
  through unchanged, method and body included. One that is still waiting when the hold time runs out gets
  `503` with `Retry-After: 5` and the code `err.stacksleep.starting`.

"Up" means ready, not just started. After `compose start`, McHarbor waits until every running container
of the stack that has a healthcheck reports healthy (one that finished its job and exited does not count)
**and** every parked route's target accepts a TCP connection from inside the proxy (`nc -z` in the
controller; only a controller without `nc` counts as unable to probe, which is logged once and leaves
readiness to the healthchecks, while any other probe failure counts as "not yet"). It checks every second. Until then held requests keep waiting and browsers keep the starting
page. A stack that is still not ready after 2 minutes gets its routes back anyway, because it is running,
and the tab notes "not ready in time".

Once the stack is ready, McHarbor gives the routes back: the proxy reloads without the wake handler, and
requests go straight to the stack again.

At most 500 requests are held at once across all stacks; beyond that a request gets `503` with
`Retry-After` straight away.

## The policy

| Setting | Meaning |
|---|---|
| **Sleep when idle** switch | Turns the policy on. Turning it off while the stack is asleep wakes it first |
| **Sleep after (minutes without requests)** | 1 to 10080 (seven days). 15 unless set |
| **Hold other requests (seconds)** | How long a request that is not a page load waits for the stack: 5 to 300, 60 unless set |
| **Wake address** | The `http://` or `https://` address at which this environment's proxy reaches McHarbor, with no path, such as `http://mcharbor:8705`. When it is left empty, `MCHARBOR_WAKE_URL` is used |

Turning the policy on is refused, with the reason, when:

- the stack runs McHarbor itself (`err.stacksleep.self`);
- no loaded plugin can both count requests and park routes, that is the Ingress and TLS plugin is missing or
  older than this release (`err.stacksleep.no_ingress`);
- no ingress route points at a container of the stack, so nothing could wake it (`err.stacksleep.no_route`);
- there is no wake address (`err.stacksleep.wake_url`).

The tab shows the hostnames that front the stack, as far as you may see the proxy (`ingress.view`).

## The wake address

The proxy runs on the stack's own environment and must reach McHarbor's wake route,
`<wake address>/api/stack-wake`.

- **McHarbor in a container on the same Docker host**: use its container name and port, such as
  `http://mcharbor:8705`. The ingress plugin creates a separate network, `mcharbor-wake`, and joins only
  the proxy controller and that container to it; the name resolves over it. McHarbor is **never** joined
  to `mcharbor-ingress`, which every routed workload shares, so no workload can reach McHarbor's API
  through the proxy's network.
- **A remote environment** (an agent): use an address of McHarbor that host can reach, for example the
  one the agent connects to.
- **McHarbor with TLS on 8705**: use `https://`. The proxy verifies the certificate, so a self-signed one
  needs a certificate the proxy trusts, or a plain `http://` listener on the internal network.

`MCHARBOR_WAKE_URL` sets the address every policy without its own falls back to.

## How it decides

The cluster's leader looks at every policy every 30 seconds, using the same per-hostname request counters
as [Autoscaling](./autoscaling.md). A request on any hostname that fronts the stack restarts the idle time.
A counter that went down (the proxy restarted) is a new baseline, not a request. Turning a policy on starts
the idle time afresh, so the stack never goes to sleep the moment you save.

When the idle time is reached:

1. a fresh wake token is minted, and only its SHA-256 hash is stored;
2. the stack's routes are parked: each keeps its upstream and gains a `forward_auth` to the wake address
   that sends the token, after the route's IP allow-list and basic-auth, so a visitor the route turns away
   cannot wake the stack either;
3. the stack's containers are stopped with `compose stop` (not removed), through the stacks contract.

If the stop is refused because a deploy or a scale holds the stack, the routes are given back and the
sleep is tried again on the next check. If anything else fails the routes are given back too, so a stack
is never left stopped with no way to wake it, nor running behind the wake handler.

A stack that comes up some other way while asleep (an operator starts it, a deploy runs) is counted as
awake on the next check and its routes are given back.

## History and audit

Both appear on the stack's deploy history with the actions **Sleep** and **Wake** and the actor
`stack-sleep`, and in the tab's **Sleep history**. Neither is a deploy: no deploy hook runs. The audit log
records `stack.sleep` and `stack.wake` (a wake by hand also `stack.wake_request` under the operator), and
`stack.sleep_policy_update` for every saved policy. The ingress plugin audits each park and release as
`plugin.ingress.sleep.parked` / `plugin.ingress.sleep.released`.

## With autoscaling

While the stack is asleep, its services' autoscaling policies are paused: their last decision reads
"Paused while the stack is asleep". On wake, every autoscaled service is put back to its minimum replicas,
and the autoscaler scales up from there as the load asks.

## Security of the wake route

`GET /api/stack-wake` is public: the proxy carries no McHarbor session.

- It answers only a request carrying the `X-McHarbor-Wake` token of a route that is parked right now. The
  proxy sets that header and replaces any value a visitor sent. The token is 256 random bits, rotated on
  every sleep and retired once the routes are given back.
- It can only start the stack the token was minted for. An unknown, malformed or retired token gets a bare
  `404` that names nothing; after 30 such requests a minute from one client it gets `429`.
- One parked stack's token may make 1200 requests a minute, shared by all its visitors.
- The proxy strips the visitor's `Cookie` and `Authorization` before asking McHarbor.
- On its `mcharbor-wake` address McHarbor answers nothing but `/api/stack-wake`: every other path is a bare
  `404`, judged by the local address the connection arrived on, which a client cannot forge. Nothing is
  remembered: at start, every 5 minutes, and whenever a route is parked or given back, each node asks the
  proxy who is on the wake network **now** and guards only an address that belongs to its own container (named
  by the container's own mounts, so a custom `hostname:` does not matter) **and** that it holds on an interface
  right now. A removed or recreated network, or a subnet Docker hands to another of McHarbor's networks, can
  therefore never leave McHarbor's main address refusing requests.
- The network is created **internal** (no route out) with IPv6 off. A stack that joins it itself (by declaring
  `mcharbor-wake` as an external network) is refused when sleep is turned on (`err.stacksleep.wake_network`)
  and the proxy refuses to park its routes.
- A public wake is audited with the client address (`stack.wake`, details `trigger=request client=…
  claimedClientIp=…`, the second being the visitor address the proxy passes on, unverified), a wake by hand
  with the operator and the environment (`stack.wake_request`).
- Compose and Docker errors are redacted (credentials, tokens, socket paths) before they are stored on the
  policy or returned.

> **Do not add Docker's ranges to `MCHARBOR_TRUSTED_PROXY_CIDRS`.** McHarbor trusts `X-Forwarded-For` only from
> those ranges. Listing a Docker bridge range (such as `172.16.0.0/12`) would let any container on it claim any
> client address, which defeats the per-client limit on bad tokens and the client address in the audit entry.
> The proxy reaches the wake route over `mcharbor-wake` without being a trusted proxy, and the limits are keyed
> per token and per proxy address instead.

## Buttons

| Button | Permission | What it does |
|---|---|---|
| **Save sleep policy** | `stacks.sleep.manage` | Saves the policy |
| **Wake now** | `stacks.sleep.manage` | Starts a sleeping stack and gives its routes back; answers once it is up |

Reading the tab needs `stacks.view`. `stacks.sleep.manage` was added to every role preset that holds
`stacks.manage`.

## CLI

`mcharbor stack sleep get <stack>`, `mcharbor stack sleep set <stack> [--on|--off] [--idle 15m]
[--hold 60s] [--wake-url http://mcharbor:8705]` and `mcharbor stack sleep wake <stack>`.
