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
| `users.manage` and `api_keys.manage` | Creating, listing and revoking its API keys. Both are needed, both global |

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
| API keys | Yes | An admin creates them for it (see below); a key is its only way to authenticate |
| Roles and overrides | Yes | Yes, the same editor |
| Elevations | Fold into an interactive session | **Never fold in** |
| Break-glass | Can be designated | Grants nothing |
| Audited as | Their id | Its id |

The kind is fixed when the account is created and cannot be changed afterwards.

## API keys

A service principal has no password and no session, so an API key is the only way an outside
system acts as it. An admin holding both `users.manage` and `api_keys.manage` creates the key:
open the principal in `/security` → **Users** and press **Create API key**. The key is shown
once. The button is disabled when you hold `users.manage` but not `api_keys.manage`.

| Route | What it does |
|---|---|
| `POST /api/users/{id}/api-keys` | Creates a key and returns it once. Takes the same body as `POST /api/api-keys`: a name, roles, scopes and environments |
| `GET /api/users/{id}/api-keys` | Lists the principal's keys, without secrets |
| `DELETE /api/users/{id}/api-keys/{keyId}` | Revokes an active key, or deletes one already revoked. A key of another account answers 404 |

- The `{id}` must be a service principal. A person's account answers 400, an unknown id 404.
- The grants are checked against the **principal's** roles, not yours, so a key can never carry
  more than the principal holds.
- Each creation is audited as `api_key.created_for_principal` at warning level, with the principal
  and the key name. The key itself is never written down.

A client that holds such a key can read `GET /api/auth/me/permissions`: `kind` is `service`
there, and a person's key answers `user`.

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
