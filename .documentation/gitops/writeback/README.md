# Git write-back

Two-way GitOps for a managed stack. A stack is linked to a repository registered under **Git**, and a saved
Compose or environment edit is committed back to it: straight to the branch, or to a new branch with a pull
request opened against it. McHarbor never force-pushes.

Write-back is per stack and off until the stack's Git source says otherwise.

## The Git source

Stack detail → **Git** tab (shown for managed stacks only). Title **Git source**.

| Field | Meaning |
|---|---|
| Repository | A repository already registered in McHarbor. Its credential comes from the vault entry. |
| Branch | The branch the stack's files live on. Default `main`. |
| Compose file path | Path of the Compose file inside the repository. Default `docker-compose.yml`. |
| Environment file path | Optional. When set, the stack's variables are written there as a dotenv file. Must differ from the Compose path. |
| Writeback | **Off**, **Commit to the branch** (`branch`) or **Open a pull request** (`pull_request`). |
| Redeploy on push | Off by default. Redeploys the stack when a push to its branch changes its files; see [Redeploy on push](../push-redeploy/README.md). Needs `stacks.manage` on the stack as well. |

Paths are relative, use `/`, and may not climb out of the repository. A branch name must be a valid Git branch
name; a leading `+`, `..`, a trailing `/` or `.lock` is refused. Saving a link records the branch's current tip as
the commit the stack is at. Moving the link to another repository or branch records the new tip; saving the same
repository and branch again keeps the recorded commit. The tab shows the **Recorded commit**, the **Last
writeback** and, in pull-request mode, the **Pull request** link.

**Unlink** deletes the link only; nothing in the repository changes. Deleting the stack removes its link too: the
GitOps scheduler deletes, on each tick, every link whose stack no longer exists.

A stack a GitOps pipeline deploys (its `managed_by` names the pipeline) is not linked automatically. It can be linked
by hand, but the pipeline owns its files: the next promotion deploys the repository's version over any local edit,
whether or not write-back committed that edit. That is by design; for such a stack, change the pipeline's repository
rather than the stack.

## Committing

With write-back on, the Compose and Environment tabs show a **Commit message** field beside the save button
(up to 4000 characters, placeholder `Update <stack> from McHarbor`). Saving the file then also commits it. The
Git tab has **Commit current files** to commit the saved files without editing.

| Mode | What happens |
|---|---|
| `branch` | The files are committed on the source branch and pushed to it. |
| `pull_request` | The commit goes to a new branch `mcharbor/<stack>-<YYYYMMDDHHMMSS>` (UTC), and a pull request (GitHub, Gitea or Forgejo) or merge request (GitLab) is opened into the source branch. The title is the first line of the commit message. |

If nothing differs from the branch, no commit is made and the result is `unchanged`. A message left empty becomes
`Update <stack> from McHarbor`.

The forge is chosen from the repository URL: `github.com` (or a subdomain of it) is GitHub, a host containing `gitlab` is GitLab, any
other host is treated as Gitea (which is also what a self-hosted Forgejo answers to). The branch is pushed before
the forge is asked. When the forge call fails the push stands, the answer carries a `providerError`, and a toast
says `The branch <branch> was pushed, but the pull request could not be opened: <error>`. The token is sent only in
the forge's authorization header and is scrubbed from every message.

Every call to the forge's API (opening, merging and probing pull requests, preview comments) follows the network
rules of a Git fetch from the same host: loopback, link-local and cloud-metadata addresses are refused, private
ranges only when the forge's own host resolves private, and `MCHARBOR_GIT_EGRESS_ALLOW` opts an address in. The host
is resolved once and the connection goes to the address that was checked, also through `HTTPS_PROXY` (the proxy is
asked to tunnel to that address, not to the name). A redirect to another host is not followed.

### Who the commit is attributed to

The author is taken from the signed-in user, never from the request: the name is the display name (or username),
and the address is `<username>@users.mcharbor.invalid`, a reserved domain no forge maps to an account. The
committer is always `McHarbor <mcharbor@localhost>`. A profile email that differs appears in the pull request body
as unverified. Nobody calling the route can attribute a commit to another account.

## What is never written to Git

| Guard | Behaviour |
|---|---|
| Environment variables that look like credentials | Left out of the env file (by name or by value). The result lists them in `withheld`, and a toast says `Left out of Git because they look like credentials: <keys>`. |
| A root-of-trust value in the Compose file | Refused with `The compose file contains a McHarbor root-of-trust value and cannot be committed` (`err.gitops.writeback.pinned_value`). |
| A literal secret in the Compose file | Anything the stack Compose view would mask is refused, so a secret never lands in Git unmasked. Code `err.gitops.writeback_would_leak_secret`: `Nothing was committed: the Compose file contains a literal secret that would be written to Git unmasked; move it to the env file or a vault secret`. The cause names the fields. |
| A link or `.git` entry in the repository | Every existing component of the target path is inspected. A symbolic link, a `.git` component, or a target that is not a regular file is refused. Code `err.gitops.writeback_unsafe_path`: `Nothing was committed: the target path in the repository is a symbolic link, a .git entry or not a regular file`. The write goes through a root-confined handle. |
| Force push | Never. The only refspec is `refs/heads/<branch>:refs/heads/<branch>`, and a refspec starting with `+` is refused. |

## Conflicts

Before committing, the branch tip on the remote is compared with the commit the stack is recorded at. When they
differ, or the remote refuses the push as non-fast-forward, nothing is pushed and the request answers
**409** with code `err.gitops.writeback.conflict` (`The branch moved on the remote since this stack's recorded
commit; nothing was pushed`). The body's `data` holds the branch, path, recorded and remote commit, both file
versions and a line diff. Both sides are masked first, because the body reaches any `gitops.manage` holder.

The dialog **The branch moved on the remote** shows `Remote at <commit>`, `Your saved file` and the difference
(`-` remote, `+` yours). **Commit on top of the remote** repeats the commit with `onTopOf` set to the remote
commit, which lands the change after it as a normal fast-forward. A conflict is audited as
`gitops.writeback.conflict` (warning).

## Network policy

Clone, ref listing and push use the Git egress guard. Loopback, link-local and metadata addresses are refused at
dial time, redirects included. A private address is reachable only when the repository's own host resolves to a
private address, so a public repository cannot redirect McHarbor inward. Hosts, IPs or CIDRs (comma separated) in
`MCHARBOR_GIT_EGRESS_ALLOW` are exempt, as the operator's explicit opt-in. A refused host fails with `the
repository host resolves to an address Git fetches may not reach` in the cause.

## Errors

| Status | Code | Message |
|---|---|---|
| 404 | `err.gitops.writeback.not_linked` | This stack is not linked to a Git repository |
| 404 | `err.gitops.writeback.stack_not_found` | That stack was not found or is not managed by McHarbor |
| 400 | `err.gitops.writeback.repo_not_found` | That Git repository was not found |
| 400 | `err.gitops.writeback.invalid` | The Git source settings are not valid: check the writeback mode, branch and paths |
| 400 | `err.gitops.writeback.off` | Writeback is off for this stack |
| 400 | `err.gitops.writeback.pinned_value` | The compose file contains a McHarbor root-of-trust value and cannot be committed |
| 400 | `err.gitops.writeback_would_leak_secret` | See above |
| 400 | `err.gitops.writeback_unsafe_path` | See above |
| 409 | `err.gitops.writeback.conflict` | See Conflicts |
| 503 | `err.gitops.writeback.unavailable` | Git writeback is not available on this server (not wired, or demo mode, where no forge is reachable) |
| 500 | `err.gitops.writeback.failed`, `err.gitops.writeback.save_failed` | Committing the change to Git failed; Could not save the Git source settings. The cause is in `detail`. |

## Routes and permissions

| Route | Key |
|---|---|
| `GET /api/gitops/stacks/{name}/source` | `gitops.view` |
| `PUT /api/gitops/stacks/{name}/source` | `gitops.manage` |
| `DELETE /api/gitops/stacks/{name}/source` | `gitops.manage` |
| `POST /api/gitops/stacks/{name}/writeback` | `gitops.manage` (body `message`, `onTopOf`) |
| `POST /api/gitops/stacks/{name}/pull-request/merge` | `gitops.approve` |

### Merging the pull request

When the last `pull_request` write-back opened a pull request, the Git tab shows **Merge pull request** (needs
`gitops.approve`; it renders disabled and names the key when missing) behind a confirmation, because it changes
the remote repository. McHarbor asks the Git host to merge with the repository's own token: GitHub
`PUT /repos/{o}/{r}/pulls/{n}/merge`, GitLab `PUT /projects/{id}/merge_requests/{iid}/merge`, Gitea and Forgejo
`POST /repos/{o}/{r}/pulls/{n}/merge`. The host decides whether it is mergeable. A refusal (not mergeable, checks
failing, conflict) answers 409 `err.gitops.merge.refused`; a token the host rejects answers 400
`err.gitops.merge.forge_denied`; both carry the host's message in `detail`. With no open pull request recorded the
answer is 409 `err.gitops.merge.no_pull_request`. After a successful merge the recorded pull request URL is cleared,
so a second merge is refused. Audit action `gitops.pull_request.merge` (severity warning).

SSH-key repositories push over SSH against an operator-pinned host key ([SSH-key repositories](../ssh-keys/README.md)).
Opening and merging a pull request uses the **API token** stored beside the key. Without one, in `pull_request` mode
the branch is pushed but no pull request is opened, and **Merge pull request** is refused with
`err.gitops.merge.forge_denied`.

The Git tab's save, unlink and commit buttons render disabled and name `gitops.manage` when it is missing. A
commit needs no stack-level key beyond that.

Audit actions: `gitops.stack_source.set`, `gitops.stack_source.unlinked`, `gitops.writeback` (details carry
`mode`, `branch`, `commit` and `pr`), `gitops.writeback.conflict`.

## CLI

| Command | Key |
|---|---|
| `mcharbor stack writeback show <stack>` | `gitops.view` |
| `mcharbor stack writeback set <stack> --repo <id> [--branch main] [--compose-path docker-compose.yml] [--env-path <path>] [--mode off\|branch\|pull_request]` | `gitops.manage` |
| `mcharbor stack writeback unlink <stack>` | `gitops.manage`, asks for confirmation |
| `mcharbor stack push <stack> [-m <message>] [--on-top-of <40-char sha>]` | `gitops.manage` |
| `mcharbor stack pr merge <stack>` | `gitops.approve`, asks for confirmation |

`stack push` exits with the conflict code (6) on a 409, prints the remote-versus-local diff on stderr and names the
commit to pass to `--on-top-of`. See the [CLI page](../../cli/README.md).
