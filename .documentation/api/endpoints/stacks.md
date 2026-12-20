# Stacks

32 endpoints. A stack is a Compose project McHarbor manages: the file, the deployment, the
containers it produced, and the webhooks that redeploy it.

Stacks are addressed by **name**, not by id. That is also why they get their own permission
scope: `RequireStackPermission` reads the stack name straight out of the path, so a role can
be granted on one stack rather than the whole environment.

| Key | Covers |
|---|---|
| `stacks.view` | List, inspect, compose file, containers, logs, env vars, webhooks |
| `stacks.manage` | Create, update, deploy, stop, restart, prune, adopt, link, webhooks |
| `stacks.autoscale.manage` | Set a service's autoscaling policy (see the table below) |
| `stacks.sleep.manage` | Set a stack's sleep policy and wake it by hand (see the table below) |
| `stacks.hooks.manage` | Set the workflows a stack runs before and after it deploys (also needs `workflows.view` and `workflows.run`) |
| `stacks.delete` | Remove the stack entirely |
| `users.manage` | Reassign a stack's owner. This is deliberately an admin key, not a stack key |

## Things worth knowing first

**Managed and discovered stacks are both visible.** A discovered stack is one Docker already
runs that McHarbor did not create. `POST /api/stacks/adopt` takes it over, and
`POST /api/stacks/adopt/preview` generates the `docker-compose.yml` it would write, so the
operator can read it before agreeing.

**Deploy, stop and down are three different things.** `up` deploys, `stop` leaves the
containers in place as exited, `down` removes them, and `?volumes=true` on `down` takes
their volumes too. `prune` removes containers for services that are no longer in the file.

**`reinstall` versus `update`.** `reinstall` force-recreates at the current images;
`update` pulls the latest images first and then redeploys.

**The compose file is the source of truth.** Editing a container that belongs to a stack is
overwritten by the next deploy. The interface warns about this, and the API does not stop
you.

**A container can be linked to a stack by hand** when the link was lost (a recreate outside
McHarbor, for instance). `GET`/`POST /api/stacks/links` and
`DELETE /api/stacks/links/{containerId}` manage that mapping.

**Stack webhooks are per-stack**, separate from the global webhook endpoints in
[Workflows](./workflows.md). They live under `/api/stacks/{name}/webhooks`.

## Endpoints

| Method | Path | Permission | What it does | Parameters |
|---|---|---|---|---|
| `GET` | `/api/stacks` | `stacks.view` | Returns all stacks with live status | — |
| `POST` | `/api/stacks` | `stacks.manage` | Deploys a new Compose stack | — |
| `POST` | `/api/stacks/adopt` | `stacks.manage` | Takes over management of a discovered stack or standalone container | — |
| `POST` | `/api/stacks/adopt/preview` | `stacks.manage` | Generates a docker-compose.yml preview from a discovered stack or standalone container | — |
| `POST` | `/api/stacks/check-updates` | `stacks.view` | Checks for available image updates across stack services | — |
| `GET` | `/api/stacks/links` | `stacks.view` | Returns the manual stack link for a container | `?containerId=` |
| `POST` | `/api/stacks/links` | `stacks.manage` | Creates or replaces a manual container-to-stack link | — |
| `DELETE` | `/api/stacks/links/{containerId}` | `stacks.manage` | Removes a manual container-to-stack link | `{containerId}` |
| `DELETE` | `/api/stacks/{name}` | `stacks.delete` | Removes a stack entirely (down containers + DB + files) | `{name}` |
| `GET` | `/api/stacks/{name}` | `stacks.view` | Returns a single stack by name, supporting both managed and discovered | `{name}` |
| `PUT` | `/api/stacks/{name}` | `stacks.manage` | Updates the compose content or description of a stack | `{name}` |
| `GET` | `/api/stacks/{name}/compose` | `stacks.view` | Returns the raw compose file content | `{name}` |
| `GET` | `/api/stacks/{name}/containers` | `stacks.view` | Returns container details for all containers in a stack | `{name}` |
| `POST` | `/api/stacks/{name}/down` | `stacks.manage` | Stops and removes all containers in a stack | `{name}` |
| `GET` | `/api/stacks/{name}/deploys` | `stacks.view` | Returns the stack's latest deploys with their hook runs | `{name}` |
| `GET` | `/api/stacks/{name}/deploys/{deployId}/output` | `stacks.view` | One chunk of a running or recent deploy's output from `?offset=` (`offset`, `next`, `data`, `truncated`, `done`, `state`). The server keeps the newest 256 KiB of a deploy and a finished deploy for 15 minutes; `404` `err.stack.deploy_output_unavailable` after that, or when another node ran it | `{deployId}`, `{name}` |
| `GET` | `/api/stacks/{name}/deploys/{deployId}/output/stream` | `stacks.view` | The same output as server-sent events: `output` events, then one `end` event with the final state. Each event id is the byte offset to resume at, so a reconnect with `Last-Event-ID` (or `?offset=`) neither repeats nor loses output | `{deployId}`, `{name}` |
| `POST` | `/api/stacks/{name}/deploys/{deployId}/cancel` | `stacks.manage` | Cancels a running deploy: Compose's process group gets SIGTERM and SIGKILL after 10 seconds (on an agent, through `compose_cancel`), the deploy ends as `cancelled` with `err.stack.deploy_cancelled`, and the stack is free again. Audited as `deploy_cancel`. `409` `err.stack.deploy_not_running` for a deploy that already ended or runs on another node | `{deployId}`, `{name}` |
| `GET` | `/api/autoscaler/stacks/{name}` | `stacks.view` | Returns every service of the stack's compose file with its autoscaling policy, whether it can run as replicas (`refusal`: `container_name`, `fixed_ports` or `self`) and the loop's last decision | `{name}` |
| `PUT` | `/api/autoscaler/stacks/{name}/services/{service}` | `stacks.autoscale.manage` | Saves one service's policy: `enabled`, `minReplicas` (1 or more), `maxReplicas` (at most 50), `cpuTarget`, `memoryTarget`, `rpsTarget` (0 leaves a signal out), `scaleUpCooldownSeconds`, `scaleDownCooldownSeconds` (10 to 86400). Enabling a service with `container_name` or a fixed host port is `409` with `err.autoscaler.container_name` or `err.autoscaler.fixed_ports` | `{name}`, `{service}` |
| `DELETE` | `/api/autoscaler/stacks/{name}/services/{service}` | `stacks.autoscale.manage` | Removes the policy, leaving the replica count where it is | `{name}`, `{service}` |
| `GET` | `/api/stack-sleep/stacks/{name}` | `stacks.view` | Returns the stack's sleep policy (`enabled`, `idleMinutes`, `holdSeconds`, `wakeUrl`), its `state` (`awake`, `asleep`, `waking`), `lastRequestAt`, `sleptAt`, `wokeAt`, `lastError`, the `hosts` that front it as the caller may see the proxy, `ingressAvailable`, `self` and `defaultWakeUrl` | `{name}` |
| `PUT` | `/api/stack-sleep/stacks/{name}` | `stacks.sleep.manage` | Saves the policy: `idleMinutes` 1 to 10080, `holdSeconds` 5 to 300 (0 means 60), `wakeUrl` a plain `http(s)://host[:port]` (empty uses `MCHARBOR_WAKE_URL`). Enabling is `409` with `err.stacksleep.self`, `err.stacksleep.no_ingress`, `err.stacksleep.no_route` or `err.stacksleep.wake_network`, and `400` with `err.stacksleep.wake_url` without an address. Disabling a sleeping stack wakes it first | `{name}` |
| `POST` | `/api/stack-sleep/stacks/{name}/wake` | `stacks.sleep.manage` | Wakes a sleeping stack and answers once it is up; `409` `err.stacksleep.busy` while a deploy holds it | `{name}` |
| `GET` | `/api/stack-wake` | public (wake token) | The ingress proxy's `forward_auth` for a parked route, authenticated by the `X-McHarbor-Wake` token of that route. `204` lets the request through; `503` with `Retry-After` is the starting page for a browser or `err.stacksleep.starting` after the hold time; `404` for any other token, `429` when rate-limited. See [Sleep](../../screens/stacks/sleep.md) | — |
| `GET` | `/api/stacks/{name}/hooks` | `stacks.view` | Returns the stack's before and after deploy hooks and whether hooks are available | `{name}` |
| `PUT` | `/api/stacks/{name}/hooks` | `stacks.hooks.manage`, `workflows.view`, `workflows.run` | Replaces the stack's deploy hooks; the timeout is 1 to 3600 seconds | `{name}` |
| `GET` | `/api/stacks/{name}/env-vars` | `stacks.view` | Returns stored environment variables for a managed stack | `{name}` |
| `PUT` | `/api/stacks/{name}/env-vars` | `stacks.manage` | Updates environment variables for a managed stack | `{name}` |
| `POST` | `/api/stacks/{name}/env-vars/import` | `stacks.manage` (vault rows also `secrets.manage` and `secrets.use`) | Imports .env text in merge or replace mode; vault rows create secrets and store `${secret:NAME}`, all or nothing. Audited as `stack.env_import` | `{name}` |
| `POST` | `/api/stacks/{name}/env-vars/import/preview` | `stacks.manage` | Parses .env text (JSON body, or multipart with a `file` part) and returns each row against the stack; credential-looking values come back masked | `{name}` |
| `GET` | `/api/stacks/{name}/logs` | `stacks.view` | Returns combined logs from all containers in a stack | `{name}`; `?tail=` |
| `PATCH` | `/api/stacks/{name}/owner` | `users.manage` | Updates the owner of a stack | `{name}` |
| `POST` | `/api/stacks/{name}/prune` | `stacks.manage` | Removes containers for services no longer in the compose file | `{name}` |
| `POST` | `/api/stacks/{name}/reinstall` | `stacks.manage` | Force recreates a managed stack without pulling new images | `{name}` |
| `POST` | `/api/stacks/{name}/restart` | `stacks.manage` | Restarts all containers in a stack | `{name}` |
| `POST` | `/api/stacks/{name}/stop` | `stacks.manage` | Stops all containers in a stack (containers remain as "exited") | `{name}` |
| `POST` | `/api/stacks/{name}/up` | `stacks.manage` | Starts the stack | `{name}` |
| `POST` | `/api/stacks/{name}/update` | `stacks.manage` | Pulls latest images and redeploys a managed stack | `{name}` |
| `GET` | `/api/stacks/{name}/webhooks` | `stacks.view` | Returns all webhooks for a stack | `{name}` |
| `POST` | `/api/stacks/{name}/webhooks` | `stacks.manage` | Creates a new webhook for a stack | `{name}` |
| `DELETE` | `/api/stacks/{name}/webhooks/{id}` | `stacks.manage` | Removes a webhook | `{id}`, `{name}` |
| `PUT` | `/api/stacks/{name}/webhooks/{id}` | `stacks.manage` | Updates an existing webhook | `{id}`, `{name}` |
| `POST` | `/api/stacks/{name}/webhooks/{id}/test` | `stacks.manage` | Sends a test payload to a webhook | `{id}`, `{name}` |


## Request bodies

**`POST` `/api/stacks`**: `name`, `compose`, `envVars`?, `description`?, `environmentId`?, `autoStart`

**`POST` `/api/stacks/adopt`**: `name`, `compose`, `description`?, `containerId`?

**`POST` `/api/stacks/adopt/preview`**: `stackName`, `containerId`?

**`POST` `/api/stacks/links`**: `containerId`, `stackName`, `serviceName`?

**`PUT` `/api/stacks/{name}`**: `compose`?, `description`?, `envVars`?, `name`?

**Vault references in `envVars`** (`POST /api/stacks`, `PUT /api/stacks/{name}`, `PUT /api/stacks/{name}/env-vars`): a new or changed `${secret:NAME}` needs `secrets.use` at the secret's scope and is recorded for the stack and the variable. Otherwise the save answers `403` `err.stack.secret_reference_denied`, whose message names the variable and the secret and whose `data` is `{ "variable", "secret" }`. A missing or host-managed secret answers the same. A value already recorded, or unchanged from what is stored, passes. The audit entry's details list the links the save recorded (`secrets_linked=VAR=NAME`). A deploy resolves only recorded references.

**`POST` `/api/stacks/{name}/env-vars/import`** and **`/import/preview`**: `text`, `mode`? (`merge` default, or `replace`), `vaultScope`? (`stack` default, or `environment`), `vault`? (rows of `key`, `name`, `link`). Text is capped at 1 MiB and 2,000 variables; a refused line comes back as `400` naming its line number. A vault name that exists answers `409` unless the row has `link: true`.

**`POST` `/api/stacks/{name}/webhooks`**: `url`, `secret`?, `events`

**`PUT` `/api/stacks/{name}/webhooks/{id}`**: `url`?, `secret`?, `events`?, `isActive`?

## Related

- [Containers](./containers.md): the containers a stack produced
- [GitOps](./gitops.md): deploying a stack from a repository
- [Stacks screen](../../screens/stacks/README.md)
