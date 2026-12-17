# Scans and auto-heal

17 endpoints: vulnerability scanning of images, and the per-container auto-heal preference.

| Key | Covers |
|---|---|
| `scans.view` | List scans, read one, its vulnerabilities, the summary, available scanners |
| `scans.manage` | Start a scan, delete one |
| `scans.digests.manage` | Create, change and delete scan digests (global; added to every role and preset that holds `scans.manage`) |
| `settings.manage` | Purge old scans; add, edit, test and remove scanner instances |
| `scans.view` and `settings.manage` | List scanner adapters and configured instances |
| `containers.manage` or `autoheal.view` | Read a container auto-heal preference |
| `containers.manage` or `autoheal.manage` | Set it |

## Things worth knowing first

**Scanners are plugins now.** A scanner is a configured instance row, not a global boolean:
two Clair servers are expressible, and each instance carries its own enabled flag.
`GET /api/scans/scanners` returns the instances a scan can actually be started with, plus
which one is the estate default. Starting a scan with none configured returns
`err.scan.no_scanner_configured`.

**What stayed global is what is true of any engine**: how long the host will hold a scan
open, and whether it scans automatically on install and on update. Those are the three
scanner settings in [Settings](../settings/reference.md).

**Auto-heal is applied as a Docker label, in place.** Turning it on for a container does not
recreate it. The preference state is held in memory and reflected on the label, which is why
the read endpoint is described as returning the in-memory state.

## Endpoints

| Method | Path | Permission | What it does | Parameters |
|---|---|---|---|---|
| `GET` | `/api/autoheal/preference/{id}` | `containers.manage` or `autoheal.view` | Returns the in-memory preference state for a container | `{id}` |
| `POST` | `/api/autoheal/preference/{id}` | `containers.manage` or `autoheal.manage` | Enables or disables auto-heal for a container | `{id}` |
| `DELETE` | `/api/scans` | `settings.manage` | Deletes every scan (and its vulnerabilities) older than the configured retention cutoff | `?vacuum=` |
| `GET` | `/api/scans` | `scans.view` | Returns a paginated list of scans. `?fixable=true` keeps scans with a finding that has a fixed version and recounts the severity columns over those findings; `?fixable=false` does the same for findings without one; any other value is `400` | `?fixable=` |
| `GET` | `/api/scans/digests` | `scans.digests.manage` (global) | Lists the scan digests with their schedule, next run and last result; a digest names environments and channels across the install, so `scans.view` is not enough | — |
| `GET` | `/api/scans/digests/channels` | `scans.digests.manage` (global) | Lists the enabled communication channels as `id`, `name` and `type` only, for the digest form's picker | — |
| `POST` | `/api/scans/digests` | `scans.digests.manage` (global) | Creates a scan digest. `400` with a code for a bad or never-matching cron, a schedule that runs more often than every 15 minutes anywhere in the next seven days, an unknown channel or environment, or no content section; `403` with `err.scan_digest.scope_forbidden` unless the caller has `scans.view` on every environment named, or a global `scans.view` when none is | — |
| `PUT` | `/api/scans/digests/{digestId}` | `scans.digests.manage` (global) | Replaces a scan digest; the same validation and the same `scans.view` rule as create | `{digestId}` |
| `DELETE` | `/api/scans/digests/{digestId}` | `scans.digests.manage` (global) | Deletes a scan digest | `{digestId}` |
| `POST` | `/api/scans` | `scans.manage` | Starts a new vulnerability scan | — |
| `GET` | `/api/scans/adapters` | `scans.view` and `settings.manage` | Lists the installed scanner engines | — |
| `GET` | `/api/scans/by-image` | `scans.view` | Returns scans for a specific image reference | `?image=` |
| `GET` | `/api/scans/configs` | `scans.view` and `settings.manage` | Lists every configured scanner instance with its config; secret fields come back only as a stored/not-stored flag | — |
| `POST` | `/api/scans/configs` | `settings.manage` | Adds one scanner instance | — |
| `DELETE` | `/api/scans/configs/{id}` | `settings.manage` | Removes one scanner instance; its plugin stays installed and past findings are kept | `{id}` |
| `PUT` | `/api/scans/configs/{id}` | `settings.manage` | Rewrites one scanner instance | `{id}` |
| `POST` | `/api/scans/configs/{id}/test` | `settings.manage` | Runs the scanner's self-test and returns a per-step report; a failing test is still `200` | `{id}` |
| `GET` | `/api/scans/scanners` | `scans.view` | Returns the enabled scanner instances a scan can be started with, plus which one is the estate default | — |
| `GET` | `/api/scans/summary` | `scans.view` | Returns aggregated vulnerability counts, plus `needsReview`: how many images whose latest completed scan found something at critical or high. `?fixable=true` or `false` counts only the findings that have, or lack, a fixed version | `?fixable=` |
| `DELETE` | `/api/scans/{id}` | `scans.manage` | Removes a scan and its vulnerabilities | `{id}` |
| `GET` | `/api/scans/{id}` | `scans.view` | Returns a single scan by ID | `{id}` |
| `GET` | `/api/scans/{id}/sarif` | `scans.view` in the scan's environment | Downloads the scan as a SARIF 2.1.0 document (`application/sarif+json`) shaped for GitHub code scanning: one run, one rule per vulnerability id (a `helpUri` only when it is an http or https URL), one result per finding. A result's location is the image repository without its tag or digest, with `uriBaseId` `%SRCROOT%` and `startLine` 1, plus the package as a logical location; `fixedVersion` is in its properties and `partialFingerprints` carries a hash of vulnerability id, package and repository that stays the same across uploads and retags. At most 25,000 results, the most severe first; a cut run says so in its `properties` (`truncated`, `totalFindings`, `omittedFindings`) | `{id}` |
| `GET` | `/api/scans/{id}/vulnerabilities` | `scans.view` | Returns vulnerabilities for a scan; `?fixable=true` or `false` filters on whether a fixed version exists, and the total follows | `{id}`, `?fixable=` |


## Request bodies

**`POST` `/api/autoheal/preference/{id}`**: `enabled`

**`POST` `/api/scans`**: `imageRef`, `scanner`, `environmentId`

**`POST` and `PUT` `/api/scans/digests`**: `name`, `enabled`, `environments` (empty means all), `channels` (communication channel ids), `severityFloor` (`critical`, `high`, `medium` or `low`), `includeNew`, `fixableOnly`, `includeTotals`, `includeTopImages`, `topN` (1 to 100, default 10), `sendWhenEmpty`, `cron`

**`POST` `/api/scans/configs`**: `name`, `scannerType`, `enabled`, `makeDefault`, `config`

**`PUT` `/api/scans/configs/{id}`**: `name`, `scannerType`, `enabled`, `makeDefault`, `config`

## Related

- [Images](./images.md): what gets scanned
- [Containers](./containers.md): the containers auto-heal watches
