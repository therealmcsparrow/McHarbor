<!-- Copyright (c) 2026 McSparrow. All rights reserved.
McHarbor is licensed under the McHarbor License. See LICENSE for details. -->

# comm-freshservice

Opens, notes and resolves Freshservice incident tickets from McHarbor alerts through the
Freshservice REST API v2 (`/api/v2/tickets`, API-key Basic auth), and reads ticket status back
from a Workflow Automator Trigger Webhook or by polling. Channel type `freshservice`,
permission key `channels.use_comm_freshservice`.

Operator documentation: `.documentation/plugins/communication/freshservice/`.

## Layout

- `backend/` is the Go plugin: `config.go` (validation), `http.go` (Basic auth, status
  classification, redaction), `client.go` (Open, Update, Resolve, Send), `probe.go` (Test),
  `webhook.go`, `poll.go`, `mapping.go`, `destination_guard.go`.
- `frontend/src/` is the UMD bundle: `ConfigForm.tsx`, `SetupGuide.tsx`, `fields.ts` and the
  validation hook that mirrors `config.go`.
- `i18n/<lang>/common.json` carries the `comm-freshservice` namespace in six languages.

## Build and test

```bash
cd backend && GOTOOLCHAIN=auto GOWORK=off go test ./...
cd ../frontend && npm install && npm run build
```

`npm run build` writes `frontend/comm-freshservice.umd.cjs`, which is committed and copied
verbatim into the tarball, so a source edit ships nothing until it is rebuilt.
