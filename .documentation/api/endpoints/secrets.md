# Secrets vault

22 endpoints: stored credentials, their rotation history, what uses them, and pushing a
rotation out to the containers and stacks that run them.

| Key | Covers |
|---|---|
| `secrets.view` | Metadata, references, impact, version history |
| `secrets.manage` | Create, rotate, edit metadata, generate a value, roll back, prune references |
| `secrets.manage_global` | On top of `secrets.manage`, for a secret whose scope is `global`, checked in the service |
| `secrets.apply` | Recreate and redeploy what uses a secret |
| `secrets.delete` | Delete a secret |
| `secrets.reveal` | Read a plaintext value, with a step-up window |
| `secrets.manage_policy` | Set a secret's own policy (reveal mode, principals, expiry action) |
| `secrets.mount.view` | View the files of a sealed mount, in the environment, with a step-up window; API keys are refused |
| `secrets.backup_key.manage` | Global: read the sealed backup passphrase's metadata, set a new passphrase (step-up) |
| `secrets.sealed_storage.manage` | Global: read and change where an environment keeps sealed volumes (step-up) |
| `secrets.approve_reveal` | Approve someone else's two-person reveal request (decided on `/api/approvals/{id}/decide` with a step-up) |

## Things worth knowing first

**Reads never return a value.** List, get, references and versions are metadata only. The one
route that hands back a stored value is `POST /api/secrets/{id}/reveal`: it is a `POST` so the
value never lands in browser history or an access log, it needs `secrets.reveal`, which ships
in no role preset, and it needs a step-up window opened with `POST /api/auth/sudo`
(`scope: "secrets.reveal"`) on the same session.

**A generated value is shown once.** Creating or rotating with `generate: true` answers
`{secret, value}`; that response is the only place the value appears.

**Rotating and applying are separate authorities.** `PUT /api/secrets/{id}` replaces the value;
`POST /api/secrets/{id}/apply` takes running workloads down for the length of a redeploy so
they pick it up, and is gated by `secrets.apply` so the first does not silently grant the
second.

**The global-scope check is in the service.** The scope arrives in the body, which middleware
cannot see, so `secrets.manage_global` is enforced by the service for a `global` secret.

## Endpoints

| Method | Path | Permission | What it does | Parameters |
|---|---|---|---|---|
| `GET` | `/api/secrets` | `secrets.view` | Returns a page of secret metadata with `tags`, `expiresAt`, `rotateEveryDays`, `rotatedAt` and `rotationDueAt`, never values. Secrets in folders whose grants hide them from the caller are left out. `search` matches name, description, folder, tag, kind, environment, stack and used-by names | `?group=`, `?includeSystem=`, `?search=`, `?unused=`, `?folder=`, `?tag=` (repeatable), `?due=rotation\|expiring\|expired` |
| `GET` | `/api/secrets/folders` | `secrets.view` | The folder tree the caller may see: `{path, explicit, hasGrants, restricted, secretCount, canManage}` | — |
| `POST` | `/api/secrets/folders` | `secrets.manage` | Creates an empty folder `{path}`; inside a restricted folder needs its manage grant | — |
| `DELETE` | `/api/secrets/folders` | `secrets.manage` | Deletes an empty folder and its grants; `409 err.secret.folder_not_empty` otherwise | `?path=` |
| `POST` | `/api/secrets/folders/rename` | `secrets.manage` | Moves `{from}` with its secrets, subfolders and grants to `{to}`, all or nothing; answers `{secrets, folders, widened?}`. Needs manage on `{from}` and on the new parent. When the folders above the new path would give anyone an action on a secret inside that the folders left behind did not, it also needs `secrets.manage_global` (else `403 err.secret.folder_rename_widens`); `widened` lists who gained what, audited at warning as `secret_folder_rename_widened` | — |
| `GET` | `/api/secrets/folders/grants` | `secrets.manage_global` (global) | A folder's grants: `[{principalType: role\|user, principalId, action: view\|use\|manage\|reveal, principalName}]` | `?path=` |
| `PUT` | `/api/secrets/folders/grants` | `secrets.manage_global` (global) | Replaces a folder's grants `{path, grants}`; an empty list makes it inherit again. Audited at warning with before and after | — |
| `POST` | `/api/secrets/bulk` | `secrets.manage` | `{ids, folder?, addTags?, removeTags?}`; each row is checked on its own and answered `{updated, skipped: [{id, reason}]}` with `reason` one of `not_found`, `system`, `denied`, `tag_limit`, `widens` (the move would give someone access they lack, for a caller without `secrets.manage_global`); `widened: {id: [gains]}` lists what a `secrets.manage_global` holder's moves opened, each audited at warning as `secret_move_widened`. `PATCH /api/secrets/{id}` applies the same rule to a folder change (`403 err.secret.folder_rename_widens`) | — |
| `POST` | `/api/secrets` | `secrets.manage` | Stores a new secret. With `generate: true` the response is `{secret, value}` and the generated value is shown here only, once | — |
| `POST` | `/api/secrets/generate` | `secrets.manage` | Mints a value without storing it, so a client can show a strong password before deciding to keep it | — |
| `DELETE` | `/api/secrets/{id}` | `secrets.delete` | Removes a secret | `{id}`, `?force=` |
| `GET` | `/api/secrets/{id}` | `secrets.view` | Returns one secret's metadata, never its value | `{id}` |
| `PATCH` | `/api/secrets/{id}` | `secrets.manage` | Updates a secret's metadata only: description, kind, group, scope | `{id}` |
| `PUT` | `/api/secrets/{id}` | `secrets.manage` | Replaces a secret's value (rotation). With `generate: true` the new value is returned once, here only | `{id}` |
| `POST` | `/api/secrets/{id}/apply` | `secrets.apply` | Recreates containers and redeploys stacks so they run with the secret's current value; an empty `resources` means every stale resource | `{id}` |
| `GET` | `/api/secrets/{id}/impact` | `secrets.view` | Reports what uses a secret and what still runs an older version of it. A plugin's use (resource type `plugin`, such as a virtual machine's cloud-init password) is a one-time copy, reported `supported: false` and shown as **Copied once** | `{id}` |
| `GET` | `/api/secrets/{id}/references` | `secrets.view` | Lists what uses a secret | `{id}` |
| `POST` | `/api/secrets/{id}/references/prune` | `secrets.manage` | Deletes the reference rows for resources that no longer exist, or for the ones named in the body | `{id}` |
| `POST` | `/api/secrets/{id}/reveal` | `secrets.reveal` | Returns a secret's plaintext value. Needs a `secrets.reveal` step-up window on the session as well as the key. A two-person secret also needs an approved `approvalId`; a never secret is refused | `{id}` |
| `GET` | `/api/secrets/{id}/policy` | `secrets.view` | The secret's policy `{secretId, revealMode: default\|never\|two_person, revealApprovers, revealPrincipals, usePrincipals, onExpiry: warn\|block, pending?, pendingApprovalId?}`; a principal list is `[{type: role\|user, id}]` and `null` means no narrowing | `{id}` |
| `PUT` | `/api/secrets/{id}/policy` | `secrets.manage_policy` | Sets the policy (`PolicySpec`). 200 `{policy, applied: true}` when applied; 202 `{policy, applied: false, approvalId, expiresAt}` when it loosens a two-person or never policy, which a second person approves (category `secret.policy`). A global secret also needs `secrets.manage_global`. `409 err.secret.policy_no_approver` when nobody else could approve a two-person reveal; `503 err.secret.policy_approvals_unavailable` without the approvals module | `{id}` |
| `POST` | `/api/secrets/{id}/policy/apply` | `secrets.manage_policy` | Applies the held loosening `{approvalId}` once approved, within 15 minutes of the approval, by the person who asked. `409 err.secret.policy_not_pending` or `err.secret.reveal_approval_invalid` otherwise, and `409 err.secret.policy_changed` when the policy changed since the loosening was held (the approval covers the exact from/to change) | `{id}` |
| `POST` | `/api/secrets/{id}/reveal-requests` | `secrets.reveal` or `secrets.manage_global` | Asks for a two-person reveal `{reason}`; the caller must pass the reveal gate. 202 `{approvalId, expiresAt}` (category `secret.reveal`, approver key `secrets.approve_reveal`). `409 err.secret.reveal_request_not_needed` for a secret that is not two-person | `{id}` |
| `DELETE` | `/api/secrets/{id}/reveal-requests/{approvalId}` | `secrets.reveal` or `secrets.manage_global` | Withdraws the caller's own reveal request | `{id}`, `{approvalId}` |
| `GET` | `/api/secrets/{id}/move-review` | `secrets.view` | The open flag `{secretId, fromFolder, toFolder, referenceCount, movedBy, movedAt}` of a secret moved to another folder while in use, or `null`. List rows carry `moveReview: true` | `{id}` |
| `DELETE` | `/api/secrets/{id}/move-review` | `secrets.manage` | Marks the move reviewed (manage on the secret, folder grants included); audited as `secret.move_reviewed`. `?movedAt=` names the move being marked; a newer one answers `409 err.secret.move_review_stale` and stays flagged. `409 err.secret.move_review_none` when nothing waits | `{id}` |
| `GET` | `/api/secrets/sealed/{owner}/files` | `secrets.mount.view` | Names and sizes `[{name, size}]` of a sealed mount. Needs a step-up window; an API key gets `403 err.auth.sudo_required`. Audited as `secret_mount_view` before it is read; 404 `err.sealed.not_readable` when the volume is missing, not sealed or owned by another id | `{owner}`, `?env=` |
| `GET` | `/api/secrets/sealed/{owner}/content` | `secrets.mount.view` | One file `{path, content}` of a sealed mount, `Cache-Control: no-store`, rate limited to 60 an hour per user (`429`), audited before it is read | `{owner}`, `?env=`, `?path=` |
| `GET` | `/api/secrets/backup-key` | `secrets.backup_key.manage` | The active key `{configured, keyId, setBy, setAt, previousKeys}`; never the passphrase. No step-up; API keys allowed | — |
| `PUT` | `/api/secrets/backup-key` | `secrets.backup_key.manage` | Sets a new passphrase `{passphrase, keyId?}` (12 to 1024 characters); earlier keys stay. Needs a step-up window. `409 err.sealed.backup_key_duplicate` for a used key id | — |
| `GET` | `/api/secrets/sealed-storage/{env}` | `secrets.sealed_storage.manage` | `{envId, mode, root, verifiedState, verifiedAt, tpmSupported, unsupportedReason?}`. No step-up; API keys allowed | `{env}` |
| `PUT` | `/api/secrets/sealed-storage/{env}` | `secrets.sealed_storage.manage` | Sets `{mode: plain\|tpm}` and marks every sealed volume there for recreation at its next deploy; `tpm` is refused on a host without it. Needs a step-up window | `{env}` |
| `POST` | `/api/secrets/sealed-storage/{env}/setup` | `secrets.sealed_storage.manage` | Formats a TPM-encrypted disk file on the host through its native agent `{root?, sizeBytes?}` (defaults `/var/lib/mcharbor-sealed`, 1 GiB; the root must be that folder or one folder below it), then verifies it; the mode is not changed. Needs a step-up window; an API key gets `403 err.auth.sudo_required`. `400 err.sealed.setup_invalid`, `409 err.sealed.setup_needs_agent` (no native agent), `409 err.sealed.setup_busy`, `409 err.sealed.setup_failed` (script error in `detail`). Audited before the agent runs | `{env}` |
| `POST` | `/api/secrets/sealed-storage/{env}/verify` | `secrets.sealed_storage.manage` | Re-checks the sealed root `{root?}` and stores the result; answers the sealed storage state with `verification {state: verified\|manual\|failed, by: agent\|marker, root, at, checks}`. No step-up; API keys allowed | `{env}` |
| `POST` | `/api/secrets/{id}/rollback` | `secrets.manage` | Restores a historical value as the current one, without displaying it | `{id}` |
| `GET` | `/api/secrets/{id}/versions` | `secrets.view` | Lists a secret's rotation history, metadata only | `{id}` |
| `GET` | `/api/secrets/sources` | `secrets.view` | Lists the external secret sources the caller may view where each one lives (`secrets.view` in its environment, or installation-wide for a global source), with `available` saying whether an installed plugin serves each provider type. Never a credential | — |
| `GET` | `/api/secrets/sources/dangling` | `secrets.view` | Lists the references saved to an external source that was removed or renamed: `{source, ref, reason, resourceType, resourceId, resourceName?, environmentId?, removedAt?}`, with `reason` one of `removed`, `renamed`, `reapprove`. Names and ids only, never a value | — |
| `POST` | `/api/secrets/sources` | `secrets.manage_global` | Adds an external source: `{name, providerType, environmentId, config, credentialsSecretId, mode, cacheTtlSeconds}`. An empty `environmentId` makes it installation-wide. The login is a vault secret id; a `config` key shaped like a token or password is refused, and so is a name shaped like an id | — |
| `PUT` | `/api/secrets/sources/{id}` | `secrets.manage_global` | Replaces a source's settings and drops its cached values and copies | `{id}` |
| `DELETE` | `/api/secrets/sources/{id}` | `secrets.manage_global` | Removes a source with its copies and approvals. References to it fail from then on | `{id}` |
| `POST` | `/api/secrets/sources/{id}/test` | `secrets.use` | Checked where the source lives, whatever `?env=` says (send the source's own environment so the route gate passes). Signs in through the source's plugin and answers `{ok, reason?}`; `reason` is a fixed code, never the provider's text | `{id}` |
| `POST` | `/api/secrets/sources/sync` | `secrets.manage_global` | Fetches `{ref}` (`ext://<source>/<path>[#field]`) again and replaces its sealed copy; answers `{ref}`. Copy-mode sources only | — |

## Request bodies

**`POST` `/api/secrets`**: `name`, `description`, `kind`, `group` (the folder path), `scope`, `environmentId`?, `stackName`?, `value`, `generate`, `generateLength`, `autoApply`, `expiresAt`? (YYYY-MM-DD or RFC 3339), `rotateEveryDays`? (1–3650), `tags`? (at most 10)

**`POST` `/api/secrets/generate`**: `length`

**`PATCH` `/api/secrets/{id}`**: `description`?, `kind`?, `group`?, `scope`?, `environmentId`?, `stackName`?, `autoApply`?, `expiresAt`? (`""` clears), `rotateEveryDays`? (`0` clears), `tags`? (replaces; `[]` clears). Moving to another folder needs manage on both folders. Changing the scope, environment or stack of a secret a credential field links answers `409 err.secret.linked_scope_change` with `data.usedBy` (the linking rows, as on a refused delete); unlink first.

**`PUT` `/api/secrets/{id}`**: `value`, `generate`, `generateLength`

**`POST` `/api/secrets/{id}/apply`**: `resources`

**`POST` `/api/secrets/{id}/references/prune`**: `resources`

**`POST` `/api/secrets/{id}/reveal`**: `reason`, `approvalId`? (required for a two-person secret: the approved reveal request it spends; `403 err.secret.reveal_approval_required` without it, `409 err.secret.reveal_approval_invalid` for one pending, denied, expired, spent, older than 15 minutes or another person's; a never secret answers `403 err.secret.reveal_never`)

**`PUT` `/api/secrets/{id}/policy`**: `revealMode`, `revealApprovers` (1–3), `revealPrincipals` (null or `[{type, id}]`), `usePrincipals` (null or `[{type, id}]`), `onExpiry`

**`POST` `/api/secrets/{id}/policy/apply`**: `approvalId`

**`POST` `/api/secrets/{id}/reveal-requests`**: `reason` (at least 10 characters)

**`POST` `/api/secrets/{id}/rollback`**: `version`

**`PUT` `/api/secrets/backup-key`**: `passphrase`, `keyId`? (letters, digits, dot, dash, underscore; a fresh id is made when empty)

**`PUT` `/api/secrets/sealed-storage/{env}`**: `mode` (`plain` or `tpm`), `root`? (for `tpm`: `/var/lib/mcharbor-sealed` or one folder directly below it, else `400 err.sealed.storage_mode_invalid`)

## Related

- [Secrets](../../screens/security/secrets.md): the screen, kinds, groups and references
- [Sealed secret mounts](../../secrets/README.md): what sealed means, backups, the TPM folder
- [Authentication](./auth.md): `POST /api/auth/sudo`, the step-up window
