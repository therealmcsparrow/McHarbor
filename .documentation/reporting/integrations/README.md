# Reporting: integration sources

Seven sources let the built-in reports describe features that are not platform workloads: image
builds, SBOMs, Git write-back, configuration-as-code applies, maintenance windows, status pages and
stack backups to Git. Each one adds a section to the report types below and is offered to the ad-hoc
studio. Four more [operations sources](#operations-sources-ad-hoc-and-facets) (debug shell leftovers,
container update history, pull-request previews and GitOps promotions) have no report section of their
own: they are offered to the ad-hoc studio, and update history also feeds a protection facet line. They are collected the same way every other host source is, and obey the same rule: a
report never shows a user more than that feature's own page would.

## Sources and the sections they feed

| Source key | What it reads | Report type | Section it prints |
|---|---|---|---|
| `int_build_runs` | Each [image build](../../builds/README.md) definition's runs inside the period | `change-delivery` (Change & Delivery) | **Image builds** |
| `int_image_sbom` | Whether each image has an SBOM, and its package count | `image-supply-chain` (Image & Supply Chain) | **Software bill of materials** |
| `int_stack_writeback` | Each Git-linked stack's write-back mode and last write-back | `drift-enforcement` (Configuration Drift & Enforcement) | **Git write-back** |
| `int_config_sync_runs` | Configuration-as-code applies inside the period | `drift-enforcement` | **Configuration-as-code runs** |
| `int_maintenance` | Maintenance windows overlapping the period | `availability-slo` (Availability & Service Levels) | **Maintenance windows** |
| `int_status_pages` | Each status page's components, state and uptime | `availability-slo` | **Status page uptime** |
| `int_availability` | Each container's, environment's and plugin subject's current state and its 24 h, 7 d and 30 d availability | `availability-slo` | **Measured availability** |
| `int_stack_git_backups` | Each stack backup plan and its runs inside the period | `backup-recovery` (Backup & Recovery) | **Stack configuration backups to Git** |

The sections are appended after the type's own sections. A source that did not answer prints **no
section at all** rather than a zero, and the Methodology annex lists it with the reason. The sources
also appear in the ad-hoc studio's source list, where the studio's AI or the author can select them;
the fields below are the only ones it can project.

### Image builds (`int_build_runs`)

Reads `GET /api/builds`, then `GET /api/builds/{id}/runs` for each definition. Columns: definition,
result, trigger, commit (12 characters), image tags pushed, who started it, when. Two figures: **Builds**
and **Failed** (target 0). A result of `succeeded`, `success` or `completed` shows as good, and `failed`
or `error` as bad. With no run in the period the section says "No image build ran in this period."
Fields: `definition`, `status`, `trigger`, `ref`, `commit`, `images`, `digest`, `started_by`,
`started_at`, `finished_at`, `sbom_id`, `sbom_status` (`generated`, `failed` or `none`), `spdx_id`, `spdx_status` (same three values, for the SPDX 2.3 document) and `redeploys`
(one line per stack, such as `web: skipped (creator_unavailable)`). The error text of a failed SBOM or
redeploy is never copied into the row; it stays in the run log. Environment-scoped.

### Software bill of materials (`int_image_sbom`)

Reads `GET /api/images`, then `GET /api/scans/sbom/image?image=` for each image. It states **coverage of the
SBOM, not vulnerabilities**: **Images with an SBOM** (for example "7 of 9"; good from 95 percent, warning
from 60) and **Packages recorded**. When an image has several documents (CycloneDX and SPDX) the one with the most
packages is used, so an image is counted once. An image with none is a row marked "none", not an unavailable item.
The section is left out when there are no images. See [SBOM](../../sbom/README.md). Fields: `image`, `sbom_present`, `format`, `scanner`, `packages`,
`generated_at`. Environment-scoped.

### Git write-back (`int_stack_writeback`)

Reads `GET /api/stacks`, then `GET /api/gitops/stacks/{name}/source` for each. Columns: stack, mode, branch, last
write-back, commit, by. See [Write-back](../../gitops/writeback/README.md). A stack with no Git source is simply not
listed; with none linked the section reads "No stack is linked to a Git repository." Fields: `stack`, `mode`, `branch`,
`last_commit_at`, `last_commit`, `pushed_branch`, `pull_request`, `updated_by`. Environment-scoped.

### Configuration-as-code runs (`int_config_sync_runs`)

Reads the run history the host records on every apply, `GET /api/config-sync/runs?mode=apply`, up to 500 rows, limited to the period
by the run's start time. **Applied** is created plus changed plus deleted; skipped, failed and the prune flag are the run's own counts,
and the result is the run's status (`success`, `failed`, `refused` or `error`). Figures: **Applies** and **Failed resources** (target 0). With no apply the section reads "No configuration bundle was applied
in this period." Fields: `actor`, `result`, `created`, `changed`, `deleted`, `applied`, `skipped`, `failed`, `prune`, `at`.

### Maintenance windows (`int_maintenance`)

Reads `GET /api/maintenance/history` (500 rows). A window belongs to the period when it **overlaps** it, not only when it began inside it,
because a window opened the evening before still took the host down. Columns: environment, started, duration ("open" while
running), source, reason, machines or containers moved, failed. Figures: **Windows**, **Time in maintenance** and **Drain failures**
(target 0). The section explains downtime that is not an incident; see [Maintenance](../../maintenance/README.md). Fields: `environment`,
`started_at`, `ended_at`, `duration_minutes`, `reason`, `started_by`, `ended_by`, `source`, `drained`, `moved`, `failed`. Environment-scoped.

### Status page uptime (`int_status_pages`)

Reads `GET /api/status-pages`, then `GET /api/status-pages/{id}/preview` for each page. Columns: page, component, state, uptime over **that page's
own window**. Uptime shows good from 99.5 percent and warning from 98; a component with no figure shows "no data". The section is left
out when there are no pages. Unpublished pages are included, with `published: false` in the projection. See [Status pages](../../status-pages/README.md).
Fields: `page`, `published`, `component`, `state`, `uptime_percent`.

### Measured availability (`int_availability`)

Reads every page of `GET /api/availability/subjects` (100 per page, up to 5 000 subjects per environment) for the
report's environment, or for each environment from `GET /api/environments` (at most 50) when the report spans them all,
since the route answers per environment. When it reads less than everything — subjects past the 5 000 cap, an
environment whose listing failed after its first page (the rows read before it are kept), or environments past the
first 50 — the section opens with **Not every subject was read** saying which, and the Methodology annex carries
the same line. Rows are ordered by
30-day availability, lowest first, and the first 40 are printed: environment, type, subject, current status, and availability over
24 h, 7 d and 30 d, good from 99.5 percent and warning from 98. Figures: **Subjects** and **Below 99.5% over 30 days** (target 0).
The figures are the history's own fixed windows, not the report period. Time McHarbor was not watching is left out of every figure.
See [Availability history](../../observability/availability/README.md). Fields: `environment`, `subject_type`, `subject`, `group`,
`status`, `since`, `uptime_24h`, `uptime_7d`, `uptime_30d`. Environment-scoped.

### Stack configuration backups to Git (`int_stack_git_backups`)

Reads `GET /api/gitops/stack-backups`, then each plan's `/runs`. Columns: plan, branch, enabled or disabled, schedule, last result and
commit, runs and failures inside the period (a failure is a run with status `failed` or `error`). With no plan the section is a
warning, "No plan backs the stacks' configuration up to a Git repository." See [Stack Git backup](../../gitops/stack-git-backup/README.md).
Fields: `plan`, `branch`, `schedule`, `enabled`, `last_run_at`, `last_status`, `last_commit`, `runs`, `failed`.

## Operations sources: ad-hoc and facets

These four sources are in the ad-hoc studio's source list, and the studio can only project the fields named
here. They obey the same rules as the seven above: collected as the generating user, a refusal is "not
permitted for this user", and per-item reads are bounded to 100 items and eight at once.

| Source key | Reads | Fields | Route key |
|---|---|---|---|
| `int_debug_leftovers` | `GET /api/containers/debug-shell/leftovers`, plus `GET /api/environments` to name the environment (the id is shown when that is refused) | `environment`, `container`, `installed_by`, `installed_at`, `expires_at`, `digest`, `last_error` | `containers.view` |
| `int_update_history` | `GET /api/updates`, then `GET /api/updates/{id}/history` for each policy, limited to the period by execution time | `policy`, `container`, `environment`, `old_image`, `new_image`, `status`, `reason`, `trigger`, `executed_at` | `updates.view` |
| `int_previews` | `GET /api/gitops/previews`; a preview belongs to the period when it was open at any point in it | `pr_number`, `pipeline_id`, `status`, `torn_down_by`, `opened_at`, `closed_at`, `lifetime_hours`, `url` | `gitops.view` |
| `int_promotions` | `GET /api/gitops/pipelines`, then `GET /api/gitops/pipelines/{id}/promotions` for each pipeline, limited to the period by creation time | `pipeline_id`, `stage_id`, `commit_sha`, `status`, `trigger_kind`, `triggered_by`, `environment_id`, `stack_name`, `last_error`, `started_at`, `finished_at` | `gitops.view` |

- **Debug shell leftovers** are sessions whose busybox is still installed in a container after the session should
  have been removed. `installed_by` is the user or API key id; the host does not return a name.
- **Update history** `status` is `success` (applied), `skipped` (held back by a cooldown or scan gate; the `reason` says which), `failure` or
  `rolled_back`. The error text is not projected.
- **Previews** `lifetime_hours` is empty while a preview is still open. A `status` of `refused` is a preview the quota
  turned away, and `torn_down_by` says whether it was closed cleanly or reaped.
- **Promotions** `last_error` is the host's recorded sentence for a failed deploy.
- The `runbook_runs` source also projects `trigger` (`manual`, `alert` or `schedule`), which separates what people did from what a
  service principal ran unattended.

Two facet platforms are fed by these and by the SBOM source, as supplemental rows that never move a headline figure:
the **protection** facet lists a **Container update posture** line per environment (protected when updates were applied in the period and none failed or rolled back; the note counts applied, held back, failed and rolled back), and the
**inventory** facet lists each image that has an SBOM as an **Image SBOMs** row carrying its package count and format. See
[Cross-platform facets](../facets/README.md).

## Permissions: the report never widens access

Reporting collects over the host's own API **as the user who generates the report**, forwarding their session cookie
or API key. Nothing is read from a table directly, so every route enforces its own key and the report simply inherits the result:

| Source | Route key (as the generating user) |
|---|---|
| `int_build_runs` | `builds.view` |
| `int_image_sbom` | the image list's view key and `scans.view` |
| `int_stack_writeback` | the stack list's view key and `gitops.view` |
| `int_config_sync_runs` | `config_sync.view`, as a **global** grant |
| `int_maintenance` | `environments.view`, filtered per environment inside the host |
| `int_status_pages` | `status_pages.view` |
| `int_availability` | `availability.view` per environment, and a plugin's own view key for its subjects (`kubernetes.view` for pods) |
| `int_stack_git_backups` | `backups.view`, as a **global** grant (a plan covers every environment's stacks) |

Reporting's own `reporting.generate` is needed in addition to open and run the report.

A refusal never fails the report. A 401 or 403 is recorded as "not permitted for this user", a 404 as "not available on this installation",
anything else as "host returned N" or "unreachable". Where a source reads one route per item (definitions, images, stacks, pages, plans),
the report says how many items were unavailable ("3 of 40 items unavailable"), and calls the whole source unavailable only when every item
was refused. A user without a key therefore gets a report without that section, and the annex says why. Two limits keep a large installation
bounded: at most **100 items** per source are followed into their per-item route, and at most **eight reads** run at once.

## Related

- [Report catalog](../reports/README.md)
- [Cross-platform facets](../facets/README.md)
- [Reporting](../README.md)
