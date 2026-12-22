# Approvals

**Security → Governance → Approvals** and **Approval rules**

An approval rule makes one category of destructive action need a second person. With **no
rule, nothing changes**: every action runs immediately, exactly as before. A fresh install has
no rules.

## How a held action works

1. A user with the permission for the action: say `containers.delete` (removes a container).
2. A rule covers `container.remove`, so the request is **not executed**. The server stores a
   canonical snapshot (method, path with query, and the JSON body) and answers **HTTP 202** with
   `success: false`, `code: err.forbidden` and `data.reason: "approval_required"`, plus
   `data.approvalId`, `category`, `requiredApprovers` and `expiresAt`.
3. The dialog the user confirmed in shows **"Sent for approval"** with the request id instead of
   an error, and a toast says the same. Every approver (holders of `approvals.decide`) gets a
   push notification.
4. Someone **other than the requester** approves it under **Approvals**. A rule can require up to
   five distinct approvers; a single **Deny** closes the request.
5. The requester presses **Run now**. The stored request is replayed through the full router as
   the requester: every middleware and route gate runs again, so a permission removed in the
   meantime is refused now. It runs **exactly once**: a second **Run now**, or a race between two,
   finds the request already executed.

A caller who would be refused by the route anyway is **not** queued; they get the route's own
403. That includes a user whose own per-user deny override on the route's permission is live: the
request is refused at once, nothing is queued and no approver is notified. On a route that accepts
several keys (plugin uninstall takes `plugins.manage` or `plugins.delete`) a deny on any one of them
refuses, as the route does. A deny scoped to one resource (for example one stack or one container
by resource ID) is checked here too, against the resource the request names: that request is refused
at once with 403 and nothing is queued, while the same action on another resource is held as usual.
The replay after approval checks everything again. An approval can therefore never widen what someone
is allowed to do.

Clicking the same destructive button twice while a request is open returns the same approval
rather than queuing a second.

### Statuses

`pending` → `approved` | `denied` | `expired` | `cancelled`, and `approved` → `executing` →
`executed`. Nothing moves backwards. A request expires when its window (`expiry_minutes` on the
rule, default 1440) passes, whether it was pending or approved but not yet run; expiry is
applied on every read, so there is no background job to wait for. **Withdraw** lets the
requester cancel an open request. A cancelled request shows who cancelled it
(`cancelledBy`, `cancelledByName`): the requester, or, for a held secret-policy change that
another administrator replaced with a newer one, that administrator.

An executed request records the replayed response's HTTP status and code. When the replay
failed (status 400 or above) the row shows the error icon; open it for the status and code.

### Secrets in the snapshot

Approvers see the body with every value whose key contains `password`, `secret`, `token`,
`key`, `credential`, `private`, `authorization`, `cookie` or `passphrase` replaced by
`[redacted]`. The exact body needed for the replay is stored separately, **encrypted with the
application key**, and is wiped once the request has run. A body that is not JSON is shown only
as `[redacted]`.

## Risk categories

| Category | Held routes | Permission the requester must hold |
|---|---|---|
| `container.remove` | `DELETE /api/containers/{id}`, `POST /api/containers/{id}/remove` | `containers.delete` |
| `container.kill` | `POST /api/containers/{id}/kill` | `containers.manage` |
| `volume.remove` | `DELETE /api/volumes/{name}` | `volumes.delete` |
| `volume.prune` | `POST /api/volumes/prune` | `volumes.manage` |
| `image.remove` | `DELETE /api/images/{id}` | `images.delete` |
| `image.prune` | `POST /api/images/prune` | `images.manage` |
| `stack.down` | `POST /api/stacks/{name}/down` | `stacks.manage` (stack scope) |
| `stack.remove` | `DELETE /api/stacks/{name}` | `stacks.delete` (stack scope) |
| `environment.delete` | `DELETE /api/environments/{id}` | `environments.manage` |
| `plugin.uninstall` | `POST /api/appstore/plugins/uninstall` | `plugins.manage` or `plugins.delete` |
| `user.delete` | `DELETE /api/users/{id}`, `POST /api/users/bulk/delete` (not its dry run) | `users.manage` |
| `role.delete` | `DELETE /api/roles/{id}` | `roles.manage` |

The rule builder lists these routes under **Holds these routes** when a category is picked.

### Plugin actions

A plugin's own routes can be held too. The category is `plugin:<permission key>`, where the key is the one the plugin
declares for the route (a delete action of a virtual machine plugin, for example). The rule builder lists each
installed plugin's actions with the plugin's own description; a key that no longer matches an installed plugin
shows as *Plugin action* followed by the key. The requester must hold the permission the plugin route itself
requires, decided the same way the route's own gate decides it. The server refuses a rule for a key no installed plugin
declares (400 `err.invalid_body`, reason `unknown_plugin_permission`).

From the CLI: `mcharbor approvals categories` lists the host categories, and `mcharbor approvals rules list|create|delete`
manages rules, with `--category plugin:<permission key>` for a plugin action (see [CLI](../../../cli/README.md)).

### Secret requests

Two requests come from the secrets vault rather than from a rule: *Reveal a two-person secret*
(`secret.reveal`) and *Loosen a protected secret's policy* (`secret.policy`). They show the
secret's name and the reason, never the value, and no route. Neither is replayed: there is no
**Run now**, and execute answers 409 with reason `subject_redeem_only`. The requester spends
the approval in the vault itself, once, within 15 minutes of the last approval (see
[Secrets](../secrets.md#per-secret-policy)).

Deciding one needs `approvals.decide`, the request's own approver key at the secret's
environment (`secrets.approve_reveal` for a reveal, `secrets.manage_policy` for a policy), and
a step-up: the decision dialog asks for your password or an authenticator code (403
`err.auth.sudo_required`, reason `step_up_required`, without one). A request that names
principals (the secret's *Who may reveal*) refuses anyone else with 403 reason
`approver_not_listed`. A service principal cannot decide one on someone's behalf, and a decision
made with an API key is refused too: the step-up must be on the approver's own signed-in session,
and a session cookie that belongs to someone else does not count.

An open secret request is reused only while it is still pending and asks for the same change; an
approved, spent or lapsed one is never handed back, so asking again after a missed 15-minute
window queues a new request. A policy approval is bound to the exact change it showed (the policy
it starts from and the one it asks for) and is refused for any other.

### Calls parked from an API key

Starting a data-root move and deleting an old copy early need a step-up window, which an API key
cannot hold. Such a call from an API key is parked here rather than refused, with no rule needed:
category *Move a data root or delete an old copy (asked from an API key)* (`data_root.move`), one
approver, and the parked request expiry (below) to decide and run. The card says it runs from the key that asked, and offers
no **Run now**.

Approving needs `approvals.decide`, `data_root.move`, and a step-up for `data_root.move` on your
own signed-in session: the decision dialog asks for your password or an authenticator code (403
`err.auth.sudo_required`, reason `step_up_required`, without one). Denying needs no step-up. An
API key, or a service principal deciding on someone's behalf, cannot approve one. The requester
runs it once through the same key (`mcharbor approvals execute <id>`, or the move command that
waits for it); see [Data root move](../../../environments/data-root/move.md#from-an-api-key-parked-for-approval).

### Approval settings

The **Approval settings** group under the rules holds **Parked request expiry (minutes)**: how long a
call parked from an API key stays open to approve and run. Default 60, from 15 to 4320 (72 hours);
the server refuses anything else with 400 `err.approvals.park_expiry_out_of_range`. The value is read
when a call is parked, so a request already waiting keeps its deadline. Reading needs
`approvals.view` or `approvals.manage`; **Save** needs `approvals.manage` and names it when you lack
it. A change is audited as `approvals.settings.update` (warning) with the old and new value. From the
CLI: `mcharbor approvals settings get` and `mcharbor approvals settings set --parked-expiry 4h`.

## Rules

| Field | Meaning |
|---|---|
| Risk category | One of the categories above |
| Environment | **All environments**, or one environment. A rule for the request's `?env=` wins over an all-environments rule |
| Required approvers | 1 to 5 distinct people, none of them the requester |
| Approver permission | The key an approver must hold in the request's environment; default `approvals.decide`. Deciding also needs `approvals.decide` on the route |
| Expires after (minutes) | 5 to 10080; the window to decide **and** run |
| Enabled | A disabled rule holds nothing |

Editing or deleting a rule affects new requests only; requests already held keep the terms
they were created with.

## Routes

| Route | Gate |
|---|---|
| `GET /api/approvals` | `approvals.view` or `approvals.decide` |
| `GET /api/approvals/mine` | signed in; the caller's own requests |
| `GET /api/approvals/{id}` | the requester, or `approvals.view` / `approvals.decide` |
| `POST /api/approvals/{id}/decide` `{approve, note, onBehalfOf}` | `approvals.decide`, plus the rule's approver permission; `onBehalfOf` only from a service principal |
| `POST /api/approvals/{id}/execute` | the requester only; an API key needs `approvals.run` or `account.self.manage`; the replayed route re-checks its own key |
| `POST /api/approvals/{id}/cancel` | the requester only; an API key needs `approvals.run` or `account.self.manage` |
| `GET /api/approvals/categories`, `GET /api/approvals/rules` | `approvals.view` or `approvals.manage` |
| `POST /api/approvals/rules`, `PUT/DELETE /api/approvals/rules/{id}` | `approvals.manage` |

## Deciding on behalf of a person

A [service principal](../service-principals/README.md) can send `onBehalfOf`, a McHarbor
username, with `POST /api/approvals/{id}/decide`. The vote then counts as that person's. The
main use is Home Assistant approving from a phone.

The integration calls with an API key of that service principal, which works only once an admin
has allowed the principal [on-behalf approval keys](../service-principals/README.md#on-behalf-approval-keys)
and created a key there. Such a key carries only `approvals.view` and `approvals.decide`, so it can
list pending requests and decide them, and nothing else. Stopping on-behalf keys on the principal
revokes it at once.

```json
{ "approve": true, "note": "ok", "onBehalfOf": "alice" }
```

McHarbor checks the person, the principal and the API key together:

- The person must hold `approvals.decide` and the rule's approver permission in the request's
  environment.
- The principal's own permissions bound the vote as well, and the key's scopes still gate the route.
- Neither the person nor the principal may be the requester.
- The requester may not have issued the key: not its creator, not the admin who allowed on-behalf
  keys on the principal, and, for a workload identity key, not the author or last editor of the
  trust policy. That person could otherwise name any approver for their own request.
- A key limited to some environments lists and opens only requests in those environments, and
  requests that name none.
- The person must not have voted already.
- By default a service principal stands behind at most one approval per request, whether it votes for
  a person or as itself. A rule that needs two approvers then always needs one that does not come
  through the same key. A deny is never limited.

**One approval per service account** is a setting on the approval rule, shown once the rule needs more
than one approver, and it is on unless you switch it off (`oneVotePerServiceAccount: false`, or
`mcharbor approvals rules create --allow-many-votes-per-account`). Switch it off when, for example, two
people in a household should both approve through Home Assistant. A held request keeps the setting it was
created with. Requests no rule governs, such as a two-person secret reveal, always have the limit.

| Answer | Reason in `data.reason` | When |
|---|---|---|
| 403 | `on_behalf_service_only` | The caller is not a service principal |
| 403 | `on_behalf_rejected` | The username is unknown, belongs to a service principal, or belongs to a user who is inactive, disabled or locked |
| 403 | `separation_of_duties` | The person or the principal filed the request |
| 403 | `on_behalf_key_issuer` | The requester issued the key that carries the vote |
| 403 | `approver_permission` | The person, or the principal, lacks the permission |
| 409 | `already_decided` | The person already voted |
| 409 | `service_account_vote_limit` | The service principal already stands behind an approval on this request, and the rule allows one |

Every username the principal may not name gets the same `on_behalf_rejected`, so a caller
cannot find out which usernames exist. The audit row keeps the real reason.

The decision lists the person as approver and shows **via <principal>** in the approvals list
(`via` and `viaId` on the decision). A call without `onBehalfOf` decides as the caller, as before.

`GET /api/auth/me/permissions` returns `features: ["approvals.on_behalf"]` on a server that
supports this, so a client can tell it from an older one.

## Audit

`approval.request` (warning), `approval.approve`, `approval.deny`, `approval.cancel`,
`approval.execute` (error severity when the replay failed), and `approval_rule.create` /
`.update` / `.delete`. The replayed action itself is audited by its own route as usual. A
parked step-up call's `approval.request` and `approval.execute` rows name its
`step_up_scope`.

An on-behalf decision is audited with both names (`decided_by` and `via`). A refused one is
audited as `approval.on_behalf_refused` (warning) with the reason: `on_behalf_service_only`,
`unknown_user`, `on_behalf_not_person`, `on_behalf_user_unavailable`, `separation_of_duties`,
`on_behalf_key_issuer`, `service_account_vote_limit`,
`approver_permission` or `already_decided`.

## What goes wrong

| Symptom | Cause |
|---|---|
| "Sent for approval" on a delete you expected to run | An enabled rule covers that category in that environment |
| Approve is disabled | You lack `approvals.decide` (on your own requests Approve and Deny are not offered at all) |
| "Forbidden" with reason `approver_permission` | The rule names an approver permission you do not hold in that environment |
| Run now answers 409 | The request was already run, is no longer approved, or expired |
| Run now succeeds but the row shows an error | The replayed route refused or failed, for example because your permission was removed after approval |

### Limits

- Execution is by the requester only; nothing runs automatically on the last approval.
- A request made with an API key is replayed with the executor's own session (or key). The
  key's environment fence is checked when the request is held, and the route re-checks the
  executor at run time.
- The App Store's streaming uninstall (`POST /api/appstore/installations/{id}/uninstall/stream`)
  is not a held route: a streamed response cannot be replayed into a single result.
