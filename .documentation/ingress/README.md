# Ingress and TLS

Publishes containers under their own hostname with automatic HTTPS. The plugin installs a managed
Caddy reverse proxy on a Docker environment, then maps hostnames to containers, with HTTP to HTTPS
redirects, basic-auth, IP allow-lists and certificate expiry for certificates issued by Let's Encrypt
(ACME HTTP-01).

- **Slug** `addon-ingress`, **version** 2026.12.01
- **Host range** `>=2026.12.01`
- **Where it appears** a top-level sidebar entry, **Ingress**, at `/plugins/addon-ingress`; the page is titled **Ingress and TLS**
- **Gated by** `ingress.view`, `ingress.manage` and `ingress.delete`
- **Scope** every route is per environment: pass `?env=<environmentId>`

It is an add-on in how it is built (own routes, page and tables), but unlike the add-ons listed in the index it is not
a product area of its own, so this is its whole section.

## Before you install

- The environment must be a Docker environment McHarbor can reach, local or through an agent.
- Ports **80 and 443 must be free on that host.** The controller publishes `80/tcp`, `443/tcp` and
  `443/udp`. Install is refused when another running container already publishes 80 or 443, and the
  refusal names each holder, for example "ports 80/443 are already published by: web (port 80)".
- A hostname's DNS record must already point at the host. Certificates are issued by HTTP-01, so port 80
  must be reachable from the internet, and nothing here issues wildcard certificates.
- The controller image is `caddy:2`, pulled on first install (five-minute limit).

## The controller

One controller per environment, a container named `mcharbor-ingress`.

| Item | Value |
|---|---|
| Container | `mcharbor-ingress`, label `mcharbor.ingress.managed=true`, restart policy `unless-stopped` |
| Network | `mcharbor-ingress` (bridge). Every route target is joined to it, so Caddy resolves targets by container name |
| Volumes | `mcharbor-ingress-config` (`/etc/caddy`), `mcharbor-ingress-data` (`/data`, the certificates) and `mcharbor-ingress-autosave` (`/config`) |
| Image | `caddy:2` |

**Install controller** asks for an optional **ACME email** ("Let's Encrypt uses this address for expiry and account
notices. Optional."). A malformed address is refused with `ingress.invalid_email`. Installing again on an
environment that has one answers `ingress.already_installed` (409).

**Reload** re-applies the stored routes, joining targets to the network again; it needs the controller
(`ingress.not_installed`, 409, otherwise).

**Uninstall** removes the container and the config and autosave volumes. **Also delete the certificate
storage (certificates are issued again on reinstall)** also removes `mcharbor-ingress-data`; without it the
certificates survive, so a reinstall does not re-issue them. Routes stay stored and are served again once the
controller is reinstalled.

The page shows the state (**Not installed**, **Running**, **Stopped**; the API also reports `missing`
when the container has been removed behind the plugin's back), the image and network, the route count, and
the last apply error under **Controller error**.

## Routes

A route maps a hostname (and optionally a path prefix) to a target container and port.

| Field | Key | Rules |
|---|---|---|
| Hostname | `host` | Lower-case dotted DNS name, last label alphabetic, at most 253 characters. No wildcard, IP or port. Stored lower-cased |
| Path prefix (optional) | `pathPrefix` | Empty or `/` followed by up to 199 of `A-Za-z0-9._~/-`; no `..` or `//` |
| Strip the prefix before proxying | `stripPrefix` | Renders `handle_path` instead of `handle` |
| Target container | `target` | A container or service name (`[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}`) |
| Port | `port` | 1 to 65535: the port inside the target |
| Redirect HTTP to HTTPS | `redirectHttps` | Default on. A hostname serves plain HTTP as well when none of its routes redirects |
| Basic-auth user / password | `authUser`, `password` | User `[A-Za-z0-9._-]{1,64}`; password at least 8 characters, stored as a bcrypt hash and never returned (`hasAuth` says one is set). Leave the password empty on edit to keep it; **Remove basic-auth** (`clearAuth`) drops both |
| Allowed IP addresses (optional) | `allowIps` | One address or CIDR range per line; other clients receive 403 |

`(hostname, path prefix)` is unique per environment; a second route for the same pair is `ingress.route_exists` (409).
Longer prefixes are matched first.

The proxy configuration is rendered from the stored routes, **validated inside the controller with
`caddy validate`, and only then reloaded**. If validation or the reload fails, the route change is rolled
back (the row is removed on create and restored on update) and the previous configuration keeps running;
nothing is half applied. A route that was stored while the controller was not installed is applied at install.

Each route carries `lastError`: when a target container does not exist or cannot join the ingress network,
the route is saved and shows the cause ("inspecting target web: ...") instead of the request failing.

## Certificates

Certificates are issued by Caddy through ACME HTTP-01. Expiry is read from the controller's
certificate storage and shown per route under **Certificate**: **No certificate**, **Valid**, or "Expires
\<date\> (\<days\> days)". `GET /api/ingress/certificates` lists the stored certificate of each route hostname
with its issuer, `notBefore`, `notAfter` and `daysLeft`; when a hostname has several, the one expiring last is shown.

A certificate within **14 days** of expiry raises the incident signal `certificate_expiring` ("Certificate
expires within 14 days") on subject type "Ingress certificate"; it settles when the certificate is renewed
beyond the window or its route is gone. See [Incident sources](../plugins/incident-sources/README.md).

## Links in the launcher

The plugin declares a `service-link-source` capability on `GET /api/ingress/links?env=` (gated by `ingress.view`). Each route of the environment appears as `https://<host><path prefix>` in the My apps widget, the Ctrl+K Apps group and `mcharbor links list`, under the group label "Ingress hostnames". See [Service link source](../development/contracts/capabilities.md#service-link-source).

## Hostnames for status pages

The plugin declares the `hostname-provider` capability, with its three routes at `/api/ingress/hostnames`
(request, status and release). That is what lets a [status page](../status-pages/README.md) answer on your own
domain: the host asks whichever installed plugin declares it, and never names this one.

- Ingress must be **installed on the environment McHarbor itself runs on**, and McHarbor must be running in a container
  there, because the route proxies the hostname to McHarbor's own container and port. Otherwise the request fails with
  "McHarbor does not run in a container on a reachable environment" or `ingress.not_installed`.
- The request creates a plain route (no path prefix) for the hostname, with HTTPS redirect on. A request for a hostname that already
  routes to the same target is answered again without change; one routed elsewhere is `ingress.route_exists`
  (409) and is never overwritten.
- State is reported as `pending` (no valid certificate stored yet), `active` (a stored certificate with days left)
  or `failed` (the route has an error, shown as the detail). Point the hostname's DNS at the host first.
- A route made for a hostname carries an ownership marker (`managedBy`, set to `hostname-provider`; the routes API never
  accepts it). A release removes only a plain route with that marker. A route you created by hand, with or without
  basic-auth or an allow-list, has no marker and is left alone; releasing a hostname with no route succeeds. Routes
  that the provider created before the marker existed have none and stay until you delete them.
- The calls run as the operator editing the page, so that operator also needs `ingress.manage` on that environment, as well as
  `status_pages.manage`.

## Permissions

| Key | Scope | Presets | What it allows |
|---|---|---|---|
| `ingress.view` | env | viewer, editor, operator | View the controller, routes, certificates and hostnames |
| `ingress.manage` | env | operator | Install the controller; create, change and reload routes; request or release a hostname |
| `ingress.delete` | env | none | Delete routes and remove the controller |

Controls are disabled, with the key named, when the key is missing.

## Routes it serves

| Route | Key | Audit action (severity) |
|---|---|---|
| `GET /api/ingress/controller` | `ingress.view` | |
| `POST /api/ingress/controller` | `ingress.manage` | `plugin.ingress.controller.installed` (warning) |
| `DELETE /api/ingress/controller` (`?purge=true`) | `ingress.delete` | `plugin.ingress.controller.removed` (warning) |
| `POST /api/ingress/controller/reload` | `ingress.manage` | `plugin.ingress.controller.reloaded` |
| `GET /api/ingress/routes` | `ingress.view` | |
| `POST /api/ingress/routes` | `ingress.manage` | `plugin.ingress.route.created` |
| `PUT /api/ingress/routes/{id}` | `ingress.manage` | `plugin.ingress.route.updated` |
| `DELETE /api/ingress/routes/{id}` | `ingress.delete` | `plugin.ingress.route.deleted` (warning) |
| `GET /api/ingress/certificates` | `ingress.view` | |
| `POST /api/ingress/hostnames` | `ingress.manage` | `plugin.ingress.hostname.requested` (warning) |
| `GET /api/ingress/hostnames` (`?hostname=`) | `ingress.view` | |
| `DELETE /api/ingress/hostnames` (`?hostname=`) | `ingress.manage` | `plugin.ingress.hostname.released` (warning) |

All take `?env=`; without it the answer is 400 `ingress.environment_required`. Route changes also record the
hostname and path as the audited entity name; passwords and hashes are never part of an audit row.

## Errors

| Code | Status | Meaning |
|---|---|---|
| `ingress.port_in_use` | 409 | Port 80 or 443 is published by another container; the cause names it |
| `ingress.already_installed` / `ingress.not_installed` | 409 | The controller already exists, or does not |
| `ingress.route_exists` | 409 | The hostname and path are already routed |
| `ingress.config_rejected` | 422 | Caddy rejected the generated configuration; the previous one still runs. The cause carries Caddy's message |
| `ingress.config_rejected` | 502 | The reload failed and the previous configuration was restored |
| `ingress.docker_unavailable` | 502 | The environment's Docker could not be reached |
| `ingress.invalid_host`, `invalid_path`, `invalid_target`, `invalid_port`, `invalid_auth_user`, `weak_password`, `invalid_ip`, `invalid_email` | 400 | A field failed the rules above |
| `ingress.route_not_found` | 404 | No such route in this environment |
| `ingress.install_failed`, `uninstall_failed`, `apply_failed`, `list_failed`, `save_failed`, `delete_failed` | 500 | Anything else; the redacted cause and the request id accompany it |

## Reports

The plugin contributes the **Exposure** facet: every route is a row (public, port 443, the target as owner, via "ingress (TLS
until \<date\>)" or "ingress (no certificate yet)"). The caller's own `ingress.view` on the environment is checked again
before rows are returned; a caller without it sees the source as "not permitted". See [Report facets](../reporting/facets/README.md).

## Command line

The plugin adds an `ingress` command group. Every command takes `--env` and calls the route with the same permission key.

| Command | Route | Permission |
|---|---|---|
| `mcharbor ingress route list` | `GET /api/ingress/routes` | `ingress.view` |
| `mcharbor ingress route add --host H --target C --port P` | `POST /api/ingress/routes` | `ingress.manage` |
| `mcharbor ingress route rm <id>` | `DELETE /api/ingress/routes/{id}` | `ingress.delete` |
| `mcharbor ingress cert list` | `GET /api/ingress/certificates` | `ingress.view` |
| `mcharbor ingress controller status` | `GET /api/ingress/controller` | `ingress.view` |
| `mcharbor ingress controller reload` | `POST /api/ingress/controller/reload` | `ingress.manage` |

`route add` also takes `--path-prefix`, `--strip-prefix`, `--redirect-https` and `--auth-user`; the basic-auth password and the IP
allow-list go in a `--data` file so they stay out of shell history. `route rm` asks for confirmation (`--yes` skips it). There is
no `cert renew`: Caddy renews on its own and the plugin declares no renew route. Installing and removing the controller, updating a
route and the hostname routes have no command yet.

## Not covered

DNS-01 and wildcard certificates, other proxies than Caddy, route health probes, a container-page tab, and preview hostnames
for GitOps.

## Related

- [Status pages](../status-pages/README.md): serving a page on your own domain
- [Reverse proxy](../getting-started/deployment/reverse-proxy.md): fronting McHarbor itself
- [Report facets](../reporting/facets/README.md)
- [Plugin catalog](../plugins/catalog.md)
