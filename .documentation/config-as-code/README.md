# Configuration as code

**Settings → System → Configuration as code** · `?tab=config-sync` · `mcharbor config`

McHarbor can export part of its configuration as YAML documents, one per resource, and
import them back through a **reviewed plan**: every create, change and delete is listed with
its field diff before anything is applied. It is the path for keeping configuration in Git
without Terraform.

Permission keys on this page: `config_sync.view`, `config_sync.manage`, and each kind's own
keys (`updates.*`, `alerts.*`, `stacks.*`, `roles.*`, `environments.*`, `rbac.policies.*`,
`workflows.*`).

| Page | Covers |
|---|---|
| [Git source](git-source.md) | Reading the bundle from a folder of a Git repository, proposing or applying each new commit |
| [ABAC policies](abac-policies.md) | The `AbacPolicy` kind: widening, deny rules, the keys an import needs |
| [Workflows](workflows.md) | The `Workflow` kind: how node credentials are exported and checked on import |

## Kinds

| Kind | Zip folder | Imported | Keys the kind uses (view / manage / delete) |
|---|---|---|---|
| `Environment` | `environments` | **No, export only** | `environments.view` |
| `Role` | `roles` | Yes | `roles.view` / `roles.manage` / `roles.manage` |
| `AbacPolicy` | `abac-policies` | Yes ([details](abac-policies.md)) | `rbac.policies.view` / `rbac.policies.manage` / `rbac.policies.manage` |
| `UpdatePolicy` | `update-policies` | Yes | `updates.view` / `updates.manage` / `updates.manage` |
| `AlertRule` | `alert-rules` | Yes | `alerts.view` / `alerts.manage` / `alerts.delete` |
| `Stack` | `stacks` | Yes | `stacks.view` / `stacks.manage` / `stacks.delete` |
| `Workflow` | `workflows` | Yes ([details](workflows.md)) | `workflows.view` / `workflows.manage` / `workflows.delete` |

`GET /api/config-sync/kinds` lists them. A kind is planned and applied in this order:
environments, roles, ABAC policies, update policies, alert rules, stacks, workflows.

- **Environments** carry the connection type and the settings (timezone, retention,
  auto-update window and so on), with `connection: redacted`. Socket paths, hosts, ports,
  TLS material, SSH details and agent tokens are never written, and an environment is never
  created or changed by an import.
- **Roles**: only custom roles. Built-in roles are never exported, changed or deleted, and a
  file cannot claim a built-in role's name (*Built-in roles cannot be imported*).
- **Stacks** are matched by name and environment. `environment` is **immutable** on an
  existing stack: a file that moves a stack to another environment is invalid. The stack
  that runs McHarbor itself is not changed by an import (the step fails with *this stack runs
  McHarbor itself and is not changed by an import*).
- **Alert rules** name their environments and notification channels by name, not id.

## Documents

```yaml
apiVersion: mcharbor.io/v1
kind: UpdatePolicy
metadata:
  name: Nightly updates
spec:
  containerMatch: "*"
  imageMatch: "*"
  schedule: 0 3 * * *
  strategy: semver
  autoRestart: true
  enabled: true
  minImageAgeHours: 24
  scanGate: no_new_critical
  rollbackOnUnhealthy: true
  healthTimeoutSeconds: 120
  settleSeconds: 30
```

- `apiVersion` must be `mcharbor.io/v1`; unknown top-level fields are refused.
- `metadata.name` is the **identity**. Resources are matched by name, because ids differ
  between the instance that exported and the one importing. It is required and at most 200
  characters. Two resources of a kind sharing a name make the plan invalid (*Several
  existing resources share this name*); two documents of one name too (*The files define
  this resource more than once*).
- A spec is checked against the kind's own rules, with unknown fields refused. Optional
  switches left out (such as `enabled`, or an update policy's `rollbackOnUnhealthy`,
  `healthTimeoutSeconds` and `settleSeconds`) take the default the form would.
- A name that does not resolve to an environment or channel (`id:<id>` is accepted for an
  object that no longer has a name) is invalid: *No single environment has this name* or
  *No single communication channel has this name*.

## Export

**Export** card: choose the **Resource kinds** and the **Format**, then **Export**.

| Format | Result |
|---|---|
| **One YAML file** (`yaml`, default) | One multi-document stream, `application/yaml` |
| **Zip with one file per resource** (`zip`) | `<folder>/<name>.yaml` per resource |

`GET /api/config-sync/export?kind=&format=` (`config_sync.view`). `kind` may repeat or be
comma-separated, by kind or folder name, case-insensitive; all kinds when omitted; an unknown
one answers *That resource kind cannot be exported*. The file is named
`mcharbor-config-YYYYMMDD-HHMM.yaml` or `.zip`, is sent `no-store`, and each export is
audited (`config_sync.export`).

**Export never reveals what the caller could not already read.** Each kind is filtered by its
own view key: `config_sync.view` is global, but a kind you lack its key for is left out, and
for an environment-scoped kind only the resources in environments you hold the key on are
written.

## Secrets

A secret is never written to a file and never accepted from one.

- A stack variable marked secret, a variable McHarbor's own keys were copied into, and a
  variable whose value looks like a credential, are exported as a reference named after the
  variable: `DB_PASSWORD` becomes `${secret:DB_PASSWORD}`. A value that already is a
  `${secret:NAME}` reference stays one. `NAME` is upper case letters, digits and `_`, up to
  64 characters.
- A literal credential inside a **compose file** is replaced by the mask `••••••••`;
  references stay readable.
- On import, a document with a literal credential in a secret field is invalid (*A secret
  field holds a literal value; use a ${secret:NAME} reference*), and so is a masked value in
  a **new** stack (*A masked value can only keep an existing value; a new stack needs
  references*). Both block the plan.
- A masked value or an unchanged reference on an **existing** stack keeps the value already
  stored, so exporting, editing something else and importing back does not overwrite a
  secret.

An import stores the reference as written; it does not create the vault secret. Create the
secret in the vault yourself so the reference resolves where the stack uses it.

## Import: plan, then apply

**Import** card: pick a `.yaml`, `.yml` or `.zip` file, optionally switch on **Delete
resources the files do not mention**, then **Plan import**.

`POST /api/config-sync/plan` (`config_sync.view`) changes nothing. Only kinds that **appear in
the files** are compared, so a file of roles never reports or prunes alert rules.

| Step | Meaning |
|---|---|
| **Create** | In the files, not in McHarbor |
| **Change** | In both, with a field diff (a list counts as one field) |
| **Delete** | In McHarbor, not in the files, **and Prune is on** |
| **Unmanaged** | In McHarbor, not in the files, Prune off: reported, never touched |
| **Invalid** | The document cannot be applied; the reason is shown |
| **Export only** | An `Environment` document; read for reference, never imported |

Unchanged resources produce no step. The summary counts create, change, delete, unmanaged,
invalid, read-only, unchanged and denied steps.

A kind in the files that you cannot view is **skipped**: nothing of it is compared and no
current state is revealed (*`<kind>` was not compared: requires the `<permission>` permission*).

Whether you may view a kind is asked of RBAC for each environment, not inferred from the resources you
can see. A caller who holds `stacks.view` and `stacks.manage` only on one environment can therefore plan and
create the first stack there; every step is still checked against its own environment, so the same bundle aimed at
another environment is shown as skipped.

A `${secret:NAME}` reference in a stack that no vault secret answers at the stack's scope (stack, environment,
global or application) produces a **warning** in the plan response (`warnings[]`, code `secret_missing`), in the
plan view (*`<kind>` `<name>`: `<field>` references the secret `<NAME>`, which is not visible at its scope yet*) and as a
`WARNING:` line from `mcharbor config plan`. It never blocks an apply, because the secret may be created before the
stack is deployed. Only existence is checked; no value is read.

Invalid reasons you may see: `apiVersion` other than `mcharbor.io/v1`, a missing or too-long
name, an unknown kind, a duplicate document, an ambiguous name, an unknown environment or
channel, a built-in role, a literal or masked secret, an immutable field, a spec that is
not valid for its kind, a workflow reference the vault does not hold (*References a secret the
vault does not hold; create it first*), or a plugin-owned ABAC policy (*Owned by a plugin and
cannot be imported*).

A step that **widens access** (today only `AbacPolicy` steps) is marked *Widens access*, and
the plan says how many there are (*N steps widen access. Applying them grants permissions
someone does not hold today.*). Such a step may also name keys under *Also requires*; see
[ABAC policies](abac-policies.md).

### Apply

**Apply plan** asks for confirmation (a plan that deletes says *This plan deletes N
resources. A delete cannot be undone.*) and posts the bundle again with the reviewed plan's
`fingerprint` to `POST /api/config-sync/apply` (`config_sync.manage`).

- **Stale-plan refusal.** The server re-plans, and the fingerprint covers the desired
  documents, the current state of every kind in scope, and the prune setting. If anything
  changed since the plan, apply answers 409 *The configuration changed since this plan was
  made; plan again before applying* and changes nothing.
- **Invalid plans are refused.** One invalid document blocks the whole apply (400 *The plan
  contains invalid documents; fix them before applying*).
- **Per-step permission.** `config_sync.manage` is never enough on its own. Each step needs
  the kind's own manage key (or delete key for a delete) **on the step's environment**. A
  step you lack it for is shown in the plan (*Skipped on apply: requires the `<key>`
  permission*), skipped on apply, and counted as skipped. When you hold none of them the
  button is disabled.
- **Order and failure.** Steps run in plan order. Apply **stops at the first failed step**:
  the steps after it are reported `not_run`. Steps already applied are not rolled back.
- **Result.** *N applied, M skipped, K failed*, with each failure's message.
- **Widening needs acceptance.** A plan with an allowed step that widens access is refused
  with 409 *This plan widens access; review the widening steps and confirm them before
  applying* unless the request carries `acceptWidening: true`. The confirmation dialog shows
  *N steps widen access. Confirming accepts them.* and sends it; the CLI needs
  `--accept-widening`.
- Applying role changes invalidates the permission cache so the new grants apply at once.

Bundle limits: 8 MiB of YAML or zip, a zip with at most 2000 files and 32 MiB uncompressed,
and 5000 documents. Past them the request is refused with *The configuration bundle is too
large*; a file that is not McHarbor YAML with *The configuration files could not be read as
McHarbor YAML*.

### Prune

Prune is off by default. With it on, every resource of a kind in the files that the files
do not mention becomes a **Delete** step, subject to that kind's delete key. A deny ABAC
policy is the exception: it is never deleted by prune and shows as *Export only* with *Deny
policies are never deleted by an import; remove it in the policy editor*. Deletes are not
undoable, so the interface and the CLI both require an explicit confirmation. A kind that is
absent from the files is never pruned.

## API routes

All under `/api/config-sync`, global scope.

| Route | Permission |
|---|---|
| `GET /kinds` | `config_sync.view` |
| `GET /export?kind=&format=` | `config_sync.view` |
| `GET /runs?mode=&status=&from=&to=` | `config_sync.view`; paginated, newest first. Each recorded run has `user`, `mode` (`plan` or `apply`), `prune`, `created`, `changed`, `deleted`, `skipped`, `failed` and `status` (`success`, `failed`, `refused`, `error`) |
| `POST /plan` body `{ format, content, prune }` | `config_sync.view` |
| `POST /apply` body `{ format, content, prune, fingerprint, acceptWidening? }` | `config_sync.manage`, then each step's kind key |
| `GET /git-source`, `POST /git-source/plan` | `config_sync.view`; see [Git source](git-source.md) |
| `PUT /git-source`, `DELETE /git-source`, `POST /git-source/apply` | `config_sync.manage`; see [Git source](git-source.md) |

`format` is `yaml` (content is the YAML text) or `zip` (content is the base64 of the zip).

## CLI

`mcharbor config`

| Command | Permission | Notes |
|---|---|---|
| `config export [--kind K]... [--format yaml\|zip] [--output-file F] [--output-dir D] [--force]` | `config_sync.view` | Stdout by default. `--output-dir` writes one `<kind>/<name>.yaml` per resource and refuses to overwrite without `--force`. A zip is refused on a terminal. |
| `config plan -f <file\|folder> [--prune]` | `config_sync.view` | Changes nothing. A folder is every `.yaml` and `.yml` under it, a `.zip` is sent as is. `-o json` for scripts. |
| `config apply -f <file\|folder> [--prune] [--accept-widening]` | `config_sync.manage` + kind keys | Plans first, refuses when the plan has invalid documents, prints the summary, then asks. A plan that deletes needs `--confirm config`; otherwise `--yes` skips the prompt. A plan that widens access needs `--accept-widening`. |
| `config git show\|set\|plan\|apply\|remove` | see [Git source](git-source.md) | The Git source. |

## Audit

| Action | Severity | When |
|---|---|---|
| `config_sync.export` | info | An export, with the document count |
| `config_sync.create`, `.change` | info | Each applied step, on the kind's own entity type; `warning` if the step failed |
| `config_sync.delete` | warning | Each pruned resource |
| `config_sync.apply` | success, or error when a step failed | The whole apply, with applied, skipped and failed counts |

Each step row carries the plan fingerprint, so a whole apply can be found from any of its
steps. Planning is not audited.

## What goes wrong

| Message | Cause and fix |
|---|---|
| *The configuration changed since this plan was made; plan again before applying* (409) | State or files changed between plan and apply. Plan again. |
| *The plan contains invalid documents; fix them before applying* (400) | See the Invalid rows. |
| *This plan widens access; review the widening steps and confirm them before applying* (409) | The request did not accept widening. Review the *Widens access* rows, then confirm (CLI: `--accept-widening`). |
| *Fix the invalid documents before applying.* | The Apply button is disabled until the plan has none. |
| *You hold the permission for none of the steps in this plan.* | Ask for the kind's manage key. |
| *Planning the import failed*, *Applying the configuration failed*, *Exporting the configuration failed* | Server-side failure; the cause is under Details. |

## Related

- [Settings: System](../settings/system/README.md)
- [Container update policies](../settings/updates/containers/README.md): the `UpdatePolicy` kind
- [CLI](../cli/README.md)
