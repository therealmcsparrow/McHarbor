# API keys

11 endpoints: minting keys, seeing what they can do, and reading what they have done.

Permissions are enforced in `routes.go` through two composed middlewares rather than one key
per route:

| Gate | Routes |
|---|---|
| `api_keys.view` or `api_keys.manage` | List, detail, usage series, usage events |
| `api_keys.manage` | Create, update, revoke, grant options |
| `settings.manage` | Clear all usage history |
| none (any API key) | Exchange, rate-limited to 30 a minute per client address |

A holder of only `manage` still sees their own keys; the handler narrows the list rather
than the route refusing it.

A key acts on its owner's own account only where it carries `account.self.manage`: profile,
second-factor enrolment, session revocation, elevation requests and licence notice dismissal
all refuse a key without it. Approval execution and cancellation accept the narrower
`approvals.run` instead (see
[Self-service routes](../conventions/permissions.md#self-service-routes)). A key cannot open a
step-up window or activate break-glass at all.

## Things worth knowing first

**The plaintext key exists once.** `POST /api/api-keys` returns it in the creation response
and it is never readable again; only a SHA-256 hash is stored.

**A key cannot outrank its owner.** Its effective rights are the intersection of what it was
granted and what the owner still holds, so demoting the owner immediately narrows every key
they issued.

**`GET /api/api-keys/options` first.** It returns the roles, environments and permissions the
caller is actually allowed to put on a key, which is a smaller set than the full catalog.

**`GET /api/api-keys/{id}` is the full access picture**: assigned roles and what each grants,
explicit grants, the configured union, and what the key can do once the owner's rights are
applied. That last column is the one that matters.

**Revoke and delete share a route.** `DELETE /api/api-keys/{id}` deactivates an active key
and permanently deletes one that is already revoked. Same path, same ownership rule, distinct
audit actions.

**A key can be locked to addresses.** `allowedCidrs` holds up to 32 IPv4/IPv6 CIDRs or single
addresses; an empty list means any address. The check runs right after the expiry check, against
the client address resolved through `MCHARBOR_TRUSTED_PROXY_CIDRS`. A request from outside the
list is answered `403` with `err.api_key.ip_denied`, recorded in the usage history with the
outcome `ip_denied`, and does not move the key's last-used time. A malformed entry is refused
on save (`err.api_key.cidr_invalid`, `err.api_key.cidr_too_many`). Rotation keeps the list.

**Exchange mints a short-lived child.** `POST /api/api-keys/exchange`, called with a key,
returns a new key marked `ephemeral` with `parentId` set. It expires after `ttlMinutes` (15 when
0, at most 60, never after the parent). Its roles, scopes, environment fence and allow-list are
each a subset of the parent's: naming `roleIds` or `scopes` replaces both lists, and anything
left out is inherited. A child cannot be exchanged, edited or rotated (`409
err.api_key.ephemeral_immutable`). Revoking, rotating or deleting the parent ends every child,
and a child whose parent is revoked, expired or gone is refused at authentication. Expired
children are deleted, with their usage history, 24 hours after they expire. A parent may have
at most 50 unexpired children (`429 err.api_key.exchange_too_many`). Any ordinary key may
exchange, including one minted by device sign-in. The audit row (`exchange` on `api_key`) names
the parent, the lifetime actually granted (`ttl_minutes`, after the parent's expiry cap), the
requested one and the expiry, never the key. A cookie session is refused with
`403 err.api_key.exchange_needs_key`. `0.0.0.0/0` and `::/0` are accepted in an allow-list but
match every address of their family; the UI and CLI warn about them. Short-lived keys are
left out of the API-key age and expiry alerts. See
[Short-lived keys for CI](../../how-to/ci-tokens/README.md).

**A key can require signed requests.** `requireSignedRequests: true` on create or `PATCH` mints a
signing secret, returned once as `signingSecret` in that response and stored encrypted; `false`
forgets it, and re-sending the current value changes nothing. Rotation keeps the flag and
returns a new `signingSecret` next to the new `key`; a short-lived child exchanged from a signed
key gets a `signingSecret` of its own in the exchange response. Every request with such a key
must carry `X-McHarbor-Content-SHA256`, `X-McHarbor-Timestamp`, `X-McHarbor-Nonce` and
`X-McHarbor-Signature: v1=<hex HMAC-SHA256>` over the canonical string, which starts with the
key's first 12 characters; a Bearer-only request is answered `401 err.api_key.signature_required`.
**Every edit needs a step-up.** `PATCH /api/api-keys/{id}` from a session needs a live
step-up window for scope `api_keys.edit` (`POST /api/auth/sudo`; `403 err.auth.sudo_required`
otherwise). An API key cannot step up: it may edit a key only when it signs its own requests
(`403 err.api_key.signing_needs_signed_caller`), never change `requireSignedRequests`
(`403 err.api_key.signing_needs_session`), and rotate a signed key only when it signs itself.
A session turning signing off is audited at warning. An
API key also cannot edit or rotate a key wider than itself (`400 err.api_key.grant_exceeds_caller`). The other refusals are
`err.api_key.signature_malformed`, `signature_stale`, `signature_invalid`, `signature_replayed`
and `signature_body_too_large`, all 401, recorded with the usage outcome `signature_invalid` and
audited as `signature_refused` on `api_key` with the reason only. See
[Signed API requests](../../how-to/signed-requests/README.md) for the canonical string and
examples.

**Clearing usage history is a retention decision, not a key action.** That is why
`DELETE /api/api-keys/usage` is gated by `settings.manage` and deliberately leaves live and
revoked credentials alone: an operator clearing history is saying "forget what happened", not
"break my automation".

## Endpoints

| Method | Path | Permission | What it does | Parameters |
|---|---|---|---|---|
| `GET` | `/api/api-keys` | `api_keys.view` or `api_keys.manage` | Returns API keys | — |
| `POST` | `/api/api-keys` | `api_keys.manage` | Creates a new API key for the caller | — |
| `POST` | `/api/users/{id}/api-keys` | `users.manage` and `api_keys.manage`, both global | Creates a key for a service principal, checked against the principal's own permissions; the secret is returned once. A person's account answers 400. Audited as `api_key.created_for_principal` | `{id}` |
| `GET` | `/api/users/{id}/api-keys` | `users.manage` and `api_keys.manage`, both global | Lists a service principal's keys, without secrets | `{id}` |
| `DELETE` | `/api/users/{id}/api-keys/{keyId}` | `users.manage` and `api_keys.manage`, both global | Revokes an active key of a service principal, or deletes one already revoked; another account's key answers 404 | `{id}`, `{keyId}` |
| `POST` | `/api/api-keys/exchange` | none; exempt as self-service, Bearer key only | Mints a short-lived child of the calling key, never wider than it; the new secret is returned once | — |
| `GET` | `/api/api-keys/options` | `api_keys.manage` | Returns the roles, environments, and permissions the caller may put on a key | — |
| `DELETE` | `/api/api-keys/usage` | `settings.manage` | Destroys all usage history and every deleted-key tombstone | — |
| `DELETE` | `/api/api-keys/{id}` | `api_keys.manage` | Deactivates an active API key the caller may manage, and permanently deletes one that is already revoked | `{id}` |
| `GET` | `/api/api-keys/{id}` | `api_keys.view` or `api_keys.manage` | Returns one key's full access picture: assigned roles and what each grants, explicit grants, the configured union, and what the key can actually do once the owner's rights are applied | `{id}` |
| `PATCH` | `/api/api-keys/{id}` | `api_keys.manage` | Changes name and grants of a key the caller may manage | `{id}` |
| `POST` | `/api/api-keys/{id}/rotate` | `api_keys.manage` | Replaces an active key with a new secret carrying the same grants and revokes the old one; the new secret is returned once | `{id}` |
| `GET` | `/api/api-keys/{id}/usage` | `api_keys.view` or `api_keys.manage` | Returns the request-count graph plus its summary | `{id}` |
| `GET` | `/api/api-keys/{id}/usage/events` | `api_keys.view` or `api_keys.manage` | Returns one page of the request history | `{id}` |


## Request bodies

**`POST` `/api/api-keys`**: `name`, `roleIds`, `scopes`, `environmentIds`, `expiresAt`?, `allowedCidrs`?, `requireSignedRequests`? (the response adds `signingSecret` when it is `true`)

**`PATCH` `/api/api-keys/{id}`**: `name`?, `roleIds`, `scopes`, `environmentIds`, `allowedCidrs`? (omitted leaves the list; `[]` clears it), `requireSignedRequests`? (omitted leaves the flag; turning it on returns `signingSecret` once)

**`POST` `/api/api-keys/exchange`**: `ttlMinutes`?, `name`?, `roleIds`?, `scopes`?, `environmentIds`?, `allowedCidrs`? (an omitted list is inherited; the body may be empty)

## Related

- [Authentication](../conventions/authentication.md): using a key
- [Permissions](../conventions/permissions.md): what a key may be granted
