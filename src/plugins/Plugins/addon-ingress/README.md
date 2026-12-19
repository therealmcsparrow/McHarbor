# addon-ingress

Ingress and automatic TLS for McHarbor. Installs a managed Caddy container (`mcharbor-ingress`,
image `caddy:2.10.2`, pinned by digest) on a Docker environment and publishes containers under their own hostname.

- Controller: install, reload and uninstall per environment. Install is refused, naming the
  container, when another container already publishes port 80 or 443. Uninstall keeps the
  certificate volume `mcharbor-ingress-data` unless purge is chosen.
- Routes: hostname, optional path prefix, target container and port, HTTP to HTTPS redirect
  (default on), optional basic-auth (stored as a bcrypt hash, never returned) and IP allow-list.
  The Caddyfile is rendered from the routes, validated inside the container with
  `caddy validate`, and only then reloaded; a rejected config rolls the route back and the
  previous configuration keeps running.
- Certificates: ACME HTTP-01 through Caddy. Expiry is read from Caddy's certificate storage and
  shown per hostname; a certificate within 14 days of expiry raises an incident signal.
- Reports: contributes the `exposure` facet (every public hostname, target, TLS state).

Permissions: `ingress.view`, `ingress.manage`, `ingress.delete` (scope `env`).

Not in phase 1: DNS-01 and wildcard certificates, Traefik, route health probes, container-page
tab, preview hostnames for gitops.

Build: `cd frontend && npm run build`, then `mcharbor plugin dev build addon-ingress`
(Linux or the Docker build; Go plugins do not build on Windows).
