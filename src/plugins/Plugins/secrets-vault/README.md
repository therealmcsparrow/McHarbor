# secrets-vault

A `secret-source` plugin for HashiCorp Vault and OpenBao (KV version 2). Once installed, add a source
under **Security → Secrets → External sources** with provider **HashiCorp Vault / OpenBao**, then
reference a value in a compose or env file:

```text
${secret:ext://<source-name>/<path>#<field>}
${secret:ext://bao/app/database#password}
```

- `<path>` is the path below the KV v2 mount (`secret` by default). The plugin reads
  `/v1/<mount>/data/<path>`.
- `#<field>` picks one key of the secret. Without it, a secret with one key returns that value and
  a secret with several returns the whole map as JSON.

## Settings

| Key | Meaning |
|---|---|
| `address` | Server base address, `https://vault.example.com:8200` |
| `namespace` | Optional Vault Enterprise / OpenBao namespace (`X-Vault-Namespace`) |
| `mount` | KV v2 mount path, default `secret` |
| `auth_method` | `token` (default) or `approle` |
| `approle_mount` | AppRole auth mount, default `approle` |

The login is never a setting. The source's credentials secret in the McHarbor vault holds either the
token, or for AppRole the JSON `{"role_id": "...", "secret_id": "..."}`.

## Routes

Both are `POST` and gated on the host's `secrets.use`. The host calls them in-process; they are not
meant for browsers.

- `/api/secrets-vault/get` — body `{config, credentials, path, field}`, answers `{value}`.
- `/api/secrets-vault/test` — signs in (and looks a token up), answers `{ok: true}`.

Failures answer a fixed code (`secrets_vault.not_found`, `denied`, `timeout`, `upstream_error`,
`unreachable`, `invalid_*`) and never Vault's own error text.

## Build

```bash
cd src/plugins/Plugins/secrets-vault/frontend && npm install && npm run build
```

The UMD bundle is committed and copied verbatim by the packager; editing `frontend/src` changes
nothing until it is rebuilt.
