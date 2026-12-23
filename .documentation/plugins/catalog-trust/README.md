# Catalog trust

A McHarbor host installs and repairs plugins from the official plugin catalog
(`https://raw.githubusercontent.com/therealmcsparrow/McHarbor-Catalog/main/Plugins`). Catalog
trust is how the host checks that the copy it fetched is the one the publisher signed, that it is
current, and that nobody is handing it an older copy to roll plugins back.

Every tarball was already signed. Catalog trust adds signatures over the catalog index itself: the
list of versions, download URLs, checksums and tarball signatures a host acts on.

## What is published

| File | Signed by | What it says |
|---|---|---|
| `root/1.json`, `root/2.json`, … | the **root** key (kept offline) | Which keys hold the `root`, `release` and `timestamp` roles. Every version is kept; hosts walk them in order |
| `snapshot.json` | the **release** key | "`index.json` version V has exactly this sha256 and length" |
| `timestamp.json` | the **timestamp** key | "snapshot version V with this hash is current until <expiry>" (30 days) |
| `index.json` | (covered by the snapshot) | Unchanged shape: every plugin, version, `download_url`, `checksum` and tarball `signature` |
| `files/<slug>-<v>.tar.gz` + `.sig` | the release key | Unchanged |

Each metadata file is a DSSE envelope (`payloadType`, base64 `payload`, `signatures[]` with a `keyid`
and an ed25519 `sig`). The exact format is the contract in `src/contracts/catalogtrust/v1.yaml`.

Not covered: `icons/` and the per-plugin `<slug>.json` files. Hosts never read `<slug>.json`
remotely, and a swapped icon is cosmetic.

## The three keys

- **Release key**: the existing plugin signing key. It signs tarballs, SBOMs and `snapshot.json`,
  so it alone decides what a plugin release *contains*.
- **Timestamp key**: signs `timestamp.json` only. It cannot make a host accept an index the release
  key did not sign, nor an index version below one the host already accepted. The most a stolen
  timestamp key can do is keep a host on what it already has until the timestamp expires.
- **Root key**: signs `root/<n>.json` only. It is kept on offline media and is never in CI. No
  command has a default path for it.

## How a host checks the catalog

On every catalog read (the Plugin Store, an install, an update, the reconciler) the host:

1. Starts from its newest root: the one it last accepted, or the root baked into its build when
   that one's version is at least as high.
2. Walks `root/<n+1>.json` until there is none (at most 16 per read). Each new root must be signed
   by the previous root's `root` keys **and** its own.
3. Verifies `timestamp.json` with a `timestamp` key and refuses a timestamp version below the last
   one it accepted.
4. Verifies `snapshot.json` with a `release` key; the snapshot must be the exact version, hash and
   length the timestamp names, and its `root_version` (the root it was signed under) may be neither
   newer than the host's newest root nor newer than the timestamp's `root_version`.
5. Refuses an index version below the last one it accepted (or below the build's floor, on first
   boot), and an equal version with different contents.
6. Refuses an expired timestamp.
7. Checks `index.json`'s length and sha256 against the snapshot, then stores the root, both
   versions, the expiry and the index bytes in one write (`plugin_catalog_trust`).

An install from that index then requires the row's signed `checksum` and a tarball signature from a
`release` key in the trust list. The checksum and signature in the install request are ignored for
such a URL.

Only the source whose index URL is the catalog the root names is checked this way. Other catalog
sources, `file://` sources and a URL pasted into the install dialog keep the tarball check against
`MCHARBOR_PLUGIN_TRUST_KEYS` and are reported as `unverified`.

## When the host refuses

A refusal never touches installed plugins: they keep running. The host serves the last copy it
accepted while that copy's timestamp is still valid under the current root, and reports why. With no
usable copy the official source lists nothing, and the reconciler keeps every installed build
(`plugins: catalog refused; reconcile keeps every installed build`).

| Reason | Code | What it means |
|---|---|---|
| `expired` | `err.plugin.catalog_expired` | The timestamp (or the root) is past its expiry. The publisher has not refreshed it, or this host's clock is wrong |
| `replayed` | `err.plugin.catalog_replayed` | The host was offered an older index or timestamp than one it accepted. Nothing to fix; it keeps the newer copy |
| `untrusted_key` | `err.plugin.catalog_untrusted_key` | A signature is from no key the trust list holds for that role. After an announced key change, update McHarbor; otherwise report it |
| `trust_unreadable` | `err.plugin.catalog_trust_unreadable` | The baked or stored root, or a published root, could not be read. Updating McHarbor restores the baked trust list |
| `metadata_missing` | `err.plugin.catalog_metadata_missing` | `timestamp.json` or `snapshot.json` is absent although signed metadata is required |
| `index_mismatch` | `err.plugin.catalog_index_mismatch` | The index, snapshot and timestamp do not agree, usually because a publish is in progress |

Each message exists in all six languages. It is shown:

- in the Plugin Store banner, under the refused source's name;
- by `mcharbor plugin catalog trust` (see the [CLI page](../../cli/README.md));
- by `GET /api/appstore/plugins/catalog/trust`, gated by `plugins.view` (or `plugins.manage`). Per
  source it returns `state` (`verified`, `stored_copy`, `refused`, `unverified`), `reason`, `code`,
  `message`, `root_version`, `index_version`, `timestamp_version`, `expires`, `accepted_at` and
  `using_stored_copy`. Every caller gets each source's `name` and `state`; `url` is filled only for a
  caller who also holds `settings.view`, the key the catalog sources settings already require, and is
  empty for everyone else;
- in the server log as `plugins: catalog refused` with `source`, `reason`, `code`, `served`,
  `accepted` and `expires`, at warn level when a stored copy is served and error level when nothing is.

### A stored row that does not read

A corrupt `plugin_catalog_trust` row is never silently replaced by the baked root, because that is
also what an attacker with database access would want. The host reports `trust_unreadable` until an
administrator deletes the row (`DELETE FROM plugin_catalog_trust WHERE source_url = '<url>'`). The
next read then starts again from the baked root and floor.

Restoring an older database backup moves the stored versions back to the backup's state, but never
below the build's floor.

## Rollout: when a host requires signed metadata

The host build carries `src/backend/modules/appstore/plugins/trust/`: a `floor` file (one integer)
and, once pinned, a `root.json`. `catalog.sh pin` writes both from the published catalog.

| Build carries | Host behaviour |
|---|---|
| no `root.json`, `floor` 0 (a dev build, and every build until the first pin) | No source is verified; the catalog reads exactly as before |
| `root.json`, `floor` 0 | Ratchet: an unsigned catalog is accepted until the first signed copy is accepted, then signed metadata is required forever on that host |
| `root.json`, `floor` > 0 (a pinned release) | Signed metadata is required from first boot, and no index version below the floor is accepted |
| `floor` > 0 without `root.json`, or a `root.json` that does not read | The official catalog is refused (`trust_unreadable`); installed plugins keep running |

Older hosts ignore `snapshot.json`, `timestamp.json` and `root/`, so publishing them changes nothing
for a host that predates catalog trust.

## Publisher tasks

All from `scripts/development/catalog.sh`; see `.claude/rules/plugin-catalog-publishing.md`.

| Task | Command |
|---|---|
| Start from the published catalog | `catalog.sh seed` (metadata, `<slug>.json` files and every listed tarball) |
| Build and sign | `catalog.sh build … --timestamp-key <path>` (or `catalog.sh index --rebuilt "<slug>…" --timestamp-key <path>`) |
| Extend the expiry without changing the index | `catalog.sh refresh --timestamp-key <path>`, then publish `timestamp.json` alone |
| Check the expiry | `catalog.sh status` (warns under 10 days) |
| Pin a host release to the published trust list | `catalog.sh pin` (the first pin: `catalog.sh pin --root-pubkey <pem>`) |
| Write the next root | `catalog.sh root --root-key <path> [--root-key <path>] --root-pub … --release-pub … --timestamp-pub …` |

### What is checked before anything is signed

The release key would sign whatever `index.json` holds, so `index`, `build` and `refresh` first run
`pluginsigner -guard-publish` over the seeded directory and refuse to sign when:

- the seeded `snapshot.json` does not verify from the trust anchor: the root pinned in
  `src/backend/modules/appstore/plugins/trust/root.json`, or, before the first pin, the offline
  root public key passed as `--root-pubkey <pem>` (`MCHARBOR_CATALOG_ROOT_PUBKEY`). A downloaded
  `root/1.json` is never trusted on its own, and with no anchor nothing is signed;
- the seeded `index.json` is not the one that snapshot signed, the snapshot is below the pinned
  floor, or the published `timestamp.json` names a newer snapshot;
- an entry the run did not build (`--rebuilt`; `build` passes the plugins it built) differs from
  the signed index, including a tarball swapped under an unchanged row, or an entry is dropped;
- a rebuilt row is below a signed version of that plugin, or its tarball does not match its
  `checksum` or carries no signature from a `release` key.

A refusal leaves `index.json` as the seeded copy. The very first signed index has no earlier
snapshot to compare against and needs `--first-signed-publish`. In CI the anchor is the pinned
root, or the repository variable `CATALOG_ROOT_PUBKEY_PEM` until one is pinned; the Catalog
workflow runs the same check right after it seeds.

`catalog.sh pin` walks the root chain from the root already pinned (the first pin needs
`--root-pubkey`) and never lowers the floor. The Release workflow fails when no root is pinned,
unless the `allow_unpinned` input or the `CATALOG_ALLOW_UNPINNED` repository variable is set for a
deliberately unverified build.

In CI the timestamp is signed **before** anything is published. The **Catalog** and **Prerelease**
workflows sign the plugins and `snapshot.json` in the `plugin-signing` environment, hand
`index.json`, `snapshot.json`, `timestamp.json` and `root/` to a job in the `catalog-timestamp`
environment, and then push the index and its timestamp in one commit. Hosts therefore never see an
index without a matching timestamp, however long an approval takes. The publish job stops when the
index that was stamped is not the index it is about to publish.

The scheduled **Catalog refresh** workflow (`.github/workflows/catalog-refresh.yml`) only extends the
expiry: it re-signs `timestamp.json` weekly and on demand, and pushes that file alone. It needs
`CATALOG_TIMESTAMP_KEY` and `CATALOG_DEPLOY_KEY`, an SSH deploy key with write access to the catalog
repository, in the `catalog-timestamp` environment. All three workflows sign through
`scripts/release/sign-catalog-timestamp.sh`.

### Rotating a key

- **Release key**: publish a root listing the old and the new key under `release`, switch signing
  to the new key, and once no host older than that root remains, publish a root without the old key.
  A host that accepts the new root stops trusting the old key; if the old key signed the index it
  holds, that index stops counting, so a stolen key cannot pin a host to a forged high version.
- **Timestamp key**: publish a root with the new key under `timestamp`, then sign the next timestamp
  with it. The release key and the index are unaffected.
- **Root key**: the next root lists the new root key and is signed by the old **and** the new one
  (`--root-key` twice).

Every rotation is a new `root/<n>.json` signed with the offline root key, followed by `catalog.sh
index` or `refresh`, publication, and `catalog.sh pin` before the next host release.
