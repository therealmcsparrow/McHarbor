<!-- Copyright (c) 2026 McSparrow. All rights reserved.
McHarbor is licensed under the McHarbor License. See LICENSE for details. -->

# comm-topdesk

Opens, updates and closes TOPdesk incidents from McHarbor alerts through the operator-side
Incident Management API (`/tas/api/incidents`, Basic auth with an API account and its
application token), and reads status back from a TOPdesk action sequence or by polling.
Channel type `topdesk`, permission key `channels.use_comm_topdesk`.

Operator documentation: `.documentation/plugins/communication/topdesk/`.

## Layout

- `backend/` is the Go plugin: `config.go` (validation), `http.go` (auth, status
  classification, redaction), `client.go` (Open, Update, Resolve, Send), `probe.go` (Test),
  `webhook.go`, `poll.go`, `mapping.go`, `destination_guard.go`.
- `frontend/src/` is the UMD bundle: `ConfigForm.tsx`, `SetupGuide.tsx`, `fields.ts` and the
  validation hook that mirrors `config.go`.
- `i18n/<lang>/common.json` carries the `comm-topdesk` namespace in six languages.

## Build and test

```bash
cd backend && GOTOOLCHAIN=auto GOWORK=off go test ./...
cd ../frontend && npm install && npm run build
```

`npm run build` writes `frontend/comm-topdesk.umd.cjs`, which is committed and copied
verbatim into the tarball, so a source edit ships nothing until it is rebuilt.

## CLI

`mcharbor topdesk test|incidents --channel <id>` — read-only channel diagnostics, gated on
`channels.use_comm_topdesk`. The routes (`backend/routes.go`) read the channel's settings
through the host's `Comms.ChannelConfig` handle (`backend/channel_handle.go`); on an older host
they answer `topdesk.host_too_old`. Operator docs:
`.documentation/plugins/communication/topdesk/README.md`.
