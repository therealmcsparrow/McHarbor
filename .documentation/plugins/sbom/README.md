# Plugin SBOMs

Every plugin release the catalog builds carries a software bill of materials (SBOM): an SPDX 2.3 JSON
document that lists the Go modules compiled into the plugin's `.so` and the npm packages behind its
interface bundle. It answers "what is inside this plugin" without unpacking it.

## What is published

For a release `<slug>-<version>` the catalog's `files/` folder holds four files:

| File | What it is |
|---|---|
| `<slug>-<version>.tar.gz` | The plugin package (unchanged). |
| `<slug>-<version>.tar.gz.sig` | Signature over the package bytes (unchanged). |
| `<slug>-<version>.tar.gz.spdx.json` | The SBOM. |
| `<slug>-<version>.tar.gz.spdx.json.sig` | Base64 ed25519 signature over the SBOM bytes, made by the same release key as the package. |

The release's row in `index.json` gains three fields, next to `checksum` and `signature`:

| Field | Meaning |
|---|---|
| `sbom_url` | The SBOM's address; always the `download_url` with `.spdx.json` appended, over https. |
| `sbom_sha256` | Hex SHA-256 of the SBOM file, written by the index script. |
| `sbom_signature` | The same base64 signature as the `.spdx.json.sig` file (64 bytes decoded). |

Hosts that do not know these fields ignore them. The catalog contract is
`src/contracts/plugincatalog/v2.yaml`.

## The SBOM names its package

The SBOM's root package, `SPDXRef-Package-<slug>`, carries the package file name and the package's SHA-256
checksum. The signed SBOM therefore says exactly which bytes it describes, and a host can check the pairing
without trusting the index. An SBOM bound to a different package is refused by the build and by the host.

## How a release is built

`scripts/development/build-plugin.sh` writes the SBOM in its build stage: it unpacks the finished package,
copies in the frontend's `package-lock.json`, and runs syft (a container image pinned by digest, see
`.references/dependencies/core/toolchain.md`) over it. `scripts/development/sbom_bind.py` then adds the package
hash. The sign stage verifies the SBOM still matches the package before it signs it, so `catalog.sh build --all`
writes an SBOM for every plugin it builds. A published release gets its SBOM at its next build; releases
published earlier have none and show no SBOM state.

The writer, `catalog_entry.py`, refuses an `sbom_url` without a signature, a signature that is not 64 bytes, and
an `sbom_url` that is not the https sibling of `download_url`. `build-plugin-catalog-index.sh` refuses a row whose
SBOM file is missing, is bound to another package, or whose `sbom_signature` differs from the `.spdx.json.sig`
next to it.

## What the Store shows

The host checks the SBOM, not your browser. For each release the catalog list carries `sbom_state`:

| State | Meaning | Store |
|---|---|---|
| `verified` | The catalog index was itself verified, the SBOM's signature is by a release key, its hash equals `sbom_sha256` and its package checksum equals the release's `checksum`. | A green shield on the plugin card. Its tooltip reads "Verified by your McHarbor host. The tarball is signed. Its SBOM has a separate signature, listed in the index." |
| `invalid` | The SBOM was fetched and failed one of those checks. | A warning shield: "Your McHarbor host could not verify this release's SBOM." |
| `pending` | The host has not finished checking. | A muted shield ("Checking"), no spinner. The Store asks again every 2 seconds, at most 5 times. |
| `unverified` | The release comes from a source whose index is not verified, such as a local or third-party catalog. | The ordinary signature icon. |
| `absent` | The release has no SBOM. | The ordinary signature icon. |

The shield changes colour over 200 ms; with a reduced-motion setting the change is instant. The list never
waits for an SBOM download: results are cached per `sbom_sha256`, at most 8 checks run at once, and each is
limited to 30 seconds. An SBOM never blocks an install or an update.

Not covered: `icons/` and `<slug>.json` in the catalog are not signed, so a swapped icon is possible and
cosmetic.

## Reading an SBOM from the CLI

`mcharbor plugin sbom <slug> [--version <v>] [--verify]` asks the host for its verdict and lists the
dependencies (package, version, package URL). Without `--version` it takes the newest stable release.
`--verify` exits 1 unless the state is `verified`, so a pipeline can gate on it. The CLI verifies nothing
itself. It needs `plugins.view` (or `plugins.manage`).

The route behind it is `GET /api/appstore/plugins/{slug}/sbom?version=<v>`. It answers 200 with the state,
including `absent` and `unverified`, and `reason` when the state is `invalid`: `hash_mismatch`, `signature`,
`tarball_mismatch` or `malformed`. If the host cannot download the SBOM it answers with the code
`err.plugin.sbom_unreadable`.

## Related

- [Catalog trust](../catalog-trust/README.md) — the signed index that makes `verified` possible.
- [Plugin catalog](./../catalog.md)
