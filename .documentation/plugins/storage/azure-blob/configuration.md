# Azure Blob Storage: Configuration

Everything this plugin asks for, as the plugin itself declares it.

## Before you start

- An Azure storage account and a **private** blob container in it. The plugin does not create the container.
- Network access from the McHarbor host to the account's blob endpoint (port 443), or to the endpoint you override.
- Credentials for one of the five methods below, or a managed or workload identity with a role on the container (see [Granting access to an identity](#granting-access-to-an-identity)).

## Fields

| Field | Type | Required | Default | What it is |
|---|---|---|---|---|
| `account_name` | string | Yes | — | Name of the storage account: 3-24 lowercase letters and digits. |
| `container` | string | Yes | — | Existing blob container that receives the backups: 3-63 lowercase letters, digits and single hyphens. |
| `prefix` | string | No | — | Optional folder inside the container. Every blob key is stored under it. |
| `auth_method` | string | Yes | `account_key` | `account_key`, `sas_token`, `entra_id`, `managed_identity` or `workload_identity`. |
| `account_key` | secret | With `account_key` | — | Base64 key from the account's Access keys page. |
| `sas_token` | secret | With `sas_token` | — | SAS query string with read, write, delete and list rights and a future expiry. A leading `?` is accepted. |
| `tenant_id` | string | With `entra_id`; optional with `workload_identity` | `AZURE_TENANT_ID` | Directory (tenant) ID. A GUID. Ignored by `managed_identity`. |
| `client_id` | string | With `entra_id`; optional with `managed_identity` and `workload_identity` | `AZURE_CLIENT_ID` for workload identity | Application (client) ID of the service principal, the client ID of a user-assigned managed identity (empty selects the system-assigned one), or the federated application. A GUID. |
| `client_secret` | secret | With `entra_id` | — | Client secret. The principal needs **Storage Blob Data Contributor** on the container. |
| `authority_host` | string | No | public cloud, or `AZURE_AUTHORITY_HOST` for workload identity | Entra sign-in authority for sovereign clouds. Must be `https`. |
| `endpoint_url` | string | No | `https://<account>.blob.core.windows.net` | Blob service URL for a sovereign cloud, private endpoint or Azurite. No credentials, query string or fragment. |

A SAS token whose `se=` expiry has passed is refused before any request is sent. Entra ID needs an `https` endpoint, because Azure refuses to send a bearer token over plain http; use an account key or SAS token with Azurite. Managed and workload identity need an `https` endpoint for the same reason. Switching the method in the form clears the credentials of the other methods, including the client ID, because the same field names a different principal in each method.

## Granting access to an identity

Both identity methods are **beta**: they are not yet verified on a real Azure VM or AKS cluster, and the form says so. Run **Test connection** and a test restore before you rely on one. A managed or workload identity holds no key, so Azure decides what it may do from a role assignment. Without one, the test reports `not authorized`.

1. In the Azure portal open the storage account (or only the container), then **Access control (IAM)**, **Add**, **Add role assignment**.
2. Choose the role **Storage Blob Data Contributor**. It covers write, read, delete and list of blobs, which is everything this plugin does.
3. Under **Members** choose **Managed identity** and pick the VM, App Service or Container Apps app (system-assigned), or the user-assigned identity. For a workload identity pick the user-assigned identity, or the application, that the AKS service account is federated with.
4. Save, wait a minute or two for the assignment to propagate, then press **Test**.

Equivalent with the Azure CLI, scoped to one container:

```bash
az role assignment create \
  --assignee-object-id <principal-object-id> --assignee-principal-type ServicePrincipal \
  --role "Storage Blob Data Contributor" \
  --scope /subscriptions/<sub>/resourceGroups/<rg>/providers/Microsoft.Storage/storageAccounts/<account>/blobServices/default/containers/<container>
```

For a system-assigned identity the object ID is the resource's `principalId`. A storage account that disallows shared-key access (`allowSharedKeyAccess: false`) works with these methods and with Entra ID, but refuses an account key.

### Workload identity in AKS

Enable the OIDC issuer and workload identity on the cluster, create a federated credential for the service account McHarbor runs under, and label the pod `azure.workload.identity/use: "true"` with the service account annotated `azure.workload.identity/client-id`. The webhook then injects the environment variables the plugin reads.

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
