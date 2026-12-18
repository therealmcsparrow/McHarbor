# secrets-1password

A `secret-source` plugin for 1Password. Two ways in:

- **Service account** (default). A service-account token works only through 1Password's SDK — there
  is no public REST API behind it — so this plugin depends on `github.com/1password/onepassword-sdk-go`
  in its own `go.mod`. The SDK runs 1Password's core as WebAssembly (wazero, pure Go). Every shared
  dependency stays at the host's version.
- **1Password Connect**. A self-hosted Connect server, read over its REST API with a Connect token.

Reference a field:

```text
${secret:ext://<source-name>/<vault>/<item>[/<section>][#field]}
${secret:ext://op/Production/Postgres#password}
```

Vault and item may be names or IDs. The field defaults to `password`.

## Settings

| Key | Meaning |
|---|---|
| `mode` | `service_account` (default) or `connect` |
| `connect_url` | Connect server address, required for `connect` |

The credentials secret in the McHarbor vault holds the service-account token (`ops_...`) or the
Connect access token.

## Routes

`POST /api/secrets-1password/get` and `POST /api/secrets-1password/test`, gated on `secrets.use`, called
by the host in-process. Failures answer a fixed `secrets_1password.*` code; the SDK's wording is used
only to classify a failure and never passed on.

## Build

```bash
cd src/plugins/Plugins/secrets-1password/frontend && npm install && npm run build
```
