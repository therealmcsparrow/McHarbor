# Redeploy on push

Several stacks can live in one repository, each with its own branch, Compose file and env file. With
**Redeploy on push** a push to the repository redeploys the stacks that opted in and whose files it changed, and
leaves every other stack alone. It is off for every stack until you switch it on.

Permission keys on this page: `gitops.view`, `gitops.manage`, `stacks.manage`.

## How a push becomes a redeploy

1. The forge posts the push to `POST /api/webhooks/gitops/push?repo=<repoId>`. The route carries no session; the
   signature is what authenticates it (see [Webhook secrets](../webhook-secret/README.md)).
2. McHarbor checks the signature over the raw body against the repository's secret, then refuses a delivery id it
   has already processed for that repository.
3. It works out which paths changed.
4. It picks the stacks that match and redeploys each of them once.
5. It records the delivery and what happened to every stack.

### Forges and signatures

| Forge | Event header | Signature | Delivery id |
|---|---|---|---|
| GitHub | `X-GitHub-Event: push` | `X-Hub-Signature-256`, HMAC-SHA256 of the body | `X-GitHub-Delivery` |
| Gitea | `X-Gitea-Event: push` | `X-Gitea-Signature` or `X-Hub-Signature-256` | `X-Gitea-Delivery` |
| GitLab | `X-Gitlab-Event: Push Hook` | `X-Gitlab-Token` carrying the secret | `X-Gitlab-Event-UUID`, where the GitLab version sends one |

A bad or missing signature, an unknown repository and a repository without a secret all answer `401` alike, so a
prober learns nothing from the difference. A repeated delivery id answers `409`, and so does the same ref and
commit under a new delivery id, so a captured body re-sent with a fresh id, or a forge's own redelivery, never
redeploys twice. A unique index on the repository, ref and commit settles two simultaneous identical deliveries:
one is accepted and the others answer `409`. The body is limited to 8 MiB and the route is rate-limited.

A delivery that queued work answers `202` at once; fetching the two commits for a diff, and the redeploys,
happen after the answer. Ignored events and deliveries no stack matched answer `200`.

Events that are not a branch push (a ping, a tag push, a branch deletion) answer `200`, are recorded as **Ignored**
and redeploy nothing.

### Which paths changed

| Case | How McHarbor finds the paths | Recorded as |
|---|---|---|
| The payload lists every commit | The `added`, `modified` and `removed` paths of the commits | Paths from the push |
| The payload may be incomplete (20 or more commits, a commit with 2,048 files or more, GitLab's `total_commits_count` above the commits listed, or no commit listed at all) | McHarbor fetches the two commits and diffs `before..after` | Paths from a diff |
| The diff cannot be taken | Every opted-in stack on that branch counts as changed | Every opted-in stack, with the note **Diff failed** |
| A force push | Every opted-in stack on that branch counts as changed | Every opted-in stack, note **Force push** |
| No earlier commit (a new branch, an all-zero `before`) | Every opted-in stack on that branch counts as changed | Every opted-in stack, note **No earlier commit to compare** |

The diff fetches two commits of the repository with its stored credential, under the same size and time limits
as a promotion's checkout. It runs after the webhook has answered `202`; when it fails the delivery falls back to
every opted-in stack as shown above.

### Which stacks match

A stack is redeployed when all of these hold:

- its Git source follows the pushed branch;
- **Redeploy on push** is on;
- a changed path is its Compose file or its env file, sits under the Compose file's folder, or matches one of its
  extra watched paths.

A Compose file at the repository root has the whole repository as its folder, so any change in it redeploys that
stack. Put stacks in their own folders to avoid that.

Extra watched paths are globs, one per line: `*` and `?` stay inside one folder, `**` crosses folders, and a
trailing `/` watches a folder. At most 20, relative to the repository, no `..` and no `.git`.

### What the redeploy does

For each matching stack McHarbor reads the Compose file at the pushed commit, saves it into the stack and
redeploys the stack through the same path a build uses, so the stack's deploy hooks, deploy events, loop guard and
its refusals (another environment, McHarbor itself) apply. Its recorded commit moves to the pushed commit, so a
later write-back is not refused as a moved remote. The actor in the log and the history is
`Git push (<repository>@<short sha>)`.

- A stack that runs McHarbor is refused before anything is saved.
- When a before-deploy hook refuses the deploy, the previous Compose file and variables are put back, so the
  stack is exactly as it was and the result says **Failed** with the hook's reason.
- When the deploy itself fails after the files were saved, the new files stay and the result says "the new files
  were saved but not deployed". The stack's Git tab shows the same under **Last push redeploy**.
- A stack whose recorded commit already equals the pushed one (this includes McHarbor's own write-back pushes) is
  not redeployed and is shown as **Skipped**.
- A push whose commit is an ancestor of the one the stack already runs (deliveries arriving out of order) is shown
  as **Skipped** and never rolls the stack back. The check reads the branch's last 200 commits; a commit outside
  them is treated as new.

- A stack is redeployed once per push, however many commits touched it.
- A redeploy already running for the stack is not duplicated. The next push waits behind it and runs afterwards; a
  still newer push replaces the waiting one, which is shown as **Replaced by a newer push**, because both would
  deploy the repository's latest Compose file.
- Switching **Redeploy on push** off while a push waits skips it (**Skipped**).
- When the stack has an **Environment file path** and the push changed it (or every opted-in stack counts as
  changed), the file is read at the pushed commit and merged into the stack's variables: a variable the file names
  is set, one it does not name is left alone. A variable the stack links to a vault secret (`${secret:NAME}`) keeps
  its link, and a masked value is never stored. A value that contains `${secret:` and differs from what the stack
  already stores is stored only when every vault secret it names is on the stack's allowed vault secrets, which
  someone holding `secrets.use` set. The save then records it as a link, and the push audits it as
  `gitops.push.secrets_linked` with the stack, the commit and the user who last saved the Git source. Anything else
  (an external reference, for instance) is not stored, because anyone who can push could otherwise name any secret
  and have it resolved into the stack. Each value that is not stored is listed on the result
  ("env variables not changed: ...", for example "vault reference from the repository ignored: link it in
  McHarbor").
- Every `${secret:NAME}` in the pushed Compose file, and in the env file when it is applied, must be on the stack's
  [allowed vault secrets](../vault-allow-list/README.md). One that is not fails the redeploy before anything is saved,
  naming the stack and the secret (`err.gitops.secret_not_allowed`), and the recorded commit does not move.

## Turning it on for a stack

Stack detail → **Git** tab → **Redeploy on push**, under the Git source fields. When it is on, **Also watch** takes
the extra paths.

Changing the switch or the watched paths needs `gitops.manage` and `stacks.manage` on that stack. Without both the
switch is shown disabled and the tab says so. While the switch is on, every change to the Git source (repository,
branch, Compose path, env path) and unlinking the source need `stacks.manage` on the stack too, because each of
them decides what a push deploys; with it off, the other fields need only `gitops.manage`. Unlinking asks for it
as well whenever the source cannot be read, since it is then not known to be off.

Redeploy on push cannot be turned on for a stack that runs McHarbor itself (`err.gitops.push.self_target`), and a
redeploy that finds a stack running McHarbor later is refused before anything is saved.

Generating, rotating or removing the webhook secret of a repository that has opted-in stacks needs `stacks.manage`
on every one of them (granted globally, on their environments or on the stacks), because the secret is what
authorises a push to deploy them.

## The webhook on the repository page

**GitOps** page, right-hand column, section **Push webhook**. One row per repository. Open a row to see:

- **Push webhook URL** and a copy button. The URL is `https://<host>/api/webhooks/gitops/push?repo=<repoId>`.
- **Recent deliveries**: the last 50, newest first. Each shows when, branch and short commit, the status
  (**Redeploying**, **No stack matched**, **Ignored**), how the paths were found, and per stack **Queued**,
  **Running**, **Redeployed**, **Failed**, **Skipped** or **Replaced by a newer push**. A failed stack's message is
  behind its error icon. The list refreshes every 10 seconds while the row is open.

McHarbor keeps the newest 500 deliveries per repository, which is also how far back a replay is refused.

Viewing the list needs `gitops.view`. The secret is the repository's existing webhook secret, generated, rotated
and removed in **Webhook secrets** with `gitops.manage`; it is shown once.

### Setting it up

**GitHub**: repository → Settings → Webhooks → Add webhook.

- Payload URL: the URL above.
- Content type: `application/json`.
- Secret: the repository's webhook secret.
- Events: Just the push event.

**GitLab**: project → Settings → Webhooks.

- URL: the URL above.
- Secret token: the repository's webhook secret.
- Trigger: Push events (you can limit it to the branch).

**Gitea**: repository → Settings → Webhooks → Add webhook → Gitea (or GitHub). URL as above, content type
`application/json`, the secret, trigger on Push events.

## Audit

Each accepted delivery is audited as `gitops.push_received` (entity type `git_repo`, the repository id, with the
branch, short commit, status and how the paths were found). A refused delivery is logged server-side only.
Changing the toggle is recorded in `gitops.stack_source.set` as `redeployOnPush=true|false`.

## From a terminal

```bash
mcharbor gitops push-deliveries <repo-id>
mcharbor stack git web --redeploy-on-push=true --watch 'shared/**'
mcharbor stack git web --redeploy-on-push=false --clear-watch
mcharbor stack git web --allow-secret DB_PASSWORD
```

`push-deliveries` needs `gitops.view` and prints a **FAILURES** column with each failed stack's message. `stack git`
needs `gitops.manage` and `stacks.manage`, reads the stack's Git source, changes only the push settings and sends
it back; the stack must already be linked (`stack writeback set`). `--allow-secret` sets the stack's
[allowed vault secrets](../vault-allow-list/README.md).

## API

| Route | Needs |
|---|---|
| `POST /api/webhooks/gitops/push?repo=<repoId>` | The forge's signature |
| `GET /api/gitops/repos/{repoId}/push-deliveries` | `gitops.view` |
| `PUT /api/gitops/stacks/{name}/source` with `redeployOnPush` and `watchPaths` | `gitops.manage`, and `stacks.manage` on the stack when either value changes or the stack already redeploys on push |
| `POST` and `DELETE /api/gitops/repos/{repoId}/webhook-secret` | `gitops.manage`, and `stacks.manage` on every opted-in stack of the repository |

Leaving `redeployOnPush` or `watchPaths` out of the `PUT` keeps the stored value.

## What goes wrong

- **401 from the forge's delivery log**: the secret in the forge does not match, was rotated, or the repository has
  none. Generate or rotate it under **Webhook secrets** and paste it into the forge.
- **No stack matched**: the branch is not the one the stack follows, the switch is off, or no changed path is under
  the Compose file's folder or a watched path.
- **Could not be processed**: McHarbor accepted the delivery but failed while matching or queueing the stacks (for
  example a database error). The delivery is marked failed with the reason behind its error icon, and any result it
  had queued is failed too, so nothing stays waiting. A failed delivery deployed nothing, so it does not count as a
  replay: re-send the push from the forge after fixing the cause.
- **Failed with a Compose error**: the pushed Compose file does not deploy. The previous containers keep running.
- **Failed, stack not found**: the stack was deleted or belongs to another environment than the one McHarbor
  recorded for the push. The stacks service reports the reason, which is kept behind the error icon.
