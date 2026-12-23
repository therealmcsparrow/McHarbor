# Azure Blob Storage: Developer

How this plugin is put together, and what to change if you fork it.

## What it registers

It implements `AdapterContributor` and registers one adapter in `RegisterAdapters`, with `EncryptedCredentials`, `SupportsListing` and `SupportsDelete` set and `OAuth` off. The client also implements `RicherStorageTester`, so the host shows the four-step test (connect, write, change, delete). It does not implement `StorageQuotaReporter`: an Azure storage account has no quota to report. Every other `Register*` method is a no-op.

## What the host calls, and when

| Call | When | What it returns |
|---|---|---|
| `Test` | You press **Test** | Nil, or one classified error |
| `TestSteps` | The host's test panel | Four steps, stopping at the first failure |
| `Upload` | A backup writes an archive | Success, or a classified error |
| `Download` | A restore reads one back | A reader that resumes after a dropped connection |
| `List` | Selective restore browses the destination | Keys relative to the prefix, every page |
| `Delete` | Retention prunes | Success (also when the blob is gone), or a classified error |

## Source layout

| File | What it holds |
|---|---|
| `backend/main.go` | The `Plugin` symbol, the adapter spec and the config schema |
| `backend/config.go` | Parsing and validation of the config map; prefix, endpoint and key handling |
| `backend/client.go` | The client: auth selection, upload, download, delete, list, test steps, the dial guard |
| `backend/errors.go` | Classification of SDK, identity and network errors into actionable messages |
| `backend/*_test.go` | Unit tests against an in-memory fake of the Blob REST API, and an Azurite integration test |

## Authentication

`auth_method` picks the client: `account_key` builds a shared-key client, `sas_token` appends the token to the container URL and sends no `Authorization` header, `entra_id` builds an `azidentity` client-secret credential from tenant, client id and secret (with `authority_host` for sovereign clouds). `managed_identity` builds an `azidentity.ManagedIdentityCredential` (`ClientID` when `client_id` is set), which reads `IDENTITY_ENDPOINT` and `IDENTITY_HEADER` itself and otherwise calls IMDS. `workload_identity` builds an `azidentity.WorkloadIdentityCredential` from `AZURE_TENANT_ID`, `AZURE_CLIENT_ID`, `AZURE_FEDERATED_TOKEN_FILE` and `AZURE_AUTHORITY_HOST`, each overridable by config except the token file. A new blob client is built per call, so rotating a secret takes effect on the next request; the two identity credentials are the exception and are cached per identity in `azureClient.creds`, because they hold the access token and azidentity renews it before expiry. Each token request is bounded to 20 seconds by `boundedCredential`, and the credentials use their own transport, not `guardedHTTPClient`, because IMDS is link-local, which that guard refuses.

## Tests

```bash
cd src/plugins/Plugins/storage-azure-blob
GOTOOLCHAIN=auto GOWORK=off go test ./backend/
```

`identity_test.go` runs the real `azidentity` credentials against httptest stand-ins for IMDS, the App Service identity endpoint and the Entra token endpoint (`clientEnv.credTransport` routes the SDK to them): the request each platform expects, user-assigned selection, token reuse and renewal, the federated assertion exchange, and that no token or identity header reaches an error. azidentity keeps a process-wide managed identity token cache, so tests that count token requests use a unique client id. The fake covers every auth method on the wire, prefix handling, chunked upload (it asserts no request carries more than one block), continuation markers, snapshot refusal on delete and each failure class. `TestAzuriteRoundTrip` starts a container named exactly `mcharbor-test-azurite` from `mcr.microsoft.com/azure-storage/azurite`, runs the same operations against it, and removes it by that name afterwards. It is skipped when Docker is missing, when the image cannot be pulled, and under `go test -short`.

## Dependencies

The plugin's own `go.mod` adds `github.com/Azure/azure-sdk-for-go/sdk/storage/azblob`, `.../azcore` and `.../azidentity`. `azblob` is pinned to v1.7.0: v1.8 pulls in `arrow-go`, `flatbuffers` and `x/exp` for query support this plugin does not use. Every package the host also links (`golang.org/x/*`, `google/uuid`, `golang-jwt/jwt/v5`) resolves to the host's version, which the plugin loader requires. Check this again after any SDK bump.

## Manifest

| Field | Value |
|---|---|
| `slug` | `storage-azure-blob` |
| `version` | 2026.12.02 |
| `mcharbor` | `>=2026.12.03` |
| `go` | `>=1.23` |
| `license` | Apache-2.0 |
| `permissions` | `storage.adapter.register`, `audit.emit` |
| `adds_permissions` | _none_ |
| `contributes.i18n_namespaces` | `storage-azure-blob` |
| `contributes.forms` | `storage_location/config_form/azure_blob`, `storage_location/setup_guide/azure_blob` |
| `migrations` | _none_ |

## Building and signing it

Build the frontend bundle once after any change under `frontend/src` (`npm install && npm run build` in `frontend/`), because the committed `storage-azure-blob.umd.cjs` is what ships. Then package and sign through the catalog scripts, which compile the `.so` in the host module context so the ABI hash matches:

```bash
scripts/development/build-plugin.sh storage-azure-blob https://raw.githubusercontent.com/therealmcsparrow/McHarbor-Catalog/main/Plugins
scripts/development/build-plugin-catalog-index.sh
```

## Forking it

1. Scaffold a new plugin with `mcharbor plugin dev new <slug>` and port the files you need; do not copy this folder.
2. Change the destination type (`azure_blob`) so it does not collide with this plugin's.
3. Update `azureConfigSchema`, then `parseConfig`, then the i18n bundles in all six locales.

## Related

- [Azure Blob Storage](../../../plugins/storage/azure-blob/README.md): what it is and how it works
- [Plugin architecture](../architecture.md): the loader, the ABI check, signing and trust
- [Developing a plugin](../developing.md): the SDK, the manifest reference and the developer loop
