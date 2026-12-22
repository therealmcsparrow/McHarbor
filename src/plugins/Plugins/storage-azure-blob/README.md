<!-- Copyright (c) 2026 McSparrow. All rights reserved.
McHarbor is licensed under the McHarbor License. See LICENSE for details. -->

# storage-azure-blob

Azure Blob Storage backup destination for McHarbor. Sign in with a storage account key, a SAS token, a Microsoft Entra ID service principal, a managed identity (no secret to store), or an AKS workload identity.

- Block-blob uploads streamed in 16 MiB blocks, so a large backup is never held in memory.
- Optional prefix applied to every key; paged listing; delete removes the blob and leaves its snapshots.
- Optional endpoint override for sovereign clouds, private endpoints and Azurite.
- Test separates rejected credentials, missing permissions, a missing container and an unreachable endpoint.
- Managed identity and workload identity use short-lived Entra tokens that are cached and renewed before they expire; grant the identity **Storage Blob Data Contributor** on the container.
- The account key, SAS token and client secret are secret fields and can link to a vault secret.

User documentation lives in `.documentation/plugins/storage/azure-blob/`; the developer page is `.documentation/development/plugins/storage/azure-blob.md`.

## Layout

```
storage-azure-blob/
├── plugin.yaml          manifest
├── go.mod               own module; adds azblob, azcore and azidentity here only
├── backend/             main.go, config.go, client.go, errors.go and tests
├── frontend/            config form and setup guide bundle (src/), vitest config
├── i18n/{en,nl,de,es,fr,pt}/common.json
└── icons/plugin.svg
```

## Tests

```bash
GOTOOLCHAIN=auto GOWORK=off go test ./backend/          # includes the Azurite test when Docker is available
GOTOOLCHAIN=auto GOWORK=off go test -short ./backend/   # skips the Azurite test
```

The Azurite test runs a container named `mcharbor-test-azurite` and removes it by that name afterwards.

## Build

Do not hand-build the `.so`. It must be compiled in the host module context so the ABI hash matches:

```bash
scripts/development/build-plugin.sh storage-azure-blob <catalog-url>
```

Rebuild the frontend bundle (`npm install && npm run build` in `frontend/`) after any change under `frontend/src`; the committed `storage-azure-blob.umd.cjs` is what ships.
