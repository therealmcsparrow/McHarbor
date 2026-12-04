# Virtual machines: balancing

Balancing keeps a set of hosts evenly loaded. A **balancing group** is two or more hosts that
McHarbor compares; it recommends live migrations that even them out and, if you allow it, performs
them. Placement rules keep chosen machines together or apart, and the same planner clears a host for
[maintenance](../../maintenance/README.md).

Balancing never creates a new way to move a machine. Every move is an ordinary
[migration](../migration/README.md), so each refusal listed there (snapshots, a virtual TPM,
passed-through devices, shared directories, attached media) also keeps a machine out of a plan.

## Where it is

**Compute → Virtual Machines → Balancing** (`/plugins/addon-kvm/balancing`; the page is the plugin's
`balancing` entry in the `vm` namespace). A group's page has three tabs: **Recommendations**,
**Placement rules** and **History**.

## Modes

| Mode (`mode`) | Label | What happens |
|---|---|---|
| `recommend` | **Recommend only** | Shows what would move. Nothing is migrated, and applying is refused. |
| `approval` | **Apply with approval** | You approve the recommendations; each approved move is then migrated. |
| `automatic` | **Automatic** | Migrates on its own every time the group's window opens. |

A group that is `automatic` needs a **window**: a cron expression (the form uses the readable schedule
field). The group is evaluated, and the moves applied, each time it fires. The scheduler checks for open
windows once a minute and runs due groups one after another. A group with **Enabled** off, or one that is
not automatic, has no next run.

Saving a group in any mode other than `recommend` asks for `vm.migrate` on every host of the group,
because the group may then move machines without anyone asking.

## Group fields

| Field | Key | Default | Limits |
|---|---|---|---|
| Name | `name` | | Required, up to 120 characters |
| Hosts | `environmentIds` | | 2 to 64 hosts |
| Mode | `mode` | `recommend` | `recommend`, `approval`, `automatic` |
| Automatic window | `windowCron` | empty | A valid cron expression; required for `automatic` |
| Enabled | `enabled` | on | |
| Imbalance threshold | `imbalanceThreshold` | 10 | 1 to 100, in percentage points |
| Moves per run | `maxMoves` | 3 | 1 to 50 |
| Processor weight (%) | `cpuWeightPct` | 50 | 0 to 100 |
| Require approval | `requireApproval` | off | Holds every apply and automatic run in the approvals queue; see [Requiring approval](#requiring-approval) |
| Default pool | `defaultPool` | none | `id`, `backend`, `target` |
| Pool on \<host\> | `hostPools` | none | One per host of the group |

A group record also carries `lastRunAt`, `nextRunAt` and `lastError`; the last is the most recent
failure of an automatic run and is cleared by the next clean one.

A request that breaks a limit is refused with `err.vm.balance_invalid` (400) and the reason in the
detail, for example "choose between 2 and 64 hosts" or "the threshold must be between 1 and 100".

### How the score is read

The **Imbalance** figure is the standard deviation of host load, in percentage points; 0 is perfectly
even. A host's load is the weighted mean of its processor use and its memory use. **Processor weight**
is the share given to processor use (recent CPU, averaged over the last 30 minutes), and the rest is
memory. Only running machines count. A running machine with no processor history yet counts as idle
and is named under the plan ("No recent processor history for ...").

No balancing move is proposed while the score is below the threshold. Above it, the planner moves one
machine at a time, always the one that lowers the score most, and stops when a move would gain less
than half a point or when **Moves per run** is spent.

A target host must have room: a machine is not placed where it would push the host's guest memory
past its size minus a reserve (15 percent, never less than 2 GiB), or its processor use past the
host's threads.

### Placement rules

Rules belong to one group and name between 2 and 200 machines.

| Kind (`kind`) | Label | Effect |
|---|---|---|
| `affinity` | **Affinity** | The machines always move together and stay on one host. |
| `anti_affinity` | **Anti-affinity** | No two of the machines may run on the same host. |

- Machines tied by affinity are moved as one unit, so a unit counts as several moves against
  **Moves per run**.
- Rules are repaired first. If anti-affinity machines share a host, the planner separates them even
  when that raises the imbalance, and then balances with what is left of the move budget. Balancing
  moves never break a rule.
- A machine in a rule is considered even while stopped, so a stopped member can still be moved apart;
  other stopped machines are not planned.
- **Placement rules broken now** on the Recommendations tab lists every rule the current layout
  breaks ("These machines share a host:", "These machines are on different hosts:").

### Target storage pools

A moved machine's disks need a pool on the target host. The pool table belongs to Compute Foundation
and cannot be read here, so a group carries what a migration needs to address one. The pool for a
target is chosen in this order:

1. The pool named for that host under **Target storage pools** (**Pool on \<host\>**).
2. The pool that host's machines already use most.
3. The group's **Default pool**.

The third is what lets a host with no machines yet receive its first one. A host with none of the
three is still counted in the score but never receives a machine ("Cannot receive machines: no storage
pool is known there yet"). A pool entered here must belong to a host of the group, and a pool the
plugin has already seen on that host must match what is on record (fields **Pool ID**, **Backend**,
**Path, dataset or volume group**); a pool with an empty id clears that entry.

### Networks

A machine is not movable to a host that lacks a bridge one of its interfaces attaches to. The planner
asks each host which bridges it has and holds a machine back with `network_missing` ("no other host
has the bridge it uses: \<bridges\>"). A move about to run asks again, fresh, because a bridge can be
removed between the plan and the migration, and refuses with `err.vm.balance_invalid`. When a host
cannot be asked, no machine is held back for it; the migration then meets the same failure and says
so. A macvlan interface needs the link it stacks on (`eth0`, a bond, a VLAN link) to exist and be up on
the target. An agent that reports its macvlan-capable links (physical, bond and VLAN links that are up,
never a bridge or a link McHarbor built; first sent by agent `2026.12.01`) is checked the same way: the
planner holds the machine back with `network_missing` naming `<link> (macvlan)`, and a move about to run
refuses with `err.vm.balance_invalid`. An older agent does not report them, so those parents stay
unchecked and the move carries them as `unverified`.

### Why a machine or host is left out

Hosts left out of a plan (**Left out: \<reason\>**): `host_unavailable` (its agent is offline),
`migrate_unsupported` (it cannot live-migrate), `capacity_unknown` (its size is unknown).

Machines left in place (**Machines left in place**):

| Code | Meaning |
|---|---|
| `no_room` | No host has room for it that also satisfies its rules |
| `network_missing` | No other host has the bridge it uses |
| `rule_conflict` | Its placement rules contradict each other |
| `affinity_split` | Its affinity group is split across hosts |
| `not_movable` | It cannot be migrated; the detail is `snapshots`, `devices`, `tpm`, `media`, `shares` or `unknown` |
| `state` | It is neither running nor stopped |
| `recently_moved` | It was moved within the last hour, so two near-equal hosts cannot trade one machine back and forth |

## Applying moves

**Apply n moves** on the Recommendations tab confirms, then starts the moves in the background.
Each running machine is live-migrated, stopped machines move offline, and the moves run **one at a
time** so migrations never compete for the same link. The plan is computed again on the server; an
approval is for what you saw, so a move the fresh plan no longer proposes is reported as stale
("n moves no longer matched the plan and were skipped") and not run. A group already applying moves
refuses a second apply with `err.vm.balance_busy`; a `recommend` group refuses with
`err.vm.balance_recommend_only`. Each move is bounded by the migration's own limits, and one apply
run by a 12-hour budget.

The **History** tab lists the group's moves, newest first (the 200 most recent), with the machine,
`from → to`, who started it (**An operator**, **Automatic window**, **Maintenance drain**), the status
(`queued`, `running`, `completed`, `failed`), the error of a failed one and the imbalance score
before and after. A group's history is kept when the group is deleted.

## Requiring approval

With **Require approval** on, applying moves does not start them. The apply (manual, 202 with a
`proposalId`) or the automatic run files the moves as one proposal in Security, Approvals, titled
with the group's name and carrying the moves and scores as data. A group has one open proposal at a
time; a second apply answers `err.vm.balance_busy` and a repeated automatic window adds nothing. The person who asked
cannot approve their own proposal; an automatic run has no requester. When it is approved the plugin plans again and
starts only the moves that plan still proposes (trigger **approved**); denied, expired or withdrawn proposals run
nothing. This uses the `approval-source` capability (see [Capabilities](../../development/contracts/capabilities.md#approval-source)),
so proposals appear when someone with `approvals.view` has the queue open, and verdicts are delivered by an approver with
`approvals.decide`.

## Maintenance drain

The plugin declares a `maintenance-drain` capability for subject type `vm`, with both routes at
`/api/vm-balancing/maintenance-drain`. When an environment is put into [maintenance](../../maintenance/README.md)
with **Drain first**, the host calls them as the operator, lists the running machines with a target or
the reason each cannot move, and live-migrates the ones that can, one at a time.

- Targets are the other hosts of every balancing group that holds the drained host, with that group's
  rules and pools; when the host is in no group, every host that has machines. The drained host is never a
  target, and neither is a host the operator lacks `vm.migrate` on.
- A machine that cannot move is reported as failed with its reason in words, for example "it has
  snapshots; delete or merge them first" or "no other host has room for it that also satisfies its
  placement rules". The rest are still moved.
- Moves are recorded in the history with the trigger **Maintenance drain** and no group.

## Reports

The shared Capacity facet carries two rows for the whole set of hosts (`cluster` / `hosts`), both unit
`points` (standard deviation of host load in percentage points, 0 is perfectly even):

| Resource | Scores |
|---|---|
| `imbalance` | How unevenly running machines' memory is spread over the hosts |
| `imbalance_cpu` | How unevenly their recent processor use is spread, from the same metrics history balancing reads; a machine with no history counts as idle |

Both are omitted, with a note, when fewer than two hosts can be sized. `imbalance_cpu` is omitted on its
own, with a note, when the metrics history cannot be read. See [Facets](../../reporting/facets/README.md).

The **Virtual machine balancing history** report type (`kvm-balance-history`, tactical and operational,
narrowable to a host) reads the move history for the period: moves, completed and failed, moves per week and
by trigger, a table per group with the score before (its first move's) and after (its last completed move's
prediction), and the failed moves with their errors. Moves still running count as neither.

## Permissions

| Key | Scope | Gates |
|---|---|---|
| `compute.balance.view` | env | Seeing groups, rules, plans, moves, and a host's drain plan. In the `viewer`, `editor` and `operator` presets |
| `compute.balance.manage` | env | Creating, changing and deleting groups and rules, applying moves, and draining. In the `operator` preset |

Both keys are scoped to an environment, so the route key alone is not the whole check. The handlers also
test the machine keys on **every host of the group**:

| Action | Also needs |
|---|---|
| Reading a group, its plan, its rules | `vm.view` on every host; lists show only groups and moves whose hosts the caller can see |
| Creating or changing a `recommend` group, rules, or deleting a group | `vm.view` on every host |
| Saving a group in `approval` or `automatic` mode, or applying moves | `vm.migrate` on every host |
| Draining a host | `vm.migrate` on that host |

A caller who lacks one is refused with `err.vm.balance_forbidden` ("You need permission to view or move
machines on every host in this group."). Buttons are disabled with the key named.

## Routes

All are mounted by the plugin under `/api` and gated by the key shown.

| Route | Key | Audit action |
|---|---|---|
| `GET /api/vm-balancing/groups` | `compute.balance.view` | |
| `POST /api/vm-balancing/groups` | `compute.balance.manage` | `plugin.kvm.balance.group_created` |
| `GET /api/vm-balancing/groups/{id}` | `compute.balance.view` | |
| `PUT /api/vm-balancing/groups/{id}` | `compute.balance.manage` | `plugin.kvm.balance.group_updated` |
| `DELETE /api/vm-balancing/groups/{id}` | `compute.balance.manage` | `plugin.kvm.balance.group_deleted` |
| `GET /api/vm-balancing/groups/{id}/plan` | `compute.balance.view` | |
| `POST /api/vm-balancing/groups/{id}/apply` | `compute.balance.manage` | `plugin.kvm.balance.applied` |
| `GET /api/vm-balancing/groups/{id}/rules` | `compute.balance.view` | |
| `POST /api/vm-balancing/groups/{id}/rules` | `compute.balance.manage` | `plugin.kvm.balance.rule_created` |
| `PUT /api/vm-balancing/groups/{id}/rules/{ruleId}` | `compute.balance.manage` | `plugin.kvm.balance.rule_updated` |
| `DELETE /api/vm-balancing/groups/{id}/rules/{ruleId}` | `compute.balance.manage` | `plugin.kvm.balance.rule_deleted` |
| `GET /api/vm-balancing/moves` (`?group=`) | `compute.balance.view` | |
| `GET /api/vm-balancing/maintenance-drain?env=` | `compute.balance.view` | |
| `POST /api/vm-balancing/maintenance-drain?env=` | `compute.balance.manage` | `plugin.kvm.balance.maintenance_drain` |
| `GET /api/vm-balancing/approvals/pending` | `approvals.view` | |
| `POST /api/vm-balancing/approvals/decided` | `approvals.decide` | `plugin.kvm.balance.approval_decided` |

The two approval routes are called by the host's approvals queue, not by operators.

`POST .../apply` takes `{ "moves": [{ "vmId", "to" }] }`, or `{ "all": true }` to approve every move of
the fresh plan, and answers 202 with `accepted` and `stale`. A body with neither is a 400.

Beside the route audits, each executed move is audited as `plugin.kvm.balance.move` (with the trigger and
status), and each automatic run as `plugin.kvm.balance.auto_run` (moves, score before and after).

## Errors

| Code | Status | Meaning |
|---|---|---|
| `err.vm.balance_invalid` | 400 | A setting is out of range, a cron window is invalid, or a move found its target without a pool or a bridge |
| `err.vm.balance_recommend_only` | 409 | The group only recommends moves; change its mode |
| `err.vm.balance_busy` | 409 | The group is already applying moves |
| `err.vm.balance_forbidden` | 403 | A permission is missing on one of the group's hosts |

A failed move records its error in the history row and logs the real cause; the row shows the same
redacted message the migration reported.

## Command line

| Command | Key | Notes |
|---|---|---|
| `mcharbor kvm balance group list` | `compute.balance.view` | Columns ID, NAME, MODE, ENABLED, THRESHOLD, MAX-MOVES, WINDOW, ERROR |
| `mcharbor kvm balance plan <group-id>` | `compute.balance.view` | The moves it would make now, with scores before and after; changes nothing |
| `mcharbor kvm balance apply <group-id>` | `compute.balance.manage` | Disruptive: live-migrates the guests of the current plan, in the background (`--all`, on by default, approves every move of the plan as computed now). Needs `vm.migrate` on every host; a `recommend` group refuses |
| `mcharbor kvm balance moves [--group <id>]` | `compute.balance.view` | Recent moves |

Groups and rules are created and changed in the interface or through the routes above; the CLI
does not create them. `--require-approval` is accepted by the group create and update commands.

## Terraform

`mcharbor_vm_balancing_group` manages a group (`name`, `environment_ids`, `mode`, `window_cron`, `enabled`,
`imbalance_threshold`, `max_moves`, `cpu_weight_percent`, `require_approval`) through the routes above, with
import by group id. Pools, bridge maps and rules are not managed and are kept as stored.

## Related

- [Virtual machines](../README.md)
- [Migration](../migration/README.md)
- [Maintenance](../../maintenance/README.md)
- [Report facets](../../reporting/facets/README.md)
