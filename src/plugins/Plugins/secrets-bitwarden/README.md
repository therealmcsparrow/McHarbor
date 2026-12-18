# secrets-bitwarden

A `secret-source` plugin for Bitwarden Secrets Manager. It signs in with a machine account's access
token and decrypts values itself (Secrets Manager encrypts client-side), using only the Go standard
library. Add a source under **Security → Secrets → External sources** with provider **Bitwarden
Secrets Manager**, then reference a secret by its ID:

```text
${secret:ext://<source-name>/<secret-id>[#value|#key|#note]}
${secret:ext://bitwarden/3f2b8f2e-1c4d-4e5f-9a8b-7c6d5e4f3a2b}
```

## Settings

| Key | Meaning |
|---|---|
| `region` | `us` (default), `eu`, or `custom` |
| `api_url`, `identity_url` | Required for `custom` (self-hosted), override the region otherwise |

The credentials secret in the McHarbor vault holds the access token exactly as Bitwarden shows it
(`0.<id>.<secret>:<key>`).

## How it reads a value

1. `POST <identity>/connect/token` (`client_credentials`, scope `api.secrets`) returns a bearer
   token and an encrypted payload.
2. The payload is opened with a key derived from the access token (HMAC-SHA256 under
   `bitwarden-accesstoken`, HKDF-SHA256 expand with `sm-access-token`) and yields the
   organization key.
3. `GET <api>/secrets/<id>` returns type-2 EncStrings (AES-256-CBC + HMAC-SHA256); the MAC is
   checked before decryption.

## Routes

`POST /api/secrets-bitwarden/get` and `POST /api/secrets-bitwarden/test`, gated on `secrets.use`,
called by the host in-process. Failures answer a fixed `secrets_bitwarden.*` code.

## Build

```bash
cd src/plugins/Plugins/secrets-bitwarden/frontend && npm install && npm run build
```
