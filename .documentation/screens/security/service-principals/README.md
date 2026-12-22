# Service principals

`/security` → **Users** → **Service principal**

A service principal is an account that acts with nobody present: today, the principal an
[unattended runbook](../../../oncall/runbooks/unattended.md) runs as. It is a real row in the users
list, with ordinary role assignments shown and edited like anyone's, and it is audited under
its own id. It can never sign in.

## Permissions

| Key | What it unlocks |
|---|---|
| `users.manage` | Creating a service principal, assigning and removing its roles, deleting it |
| `account.manage` | Disabling and re-enabling it |
| `runbooks.automate` | Assigning a runbook to it, which is a separate decision from creating it |
| `users.manage` and `api_keys.manage` | Allowing on-behalf approval keys, creating them, listing and revoking its keys. Both are needed, both global |

## Creating one

**Service principal** in the users toolbar opens **New service principal**, which asks for:

| Field | Notes |
|---|---|
| **Username** | How it appears in the users list, in audit rows and as a run's **Started by** |
| **Display name** | Optional |
| **Role** | Required. The server refuses a service principal with no role (`err.user.service_principal_role`) |

There is no password field. A request that sends one is refused with
`err.user.service_principal_sign_in`. Over the API it is `POST /api/users` with
`"kind": "service"` and a `roleId`.

## How it differs from a person

| | A person | A service principal |
|---|---|---|
| Users list | Name | Name, labelled **Service principal** |
| Password | Yes | None; every password path refuses it |
| Sign-in / session | Yes | Never; it answers like a wrong password |
| API keys | Yes | Only on-behalf approval keys, once an admin allows them, and keys a workload identity trust policy mints (see below) |
| Roles and overrides | Yes | Yes, the same editor |
| Elevations | Fold into an interactive session | **Never fold in** |
| Break-glass | Can be designated | Grants nothing |
| Audited as | Their id | Its id |

The kind is fixed when the account is created and cannot be changed afterwards.

## How a service principal acts

A service principal has no password and no session. It acts in exactly three ways:

- **Runbook automation.** An unattended runbook runs as the principal it is assigned to, inside
  McHarbor; no credential leaves the server.
- **Workload identity keys.** A [workload identity trust policy](../../../how-to/ci-tokens/README.md#oidc-workload-identity-no-stored-secret-at-all)
  owns a principal of its own and mints short-lived keys for it from CI tokens.
- **On-behalf approval keys.** A principal an admin has explicitly allowed them may hold API keys
  that only read pending approvals and [decide them for a named person](../governance/approvals.md#deciding-on-behalf-of-a-person),
  which is what the Home Assistant integration does (see below).

These are the only API keys of a service principal that authenticate: the Bearer check admits a
service-principal owner only when the API keys module vouches for that exact key. Any other key a
principal holds, such as one made before this release, is refused with `401 err.api_key.invalid`
and the usage outcome `owner_invalid`.

## On-behalf approval keys

On the principal's page in `/security` → **Users**, the **On-behalf approval keys** panel shows
whether the principal is allowed them. Changing it needs both `users.manage` and `api_keys.manage`
as global grants, plus `approvals.decide` (global) to allow them or create a key, since either hands
out a vote on approvals; stopping them does not need it. It also needs a browser session (an API key is refused with
`403 err.api_key.on_behalf.session_required`), and a step-up: your password or authenticator code,
asked once and then not again for five minutes (sudo scope `api_keys.on_behalf`; without it
`403 err.auth.sudo_required`). A refused attempt is audited as `api_key.on_behalf_refused` at warning.

- **Allow on-behalf approval keys** sets the flag, audited as `api_key.on_behalf_enabled` at
  warning. A workload identity principal can never be allowed (`400 err.api_key.on_behalf.workload_principal`).
- **Create API key** appears only while the principal is allowed. The key carries only
  `approvals.view` and `approvals.decide`, chosen in the dialog, and no role; anything else is
  refused with `400 err.api_key.on_behalf.grant_not_allowed`. The principal must hold each
  permission through its own roles, since a key is the intersection with its owner. The key is
  shown once and audited as `api_key.created_for_principal` at warning, with its environments,
  allowed addresses and expiry.
- **Stop on-behalf approval keys** clears the flag after a confirmation, audited as
  `api_key.on_behalf_disabled` at warning. Every key the principal holds stops on the next
  request and is revoked.

The check runs on every request: a key that later gains a role or another permission, or whose
principal loses the flag, stops authenticating at once. Each time an admin allows on-behalf keys a new
grant starts, and a key works only under the grant it was created in. Allowing them again never
brings an older key back.

A service principal's key cannot be edited, rotated or exchanged. `PATCH /api/api-keys/{id}` and
`POST /api/api-keys/{id}/rotate` answer `409 err.api_key.principal_key_immutable`, audited as
`api_key.principal_key_refused` at warning, and the API keys list shows both buttons disabled. To
replace a key, create a new one here and revoke the old one.

Whoever created the key, or allowed on-behalf keys on its principal, cannot have their own requests
decided through it; see [Deciding on behalf of a person](../governance/approvals.md#deciding-on-behalf-of-a-person).

| Route | Permission | What it does |
|---|---|---|
| `GET /api/users/{id}/api-keys/on-behalf` | `users.manage` and `api_keys.manage`, global | `{enabled, eligible, enabledBy, enabledAt, scopes}` |
| `PUT /api/users/{id}/api-keys/on-behalf` | as above plus `approvals.decide`, session and step-up | Allows on-behalf approval keys |
| `DELETE /api/users/{id}/api-keys/on-behalf` | as above, session and step-up | Stops them and revokes the principal's keys |
| `POST /api/users/{id}/api-keys` | as above plus `approvals.decide`, session and step-up | Creates an on-behalf approval key: `{name, scopes, environmentIds?, expiresAt?}`. For a principal that is not allowed, `410 err.api_key.principal_keys_retired` |
| `GET /api/users/{id}/api-keys` | as above | Lists the principal's keys, without secrets |
| `DELETE /api/users/{id}/api-keys/{keyId}` | as above | Revokes an active key, or deletes one already revoked. A key of another account answers 404 |

A key that authenticates can read `GET /api/auth/me/permissions`: `kind` is `service` there, and a
person's key answers `user`.

## Workload identity principals

Every [workload identity trust policy](../../../how-to/ci-tokens/README.md#oidc-workload-identity-no-stored-secret-at-all)
creates a service principal of its own, `workload-<policy id>`, named `Workload: <policy name>`,
holding the policy's roles and marked with the sign-in provider `workload`. Editing the policy
re-grants those roles; deleting it disables the principal and keeps the row for the audit trail.
Its roles change only through the policy: the **Users** role editor refuses it with
`409 err.user_role.workload_principal`, and runbook automation neither lists nor accepts it.

## Deciding approvals for a person

A service principal can vote on an [approval](../governance/approvals.md#deciding-on-behalf-of-a-person)
for a named person. This is how an integration, such as Home Assistant on a phone, approves
for someone who tapped a button.

## Keeping it narrow

Give a service principal the roles its runbooks need and nothing else, typically
`runbooks.run` plus the key of each action its runbooks take, such as `containers.manage`,
scoped to the environments involved. Every step of an unattended run is checked against these
roles, so a role left off is a step that is refused and recorded, not one that runs.

Disabling a service principal stops every unattended run that acts as it; each affected
runbook shows *the service principal is missing or disabled; nothing ran* on its editor page.

## Related

- [Unattended runs](../../../oncall/runbooks/unattended.md): what runs as a service principal and where it stops
- [Elevations](../elevations/README.md): why an elevation never reaches a service principal
