# Git source

**Settings → System → Configuration as code → Git source** · `mcharbor config git`

The Git source reads the configuration bundle from one folder of a repository registered under
Git repositories, instead of an uploaded file. McHarbor polls the branch; each **new commit** is
planned exactly like an upload, then either proposed for review or applied.

Permission keys: `config_sync.view` (read the settings, plan a commit) and `config_sync.manage`
(save or remove the source, apply a commit). An apply still needs every step's own kind key,
exactly as an upload does ([Configuration as code](README.md)).

## Settings

| Field | Meaning |
|---|---|
| **Repository** | A repository from Git repositories. Its stored credentials (token, basic or SSH key, through the vault) are used to read it. |
| **Branch** | The branch to read. Empty uses the repository's own branch, then `main`. |
| **Folder** | The folder holding the YAML files, relative to the repository root. Every `.yaml` and `.yml` regular file under it is read, in any sub-folder layout (the zip export's `<kind>/<name>.yaml` layout works as is). Symbolic links are never followed. Empty is the whole repository. `..` and absolute paths are refused. |
| **When a new commit arrives** | *Propose for review* (`propose`, default) or *Apply automatically* (`apply`). |
| **Check every (minutes)** | 5 to 1440, default 15. |
| **Watch the repository** | Off: nothing is polled, but **Plan latest commit** still works. |
| **Delete resources the files do not mention** | Prune, as for an upload. |

**Saving makes you the owner.** An automatic apply runs as the owner, with the owner's
permissions evaluated at the time it runs (roles, overrides, elevations and ABAC policies all
count). It never holds more than the owner does, and a different person saving the settings
becomes the new owner.

An automatic apply has no HTTP request, so **request attributes are unknown** to the ABAC policies
it is checked against. A policy whose expression reads `request` (`request.ip`, `request.apiKey`,
`request.readOnly`, …) fails closed: a `deny` applies without being evaluated and is audited as
`abac.denied` with `request=unknown`, and an `allow` is skipped. So an IP allow-list written as a
deny keeps the owner's unattended apply out exactly when it would keep the owner out of an
unknown network. A deny on `config_sync.manage` turns the commit into *Needs review*; a deny on a
step's own key leaves that step unapplied. Policies that do not read `request` are evaluated as
for a signed-in request. Apply such a commit by hand from a permitted address, or narrow the
policy (for example with `user.id`) if the owner is meant to be exempt.

One source per instance. `PUT /api/config-sync/git-source` stores it; the repository must exist
or the request answers *The Git source settings are not valid*.

## What happens on a new commit

The watcher looks once a minute; a source is read when its interval has passed. The branch head
is cloned into memory (nothing is checked out), and a commit already seen is not planned again.
With several McHarbor nodes, only the node that records the new commit first acts on it.

| Mode | Result | **Last check** shows |
|---|---|---|
| Either | Nothing to create, change or delete | *No changes* |
| Propose | The plan's commit, fingerprint and counts are stored as the pending proposal | *Proposed* |
| Apply | Applied as the owner | *Applied*, or *Failed* with the first failure behind the error icon |
| Apply | The plan has an invalid document | *Refused*, kept as the pending proposal |
| Apply | The plan **widens access**, changes any ABAC policy, or the owner no longer holds `config_sync.manage` | *Needs review*, kept as the pending proposal; nothing is applied |

An unattended apply never accepts widening and never touches an ABAC policy, not even to add a
deny: a deny on `rbac.policies.manage` would lock every administrator out. A person reviews it. Each step is audited under the
owner (`config_sync.<action>`, details `source=git unattended=true`) and the apply is recorded in
**Configuration apply history**.

A read failure (network, credentials, a repository too large) sets *Failed* with the redacted
cause. Limits: 2000 files, 1 MiB per file, 32 MiB in total, 5000 documents.

## Reviewing and applying

- **Plan latest commit** plans the branch head as you (`POST /api/config-sync/git-source/plan`,
  body `{ "commit": "" }`).
- **Review proposal** plans the stored pending commit (`{ "commit": "<sha>" }`).
- **Apply plan** sends `POST /api/config-sync/git-source/apply` with
  `{ commit, fingerprint, acceptWidening }`. The commit is **pinned**: the server reads exactly
  that commit again, re-plans, and refuses a stale fingerprint (409), so a push between plan and
  apply is never applied unreviewed. A named commit must be one of the last 200 commits of the
  branch, or the answer is *That commit was not found on the configured branch* (404).

Applying the pending proposal's commit clears the proposal.

## API routes

All under `/api/config-sync/git-source`, global scope.

| Route | Permission |
|---|---|
| `GET /` → `{ source }` (`null` when none) | `config_sync.view` |
| `PUT /` body `{ repoId, branch, path, mode, prune, enabled, intervalMinutes }` | `config_sync.manage` |
| `DELETE /` | `config_sync.manage` |
| `POST /plan` body `{ commit }` → `{ commit, plan }` | `config_sync.view` |
| `POST /apply` body `{ commit, fingerprint, acceptWidening? }` → `{ commit, result }` | `config_sync.manage`, then each step's kind key |

Saving is audited as `config_sync.git_source.save` (info), removing as
`config_sync.git_source.delete` (warning). Removing the source undoes nothing it applied.

## CLI

| Command | Permission |
|---|---|
| `config git show` | `config_sync.view` |
| `config git set --repo <id> [--branch B] [--path P] [--mode propose\|apply] [--prune] [--enabled] [--interval N]` | `config_sync.manage` |
| `config git plan [--commit <sha>]` | `config_sync.view` |
| `config git apply [--commit <sha>] [--accept-widening] [--yes \| --confirm config]` | `config_sync.manage` + kind keys |
| `config git remove` | `config_sync.manage` |

## What goes wrong

| Message | Cause and fix |
|---|---|
| *No Git source is configured for configuration as code* (404) | Save a source first. |
| *The Git source settings are not valid* (400) | Unknown repository, a branch with `..`, a folder that climbs out, an unknown mode or an interval outside 5–1440. |
| *That commit was not found on the configured branch* (404) | The commit is not among the branch's last 200 commits. |
| *Reading the configuration from the Git repository failed* | Network, credentials or host keys; the cause is under Details. |
| *The configuration bundle is too large* | The folder holds more than the limits above. |
