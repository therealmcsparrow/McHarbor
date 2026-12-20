<!-- Copyright (c) 2026 McSparrow. All rights reserved.
McHarbor is licensed under the McHarbor License. See LICENSE for details. -->

# comm-servicenow

Opens, notes and resolves ServiceNow incidents from McHarbor alerts through the Table API
(`/api/now/table/incident`), or sends Event Management events (`/api/global/em/jsonv2`), and
reads state back from an after-update Business Rule or by polling. Channel type `servicenow`,
permission key `channels.use_comm_servicenow`.

Operator documentation: `.documentation/plugins/communication/servicenow/`.

## Layout

- `backend/` is the Go plugin: `config.go` (validation), `http.go` (status classification,
  redaction), `auth.go` (OAuth token cache), `client.go` (Open, Update, Resolve, Send),
  `event_mode.go`, `probe.go` (Test), `webhook.go`, `poll.go`, `mapping.go`,
  `destination_guard.go`.
- `frontend/src/` is the UMD bundle: `ConfigForm.tsx`, `SetupGuide.tsx`, `fields.ts` and the
  validation hook that mirrors `config.go`.
- `i18n/<lang>/common.json` carries the `comm-servicenow` namespace in six languages.

## Build and test

```bash
cd backend && GOTOOLCHAIN=auto GOWORK=off go test ./...
cd ../frontend && npm install && npm run build
```

`npm run build` writes `frontend/comm-servicenow.umd.cjs`, which is committed and copied
verbatim into the tarball, so a source edit ships nothing until it is rebuilt.

## CLI

`mcharbor servicenow test|probe|incidents --channel <id>` — read-only channel diagnostics,
gated on `channels.use_comm_servicenow`. The routes (`backend/routes.go`) read the channel's
settings through the host's `Comms.ChannelConfig` handle (`backend/channel_handle.go`); on an
older host they answer `servicenow.host_too_old`. Operator docs:
`.documentation/plugins/communication/servicenow/README.md`.
