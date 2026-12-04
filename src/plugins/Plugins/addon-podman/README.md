<!-- Copyright (c) 2026 McSparrow. All rights reserved.
McHarbor is licensed under the McHarbor License. See LICENSE for details. -->

# addon-podman

Podman pods and Kubernetes YAML on environments whose engine serves the libpod API. Operator
documentation: `.documentation/podman/pods/README.md`.

## How it reaches Podman

The plugin asks the host's docker pool (`docker.socket.read`/`write`) for the environment's SDK
client, reads only its `DaemonHost()`, and opens its own HTTP client to that address: a unix socket or
plain TCP. Every call goes to `/v4.0.0/libpod/...` after a `GET /libpod/_ping`; a 404 there means a
Docker engine and nothing else is sent. Agent environments are refused before the pool is asked,
because their SDK client reports the default local socket.

## Layout

```
backend/
  main.go          manifest, routes, menu, permissions, report adapter, Init
  libpod.go        resolver (pool -> libpod client), request helper, ping
  service.go       pods, pod actions, remove, kube play/down/generate
  handler.go       HTTP handlers, error mapping, audit
  validate.go      pod reference grammar, action set, YAML size
  model.go         wire types (own JSON and libpod's)
  reports.go       inventory facet (pods)
  cli.go           `mcharbor podman ...`
  internal/i18n    backend messages, six languages
  internal/response  envelope writer
frontend/src/      page, dialogs, hooks (UMD bundle, built with npm run build)
i18n/<lang>/podman.json
```

## Build and test

```bash
cd backend && GOTOOLCHAIN=auto GOWORK=off go test ./...
cd ../../../../frontend && npx vitest run --dir ../plugins/Plugins/addon-podman
cd ../plugins/Plugins/addon-podman/frontend && npm run build   # writes addon-podman.umd.cjs
mcharbor plugin dev validate addon-podman
```
