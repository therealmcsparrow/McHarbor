# secrets-infisical

A `secret-source` plugin for Infisical (cloud or self-hosted), signing in with a machine identity's
universal auth. Add a source under **Security → Secrets → External sources** with provider
**Infisical**, then reference a secret:

```text
${secret:ext://<source-name>/<folder...>/<SECRET_NAME>[#field]}
${secret:ext://infisical/backend/db/DB_PASSWORD}
```

The last path segment is the secret's name; the segments before it are folders below the source's
base folder. `#field` reads one key when the secret's value is a JSON object.

## Settings

| Key | Meaning |
|---|---|
| `site_url` | Default `https://app.infisical.com`; `https://eu.infisical.com` for the EU region |
| `project_id` | The project (workspace) ID — required |
| `environment` | Environment slug, `prod` — required |
| `secret_path` | Base folder, default `/` |

The credentials secret in the McHarbor vault holds `{"client_id": "...", "client_secret": "..."}`.

## Routes

`POST /api/secrets-infisical/get` and `POST /api/secrets-infisical/test`, both gated on `secrets.use`
and called by the host in-process. The plugin uses `POST /api/v1/auth/universal-auth/login` and
`GET /api/v3/secrets/raw/{name}`. Failures answer a fixed `secrets_infisical.*` code.

## Build

```bash
cd src/plugins/Plugins/secrets-infisical/frontend && npm install && npm run build
```
