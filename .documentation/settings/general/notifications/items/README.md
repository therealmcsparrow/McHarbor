# In-app notification items

**Settings → General → Notifications → In-app notification items** · `?tab=notifications`

Which events reach the bell and the Notifications page, for everyone, and which of those each
person may hide for their own account. Email, chat and other channels are not affected.

## Permissions

| Key | What it unlocks |
|---|---|
| `settings.view` | Read the policy (`GET /api/notifications/policy`) |
| `settings.manage` | Change it (`PUT /api/notifications/policy`) |

Without `settings.manage` every switch and **Save** render disabled, and a notice names the key.

## Items

An item is an **area and an action**, shown as `Containers · Started`. The catalog lists only
combinations McHarbor can actually produce, so a page of 15 areas does not become a full grid.
Areas: Containers, Stacks and deployments, Images, Volumes and networks, Environments and agents,
Users and roles, Plugins, Backups, Alerts and incidents, Auto-heal, Security checks, Secrets,
Workflows and automation, System, Other. Every area has an **Other** item for events with no
more specific action. The key written by the CLI and the API is `area.action`, for example
`containers.started` or `alerts.fired`.

Each notification stores its item when it is written; older ones are stamped in the background on
the first start after the upgrade.

## The two switches

| Switch | Meaning |
|---|---|
| **On** | The item reaches everyone's bell. Off hides it for everyone. |
| **Users may change** | Each account may hide the item for itself on Profile → Notifications. Only meaningful while the item is on, so it is disabled while the item is off, and a value sent for an off item is ignored. |

An item with no stored policy is on and changeable, which is how every install behaved before.
**All on** and **All off** inside an area set the **On** switch of every item in it. Changes are
held until **Save**, which sends only what changed.

| Policy | A user's own choice | Shown to the user |
|---|---|---|
| Off | ignored | no |
| On, not changeable | ignored, kept | yes |
| On, changeable | decides | their choice, default yes |

## Nothing is deleted

Filtering happens when notifications are read: the list, the unread count, the filter chips and
**Mark all read** all skip hidden items, and **Mark all read** leaves them unread. Turning an item
back on shows its history again.

Changing the policy is audited as `notification_policy.update` and does not itself post to the bell.

## Command line

`mcharbor settings notifications policy list`, `policy set <item> [--on|--off] [--user-changeable|--locked]`;
see [CLI](../../../../cli/README.md).

## Related

- [Notifications](../README.md): toast defaults on the same tab
- [Notifications inbox](../../../../screens/notifications/README.md)
- [Profile](../../../../screens/profile/README.md): the per-account choices
