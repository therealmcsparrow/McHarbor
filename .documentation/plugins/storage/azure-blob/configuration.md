# Azure Blob Storage: Configuration

Everything this plugin asks for, as the plugin itself declares it.

## Before you start

- An Azure storage account and a **private** blob container in it. The plugin does not create the container.
- Network access from the McHarbor host to the account's blob endpoint (port 443), or to the endpoint you override.
- Credentials for one of the three methods below.

## Fields

| Field | Type | Required | Default | What it is |
|---|---|---|---|---|
| `account_name` | string | Yes | — | Name of the storage account: 3-24 lowercase letters and digits. |
| `container` | string | Yes | — | Existing blob container that receives the backups: 3-63 lowercase letters, digits and single hyphens. |
| `prefix` | string | No | — | Optional folder inside the container. Every blob key is stored under it. |
| `auth_method` | string | Yes | `account_key` | `account_key`, `sas_token` or `entra_id`. |
| `account_key` | secret | With `account_key` | — | Base64 key from the account's Access keys page. |
| `sas_token` | secret | With `sas_token` | — | SAS query string with read, write, delete and list rights and a future expiry. A leading `?` is accepted. |
| `tenant_id` | string | With `entra_id` | — | Directory (tenant) ID. |
| `client_id` | string | With `entra_id` | — | Application (client) ID of the service principal. |
| `client_secret` | secret | With `entra_id` | — | Client secret. The principal needs **Storage Blob Data Contributor** on the container. |
| `authority_host` | string | No | public cloud | Entra sign-in authority for sovereign clouds. Must be `https`. |
| `endpoint_url` | string | No | `https://<account>.blob.core.windows.net` | Blob service URL for a sovereign cloud, private endpoint or Azurite. No credentials, query string or fragment. |

A SAS token whose `se=` expiry has passed is refused before any request is sent. Entra ID needs an `https` endpoint, because Azure refuses to send a bearer token over plain http; use an account key or SAS token with Azurite. Switching the method in the form clears the credentials of the other methods.

Secrets are encrypted with the host's AES-256-GCM service before they are written, and the API never returns them once saved. Editing an existing entry leaves a stored secret in place unless you replace it. Linking a secret to a vault entry keeps it current when the vault value rotates.

## Setting it up

1. Install the plugin from **App Store → Plugins**.
2. Open **Settings → Integrations → Storage** and add a destination of type **Azure Blob Storage**.
3. Fill in the fields above for the sign-in method you chose.
4. Press **Test**, then select the destination on a backup plan.

The test connects, writes a probe blob, overwrites and reads it back, then deletes it.

## Host scopes it requests

| Scope token | What it allows |
|---|---|
| `storage.adapter.register` | Register a backup-destination type with the host storage registry. |
| `audit.emit` | Write entries into the tamper-evident audit trail. |

## Related

- [Azure Blob Storage](./README.md): what it is and how it works
- [Troubleshooting](./troubleshooting.md): when a field is right and it still fails
