# Azure Blob Storage: Troubleshooting

| Symptom | Usual cause | Fix |
|---|---|---|
| `authentication failed: Azure rejected the credentials (AuthenticationFailed)` | Wrong account name, a rotated account key, or a SAS token signed for another account | Copy the current key or generate a new SAS token, and check **Storage account**. |
| `authentication failed: Azure refused the request (AuthorizationFailure)` | The credentials are wrong, or the storage account firewall blocks this host | Check the credentials, then **Networking** on the account for the host's address. |
| `authentication failed: Microsoft Entra ID rejected the service principal (AADSTS…)` | Wrong tenant, client id or secret, or the secret expired | Create a new client secret and check the three ids. The `AADSTS` code names the exact reason in Microsoft's error list. |
| `authentication failed: no token for the system-assigned identity` / `the user-assigned identity …` | McHarbor is not on an Azure resource with that identity assigned, the client ID is wrong, or the identity endpoint is blocked | Run McHarbor on an Azure VM, App Service, Container Apps or Arc host, enable or attach the identity, and check **Client ID**. A user-assigned identity must be attached to the resource. |
| `authentication failed: Microsoft Entra ID rejected the federated token (AADSTS…)` | The service account is not federated with that client, the issuer or subject does not match, or the token file is stale | Check the federated credential's issuer, namespace and service account, and the **Client ID** and **Tenant ID**. |
| `workload identity needs AZURE_FEDERATED_TOKEN_FILE` (or `AZURE_TENANT_ID`, `AZURE_CLIENT_ID`) | McHarbor is not running in a pod with the workload identity webhook, or the pod lacks the label | Label the pod `azure.workload.identity/use: "true"`, or fill **Tenant ID** and **Client ID** and leave only the token file to the webhook. |
| `managed and workload identity need an https endpoint` | The endpoint override is an `http` URL such as Azurite | Use an account key or SAS token with Azurite, or an `https` endpoint. |
| `not authorized: credentials are valid but lack permission` | The principal has no data-plane role, or the SAS lacks a right | Assign **Storage Blob Data Contributor** on the container, or regenerate the SAS with read, add, create, write, delete and list. |
| `container not found` | The container does not exist in that account | Create it, or fix **Container**. The plugin never creates it. |
| `network error: cannot reach …` | DNS, a firewall, or a wrong endpoint | Check the endpoint host, DNS and egress from the McHarbor host. |
| `the configured endpoint resolves to a refused address` | The endpoint points at a link-local or metadata address | Use the account's real endpoint, or a private address. |
| `SAS token … expired` | The `se=` date has passed | Generate a new token. |
| Delete fails with `blob has snapshots` | The blob has snapshots; the plugin does not remove them | Delete the snapshots in Azure, or enable a lifecycle rule for them. |
| Large upload fails near 800 GiB | A blob holds at most 50,000 blocks | Split the backup. |

Run **Test** on the destination after any change. It performs a full write, change and delete round trip, so a green test also proves the credentials can clean up after themselves, which is what retention needs.

## Reading a failure

The host logs the real error server-side and returns an i18n code to the browser. The test panel shows the plugin's own message, which names the failing step. For anything not obvious from the table, the container log has the rest:

```bash
docker compose logs mcharbor | grep -i storage-azure-blob
```

## Related

- [Configuration](./configuration.md): every field and what it is for
- [Azure Blob Storage](./README.md): what it is and how it works
