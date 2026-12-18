<!-- Copyright (c) 2026 McSparrow. All rights reserved.
McHarbor is licensed under the McHarbor License. See LICENSE for details. -->

# addon-tunnel

Publish services through a Cloudflare Tunnel or Tailscale without opening a port. A tunnel is a managed,
labelled connector container (`cloudflared` or `tailscale`, images pinned by digest), one per environment or a
sidecar on one stack's network. Its token is a vault secret, written into the container as a file. The plugin
declares `hostname-provider`, so PR previews can take their public name from a tunnel.

User documentation: `.documentation/tunnels/README.md`.

## Layout

```
addon-tunnel/
├── plugin.yaml        # routes, permissions (tunnel.view|manage|delete), hostname-provider capability
├── migrations/        # plugin_addon_tunnel_tunnels, plugin_addon_tunnel_exposures
├── backend/
│   ├── main.go        # Plugin symbol, route table, Init
│   ├── handler.go     # parse, auth, call service, audit, respond
│   ├── service.go     # create / expose / unexpose / remove / sweep
│   ├── hostnames.go   # hostname-provider request / status / release
│   ├── cloudflare.go  # Cloudflare API client: ingress rules and CNAME records
│   ├── tailscale.go   # serve configuration and the three HTTPS ports
│   ├── spec.go        # the connector container spec (pure, testable without Docker)
│   ├── docker.go      # engine over the host's Docker pool; acts only on labelled objects
│   ├── vault.go       # secrets read as the requesting user, secrets.reveal required
│   └── cli.go         # `mcharbor tunnel list|create|expose|remove`
├── frontend/          # UMD bundle: tunnels table, create / publish / remove dialogs
└── i18n/              # `tunnel` namespace, six locales
```

## Build

The frontend bundle is committed and copied verbatim, so build it before packaging:

```bash
cd frontend && npm run build
mcharbor plugin dev validate addon-tunnel
mcharbor plugin dev build addon-tunnel
```

## Test

```bash
cd backend && GOTOOLCHAIN=auto GOWORK=off go test ./...
cd ../../../../frontend && npx vitest run --dir ../plugins/Plugins/addon-tunnel
```

The Docker engine and the Cloudflare API are faked (`httptest` for Cloudflare); no test touches a container.
