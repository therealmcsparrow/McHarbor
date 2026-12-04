# Stack configuration backup to Git

A backup plan commits the configuration of every stack to a folder of a Git repository on a schedule, and a
restore reads it back from any backup commit. It is the Git counterpart of the Stack kind of Configuration as
code: the same export, the same redaction, the same restore planner.

It backs up configuration only: Compose file, variables and settings, as one YAML document per stack. It does not
back up container data; see [Backup](../../backup/README.md) for that.

## Plans

Settings → **Configuration as code** → **Stack configuration backup to Git** → **Add backup plan**.

| Field | Meaning |
|---|---|
| Name | Required, up to 100 characters. |
| Repository | A repository registered in McHarbor; its credential comes from its vault entry. |
| Environment | **All environments** (default) or one environment. Chosen when the plan is created and never changed afterwards; see [Plans for one environment](#plans-for-one-environment). |
| Branch | Default `main`. An empty remote repository gets the branch on the first run. |
| Folder | Optional folder inside the repository. Stacks are written to `<folder>/stacks/<name>.yaml`, or `stacks/` at the root. Up to 6 plain names (letters, digits, `.`, `_`, `-`); `.git` and names ending `.lock` are refused. |
| Schedule | Optional cron expression, validated on save; empty means on demand only. |
| Run on schedule | When off, the plan is kept but never fires. |

Scheduled plans run on the GitOps scheduler's leader-gated tick, so one node runs them. The plan shows `Next run
<when>`, `Manual only` or `Never run`. A failed scheduled run still moves the next run on, so a broken plan does
not retry every minute. Demo mode skips scheduled runs.

## What a run does

1. Exports every stack (of the plan's environment, for a scoped plan) as YAML. Secrets are written as `${secret:NAME}` references, never as values; a
   root-of-trust value is redacted by the same engine. A scheduled run has no caller, so the export is not narrowed
   by anyone's permissions.
2. Clones the branch, writes the documents, and removes `*.yaml` and `*.yml` files in the stacks folder that the
   export no longer produces, so a deleted stack leaves the backup too.
3. Commits **only when something changed**. An unchanged run is recorded as `Unchanged`, makes no commit and
   pushes nothing. A change is pushed without force.

The commit message starts `McHarbor stack backup: <plan name>` and carries the run id, trigger (`manual` or
`scheduled`) and stack count. That prefix is what a restore uses to list its restore points, so an operator's own
commits in the same repository are never offered. A scheduled run is committed as `McHarbor <mcharbor@localhost>`;
a manual run takes the author name and email from the signed-in user's profile, with McHarbor as committer.

Every run is recorded, success or failure (the last 200 per plan are kept; the list shows the newest 50). Statuses:
**Committed** (`success`), **Unchanged**, **Failed**. Writes refuse symbolic links and `.git` entries
(`err.gitops.writeback_unsafe_path`).

The plan row's **Run history** button (needs `backups.view`; it renders disabled and names the key when missing)
opens those 50 runs, newest first: when each started, its trigger (**Manual** or **Scheduled**), the result, the
commit it made and the stack count. A failed run's message sits behind the error icon beside **Failed**.

A plan set to **All environments** covers the stacks of every environment and is managed with global grants.
A plan set to one environment is described next.

### Plans for one environment

A plan created with an environment exports only that environment's stacks, so the commit never contains
another environment's configuration. Its gating moves to that environment:

- The route gates take `backups.view`, `backups.manage`, `backups.delete`, `restore.view` and `restore.run`
  **on that environment**, so a role granted on one environment can run its plans and no others. Creating the plan
  needs `backups.manage` on the chosen environment, and the list shows a plan only to a caller who holds
  `backups.view` on its environment (an all-environments plan needs the global grant).
- A restore plan or apply from a scoped plan reads and writes only that environment. Any step aimed at another
  environment, or at the global level, is reported as denied.
- The scope cannot be changed. An update that names a different environment is refused with 409
  `err.gitops.backup.scope_immutable` (*A backup plan keeps the environment it was created for*); an environment that
  does not exist with 400 `err.gitops.backup.environment_not_found`. To move a plan, create a new one and delete the
  old one.
- The plan remembers the user who last saved it. A **scheduled** run of a scoped plan checks that this user still
  holds `backups.manage` on the environment; when not, the run is recorded as failed and nothing is committed, so
  removing someone's grant also stops the schedule. The failed run's message is the server's English error text
  (`gitops: the user who scoped this plan no longer holds backups.manage on its environment`), not translated. Saving the plan again as an authorised user restores it.
  A manual run is checked against the caller instead.
- The buttons follow the same rule: The actions on a scoped plan's row (edit, run, restore, delete) and their dialogs are enabled for a role that
  holds the key on the plan's environment, and show the missing key in their tooltip otherwise. The page reads
  those grants from the `environments` map of `GET /api/auth/me/permissions`.
- The plan row shows the environment's name as a badge. **Environment** in the plan dialog is disabled when an
  existing plan is edited. `mcharbor backup stack-git list` shows an ENVIRONMENT column.

If the branch moved while the push was happening, nothing is overwritten and the run fails with `The branch moved
while the backup was being pushed; nothing was overwritten, run the backup again` (409,
`err.gitops.backup.remote_moved`).

## Restore

Plan row → **Restore from a commit**.

1. **Backup commit**: the newest 50 backup commits on the branch (SHA, message, author, time), read from the last
   100 commits of the branch.
2. **Delete stacks missing from the backup** (`prune`): off by default; stacks the backup lacks are then left
   alone.
3. **Preview plan** lists what would be created, changed, deleted or denied, and any invalid documents, which block
   the restore (`Fix the invalid documents before restoring.`). Nothing changes.
4. **Restore** asks for confirmation, with a stronger warning when stacks would be deleted, and sends the plan's
   fingerprint. The server re-plans and refuses with `The restore plan no longer matches the current state; review
   it again` (409, `err.gitops.backup.stale_plan`) when anything changed since the preview. A commit that matches
   the current stacks reports that there is nothing to restore.

Documents are read straight from Git objects, never from a work tree, so no link or hook in the repository is
followed. Limits: 2000 documents and 1 MiB per document. Each applied step is also checked against the stack's own
permission for the caller, on top of `restore.run`; a step the caller may not make is reported as denied. A delete
cannot be undone.

## Errors

| Status | Code | Message |
|---|---|---|
| 400 | `err.gitops.backup.invalid` | The backup plan settings are not valid: check the name, repository, branch, folder and schedule |
| 400 | `err.gitops.backup.plan_invalid` | The backup contains documents that cannot be restored |
| 400 | `err.gitops.writeback.repo_not_found` | That Git repository was not found |
| 400 | `err.gitops.backup.environment_not_found` | The environment for that backup plan was not found |
| 409 | `err.gitops.backup.scope_immutable` | A backup plan keeps the environment it was created for |
| 404 | `err.gitops.backup.not_found` | That backup plan was not found |
| 404 | `err.gitops.backup.commit_not_found` | That commit is not in the backup repository |
| 409 | `err.gitops.backup.remote_moved`, `err.gitops.backup.stale_plan` | See above |
| 503 | `err.gitops.backup.unavailable` | Stack configuration backup to Git is not available on this server |
| 500 | `err.gitops.backup.failed`, `.save_failed`, `.restore_failed` | The cause is in `detail` |

## Network policy

The backup clone, its push and the restore clone use the same Git egress guard as
[write-back](../writeback/README.md#network-policy). Loopback, link-local and metadata addresses are
refused, and a private address is reachable only when the repository's own host resolves to a private
address. Hosts, IPs or CIDRs in `MCHARBOR_GIT_EGRESS_ALLOW` are exempt. A refused repository fails the
run with `the repository host resolves to an address Git fetches may not reach` in its error.

## Routes and permissions

An all-environments plan needs each key as a **global** grant; a plan for one environment needs it on that
environment: for the routes with a `{planId}` the gate reads the plan's own environment, not `?env=`. `POST
/api/gitops/stack-backups` takes the grant on the `environmentId` in the body (empty means global), and the `GET`
list returns only the plans the caller may view. Each plan in the response carries its `environmentId`.

| Route | Key |
|---|---|
| `GET /api/gitops/stack-backups` | `backups.view` |
| `POST /api/gitops/stack-backups` | `backups.manage` |
| `PUT /api/gitops/stack-backups/{planId}` | `backups.manage` |
| `DELETE /api/gitops/stack-backups/{planId}` | `backups.delete` |
| `POST /api/gitops/stack-backups/{planId}/run` | `backups.manage` |
| `GET /api/gitops/stack-backups/{planId}/runs` | `backups.view` |
| `GET /api/gitops/stack-backups/{planId}/commits` | `restore.view` |
| `POST /api/gitops/stack-backups/{planId}/restore/plan` | `restore.view` (body `commit`, `prune`) |
| `POST /api/gitops/stack-backups/{planId}/restore/apply` | `restore.run` (body `commit`, `prune`, `fingerprint`) |

Deleting a plan removes it and its run history; the commits stay in the repository.

Audit actions: `gitops.stack_backup.created`, `.updated`, `.deleted` (warning), `.run` (details `status`, `commit`,
`stacks`), `gitops.stack_backup.restore` (applied, skipped and failed counts) and one
`gitops.stack_backup.restore.<action>` per step (a delete or a failed step is a warning).

## CLI

Plans are created and edited in the web UI.

| Command | Key |
|---|---|
| `mcharbor backup stack-git list` | `backups.view` |
| `mcharbor backup stack-git run <plan-id>` | `backups.manage` |
| `mcharbor backup stack-git runs <plan-id>` | `backups.view` |
| `mcharbor backup stack-git commits <plan-id>` | `restore.view` |
| `mcharbor backup stack-git restore <plan-id> [--commit <sha>] [--prune] [--plan-only]` | `restore.view` to plan, `restore.run` to apply; irreversible, asks for `--confirm <plan-id>` |

`restore` prints the plan and, unless `--plan-only`, applies it with the fingerprint it just received. Without
`--commit` the branch tip is used. See the [CLI page](../../cli/README.md).
