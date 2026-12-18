# Tunnels (Cloudflare Tunnel and Tailscale)

Publishes services without opening a port. The plugin runs a managed connector container, either
`cloudflared` (Cloudflare Tunnel) or `tailscale`, and publishes hostnames through it: Cloudflare public
hostnames through the Cloudflare API, or a Tailscale serve (and optional Funnel) configuration. It is also a
**hostname provider**, so a pull-request preview can take its public name from a tunnel.

- **Slug** `addon-tunnel`, **version** 2026.12.01
- **Host range** `>=2026.12.01`
- **Where it appears** a top-level sidebar entry, **Tunnels**, at `/plugins/addon-tunnel`
- **Gated by** `tunnel.view`, `tunnel.manage` and `tunnel.delete`; the vault pickers also need the host's
  `secrets.view` and `secrets.reveal`, and an environment tunnel needs `containers.manage` to list or publish
  the environment's containers
- **Scope** every route is per environment: pass `?env=<environmentId>`

## Before you create a tunnel

| | Cloudflare | Tailscale |
|---|---|---|
| Connector | `cloudflared`, remotely managed tunnel | `tailscale` in userspace-networking mode |
| Credential in the connector | the tunnel token | an auth key |
| Credential McHarbor itself uses | a Cloudflare API token with **Account: Cloudflare Tunnel: Edit** and **Zone: DNS: Edit** | none |
| You create beforehand | the tunnel (dashboard or API) and the zone | a reusable or tagged auth key |
| You give McHarbor | account id, tunnel id, zone id, zone name | the node's hostname and your tailnet domain (`<name>.ts.net`), both required |

Every credential is a **vault secret named in the form**. The plugin stores the name only, reads the value
when the connector starts (and, for the Cloudflare API token, each time a hostname is published or removed),
and never returns it from the API, the audit log or the logs. Reading a value needs the host's
`secrets.view` and `secrets.reveal` in that environment, because the value is copied into a container.

Creating a tunnel starts a container, so it needs the host's `containers.manage` in the environment as well as
`tunnel.manage`. Audit rows for creating, publishing, un-publishing and removing record the tunnel, stack,
hostname, target, port and Funnel setting (a removed tunnel lists the target and port of every hostname it
withdrew), never a secret. Releasing a hostname the provider did not publish withdraws nothing and writes no
audit row.

## Placement

Chosen when the tunnel is created.

- **One per environment.** One connector container on a network of its own, `mcharbor-tunnel-<id>`, and
  nothing else: it is created with that network as its only network, never the default bridge. When you
  publish a service, McHarbor joins **only that container** to the tunnel's network so the connector can
  resolve it by name, and it does so only for a user who holds `containers.manage` in the environment.
  Removing the tunnel disconnects them again.
- **Sidecar on a stack.** The connector joins one network of the stack (`<stack>_default`, or the network you
  name) and nothing else, again as its only network. McHarbor checks that the network carries the stack's
  compose project label, and refuses `host`, `bridge`, `none`, the default and ingress networks and any
  network of another stack. It sees only that stack, and nothing is joined or removed on the stack's side.

## The connector container

- Named `mcharbor-tunnel-<first 12 characters of the tunnel id>` and labelled `mcharbor.tunnel.managed=true`,
  `mcharbor.tunnel.id`, `mcharbor.tunnel.provider` and `mcharbor.tunnel.placement`.
- Images are pinned by digest, so an upstream push cannot change what runs. Updating a pin is a plugin release.
- The token is written into the container as a file, `/run/mcharbor/token` (mode 0400, owned by the
  connector's user), before the first start and read through `--token-file` (cloudflared) or
  `--auth-key=file:` (tailscale). It is not an environment variable, so it is absent from `docker inspect` and
  from sibling processes' environments. **Where it lives:** in the container's writable layer, so it is
  readable with `docker cp` or `docker diff` by anyone who controls the Docker daemon, and it is deleted with
  the container. A tmpfs mount would keep it off disk, but Docker does not copy files into a tmpfs of a
  container that has not started, and the cloudflared image has no shell to fetch it at start, so the plugin
  does not use one.
- Every connector is labelled with its environment (`mcharbor.tunnel.environment`); orphan clean-up in one
  environment never touches another's.
- No host network, no published ports, every Linux capability dropped, `no-new-privileges`. cloudflared only
  dials out; tailscale runs with `TS_USERSPACE=true`, so it needs no `/dev/net/tun` and no `NET_ADMIN`.
- Restart policy `unless-stopped`. A Tailscale node keeps its state in the labelled volume
  `mcharbor-tunnel-<id>-state`, so a restart does not register a new node.

## Publishing a service

**Publish a service** on a tunnel takes a hostname, a **target** you pick from a list, and a port. A target is
always a container of the environment resolved through Docker, never free text: an IP address, `localhost`,
`host.docker.internal`, a LAN name or a container that does not exist is refused. A stack tunnel lists only the
containers of its own stack (by compose service name) that are attached to the connector's network; an
environment tunnel lists the environment's other running containers, and the connector containers are never
offered. The name the connector dials is derived from the container itself, never taken on trust from a
label. Docker forwards any name it does not know to the host's resolver, so a made-up name such as `nas.lan`
could reach the LAN; the connector therefore dials only a name Docker itself resolves to that container on the
connector's network. That is the container's own name, or a network alias or DNS name that Docker reports for
the container on that network (read from an inspect), has no dot, is a valid name and is answered by no other
container. The compose service label alone never qualifies: a label with no matching Docker alias is ignored
and the container is dialled by its own name. A container whose name is an address or host alias is not
offered at all. Every provider path (Cloudflare, Tailscale serve, the
hostname provider) validates the dial name again. The dialog shows the ports a container exposes and ends with a confirmation that says where the
service becomes reachable. `GET /api/tunnel/tunnels/{id}/targets` returns the list.

- **Cloudflare.** The tunnel's ingress configuration gets a rule `hostname -> http://target:port`, inserted
  before the existing catch-all (which stays last and is kept as it is; one is added only when there is none).
  Every other rule, and every setting the plugin does not own, is written back untouched. A proxied `CNAME` to
  `<tunnel id>.cfargotunnel.com` is created in the zone with the comment `mcharbor-tunnel:<exposure id>`, and its
  record id is stored. **Nothing McHarbor did not create is ever overwritten**: a hostname that already has an
  ingress rule, or a DNS record of any type, is refused with a conflict naming the hostname, and both are left
  as they were. If the DNS record cannot be created, the ingress rule is taken back out. The hostname must be
  the zone name or inside it.
- **Tailscale.** The node's serve configuration is rewritten and the container reads it. Tailscale can serve
  HTTPS on **443, 8443 and 10000** only, so one node publishes at most three services; leave the listen port
  empty to take the first free one. The hostname is the node's own MagicDNS name, `<node>.<tailnet>.ts.net`;
  both parts are required when the tunnel is created and the match is exact, never on the first label alone.
  **Open to the internet (Funnel)** adds the listener to `AllowFunnel` and needs a second, explicit
  acknowledgement: the dialog asks for it, the API refuses a Funnel exposure without `confirmFunnel: true`, and
  the CLI needs `--confirm-funnel`.

**A container with a dot in its name is never published** (Docker allows `container_name: nas.lan`), whatever
alias Docker also reports for it; the picker does not list it and the API answers `tunnel.target_dotted`,
telling you to rename it.

**When the target goes away.** An exposure is made for one container, and the connector reaches it by a name.
If that container is stopped or removed, the name is no longer guaranteed to resolve inside Docker: its DNS
forwards the name to the host's resolver, where a search domain can turn `nas` into `nas.lan`. So every
listing, status read and publish, and a janitor that runs every 30 seconds, compares each exposure with the
running containers. An exposure whose container (same name, and for a stack tunnel the same stack and network)
is missing is **suspended**: Cloudflare's ingress rule is switched to `http_status:503`, keeping the hostname
and the DNS record McHarbor owns so it can resume; a Tailscale node stops serving it. The exposure shows
**Target missing** with a status error naming the container, a hostname-provider status reads `failed` with
the same reason, and the change is audited as `plugin.tunnel.exposure.suspended`. When the same container is
back, the exposure resumes by itself (an environment tunnel attaches the container to its network again) and
`plugin.tunnel.exposure.resumed` is audited. A different container, even one with the same service name, does
not resume it. If Docker cannot be listed, nothing changes.

The Cloudflare API token can be read only as a user, so the janitor, which has none, suspends and resumes
Tailscale nodes on its own but leaves a Cloudflare rule for the next request made by a user (opening the page,
a status poll, a publish). Until then that hostname still points at the stale name.

**Stop publishing** withdraws only what this exposure created: the ingress rule that routes the hostname to
exactly the service it wrote, and the DNS record whose id and marker comment it stored (a record or rule that
has since changed hands is left alone). The audit row of every publish records the hostname, target, port,
listen port and whether Funnel was on.

## Removing a tunnel

Removing a tunnel withdraws every hostname from the provider first, then deletes the connector, the network
and the state volume it owns. If the provider refuses to withdraw a hostname, nothing is deleted and the error
is shown, so you can retry; **Remove even if the provider refuses** (`--force`) removes the connector anyway
and logs the records left behind.

**Clean up orphans** (`POST /api/tunnel/sweep`) removes connectors this plugin labelled whose tunnel no longer
exists, for example after a restore. It acts only on containers carrying `mcharbor.tunnel.managed=true`; a
container without the label is never touched, whatever its name.

## Hostname provider (PR previews)

The plugin declares the `hostname-provider` capability with the same contract as the Ingress plugin:

| Route | Does |
|---|---|
| `POST /api/tunnel/hostnames?env=` body `{"hostname","upstream":{"target","port"}}` | Publishes the name through the first tunnel of the environment that can serve it (a Cloudflare tunnel whose zone contains it, or the Tailscale node it names) and answers `{hostname,status,detail}`. The same request again is answered again; a name already pointing at another upstream is a conflict (409). No tunnel can serve it: 409 `tunnel.no_provider`. |
| `GET /api/tunnel/hostnames?env=&hostname=` | `active` once the connector is running, `pending` until then, `failed` with the provider's message. 404 when the name is not published. |
| `DELETE /api/tunnel/hostnames?env=&hostname=` | Withdraws the name, only when the hostname provider created it. A name published by hand is left alone; a missing one is already released. |

A Tailscale node has three ports to give, so previews fit Cloudflare far better; a Tailscale node serves one
preview name at a time, and only its real `*.ts.net` name: a request for any other name is refused with
`tunnel.no_provider`, and the status reports the real name. The target of a request is resolved like any other,
so it must be a container the tunnel may publish, and the requesting user needs `containers.manage` for an
environment tunnel.

## CLI

```
mcharbor tunnel list   --env <env>
mcharbor tunnel create --env <env> --name edge --provider cloudflare --placement environment \
    --token-secret cf-connector --api-token-secret cf-api \
    --account-id <id> --tunnel-id <uuid> --zone-id <id> --zone-name example.com
mcharbor tunnel create --env <env> --name home --provider tailscale --placement stack --stack shop \
    --token-secret ts-authkey --node-name shop --tailnet-domain tail1234.ts.net
mcharbor tunnel expose <tunnel-id> --env <env> --hostname app.example.com --target web --port 8080
mcharbor tunnel expose <tunnel-id> --env <env> --hostname shop.tail1234.ts.net --target web --port 80 --funnel --confirm-funnel
mcharbor tunnel remove <tunnel-id> --env <env> --confirm <tunnel-id> [--force]
```

Credential flags take **vault secret names**, never values.

## Permissions

| Key | Allows | Preset |
|---|---|---|
| `tunnel.view` | List tunnels, their connector state and published services; read a hostname's status | viewer, editor, operator |
| `tunnel.manage` | Create tunnels, publish services, request and release hostnames | operator |
| `tunnel.delete` | Remove tunnels, stop publishing, clean up orphans | none |

## Limits

- Docker environments only (local or through an agent). The connector images are fetched on first use.
- Publishing is HTTP to the target. TLS to the visitor is terminated by Cloudflare or Tailscale.
- Rotating a vault secret does not reach a running connector, because the value is copied once when it starts.
  Remove the tunnel and create it again (its hostnames are withdrawn and published again by you).
