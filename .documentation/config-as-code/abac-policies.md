# ABAC policies

Kind `AbacPolicy`, zip folder `abac-policies`. Keys: `rbac.policies.view` to export and plan,
`rbac.policies.manage` for every create, change and delete step, on top of `config_sync.view` /
`config_sync.manage`.

An enabled `allow` policy that matches a request **grants** the permissions it is bound to,
whatever the caller's roles say, and an enabled `deny` policy refuses them. So an import of
policies is an access change, and it is treated as one.

```yaml
apiVersion: mcharbor.io/v1
kind: AbacPolicy
metadata:
  name: Production tier is read-only
spec:
  description: Refuses containers.manage on prod-labelled containers.
  effect: deny
  resourceType: container
  expression: resource.labels["mcharbor.tier"] == "prod"
  priority: 10
  enabled: true
  permissions:
    - containers.manage
```

- `effect` is `allow` or `deny`; `expression` is required (at most 8192 characters);
  `priority` 0–10000 (lower is evaluated first); `permissions` must be at least one key that
  exists in the permission catalog. `enabled` left out means **off**.
- `effect` is **immutable**: turning a deny into an allow (or back) is invalid in a plan. Do it
  in the policy editor, where it is a delete and a create.
- Policies a **plugin** installed are not exported, never changed or deleted, and a file cannot
  use their name (*Owned by a plugin and cannot be imported*).

## Widening

A step is marked **Widens access** when it may grant access nobody has today:

| Step | Widens |
|---|---|
| Create an enabled `allow` | Yes |
| Create a disabled policy, or an enabled `deny` | No |
| Change an `allow` that is enabled afterwards (anything but the description) | Yes |
| Change an enabled `deny`: disable it, or change its expression, priority, resource type or permissions | Yes |
| Enable a disabled `deny` | No |
| Delete an `allow` | No |

A changed expression is never assumed to be narrower: it is JavaScript the plan cannot reason
about, so it counts as widening.

A widening step:

- needs the caller to also hold, **globally**, every permission the policy grants or guards,
  listed as *Also requires: …*. A policy administrator who lacks `containers.delete` cannot
  import an allow for `containers.delete`; the step is shown and skipped. The policy editor
  applies the same rule to every save, enable and delete
  ([policies](../screens/security/policies/README.md#you-cannot-grant-what-you-do-not-hold)).
- is refused on apply unless the request accepts widening (`acceptWidening: true`, the
  confirmation dialog, or `--accept-widening`), with 409 *This plan widens access; review the
  widening steps and confirm them before applying*.
- is never applied by the [Git source](git-source.md) unattended. No policy step is, widening or
  not; that commit waits for review.

## Deny policies are preserved

Prune never deletes a `deny` policy, enabled or not. The plan shows it as *Export only* with
*Deny policies are never deleted by an import; remove it in the policy editor*.

## Order

Policies are applied after roles and before everything else. Within the kind, steps that do not
widen access run first, then the widening ones, so a new deny lands before an allow that
arrives with it. Apply stops at the first failed step, so a failed narrowing step leaves the
widening steps after it unapplied (`not_run`).

Each applied step is audited as `config_sync.<action>` on entity type `rbac_policy`; a widening
step is logged at `warning`. The policy's own history records the change with you as the actor.
