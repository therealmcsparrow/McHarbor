# Secrets

**Secrets** is McHarbor's built-in credential vault. You store a credential once, reference
it as `${secret:NAME}` from a stack, a container or a workflow, and McHarbor substitutes
the real value server-side at the moment it invokes Docker, never before, and never in
anything it sends to your browser.

Reach it from **Security → Secrets**. The section requires `secrets.view`.

It sits with the rest of the application's access control rather than under Docker: the
vault holds registry passwords, git credentials, SMTP settings, TLS certificates, OIDC
client secrets and agent enrolment tokens, none of which is a Docker concept. Stack
environment variables were simply the first thing it served.

## What the vault does, and what it does not

**It does:**

- Encrypt every stored credential at rest with AES-256-GCM, so a copy of the database, a
  volume snapshot, a backup archive or a support bundle carries ciphertext rather than
  passwords.
- Put access behind RBAC, with reading a *value* gated far more tightly than reading the
  list.
- Record every disclosure in the tamper-evident audit log.
- Let you reuse one credential across many stacks and rotate it in one place, and tell you
  exactly what is still running the old value afterwards.
- Keep `${secret:NAME}` in your compose file and your database instead of the password.

**It does not, and cannot:**

- Hide a value from `docker inspect` once the container is running, *unless you turn on
  file mode*, below. By default the resolver hands the plaintext to Docker, so anyone
  holding `stacks.manage` or `containers.manage` can reference a secret in a throwaway
  workload, deploy it, and read the value out. The vault is a hard boundary against
  someone holding only `secrets.view`, against API keys, and against anyone reading the
  database directly. It is not a boundary against someone who can deploy.
- Protect against compromise of the McHarbor host itself. The master key lives beside the
  database (or comes from `ENCRYPTION_KEY`), so this protects exfiltration of the *data*,
  not of the *machine*.

## File mode: keeping the value out of the environment

By default a `${secret:NAME}` reference is replaced with the plaintext and handed to
Docker as an ordinary environment variable, where `docker inspect`, `docker compose
config` and the container's own `/proc/1/environ` all show it.

**File mode** changes the delivery. Turn it on and McHarbor instead:

1. writes each referenced value into a file inside a dedicated, read-only Docker volume
   (`mcharbor-secrets-<id>`), mode `0400`;
2. mounts that volume at `/run/secrets`;
3. sets `<VAR>_FILE` to the file's path, and does **not** set `<VAR>`.

So `POSTGRES_PASSWORD=${secret:PG_PW}` becomes
`POSTGRES_PASSWORD_FILE=/run/secrets/POSTGRES_PASSWORD`, and the password itself appears
in no inspect output, no `docker ps` view, and no process environment.

### It is opt-in, per workload

The toggle appears in three places, and defaults to off in all three:

| Where | Applies to |
|---|---|
| **Containers → Create**, Environment section | that container |
| **App Store → Install**, environment step | the stack the install creates |
| **Stack → Environment tab** | that stack, from its next deploy |
| **Container detail → Recreate** | an existing container, on the replacement |

### Changing it on a container that already exists

Docker fixes a container's environment and its mounts at creation, so switching file mode
on or off is always a recreate; there is no live toggle. The **Recreate** confirm dialog
on the container detail page therefore carries the switch, pre-set to how the container
was built. Confirming replaces the container with one built the other way.

For that to be possible at all the container has to remember its own references: a
running container's environment holds the *resolved* value, and `${secret:NAME}` is gone
from it. McHarbor stores the references (secret **names**, never values) in a
`com.mcharbor.secret-refs` label at create time and restores them before re-planning. The
switch is therefore only offered on containers that carry that label or are already in
file mode; on anything else it would have nothing to convert.

Turning it off removes the secret volume once the old container is gone, so the files do
not outlive the decision.

For a stack, McHarbor writes a generated `docker-compose.mcharbor-secrets.yml` beside your
own file and deploys that one. Your compose file is never edited, so a GitOps-managed stack
keeps a clean `git diff`. Turning file mode off deletes the generated file again.

### The image has to support it

This is the whole of the catch. `<VAR>_FILE` is a docker-library convention, not a Docker
feature: the image's entrypoint has to look for it. Most official database, proxy and
queue images do: `POSTGRES_PASSWORD_FILE`, `MYSQL_ROOT_PASSWORD_FILE`,
`MARIADB_PASSWORD_FILE`, `REDIS_PASSWORD_FILE` and similar. An image that does not read
the `_FILE` variant will start with no credential at all, and usually fail loudly on
first connection. Turn file mode on for a workload you have checked, not for everything.

Two further limits worth stating plainly:

- **Only a whole-value reference becomes a file.** `DB_PASSWORD=${secret:PG_PW}` does.
  `DATABASE_URL=postgres://app:${secret:PG_PW}@db/app` cannot: the value is a fragment of
  a larger string, so it is resolved inline as before and stays visible in the
  environment. The install and create forms tell you which variables were converted.
- **It is not a boundary against the Docker socket.** Anyone who can reach the daemon can
  `docker exec` into the container and `cat /run/secrets/POSTGRES_PASSWORD`. File mode
  removes the value from the *metadata* every read-only Docker viewer can see; it does not
  remove the daemon's authority over its own containers.

### The container Files tab needs `secrets.reveal`

The mount is real, so the container's *Files* tab could browse straight into it. It cannot.

- `/run/secrets` is **hidden** for anyone without `secrets.reveal`: the quick-access card
  is gone, and the directory is filtered out of a listing of `/run`, so the path is not
  even advertised.
- Asking for it directly returns **403** with *Reading the secret mount requires the
  secrets.reveal permission*. Reading a file under it, writing, renaming, chmod-ing and
  deleting are all gated the same way.
- Every attempt is audited, permitted or not, at **warning** severity:
  `secret_file_list`, `secret_file_read`, `secret_file_write`, each with a `_denied`
  counterpart. A permitted read is still a credential leaving the vault, so it is logged
  as loudly as a refused one.

This gate is the file browser only. It is not a second boundary against the Docker socket
(the caveat above still holds), and it does not yet ask for the step-up window and
written reason that *Reveal* on the secret itself requires.

### Every mount and volume is audited in the Files tab

Wider than secrets, and for the same reason: data on a volume outlives the container that
wrote it. When a browsed path falls inside any mount, the audit row names it.

| Action | Written when |
|---|---|
| `file_list` | a directory inside a mount is listed |
| `file_read` / `file_download` | a file inside a mount is opened or downloaded |
| `file_save`, `file_upload`, `file_mkdir`, `file_rename`, `file_chmod`, `file_delete` | the change succeeds, anywhere in the container |

Each row carries `mount=<destination>`, `volume=<name or bind source>` and `type=`, and
the innermost mount wins when they nest: `/data/pgdata` is never attributed to `/data`.
Reads **outside** a mount are deliberately not logged: browsing a container's own ephemeral
filesystem is the bulk of the traffic, and a log nobody can read through is a log nobody
reads. Mutations are logged wherever they land.

## Using a secret

1. **Create it.** *New secret* asks for a name (`DB_PASSWORD`; uppercase, digits and
   underscores, starting with a letter), a value (paste one, or press the generate button
   for a strong one from `crypto/rand`), a kind, and a scope.
2. **Reference it.** In a stack's environment variables, an App Store install form, or a
   workflow node, use the picker or type `${secret:DB_PASSWORD}`.
3. **Deploy.** McHarbor resolves the reference immediately before calling Docker. Nothing
   is cached; a rotation takes effect on the next deploy.

### Shift + right-click any field

Anywhere in McHarbor, hold **Shift** and right-click a text or number input and a picker
opens listing your stored secrets. Choose one and the field receives its `${secret:NAME}`
reference. The picker shows names and scopes only; it cannot read a value, and neither
can the endpoint behind it.

The list is a **tree** (scope, then kind, then group, then the secrets themselves), with
every branch collapsible, so a vault of eighty credentials is navigated rather than
scrolled. Scopes appear in resolution order (stack, environment, global, application) and
secrets with no group sit under **Ungrouped**, last within their kind. Typing in the search box
expands the whole tree for as long as the query is there: a collapsed branch hiding a match
is the one thing a search must never do.

A plain right-click, without Shift, gives you the browser's own menu as always, and the
picker never appears for an account without `secrets.view`.

To write a literal `${secret:NAME}` that should *not* be substituted, escape it as
`$${secret:NAME}`.

**A missing reference fails the deploy.** McHarbor will not substitute an empty string;
that is how a database ends up running with a blank root password.

### Saving a reference needs `secrets.use`

Typing a secret's name into a field is not enough to use it. When you save a
`${secret:NAME}` reference in one of these places, you need `secrets.use` at the secret's
scope (a global secret needs a global grant, an environment secret a grant on its
environment):

- a stack's environment variables: creating a stack, editing it, the **Environment** tab and
  `mcharbor stack env set` (`POST /api/stacks`, `PUT /api/stacks/{name}`,
  `PUT /api/stacks/{name}/env-vars`), and a `.env` import;
- an App Store install, including a catalog default that names a vault secret;
- a workflow node's configuration, when you save the canvas or import a workflow;
- a build definition's Git token and build arguments.

The save records the link: which secret, for which stack, node or build, and for which
field. The vault's **Used by** list shows it, and the save's audit entry names it in its
details (`secrets_linked=FIELD=NAME`). Saving a value that is already recorded, or that is
unchanged from what is stored, needs nothing more, so someone without `secrets.use` can
still edit the rest of the stack.

Without the grant the save is refused with 403, and the message names the variable or field
and the secret. A missing secret and a host-managed secret give the same refusal, so a save
cannot be used to find out which names exist. The vault picker in the stack and App Store
forms, and the Shift + right-click picker, show secrets you cannot use greyed out, with the
key in the tooltip.

**Only recorded references resolve.** A stack deploy, a workflow run and a build resolve a
vault reference only when a save recorded it for that resource and field, and only for the
same secret: if a new stack- or environment-scoped secret with the same name now takes
precedence, the reference fails until someone with `secrets.use` saves it again. The deploy,
run or build fails naming the variable and the secret. A workflow node's record is keyed on
the workflow and the node together, so a node in one workflow never borrows another's.

A workflow node with no **environment** setting runs in whatever environment its trigger or
caller supplies. Saving it records the reference for every secret of that name it can reach:
the global one, and each environment's own secret that you hold `secrets.use` on.

**GitOps pushes.** A push has no person behind it. A reference that a pushed `.env` adds is
stored and recorded only when every secret it names is on the stack's **Allowed vault
secrets** list, which someone holding `secrets.use` set. The push audits the links it
recorded as `gitops.push.secrets_linked`, naming the stack, the commit and the user who last
saved the Git source. A reference that is not on the list refuses the whole push, as before.

References stored before this check existed are recorded once, on the first start after the
upgrade, and audited as `stack.secret_references_seeded`,
`workflow.secret_references_seeded` and `build.secret_references_seeded` (user
`mcharbor-upgrade`).

- **A resource that cannot be read is skipped**, so the recording always finishes. For
  example, a stack whose stored variables no longer decrypt, a workflow whose canvas does
  not decrypt, is empty (NULL) or is not valid JSON, or a build definition whose stored JSON
  cannot be read. It is audited as `stack.secret_references_seed_skipped` (or `workflow.` / `build.`),
  naming the resource and the reason, never a value. Once the recording has finished, that
  resource's references are refused until someone holding `secrets.use` saves it once.
- **Until the recording has finished**, a stack, workflow or build last saved before the
  upgrade does not refuse a reference for lacking a record. Using it there never creates a
  link either. A resource saved or created after the upgrade is checked straight away.
- **A recording that fails or that another node is still running** is retried in the
  background, after 30 seconds and backing off to every 10 minutes. After five tries it is
  logged as an error and audited as a warning (`stack.secret_references_seed_incomplete`, or
  `workflow.` / `build.`), so the audit log shows it.
- **A backup restored before the recording has finished** brings back the stored timestamps of
  the time it was taken, so a resource saved after the upgrade but before the restore reads as
  older than the upgrade again and is not checked until the recording completes. Let the
  recording finish (it audits `*.secret_references_seed_incomplete` if it cannot), or save the
  resource once as someone holding `secrets.use`, after a restore in that window.
- **The recording's state is visible in the audit log only.** Health and system information
  have no place for a module's status yet.
- **A secret created after the upgrade.** A reference whose secret did not exist at that
  moment is not recorded. After you create the secret, save the stack, workflow or build
  once as someone holding `secrets.use`. `ext://` references keep their own per-source approval, described under
[external secret managers](../../plugins/secret-managers/README.md).

### Link a secret to a credential field

A credential field can point at a vault secret instead of holding its own value. These fields take a link:

- Registry: password.
- Git repository: credential, API token and SSH key passphrase.
- Storage location: password, private key, passphrase, CA certificate, client certificate, client key, access key id, secret access key and client secret.
- AI provider: API key and OAuth client secret.
- Identity provider: client secret.
- Environment (TLS connection): CA certificate, client certificate and client key.
- Plugin settings: the secret fields of communication channels and identity providers, such as an SMTP password or an LDAP bind password.

To link a field:

1. Press **From vault** on the field and pick a secret. Once linked, the field shows `NAME · vN` and an **Unlink** button.
2. To make a new secret on the spot, press **New secret** in the picker. It creates the secret and links it in one step. The Shift + right-click picker has the same button and inserts the new secret.
3. Save the form.

A row with no environment links **global** secrets only. An environment's TLS fields also take that environment's own secrets.

For plugin settings, use the **Link settings to the vault** block in the create or edit dialog of the channel or identity provider; the identity-provider wizard shows it on its Configure step, with the client secret link above it. A field linked while creating needs no typed value. Typing stays in the plugin's own form: there, Shift + right-click a field and choose a secret. That inserts `${secret:NAME}`, and McHarbor turns it into a link when you save. A storage location's edit dialog has a **Link credentials to the vault** block for its credentials. A channel saved while its plugin is not loaded cannot say which fields are secret, so a `${secret:NAME}` typed in it is stored as that literal text and is not linked. Load the plugin and save again, or link the field from the edit dialog.

A linked field always uses the secret's current value. Rotate the secret and every store follows. Registry pulls, git, backups, notification sends and sign-in read the vault each time they run, and nothing is cached. If the linked secret is missing, the action fails with an error that names the secret and the store. It never sends an empty credential.

Typing `${secret:NAME}` into a credential field is refused: link it instead. Text saved that way before 2026.12.02 is converted into a link once, at start-up. Only a value that is exactly one reference and matches exactly one allowed secret is converted. McHarbor leaves the others as they are and logs them.

A linked secret keeps its scope: changing the scope, environment or stack of a secret a credential field links is refused, and the refusal lists the fields to unlink first. **Used by** shows each linking row under its current name, so a renamed registry, repository, location, provider or channel appears renamed.

Linking needs `secrets.use`, checked at the linked secret's scope: a global secret needs a global grant, while the key itself is environment-scoped in the role editor. It was added to every role and role preset that already holds `secrets.manage`.

**Environment TLS and SSH.** An environment's TLS CA certificate, client certificate and client key are linkable, scoped to that environment, and McHarbor follows the link when it connects. Link them in **Edit environment** on a TLS environment: the **TLS certificates** block has **From vault**, **New secret** and **Unlink** on each field, and a field holding an own value says so without showing it. A link or unlink there needs `environments.manage` and `secrets.use`, and is audited as `link_environment_tls` / `unlink_environment_tls` with the field. Environment SSH keys are not linkable: no Docker connection uses them.

### Folders

A secret can sit in a **folder**: a `/`-separated path such as `prod/db` (at most four
levels, each a letter or digit followed by letters, digits, spaces, dots, dashes and
underscores, 64 characters in all). A folder is never part of the secret's name, never
appears in a `${secret:NAME}` reference, and never changes what a reference resolves to.
Two secrets in different folders still collide if they share a name at the same scope.

The **Folders** tree beside the table lists every folder you may see, with the number of
secrets in it and below it. Selecting one narrows the table to that folder and everything
under it; **All secrets** and **No folder** are always there. A lock marks a folder that
carries its own access.

- **New folder** (the folder-plus button) makes an empty folder. **New subfolder**, **Rename
  or move folder** and **Delete folder** appear on a folder's row.
- **Rename or move** moves the folder, every secret in it, its subfolders and its access to
  the new path, all or nothing. It needs manage on the folder and on the folder it moves into;
  each secret inside needs `secrets.manage` in its own environment (`secrets.manage_global`
  for a global or application secret) and may not end up with wider access for you (see the
  folder rules below); one refusal moves nothing. A secret filed in the folder
  while the rename runs is checked and moved with the rest. A folder holding an application
  credential cannot be renamed.
- **Delete** removes only an empty folder (no secret and no subfolder); anything else is
  refused with *Only an empty folder can be deleted*.
- **Filing a secret**: the Folder field on create (it starts on the folder selected in the
  tree) and in **Edit details**, or **Move to folder** on a selection of rows.

Before folders this field was a free-text *group*. Existing labels keep working as folders;
a new or changed one must follow the path rules above.

**Grouped view.** The **Group** switch above the table swaps the flat list for collapsible
sections, one per folder.

### Folder access

A folder can carry its own **access**: grants that name a role or a user and one of four
actions, **View**, **Use**, **Manage** or **Reveal**. Open it with the shield button on a
folder's row (**Access to &lt;folder&gt;**); reading and changing it needs
`secrets.manage_global`.

- **A grant only narrows.** Access to a secret in a restricted folder needs both the role
  permission (`secrets.view`, `secrets.use`, `secrets.manage` or `secrets.reveal`) and the
  folder's grant for that action. Ticking a box never gives a permission the role lacks.
- **Every restricted folder on the path counts.** A secret in `prod/db` needs the grant of
  `prod` (if it has any) and of `prod/db` (if it has any). A folder with no grants inherits
  from its parent, up to plain scope and role permissions.
- **Any grant on a folder lets its holder see it.** View is implied by Use, Manage and Reveal.
- **Roles are matched where the secret lives**: a role assigned globally, or in the secret's
  environment.
- **`secrets.manage_global` is bound by folder grants too.** It reads and changes a folder's
  access (audited at warning), but viewing, using, managing and revealing a secret in a
  restricted folder still need the folder's grant.
- **A move never widens access.** Moving a secret out of a restricted folder (by **Edit
  details** or **Move to folder**) needs every action that folder path restricts (view, use,
  manage and reveal) on both the folder it leaves and the folder it enters, plus manage on
  both. Someone who may manage but not reveal cannot move a secret to the root and reveal it
  there. Moving into a folder needs manage there. A move that would give anyone else, any role
  or user the new folders grant more than the old ones, an action on the secret needs
  `secrets.manage_global` too and is audited at warning as `secret_move_widened` with who gains
  what; without it **Edit details** is refused (`err.secret.folder_rename_widens`) and **Move
  to folder** skips the row (*the move would give someone access they do not have now*). The
  check runs again inside the move's own transaction (on Postgres, MySQL and SQL Server, moves,
  renames and grant changes also take one shared lock row), so a grant change made at the same moment
  cannot slip through.
- **Renaming or moving a folder needs manage on it and on the folder it moves into.** The
  folder's own access travels with it; the access of the folders above it does not, and the
  folders above the new path apply instead. When that could give anyone (you, or any role or
  user the new parents grant more than the old ones did) an action on a secret inside that they
  lack today, the rename is a change of access: it needs `secrets.manage_global` too, and is
  audited at warning as `secret_folder_rename_widened` listing who gains what. Without it the
  rename is refused (`err.secret.folder_rename_widens`) and nothing moves.
- **Folder paths compare case-insensitively.** `OPS/db` is in the folder `ops`, and creating
  `OPS` when `ops` exists is refused (*A folder with that path already exists*); the database
  enforces one folder per case-folded path. `_` and `%` in a path are literal characters.
- A secret you may not view is left out of the list, the tree, the usage panel and every
  picker, and opening it by id answers **not found**. One you may view but not use, manage or
  reveal answers *This secret's folder does not grant you that action*, and the refusal is
  audited (`secret_access_denied`, warning).
- Every change is audited at warning as `secret_folder_grants_changed`, with the grants
  before and after. Creating, renaming and deleting folders are audited too
  (`secret_folder_created`, `secret_folder_renamed`, `secret_folder_deleted`).

Where folder access applies: the list and search, the detail, references, impact and
versions, rotate, edit, move, roll back, apply, prune and delete, reveal, saving a
`${secret:NAME}` reference (stacks, App Store installs, workflows, builds, the `.env`
import), linking a secret to a credential field, a GitOps allow-list, the SSH credential
picker on an environment's Access tab, a plugin reading a secret for you, bulk edits and the
CLI. A deploy, a workflow run or a scheduled job that resolves a reference saved earlier is
not a person and is not checked again: moving a secret into a restricted folder does not
break what already uses it.

### Expiry, rotation reminders and tags

**Edit details** and the create form carry three more fields:

- **Expires on**: the credential's own end date, such as a provider token's.
- **Rotate every**: 30, 90, 180 or 365 days, a custom number of days (1 to 3650), or **No
  reminder**. The secret is *due* once its current value is older than that. The current
  value's age counts from its last rotation or rollback, or from creation.
- **Tags**: lowercase words (letters, digits, dots, dashes, underscores, up to 32
  characters), at most ten per secret.

The table shows **Due**, **Expiring** (within 14 days) and **Expired** badges and the tags
beside the name; the **Rotation and expiry** and **Tag** filters narrow to them, and a banner
above the table says how many are due ("3 secrets are due for rotation · Review"). Rotating
a secret clears its due state.

The alert rules (**Alerts → New rule → Platform**) gain three conditions: **Secret due for
rotation** (`secret_rotation_due`), **Secret expiring** (`secret_expiring`, days left, `<= 14`
by default) and **Secret expired** (`secret_expired`). No rule is created for you, the same
as the API-key conditions. Each fires once per
secret and resolves when it is rotated, re-dated or deleted; application credentials never
fire. Alerts go to channels whatever the reader's folder access, so secrets in restricted
folders are never named: they fire together as one subject, *N secrets in restricted folders*. The elected node also posts an in-app notice (*Secrets need attention*, item *Secrets
→ Due for rotation or expiring*) when the set of due secrets changes. It names counts only,
never a secret.

**Bulk edits.** Selecting rows offers **Move to folder** and **Tag**. Each row is checked on
its own; rows you may not change are skipped and listed with the reason, never half-changed.

**Search** matches the name, description, folder, tag, kind, environment, stack and the
names of the resources that use a secret. It never touches a value.

Application credentials (the `System` rows) cannot be edited here; they are filed and
described by the module that owns them.

### Kinds

**Kind** labels what a credential *is*: `env`, `password`, `token`, `cert`,
`private_key`, `kubeconfig`, `ssh_key`, `json`. Like the group it is presentation only:
every kind is encrypted, stored and resolved identically, and nothing branches on it.

Those eight are the defaults, not the permitted set. The Kind field on the create form is
the same creatable selector the group uses, so typing `api_key` and choosing **Create
"api_key"** adds it. A custom kind is normalised to lowercase with underscores for spaces
and must match `^[a-z][a-z0-9_]{0,31}$`; the eight built-ins are translated in the UI, a
custom one renders verbatim.

Kind is set when the secret is created and is not part of the Edit dialog.

### Scope

A reference resolves narrowest-first: **stack → environment → global → application**,
first match wins. So one name, `DB_PASSWORD`, can hold a different value per environment,
and a single stack can override the shared one without renaming anything.

| Scope | Visible to | Needs |
|---|---|---|
| `stack` | one stack in one environment | `secrets.manage` |
| `environment` | every stack in one environment | `secrets.manage` |
| `global` | every environment | `secrets.manage_global` |
| `application` | every environment, resolved last | `secrets.manage_global` |

`secrets.manage_global` is separate on purpose: it stops an environment-level administrator
from planting a credential that every other environment reads. `application` sits behind the
same key for the same reason: it is just as instance-wide as `global`.

**`application` is for credentials McHarbor itself uses**, rather than for a workload, and it
is deliberately **last** in the resolution chain. That ordering is what makes the scope safe
to introduce: an application-scoped secret can only ever resolve a name that resolves to
nothing today, so creating one can never change what an existing `${secret:NAME}` already
means. It is a fallback, not a broader `global`.

Do not confuse it with the **Application credentials** further down this page; those are
the `system = 1` rows a host module owns and manages for itself. The two are independent: a
system secret can carry any scope, and an application-scoped secret you create is an
ordinary secret you own.

## Reading a value back

Reading a stored value is deliberately expensive: it is the one thing on this page that
takes more than a click.

To reveal a secret you need **all** of:

1. **The `secrets.reveal` permission**, which ships in **no role preset**. You obtain it by
   requesting an *elevation*, which an approver grants for a bounded window, 15 minutes by
   default. The approver can widen it.
2. **A step-up confirmation.** Immediately before the reveal, confirm your password or a
   code from your authenticator app. That opens a five-minute window bound to *this browser
   session*, so a stolen session cookie is not enough even when its owner holds a live
   elevation.
3. **A reason**, at least ten characters, recorded verbatim in the audit log.

Then, before the value is returned:

- an audit entry is written (actor, secret name, scope, reason, source IP, user agent, and
  never the value);
- administrators get an in-app notification;
- the response is marked `no-store`.

You are limited to **ten reveals per hour**. The value is shown in a copy panel that hides
itself after 30 seconds, and it is never written to browser storage, to the query cache, or
to the URL.

### Solo reveal

A one-administrator install cannot reveal at all, because nobody can approve their own elevation.
**Security → Secrets → Vault settings → Solo reveal** (off by default) lets a holder of
`secrets.manage_global` reveal **without** an elevation: *Administrators can read secret values
without a second person approving.* Everything else above still applies (the step-up, the reason,
the hourly limit, the audit entry and the notice to every administrator), and API keys still cannot
reveal. Each reveal's audit entry records which way it went: `path=elevation` or `path=solo`.

Turning it on needs `secrets.manage_global` held installation-wide and a step-up; turning it off
needs only the permission, so `mcharbor secrets settings set --solo-reveal off` works from a script.
Every change is audited at warning as `secrets.solo_reveal_changed` and announced to every
administrator in-app. `mcharbor secrets settings get` shows the setting.

### Per-secret policy

A secret can carry a **policy** of its own, on the **Policy** tab of its detail view
(click the name). A policy only narrows what roles and folder grants already allow; it never
gives anyone access. It is checked after the role permission and the folder grants.

| Field | Values | What it does |
|---|---|---|
| **Reveal** | *As roles allow* (`default`), *Nobody reveals it* (`never`), *Two people* (`two_person`) | `never` refuses every reveal, administrators and solo reveal included; `two_person` needs another person's approval for each reveal |
| **Approvals needed** | 1 to 3 | How many people must approve a two-person reveal |
| **Who may reveal** | roles and users | With any listed, only they may reveal the secret or approve a reveal of it |
| **Who may link** | roles and users | With any listed, only they may save a new `${secret:NAME}` reference to it or link it to a credential field. A refusal reads exactly like a missing secret |
| **On expiry** | *Warn* (`warn`), *Block new use* (`block`) | After the secret's **Expires on** date, `block` refuses new references and every new resolution (a `${secret:NAME}` in a deploy, workflow or build, a credential field linked to it such as a registry or Git login, and a plugin or channel setting linked to it) with an error naming the secret; a stack deploy fails with *The vault secret NAME has expired and its policy blocks new use* (`err.stack.secret_expired`), and a registry, Git, AI provider, channel, identity provider or storage location whose linked credential or setting points at it answers 409 with its own code naming the secret (`err.registry.secret_expired`, `err.git.secret_expired`, `err.ai_provider.secret_expired`, `err.comm_channel.secret_expired`, `err.identity.secret_expired`, `err.storage_location.secret_expired`; the name is also in `data.secret`). The name is given only to someone who may view that secret; anyone else gets the same refusal without it (`err.<module>.secret_expired_hidden`). Running workloads are not touched. `warn` only alerts |

The table shows a shield badge beside a two-person or never secret.

**References recorded before a policy keep resolving.** Narrowing *Who may link* does not
break what already uses the secret; the Policy tab says how many references predate it, and the
**Used by** tab links to each one to edit it. A credential link (a registry, Git repository, storage
location, AI provider, identity provider, channel or environment field that reads the secret) is also listed
on the Policy tab with its own **Unlink**, which asks first and needs `secrets.manage` on the secret. The row
then stops using the secret and its field stays empty until a credential is set there again. It is audited as
`unlink_secret_reference` with the row and field; `DELETE /api/secrets/{id}/references/{refId}` does the same and
answers 400 `err.secret.reference_not_link` for a reference that is not a credential link (a stack or container
using the secret by name is edited in that resource).

**Two-person reveal.** The reveal dialog follows the request:

1. **Request reveal**: you give a reason (at least ten characters). You need the same reveal
   authority as for a reveal (an elevation for `secrets.reveal`, or solo reveal). The request
   appears on **Security → Approvals** as *Reveal a two-person secret*, with the secret's name,
   scope, your name and the reason, never the value, and approvers get a push notice.
2. **Waiting for approval**: **Cancel request** withdraws it. It stays available once approved,
   and when an approval lapsed unused the dialog says so and offers to withdraw it while you ask
   again.
3. An approver approves it on **Security → Approvals**. The approver needs `approvals.decide`
   (to reach the queue) and `secrets.approve_reveal` at the secret's environment, must confirm
   a step-up in the decision dialog, cannot be the requester, and must be in *Who may reveal*
   when that is set.
4. **Approved, reveal within 14:32**: within **15 minutes** of the last approval you reveal it
   through the ordinary path (step-up, reason, hourly limit, audit before the value is read,
   the notice to administrators). One approval gives one reveal; the reveal's audit entry
   carries `approval=<id>`.

A reveal request is never a replayable approval route: the approval is spent by the reveal
itself, so the value only ever goes to the person who asked.

**Changing a policy.** Tightening applies at once. Loosening a two-person or never secret (a
looser reveal mode, fewer approvers, a wider principal list, or `block` to `warn`) is held:
the tab says *Needs approval from a second person*, the change waits as *A loosening waits for
approval* (approval category *Loosen a protected secret's policy*, approver key
`secrets.manage_policy`, decided with a step-up), and you apply it with **Apply approved
change** within 15 minutes of the approval. The approval applies only the exact change it showed,
and only if the policy has not changed since; otherwise apply answers *The policy changed after
this change was held* (`err.secret.policy_changed`) and nothing is applied. This stops one administrator from switching a
policy off, revealing, and switching it back. Setting *Two people* is refused when no other
active person could approve (`secrets.approve_reveal` at the secret's environment,
`approvals.decide`, and a place in *Who may reveal*), so a secret cannot be locked out by
accident. A global secret's policy also needs `secrets.manage_global`, and a secret in a
restricted folder needs the folder's manage grant.

Without the approvals module, *Two people* cannot be set, and an existing two-person secret
cannot be revealed (*Two-person rules need the approvals module*).

Audit actions, all at warning: `secret.policy_changed`, `secret.policy_loosen_requested`,
`secret.policy_loosened`, `secret.reveal_requested`, `secret.reveal_request_cancelled`, and
`reveal_secret_denied` with `reason=policy_never`, `approval_required`, `approval_invalid` or
`approvals_unavailable`. The approvals module audits the decisions as it does for every request.

Two things are never revealable at all: **application credentials** (see below), and
historical versions. Rolling back restores a previous value as the current one; it does not
display it.

## Application credentials

The list hides rows marked **Application** unless you turn on *Show application
credentials*. These are the credentials McHarbor manages for itself: registry passwords,
git credentials, SMTP settings, storage backends, the agent enrolment token, your TLS
certificate and key. They were moved into the vault so there is one place to rotate, one
audit trail, and one future path to an external KMS.

They are managed where they were always managed (in the module that owns them), so from
this page they are read-only: not deletable, not rotatable, not revealable.

Two categories are deliberately **not** in the vault:

- **Your multi-factor secrets.** TOTP seeds and recovery codes stay where they are. They
  are not operator credentials; they are your second factor, and an administrator who could
  reveal them could impersonate your MFA indefinitely.
- **Machine-rotated OAuth tokens.** They refresh hourly and nobody needs to read or roll
  one back.

## Rotating

*Rotate* opens one dialog with three steps:

1. **New value**: type one, or *Generate*.
2. **Impact**: every reference, marked *Restarts* (a stack or container McHarbor can redeploy),
   *Reads it on next use* (a credential link, workflow or build), *Cannot be applied* or
   *Missing*. Everything that restarts is pre-selected; untick what should wait.
3. **Confirm**: the value is saved (`secrets.manage`), then the selected resources are applied
   one at a time (`secrets.apply`). Each row reports its own result; a failed one opens the reason
   behind its error icon, and **Roll back value** restores the previous value and applies it to the
   same rows again.

Without `secrets.apply` the impact step is read-only and names the key; the rotation still runs
and the banner stays until everything has picked the new value up.

A rotation archives the previous value (the last five are kept, so a bad rotation can be rolled
back). **A rotation changes nothing that is already running**: a
container keeps the environment it started with, and Docker has no way to change it.

What happens next depends on how the credential is consumed, and the three cases behave
very differently:

| Consumer | Effect of a rotation |
|---|---|
| **Application credentials**: registries, git, agents, identity providers, storage backends, SMTP, AI providers | **Immediate.** They read the vault on every use, so the next connection uses the new value. Nothing to redeploy. |
| **Workflows** | **Immediate.** References resolve per execution. |
| **Containers and stacks** | **Deferred.** The resolved value was baked in at create or deploy time, so it takes effect when the resource is recreated or redeployed. |

McHarbor tracks that third case rather than leaving you to remember it.

### Out of date, and what it means

Every time a reference is resolved, McHarbor records the secret **version** the resource was
built with. A resource whose recorded version is behind the secret's current version is
**out of date**: it is still running an older value.

The *Out of date* column on the list is that count per secret; a resource with no recorded
version at all (anything deployed before this tracking existed) counts as out of date, because
its version is genuinely unknown.

### Reviewing the impact

The list's **Review what uses this** action, and the *Review and apply* button on the banner
after a rotation, open the impact dialog. It groups every reference by resource (a stack with
four variables pointing at one secret is one row, not four) and shows for each:

- the variables that reference the secret;
- whether it is out of date, and which version it was built with;
- whether McHarbor can do anything about it. A **Not applicable** resource reads the secret
  each time it runs, so the rotation already reached it and there is nothing to restart.

Reviewing needs only `secrets.view`.

### Applying

*Apply* makes the selected resources run with the current value. Containers are recreated,
stacks redeployed; both re-resolve every `${secret:NAME}` on the way through.

Four things about it are deliberate:

- **It is a separate permission.** `secrets.apply`, not `secrets.manage`. Rotating a value and
  restarting someone's production stack are different authorities, and one key covering both
  would hand out the second silently with the first.
- **The selection defaults to the out-of-date resources and nothing else.** A resource already
  running the current value has no reason to be restarted, though you may select one anyway.
- **It runs one resource at a time and finishes.** Recreating forty containers at once is a
  self-inflicted outage, so they go in turn, but a failure on one says nothing about the next,
  so the run continues and each resource gets its own verdict. The reason for a failure is in
  the server log, not in the browser. If *every* resource failed, suspect the rotated value
  itself rather than the resources.
- **A container in file mode may not restart at all.** If every reference it holds is delivered
  as a file under `/run/secrets`, McHarbor rewrites those files in place, with no recreate and no
  downtime. Whether the process notices is up to the image: most read a `_FILE` variable once at
  start-up. Set the container label `com.mcharbor.secret-signal` to a signal name (`HUP`, say) and
  McHarbor sends it after the refresh, for a process that re-reads on one. Anything else (a
  stopped container, a reference interpolated into a larger string, a change to *which* variables
  are secrets) falls back to a recreate.

### References to things that no longer exist

Every resolve records which resource used the secret. Containers are recreated and removed all
the time, and a reference left behind by one is not an error; it is bookkeeping that nobody
cleaned up. Before this existed, one WordPress container could appear four times in the impact
list: once under its name, and once under the id of each incarnation a recreate had replaced.

The impact dialog now asks each resource whether it is still there, and marks the ones that are
not as **No longer exists**. A missing resource:

- is **not** counted as out of date, since there is nothing left to bring up to date;
- cannot be selected, and is skipped by *Apply* even if named explicitly;
- can be cleared with **Remove stale references**, which needs `secrets.manage`.

The prune is deliberate and never automatic. A page that silently deleted rows while you looked
at it would also delete the evidence that something upstream had stopped cleaning up after
itself.

The probe runs concurrently and is bounded: on an agent environment each check is a round trip
over the WebSocket transport, and asking about thirty containers one at a time is what makes a
dialog feel broken. A probe that fails leaves the resource alone: "could not tell" must never
read as "gone".

### Applying automatically

*Apply rotations automatically* on the secret's form propagates every rotation of that secret
without being asked. It is **off by default and should stay off for anything shared**: a global
secret referenced by forty containers would restart all forty the moment somebody rotated it.

When it is on, the work runs in the background rather than holding the rotation request open,
and the banner says so. The outcome of every resource is written to the audit log either way.

## Deleting

Deleting a secret that something still uses fails the next deploy of everything that uses it,
so the delete rule sorts each reference into one of three kinds:

| Reference | Normal delete | Forced delete (`?force=true`) |
|---|---|---|
| A **credential link** (a registry password, a git token, a channel) | Refused | Refused. Unlink it in its own settings first |
| A **live reference**: a stack, container or workflow that still exists and resolves the secret, or one McHarbor cannot confirm is gone | Refused with `err.secret.live_in_use` | Allowed only for `secrets.manage_global` |
| A reference to a resource that **no longer exists** | Never blocks; pruned in the same transaction | Same |

The delete dialog lists every live reference with an **Open to unlink or edit** link to the
stack, container or workflow. An administrator with `secrets.manage_global` sees a field to type
the secret's name and delete it anyway; anyone else sees the delete disabled until the references
are gone. A forced delete is audited at **warning** severity, and its `delete_secret` entry lists
every live reference it broke (`broken=stack:web@<env>,...`, read inside the delete itself, so a
reference written a moment earlier is listed too) along with `pruned=<n>`, the number of dead
references it removed; `forced=true` appears only when the force actually carried the delete past
a live reference. A caller without `secrets.manage_global` who sends `force=true`
gets 403 `err.secret.force_denied`, and that attempt is audited as `delete_secret_denied`.

> **Changed in 2026.12.02.** `force=true` used to delete past every resolver reference for anyone
> holding `secrets.delete`. It now needs `secrets.manage_global` when a live reference exists. CLI
> scripts and Terraform plans that relied on the old behaviour get a 403 instead.

To see where a secret is used from a terminal, run `mcharbor secrets used-by <name>` (options
`--id`, `--scope`, plus the global `--env`). It needs `secrets.view`.

### Used by, and unused secrets

Click a secret's name for its detail view. The **Used by** tab lists every stack, container and
workflow that resolves it (with a link to each and a *No longer exists* mark for the gone ones)
and every credential field that links it, by store, row name and field. The **Versions** tab
lists the current version and each archived one with the time a rotation replaced it; it shows
no value (`GET /api/secrets/{id}/versions`, `secrets.view`). The **Leaks** tab lists where the leak scan saw this
secret's value where it should not be, with its class and status; it needs `leakscan.view`
(see [Leak scan](./leak-scan/README.md)). Every value is fingerprinted when it is created, rotated
or rolled back, so the leak scan can match it without a copy of the value.

A secret moved to another folder (by **Edit details**, **Move to folder** or a folder rename)
while something references it is flagged **Review links** in the list. Its links keep resolving,
so nothing that uses it breaks, but they now reach it under the new folder's access. The **Used
by** tab says where it moved from and to, when, and how many resources used it; someone holding
`secrets.manage` on it clicks **Mark reviewed** once each user is confirmed (`DELETE
/api/secrets/{id}/move-review`, audited as `secret.move_reviewed`). Moving it back where it came
from clears the flag; a second move before the review keeps the first origin.

A secret is **Unused** when nothing references it and nothing has read it for 90 days. The list
marks it with a badge, and **Unused only** in the toolbar filters to those (`GET
/api/secrets?unused=true` from a script).

The view also works the other way round. A stack's **Environment** tab shows *This stack uses 4
vault secrets, 1 is stale*, with each name and whether it runs an older version. It reads `GET
/api/secrets/usage?resourceType=stack&resourceId=<name>&env=<id>`, which needs `secrets.view` and
the resource's own view key (`stacks.view` on that stack, so a grant on one stack is enough;
`containers.view` or `workflows.view` in the environment), and returns names only. With `env=`, a
reference recorded without an environment is listed only when its secret is global. From a terminal: `mcharbor secrets used-by --resource stack:<name>`.

## Moving a value into the vault

A stack's **Environment** tab marks each stored variable that looks like a credential with
**Looks like a secret · Move to vault**. *Move to vault* stores the value in a new stack-scoped
secret named `<STACK>_<KEY>` and replaces the variable with `${secret:NAME}`. The server reads the
stored value itself: it never travels to the browser, and the response names keys and secret names
only. It is all or nothing; if the stack cannot be saved, the secrets the move created are removed
again. Moving needs `stacks.manage` on the stack plus `secrets.manage` and `secrets.use` where the
secret lands, and is audited as `stack.env_vaulted`.

*Not a secret* hides the hint for that variable until its value changes (`stacks.manage`, audited
as `stack.vault_nudge_dismissed`).

A row is flagged when its name contains `PASSWORD`, `PASSWD`, `PWD`, `SECRET`, `TOKEN`, `KEY`,
`PRIVATE`, `CREDENTIAL`, `AUTH` or `DSN` and its value is not a flag or a number; when its value
has a credential's shape (a URL with a password, a private key, a GitHub, Slack, AWS or Stripe
token, a JWT); or when it is 20 or more characters of random-looking text, or 32 or more hex
digits. References, flags, numbers, UUIDs, URLs without credentials, paths and image references
are never flagged, nor are `*_HOST`, `*_PORT`, `*_URL`, `TZ`, `PUID` and `PGID`. A row the server
masks is always flagged, because the mask is already its verdict.

The same hint appears under the variables of the stack editor, the App Store install form and the
container create form. There the value was typed in your browser, so *Move to vault* opens the
vault's create form with the value filled in, and the row becomes a reference once you save.

Linking a variable to a secret that already exists (the `link` row flag, `--link`, or *link* in the
`.env` import) is refused with 409 `err.stack.env_import_vault_differs` when the secret holds a
different value, because the link would silently change what the stack runs. The refusal names the
variable and the secret, never a value. Set `acceptDifferent` (`--accept-different`) to link anyway
and run the secret's value.

From a terminal: `mcharbor stack env vault <stack> KEY[=NAME]... [--scope stack|environment]
[--link [--accept-different]]`.

## Back up your encryption key

> **This is the most important line on this page.**
>
> Every value in the vault is encrypted with the master key at `data/.encryption_key`, or
> with `ENCRYPTION_KEY` if you set one. **Lose that key and every secret is unrecoverable**,
> and since McHarbor's own module credentials now live here too, that means your registry
> passwords, git credentials, SMTP settings, storage backends, TLS private key and agent
> enrolment tokens as well.
>
> Back it up somewhere other than beside the database, and treat it with the same care as
> the database itself.

## Permissions

| Key | Grants | Scope |
|---|---|---|
| `secrets.view` | List names and metadata. **Never values.** | environment |
| `secrets.manage` | Create and rotate environment- and stack-scoped secrets | environment |
| `secrets.manage_global` | Create and rotate secrets every environment can read | global |
| `secrets.delete` | Remove secrets | environment |
| `secrets.use` | Link a vault secret to a credential field, or save a new `${secret:NAME}` in stack variables, an App Store install, a workflow node or a build definition, checked at the secret's scope; save or test a reference to an external source, checked where that source lives | environment |
| `secrets.reveal` | Read a stored value in plaintext, and browse `/run/secrets` in a container's Files tab | environment |
| `secrets.apply` | Recreate containers and redeploy stacks so they pick up a rotated secret | environment |
| `secrets.manage_policy` | Set a secret's own policy; loosening a protected one is held for a second holder's approval | environment |
| `secrets.approve_reveal` | Approve another person's request to reveal a two-person secret, inside a step-up window | environment |

`secrets.reveal` is in no preset by design, and is unreachable via an API key; reveals are
interactive sessions only. With solo reveal on, `secrets.manage_global` also reveals (still only
in an interactive session). `secrets.manage_global` is also what forces a delete past a live
reference, and what reads and changes a folder's access. A folder's grants narrow every key
above for the secrets in it; they never add one (see *Folder access*). A secret's own policy
narrows them further (see *Per-secret policy*). Neither new key is in a role preset.

## Routes

```
GET    /api/secrets                  list metadata        secrets.view (?search=, ?folder=, ?tag=, ?due=rotation|expiring|expired, ?unused=true, ?group= narrow)
GET    /api/secrets/folders          the folder tree      secrets.view (folders you may not view are left out)
POST   /api/secrets/folders          create a folder      secrets.manage + manage on the parent folder
DELETE /api/secrets/folders?path=    delete an empty one  secrets.manage + manage on the folder
POST   /api/secrets/folders/rename   move a folder        secrets.manage + manage on the folder and the new parent; + secrets.manage_global when anyone would gain access
GET    /api/secrets/folders/grants?path=  a folder's access   secrets.manage_global (global)
PUT    /api/secrets/folders/grants   replace it           secrets.manage_global (global); audited at warning
POST   /api/secrets/bulk             move and tag rows    secrets.manage, checked per row (skipped rows listed)
GET    /api/secrets/usage            secrets one resource uses   secrets.view + the resource's view key
GET    /api/secrets/settings         vault settings       secrets.view
PUT    /api/secrets/settings         change them          secrets.manage_global (global) + a step-up to turn solo reveal on
POST   /api/stacks/{name}/env-vars/vault   move stored rows to the vault   stacks.manage + secrets.manage + secrets.use
GET    /api/stacks/{name}/env-vars/vault-nudges   secret-looking keys    stacks.view
POST   /api/stacks/{name}/env-vars/vault-nudges/dismiss   "not a secret"   stacks.manage
POST   /api/secrets                  create               secrets.manage (+ manage_global if scope=global)
GET    /api/secrets/{id}             metadata             secrets.view
PUT    /api/secrets/{id}             rotate               secrets.manage
PATCH  /api/secrets/{id}             metadata only (incl. folder, expiresAt, rotateEveryDays, tags)  secrets.manage + manage on both folders when it moves
DELETE /api/secrets/{id}             delete               secrets.delete (?force=true past live references: + manage_global)
GET    /api/secrets/{id}/references  list usages          secrets.view
GET    /api/secrets/{id}/impact      usages + staleness   secrets.view
POST   /api/secrets/{id}/apply       propagate a rotation secrets.apply
POST   /api/secrets/{id}/references/prune  drop dead references  secrets.manage
GET    /api/secrets/{id}/versions    rotation history     secrets.view
POST   /api/secrets/{id}/rollback    restore a version    secrets.manage
POST   /api/secrets/generate         mint a value         secrets.manage
POST   /api/secrets/{id}/reveal      read a value         secrets.reveal (or manage_global with solo reveal on) + a step-up window (+ approvalId for a two-person secret)
GET    /api/secrets/{id}/policy      the policy           secrets.view
PUT    /api/secrets/{id}/policy      change it            secrets.manage_policy (+ manage_global for a global secret); 202 + approvalId when a loosening is held
POST   /api/secrets/{id}/policy/apply  apply a held loosening   secrets.manage_policy
GET    /api/secrets/{id}/move-review   the open move flag, or null   secrets.view
DELETE /api/secrets/{id}/move-review   mark the move reviewed   secrets.manage + manage on the secret
POST   /api/secrets/{id}/reveal-requests   ask a second person   secrets.reveal or manage_global (the reveal gate); 202 {approvalId, expiresAt}
DELETE /api/secrets/{id}/reveal-requests/{approvalId}   cancel it   secrets.reveal or manage_global
POST   /api/auth/sudo                open a step-up window (self-service)
```
