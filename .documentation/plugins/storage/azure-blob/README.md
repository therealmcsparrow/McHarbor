# Azure Blob Storage

Stores backup archives in an Azure Blob Storage container, using the official Azure SDK for Go (`azblob` and `azidentity`). Five ways to sign in are supported: a storage account key, a SAS token, a Microsoft Entra ID service principal, a managed identity, and an AKS workload identity. The last two store no secret at all.

- **Slug** `storage-azure-blob`, **version** 2026.12.02, **destination type** `azure_blob`
- **Host range** `>=2026.12.01`
- **Where it appears** Settings → Integrations → Storage, and in the destination picker on a backup plan
- **Gated by** the host storage screen: `settings.view` or `storage_locations.view` to read, `settings.manage` or `storage_locations.manage` to change. This plugin declares no permission keys of its own

## How it works

- **Block blobs, streamed.** An upload is cut into 16 MiB blocks, up to four in flight, and committed with one block list. A backup larger than memory is never held whole, and a single blob can reach roughly 800 GiB. An input smaller than one block goes up in a single request.
- **Prefix.** The optional **Prefix** is put in front of every key, for upload, download, delete and list. A listing returns keys relative to it and never shows anything outside it. A key containing `..` is refused.
- **List** follows Azure's continuation markers until the container is exhausted.
- **Delete** removes the blob only. Azure refuses to delete a blob that still has snapshots, and the plugin reports that instead of removing them. Deleting a blob that is already gone succeeds.
- **Endpoint override** points the plugin at a sovereign cloud (`https://<account>.blob.core.usgovcloudapi.net`), a private endpoint, or Azurite (`http://127.0.0.1:10000/devstoreaccount1`). Addresses that are never a storage service (link-local, which covers cloud metadata services, unspecified and multicast) are refused at connection time. Loopback and private ranges are allowed.
- **Entra ID in a sovereign cloud** also needs **Entra authority host**, for example `https://login.microsoftonline.us/`.
- **Managed identity (beta)** asks the platform for a token instead of holding a secret. It tries, in this order, the App Service and Container Apps identity endpoint (`IDENTITY_ENDPOINT` and `IDENTITY_HEADER`) and then the Azure instance metadata service. Leave **Client ID** empty for the system-assigned identity, or enter the client ID of a user-assigned one. McHarbor must run on an Azure VM, App Service, Container Apps or Arc host that has the identity assigned; anywhere else the test fails with a sign-in error after at most 20 seconds.
- **Workload identity (beta)** is for McHarbor running in an AKS pod whose service account is federated with an Entra application or user-assigned identity. The pod gets `AZURE_CLIENT_ID`, `AZURE_TENANT_ID`, `AZURE_AUTHORITY_HOST` and `AZURE_FEDERATED_TOKEN_FILE` from the workload identity webhook; the plugin exchanges the token in that file for an Entra token. **Tenant ID** and **Client ID** are optional and override the injected values; the token file path is only ever read from the environment.
- **Tokens** for both identity methods are cached per identity and renewed shortly before they expire, so a backup does not call the identity service on every request. Both need an `https` endpoint (Azure refuses to send a bearer token over http), so they do not work with Azurite.
- **Test** distinguishes four failures: rejected credentials, credentials that lack permission, a container that does not exist, and an endpoint that cannot be reached. Secrets are removed from every message.
- **Not supported:** Azure Files, and a storage quota bar (an Azure account has no quota to show).

## Capabilities it advertises

| Capability | Set | Meaning |
|---|---|---|
| `EncryptedCredentials` | Yes | Credentials are handed to the plugin decrypted and stored re-encrypted by the host. |
| `SupportsListing` | Yes | The host can list what is already at the destination, which is what selective restore browses. |
| `SupportsDelete` | Yes | Retention can delete old archives at the destination instead of only locally. |

The account key, the SAS token and the client secret are declared as secret fields (managed and workload identity have none), so each can be linked to a vault secret instead of typed in.

## In this folder

| Page | What it covers |
|---|---|
| [Configuration](./configuration.md) | Prerequisites, every field, and the setup order |
| [Troubleshooting](./troubleshooting.md) | Symptoms, causes and fixes |
| [Developer](../../../development/plugins/storage/azure-blob.md) | The adapter it registers, its Go layout, and how to build, sign and fork it |

## Related

- [Storage destinations](../README.md): the family, and what the host does with it
- [Plugin catalog](../../catalog.md): every shipped plugin
