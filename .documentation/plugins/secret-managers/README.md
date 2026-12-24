# External secret managers

A stack can read a value that lives in another secret manager instead of the McHarbor vault. Install
the plugin for that manager, add a **source** under **Security → Secrets → External sources**, and
reference it in a compose or env file:

```text
${secret:ext://<source>/<path>[#field]}
```

The value is resolved server-side at deploy time, exactly like `${secret:NAME}`. Nothing in the file is
a credential, and the value never reaches the browser.

## The plugins

| Plugin | Manager | Signs in with | Reference |
|---|---|---|---|
| `secrets-vault` | HashiCorp Vault, OpenBao (KV v2) | Token, or AppRole `{"role_id","secret_id"}` | `ext://bao/app/db#password` |
| `secrets-infisical` | Infisical, cloud or self-hosted | Machine identity, universal auth `{"client_id","client_secret"}` | `ext://inf/backend/DB_PASSWORD` |
| `secrets-bitwarden` | Bitwarden Secrets Manager (US, EU, self-hosted) | Machine account access token | `ext://bw/<secret-id>` |
| `secrets-1password` | 1Password | Service account token, or a Connect server token | `ext://op/<vault>/<item>#<field>` |
| `secrets-keeper` | Keeper Secrets Manager | Application device configuration (base64) | `ext://keeper/<record-uid>#password` |

Each plugin's own README (in `src/plugins/Plugins/<slug>/`) lists its settings. **LastPass is not
offered**: LastPass has no supported, non-interactive machine API for reading secrets (its Enterprise
API manages users and shared folders, and `lpass` needs a person's master password), so there is no
safe way to sign in as a service.

## Setup guide

Each of these plugins has a step-by-step guide. Under **Security → Secrets → External sources**, choose
**Add source**, pick the provider and press **Setup guide** under it. The guide opens next to the form and
covers creating a login with read-only access in that manager, storing it as a global vault secret,
filling in the form, and an example reference. It is also there when you edit a source.

The button appears only when the installed plugin version contains a guide: `2026.12.01` or later for these
five. Update an older one under **Plugins**.

## Sources

A source is a name, a provider type, non-secret settings (address, mount, project) and **a vault secret
holding the login**. The login is never a setting: the API has no field for it, and a setting named like
a token, password, secret id, client secret, API key or private key is refused. Adding, changing or
removing a source needs `secrets.manage_global`.

A source is either **installation-wide** or scoped to **one environment**. An environment source can be
referenced only from that environment, and `secrets.use` is checked there; an installation-wide source
needs `secrets.use` installation-wide. A build may only use a source scoped to its builder environment.

The source name is what references use, so renaming a source breaks references to it. A name shaped
like a source id (20 characters of `0-9a-v`) is refused, so a reference always names one source.

Self-hosted addresses on plain `http://` are refused unless the source turns on **Allow plain HTTP**
(the login would cross the network unencrypted, and the form warns). An address on the McHarbor host
itself (loopback) is refused unless the source turns on **Allow loopback**. Keeper has no self-hosted
address, so it always refuses both.

## Approval at save time

Storing a value that contains `${secret:ext://<source>/...}` anywhere McHarbor keeps references (stack
environment, container environment, build arguments and git token) **approves** that reference for that
one resource. Saving needs `secrets.use` on the source; the approval records the source, the reference,
the resource, its environment and who approved it. Someone without `secrets.use` on the source may
re-save a reference that is already approved for that resource, but cannot add one.

An approval belongs to one resource in one environment, under an id that is never reused:

- a **stack** or a **build definition** by its own id;
- a **container** by the id Docker assigned it, never its name. On create the approval is recorded
  under a one-off id and moved onto the Docker id once the container exists (dropped if the create
  fails); a recreate moves it from the old container's id to the new one.

Deleting the stack, build definition or container deletes its approvals, so a new one under the same
name starts with none. A resource with no environment can reach installation-wide sources only.

McHarbor's own container is recreated by a detached helper that starts the replacement after McHarbor
has stopped, so its approvals are parked under a key for its environment and claimed by McHarbor's own
new container (detected from where the process runs, never from a name or image) on its next recreate.

### GitOps

A repository may only bring in what its stack's Git source lists under **Allowed vault secrets**, and an
`ext://` reference is listed the same way. Listing one *is* the approval for that stack: it needs
`secrets.use` on the source and records the approval under the stack's id and environment, the resource
a deploy resolves under. A push or promotion then saves the stack's variables with nobody behind it, so
an `ext://` value it brings in is saved only because of that approval, and one never approved is
refused before anything is fetched.

The allow-list, the container link checks and the resolver read `ext://` with one grammar: a lowercase
source, no `.` or `..` path segment, letters, digits and `_.@:+-` in the path, at most one `#field`.
The vault never answers for an `ext://` name.

At deploy time only an approved reference resolves, whoever runs the deploy (a background run included).
An unapproved one stops the deploy with `... is not approved for this resource`. So a reference typed
into storage by any other route cannot borrow the system's access.

Not approvable yet, so refused at run time: workflow node settings (a node has no stable, workflow-scoped
id at run time), agent deploy credentials and a plugin's secrets handle. Config links already accept only
vault secrets.

## Modes

| Mode | What happens on a deploy |
|---|---|
| **Keep a sealed copy** (default) | The first deploy fetches the value and keeps it sealed (AES-256-GCM) with the source, in its own table. It is **not** a vault secret: the vault list does not show it and `${secret:NAME}` cannot read it, only the same `ext://` reference can. Later deploys read the copy, so they keep working while the manager is down. `mcharbor secrets sync <ref>` (or `POST /api/secrets/sources/sync`, which needs `secrets.manage_global`) fetches it again and replaces the copy. Changing or removing the source drops its copies; a master-key rotation re-seals them. |
| **Fetch and cache** | Fetched and kept in memory for the cache time (10 s to 24 h, default 5 min), then fetched again. Changing or removing the source drops its cache. |
| **Fetch every time** | Fetched on every deploy and never stored anywhere. |

## Audit, timeouts and errors

- Every fetch from a manager is audited as `secret_source.copy`, `secret_source.fetch`,
  `secret_source.sync` or `secret_source.test`, with the reference, the mode and the outcome. Never the
  value or the login. A copy-mode read of an existing copy and a cache hit are not fetches.
- A fetch, a sync and a test are each bounded at **10 seconds**. A deploy whose fetch times out or
  fails stops, and the error names the reference:
  `external secret ext://bao/app/db#password was not fetched within 10s`.
- The error carries a fixed reason (`unavailable`, `source_not_found`, `not_found`, `denied`, `timeout`,
  `failed`, `not_approved`). A manager's or plugin's own error text is never passed on, because it can
  echo a token. A refused unapproved reference is audited as `secret_source.refused`.
- In build logs an external value is masked wherever it appears, including inside a longer string.
  A build fetches each external value once, however often an argument repeats it.
- Testing a source needs `secrets.use` where the source lives, and the source list shows only the
  sources you may view there (`secrets.view` in that environment, or installation-wide for a global one).

## Who the fetch runs as

The host calls the plugin's `get` route in-process, as the person who started the deploy or, for a
background deploy, as the system. Access was decided when the reference was saved (see *Approval at
save time*), so the plugin route's own `secrets.use` gate is a second line only.

1Password's service-account mode keeps one SDK client per token, so only the first fetch pays the SDK's
start-up cost (a second or two).

## The vault picker

Shift + right-click in a text field opens the vault picker. Its **External** tab builds a reference:
choose a source, type the path and (optionally) the field, and insert. The tab is not shown when the
picker links a credential field, because a link needs a vault secret.

## References to a removed source

Removing a source deletes its approvals, so a stack, container or workflow that saved `ext://bao/...` fails on its next deploy. McHarbor keeps one record per such reference when the source is removed and lists it under `GET /api/secrets/sources/dangling` (`secrets.view`) and in the **Secrets Hygiene** report, in a section named *References to removed secret sources*. Each row has the resource (a stack by its name), the reference, and why: `removed`, `renamed` (the saved text names the old name) or `reapprove` (a source of that name exists again, but approvals do not carry over). A row clears when the reference is approved again, dropped from the stack's allow-list, or its resource is deleted. References to sources removed before this record existed are not listed.

## CLI

```bash
mcharbor secrets source list
mcharbor secrets source add bao --provider vault --credentials BAO_TOKEN \
  --set address=https://bao.example.com:8200 --set mount=kv
mcharbor secrets source test bao
mcharbor secrets source remove bao --confirm bao
mcharbor secrets source dangling
mcharbor secrets sync 'ext://bao/app/db#password'
```

## For plugin authors

A manager plugin declares the `secret-source` capability; see
[Capabilities](../../development/contracts/capabilities.md#secret-source).
