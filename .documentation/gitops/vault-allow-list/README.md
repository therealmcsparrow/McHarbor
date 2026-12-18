# Allowed vault secrets

A stack that deploys from Git runs files that anyone who can push to the repository can change. A
`${secret:NAME}` in those files names a secret in McHarbor's vault. Each stack's Git source therefore carries a
list of **allowed vault secrets**, and a deploy from the repository may reference only the secrets on that list.

Permission keys on this page: `gitops.manage`, `stacks.manage`, `secrets.use`.

## What is checked

Before anything is saved or deployed, McHarbor reads the files the deploy takes from the repository and looks for
every `${secret:...}` in them:

| Deploy | Files checked |
|---|---|
| [Redeploy on push](../push-redeploy/README.md) | The Compose file at the pushed commit, and the env file when the push applies it |
| [Promotion](../promotions/README.md) into a pipeline stage | The Compose file at the promoted commit |
| [Pull-request preview](../previews/README.md) | The Compose file at the pull request's commit |

Every reference must be on the list of the stack being deployed. One that is not refuses the whole deploy: nothing is
saved, nothing is deployed and the stack keeps running what it ran. The refusal names the stack and the secret, with
the code `err.gitops.secret_not_allowed`, for example:

```text
deploying stack web was refused [err.gitops.secret_not_allowed]: Stack web: the repository references the vault
secret PROD_ROOT, which the stack's Git source does not allow. Add it under Allowed vault secrets on the stack's Git tab
```

A push redeploy shows this on the stack's Git tab under **Last push redeploy** and in the repository's push deliveries;
a promotion shows it in the deployment history.

- A stack with no Git source has an empty list. A promotion or preview stack (`gitops-<pipeline>-<stage>`,
  `preview-<pipeline>-pr-<number>`) has none unless you link one, so its Compose file may reference no vault secret.
  The list is read by the id of the stack in the stage's target environment.
- The Compose file is read the way Compose reads it, not only as text:
  - every YAML string is checked after decoding, so a `"\x24\x24{secret:NAME}"` escape counts;
  - `$${secret:NAME}` counts: Compose turns `$$` into `$` and the container would receive `${secret:NAME}`;
  - defaults and alternatives count (`${VAR:-...}`), and so does text glued after a variable that could hold a `$`
    (`${VAR:-$$}{secret:NAME}`, `${VAR}{secret:NAME}`).
- Every `${secret:...}` counts, including a malformed name and the external form
  `${secret:ext://<source>/<path>[#field]}`. A malformed one can never be listed, so it is always refused.
- Every YAML document in the file counts, not only the first. A file with more than 64 documents cannot be checked
  in full and is refused (`err.gitops.compose_too_many_documents`, naming the limit).
- A comment in the Compose file is checked like any other text.
- The env file is checked by its variables, so a commented-out line is not. A variable whose value equals what the
  stack already stores is not checked: that is a link made in McHarbor and written back to Git.

Stacks that do not deploy from Git are not affected. Deploying a stack from the Stacks page, or redeploying it after
a build, resolves its own variables exactly as before.

Being on the list does not make a reference from the repository's env file a new link: as before, a variable the
repository sets to a `${secret:NAME}` that differs from what the stack stores is not stored, and the result says so.
Link a variable to a vault secret in McHarbor, on the stack's Environment tab.

## Setting the list

Stack detail → **Git** tab → **Allowed vault secrets**, under the Git source fields. Pick secrets from the vault and
choose **Save allowed secrets**. The section appears once the stack is linked to a repository.

| To | You need |
|---|---|
| Change the list at all | `gitops.manage` and `stacks.manage` on the stack |
| Add a secret | Also `secrets.use` where that secret lives: the global grant for a global secret, the environment's for an environment or stack secret |
| Remove a secret | Nothing more: removing grants nothing |

The secret a name means is the one a deploy of this stack would resolve: a secret scoped to this stack, then one scoped
to the stack's environment, then a global one. A name that matches no secret, a host-managed secret, and a secret you
may not use are refused alike (`403`, `err.gitops.allowed_secrets.denied`), so the form cannot be used to find out which
names exist. A list holds at most 100 names.

An external reference, `ext://<source>/<path>` with an optional `#field`, can be listed too (type it into the
picker). Listing one is its source's approval for this stack: it needs `secrets.use` where the source lives (its
environment, or installation-wide for a global source) and records the approval under the stack's id and environment.
A push that brings the reference in passes only because of that approval. Removing it from the list revokes
the approval, so a value pushed earlier stops resolving until someone with `secrets.use` on the source saves it
again. A change to the list is all or nothing: if one name is refused or the list cannot be saved, the approvals that
change added are withdrawn again. See [External secret managers](../../plugins/secret-managers/README.md).

An allowed name is not pinned to one secret. A deploy resolves it at push time to whichever secret of that name
it finds then (the stack's, the environment's, then a global one), so a secret created or renamed later under an
allowed name is the one a push links, and the audit entry names the secret it linked. The audit entry also names the
user who last saved the Git source (`source_updated_by`), which is not necessarily the person who allowed the name.

The list stays when you change the branch or paths of the Git source. Pointing the source at another repository
empties it, because it was approved for the old one. Unlinking the source deletes it; a new link starts with an empty
list.

## Containers and the reconciler

A reference that reaches a container literally, from any source, is never resolved later behind the operator's back:

- **Creating a container** with a `${secret:...}` in its environment links it, so it needs `secrets.use` where each
  secret lives, not only `containers.manage`. An external reference is approved for the container by its source
  instead (`secrets.use` where the source lives), and a recreate resolves it only when approved for that container's id.
- **Recreating a container** (the container editor, an update with auto-rollback, the reconciler) resolves the
  references McHarbor itself recorded resolving for that container, per variable. A reference the caller types into
  the editor is a new link and needs `secrets.use` where the secret lives. A variable with no recorded reference at
  all (a container from before references were recorded) is accepted for a caller with `secrets.use`, and recorded
  from then on. Anything else, such as a reference in the `com.mcharbor.secret-refs` label that differs from what was
  recorded for that variable, or any reference when nobody with `secrets.use` is asking, refuses the recreate with
  `403`, `err.container.secret_ref_unlinked`; the editor names the variable in the error's details. A recreate that
  does not send an environment carries a literal reference on unresolved.
- **Refreshing secret files in place** after a rotation re-resolves recorded references only.
- **The reconciler** turns a desired-state env value that names a vault secret, escaped or not, into a manual step
  (`secret_reference`) unless it is the reference the container was built with.

## Upgrading

The first start after the upgrade seeds the list of every stack that was already linked to Git. For each, McHarbor
reads the stack's saved Compose file and variables and lists every vault secret they reference, so a deploy that worked
before keeps working. Each seeded stack is audited once as `gitops.stack_source.allowed_secrets_seeded`, by the actor
`mcharbor-upgrade`, with the names. It happens once per stack: a stack whose list you have saved, or that was seeded
already, is never seeded again. A stack whose files cannot be read is retried on the next start. Only vault names are
seeded; an external or malformed reference stays refused.

After the upgrade, a new reference in a repository needs someone with `secrets.use` to allow it first.

## Audit

| Action | When |
|---|---|
| `gitops.stack_source.allowed_secrets` | The list was saved; the details name the secrets added, removed and now listed |
| `gitops.stack_source.allowed_secrets_seeded` | The one-time seed on upgrade |

## From a terminal

```bash
mcharbor stack git web --allow-secret DB_PASSWORD --allow-secret API_KEY
mcharbor stack git web --clear-allowed-secrets
```

`--allow-secret` sets the whole list; give it once per secret. `--clear-allowed-secrets` empties it. Both are
Disruptive and prompt unless `--yes`. They can be combined with `--redeploy-on-push` and `--watch`.

## API

| Route | Needs |
|---|---|
| `PUT /api/gitops/stacks/{name}/allowed-secrets` with `{"secrets": ["NAME", ...]}` | `gitops.manage`; `stacks.manage` on the stack; `secrets.use` on each added secret at its scope |
| `GET /api/gitops/stacks/{name}/source` | `gitops.view`; the answer carries `allowedSecrets` |

The `PUT` answers with the Git source. A refused secret answers `403` with `data.secret` naming it.
