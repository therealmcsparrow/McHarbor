# Image Scanners

An image-scanner plugin answers one question for McHarbor: what is known to be wrong with
this image? The host owns scan scheduling, the findings store and the severity display;
the plugin runs the scan and returns findings.

| Plugin | Scanner type | Runs | What it scans with |
|---|---|---|---|
| [Clair](./clair/README.md) | `clair` | On a server you run | Scan container images against a Clair v4 server. |
| [Grype](./grype/README.md) | `grype` | Where McHarbor runs | Scan container images for vulnerabilities with Anchore's Grype. |
| [Trivy](./trivy/README.md) | `trivy` | Where McHarbor runs | Scan container images for vulnerabilities with Aqua Security's Trivy. |

Each plugin has a folder of its own: a README, the configuration reference, a
troubleshooting table, and a developer page covering the adapter it registers and how to
build, sign and fork it.

## What they have in common

- They register through `AdapterRegistry.Scanner()` and are configured under
  **Security → Scanners**.
- Findings are stored by McHarbor, so history and comparison across scans are the host's
  job, not the scanner's.
- All three support **Test**, which checks configuration and reachability without running
  a full scan.
- Severity filtering is available in every one of them, and in every one of them it is a
  reporting decision, not a security one: hiding unfixed vulnerabilities makes a patch
  queue tidier and a risk review wrong.

## Where Trivy and Grype come from

McHarbor ships neither program, in the container image or in a native install. Each plugin fetches
its own:

- When the plugin starts and finds no `trivy` or `grype` on McHarbor's `PATH`, it downloads one
  pinned release into its own install folder, `<data>/plugins/<slug>@<version>/bin/`: Trivy
  **0.77.0**, Grype **0.124.0**, for `linux/amd64` or `linux/arm64`. That is about 50 MB per
  scanner.
- Both are McHarbor's own builds of the unmodified upstream source, published as a release of
  [McHarbor-Catalog](https://github.com/therealmcsparrow/McHarbor-Catalog/releases). The official
  binaries of these versions carry known vulnerabilities in the libraries they were built with.
- The archive is refused unless its SHA-256 matches the value pinned in the plugin, and the
  binary is moved into place only once it is complete. Nothing else in the archive is kept.
- The folder is on the data volume, so a restart or a new container downloads nothing. Uninstalling
  the plugin deletes the folder and the binary with it. A newer plugin build may pin a newer
  release; the scanner moves with the plugin.
- A binary already on `PATH` always wins.

The container image carried both programs up to 2026.12.03 build 202612232139. After an upgrade from
such a build the plugins download theirs at the first start, and scans work again within a few
minutes.

### Without internet access

Put your own copy on the `PATH`. On a native install that is `/usr/local/bin/trivy` or
`/usr/local/bin/grype`. For the container, mount the file:

```yaml
services:
  mcharbor:
    volumes:
      - ./bin/trivy:/usr/local/bin/trivy:ro
```

The archives are on the McHarbor-Catalog release above; unpack one and make the file executable. The
vulnerability database is a separate download the scanner makes itself, so an air-gapped host also
needs a mirror of that.

### While the download runs

The download needs outbound access to `github.com` (and its release storage) once per
plugin install. Until it finishes the scanner reads **Binary missing**, and its **Test** says
whether the download is still running or why it failed; the reason is also logged as
`scanner-trivy: downloading trivy failed`. After a failed download the next scan or **Test** starts a new one. Their vulnerability databases are cached under the
`mcharbor` user's home, `/var/lib/mcharbor`. Clair needs no binary; it reads **Not
configured** until it has a server URL.

## A fresh install's scanner list

A fresh install lists only the scanners whose plugin is installed. An install that never
used the built-in scanners of earlier versions no longer shows Trivy and Grype rows reading
**Plugin removed**, one of them marked as the default: those rows were carried forward by a
migration that also ran on new databases, and are removed at start-up unless the engine is
installed, the row was configured, or the old scanner settings show it was used.

## Choosing

Trivy and Grype both run where McHarbor runs and need no infrastructure, so start
with either. Clair is the one to pick when a Clair server already exists, or when several
tools should share one vulnerability database.

Running two scanners is reasonable; their feeds and matching rules differ, so their counts
will differ too. Compare each against its own history, not against the other.

## Related

- [Plugin catalog](../catalog.md): every shipped plugin in one table
- [Plugins](../README.md): the section index
