# Software bill of materials (SBOM)

**Images → an image → SBOM tab** to generate and export · **Govern → SBOM search**
(`/security/sbom`) to search across the fleet

McHarbor asks an installed scanner to produce the package list of an image, stores the
document keyed by the image's **content digest**, and indexes its packages. The stored
SBOM can be downloaded as CycloneDX or SPDX JSON, and the index answers a fleet question:
*which containers run this package, optionally in a version below X.*

Permission keys on this page: `scans.view`, `scans.manage`.

## Permissions

| Key | What it unlocks |
|---|---|
| `scans.view` | See the SBOM tab and its package list, download a stored SBOM, open SBOM search. |
| `scans.manage` | Generate (or regenerate) an SBOM. **Generate** renders disabled with a tooltip naming the key without it. |

Both keys are environment-scoped. Reading and generating act on the environment selected
for the request (`?env=`). Fleet search checks `scans.view` on every active environment and
silently skips the ones you lack it on, so it never reveals that another environment exists.

## Which scanners can generate

Generation is a scanner plugin capability (`SupportsSBOM` with the `SBOMFormats` it
declares), served by whichever enabled, installed, runnable scanner supports the requested
format, the default scanner first.

| Scanner plugin | CycloneDX | SPDX |
|---|---|---|
| Trivy (`scanner-trivy`) | yes | yes |
| Grype (`scanner-grype`) | yes | no (SPDX needs Syft, which is not shipped) |

The SBOM tab asks `GET /api/scans/sbom/capability` first and disables a **Generate**
button for a format no enabled scanner supports, with the reason underneath. With no
scanner at all it reads *No enabled scanner can generate an SBOM. Install and enable Trivy
or Grype under Security → Scanners.*

## Generating

On the SBOM tab, **Generate CycloneDX** or **Generate SPDX**:

1. The image reference is resolved in the selected environment to its **image ID**, the
   digest containers report. An image absent from the environment is refused.
2. The scanner is given the image's first **repo digest** when it has one, so it reads the
   bytes that run and not whatever the tag has moved to; otherwise the reference.
3. The document is checked (at most **64 MiB**, at most **50,000 packages**) and parsed.
4. It is stored, **replacing** any earlier SBOM for the same digest and format, with the
   scanner, the image reference and the environment it came from. One SBOM per digest and
   format is kept.

The generate call is bounded by the scanner's configured timeout.

## Formats

| Format | API value | CLI `--format` | Download | Content type |
|---|---|---|---|---|
| CycloneDX JSON | `cyclonedx-json` | `cyclonedx` | `<image>.cdx.json` | `application/vnd.cyclonedx+json` |
| SPDX JSON | `spdx-json` | `spdx` | `<image>.spdx.json` | `application/spdx+json` |

The short names `cyclonedx` and `spdx` are accepted everywhere; an empty format means
CycloneDX. The download filename is the image reference with anything outside letters,
digits, `.`, `_` and `-` replaced by `_`.

## The SBOM tab

Per format it shows the stored summary (package count, size, scanner, age) or *Not
generated yet*, with a **Download** button when one exists. Below, the package table
(name, version, type, package URL) pages through the image's newest stored SBOM and has a
**Filter packages** box (case-insensitive substring on the name; up to 200 characters).
Without a stored SBOM it reads *Generate an SBOM to list the packages in this image.*

## SBOM search

**Govern → SBOM search.** Type a package name (substring, case-insensitive) and optionally
**Below version** to find everything older, for example `log4j-core` below `2.17.1`.

- Each row is a package in an image: **Package**, **Version**, **Type**, **Image**, and
  **Running in**, the containers whose image ID equals that digest, named
  `environment / container`. An image with no running container shows *Not running*.
- Only **running** containers count. The search reads every readable environment's running
  containers in parallel (eight at a time).
- A hit is shown only when its image runs in, or its SBOM was generated from, an
  environment you hold `scans.view` on.
- An environment whose containers could not be listed is named in a banner, *Containers
  could not be listed in: ...*, so a partial answer never reads as "not running anywhere".
- Results are capped at 1000 rows.
- The version comparison covers semver, Debian (including epochs), Alpine, RPM and Python
  versions: digit runs compare numerically, letter runs as text, and a trailing letter run
  (`1.0.0-rc1`) sorts before the release.
- Only images with a stored SBOM are searched. Search finds nothing for an image until
  its SBOM has been generated.

## Retention

Stored SBOMs follow the **scan retention** setting (Settings → Data retention, default 90 days; `retention_scan_days`).
Once a day a sweep deletes every SBOM, with its package rows, that has not been written for longer than
that. Generating again, or a build that pushes the image again, refreshes the age. `0` keeps SBOMs forever.
An expired SBOM makes the compliance control below warn until the image is generated again.

## Compliance control

The CIS compliance pack carries a McHarbor control, **6.3 An SBOM is stored for every running image** (see
[CIS Docker Benchmark evidence](../compliance/cis-docker-benchmark/README.md)). It warns and names the
running containers whose image ID has no stored SBOM, and reports *unknown* when the SBOM store cannot be read.
Stopped containers are not counted.

## Workflow node

The **Generate SBOM** action node (`generate-sbom`) does the same as **Generate** on the SBOM tab, from a workflow
(see [Action nodes](../workflows/nodes/actions/README.md)).

## API routes

All under `/api/scans/sbom`, scoped by `?env=` except capability and search.

| Route | Permission | Notes |
|---|---|---|
| `POST /` | `scans.manage` | Body `{ "imageRef", "format" }`. Returns the stored record (201). |
| `GET /capability` | `scans.view` | `{ formats, scanners }` currently able to generate. |
| `GET /image?image=` | `scans.view` | Digest, stored SBOMs, generator formats and scanners. |
| `GET /document?image=&format=` | `scans.view` | The document as a file download. |
| `GET /packages?image=&search=` | `scans.view` | Paginated package list (default 25, max 1000). |
| `GET /search?q=&below=` | `scans.view` | `{ hits, unreachable }`; `q` required, each filter up to 200 characters. |

## CLI

| Command | Permission | Notes |
|---|---|---|
| `mcharbor image sbom <ref\|id> [--format cyclonedx\|spdx] [--out FILE]` | `scans.view` | Writes the stored document to stdout or `--out`. Uses the selected environment (`--env`). |
| `mcharbor image sbom <ref> --generate` | `scans.manage` | Generates first (reversible, replaces the stored document), then downloads. |
| `mcharbor sbom search <package> [--below VERSION]` | `scans.view` | Table of package, version, type, image, digest and containers; `-o json` for scripts. Unreachable environments are reported on stderr. |

Downloads are capped at 64 MiB.

## Audit

Generating writes an audit entry with action `create` on entity type `sbom`, named by the
image reference, with the format, digest, package count and scanner in the details.
Downloads and searches are not audited.

## What goes wrong

| Message | Cause and fix |
|---|---|
| *No enabled scanner can generate an SBOM in that format* | Enable a scanner that supports the format (SPDX needs Trivy). |
| *The SBOM format must be cyclonedx or spdx* | Any other format value. |
| *An image reference is required* | Missing `image` or `imageRef`. |
| *That image was not found in this environment* (404) | The image is not present in the selected environment; pull it, or change environment. |
| *No SBOM has been generated for this image in that format* (404) | Generate it first. |
| *The SBOM is larger than the 64 MiB limit* | The scanner returned too much. |
| *The scanner returned an SBOM that could not be read* | Malformed document, or more than 50,000 packages. |
| *Generating the SBOM failed* | The scanner failed; the cause is under Details and in the server log. |
| *A package name is required* | Search with an empty `q`. |

## Related

- [Image builds](../builds/README.md): images built and pushed from Git
