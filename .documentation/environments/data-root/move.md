# Moving workloads to a new data root

Changing the data root (see the [data root page](README.md)) does not touch existing data.
A **move** copies the data of workloads you choose to the new root, points the workload at
the copy, and deletes the old copy later, behind safety gates. A workload you do not choose
stays exactly where it is and keeps running.

## What a move does

For each workload you tick, one at a time:

1. **Stop** the workload.
2. **Copy** its folder from `<old root>/<folder>` to `<new root>/<folder>`.
3. **Verify** the copy by walking it again from fresh file handles and comparing a SHA-256 of
   every entry. The agent records a SHA-256 of the whole manifest.
4. **Seal** the old copy. Its write permissions are taken away so nothing changes it.
5. **Repoint** the workload. A stack gets its pinned folder and its bind sources rewritten and
   is redeployed. A container is recreated with its binds rewritten.
6. **Start** it from the new folder.
7. **Health window.** For 30 minutes the workload is sampled every 30 seconds. Every sample
   must be healthy.
8. **Grace.** The old copy waits out the grace period, then the delete gates run and the old
   copy goes (see Deleting old copies).

The new root is committed when the move starts, before anything is stopped. Workloads created
from then on go under the new root.

A move holds the environment only while its workloads are moving or in their health window.
During that time `PUT /api/data-root/{envId}` and a second move answer 409
`err.data_root.move_running`. It does not hold the environment during the grace period.

The phases of a workload, as the progress list and the API show them (`phase`):

| Phase | Meaning |
|---|---|
| `pending` | Ticked, not started. Workloads move in order, one at a time. |
| `stopping`, `copied`, `verified` | Before the switch. A failure here rolls back (see Rollback). |
| `switching` | Repointing and starting. |
| `switched` | Running from the new folder, inside the health window. `healthUntil` is when the window ends. |
| `healthy` | The window passed. |
| `grace` | Waiting for `deleteAfter`. |
| `backing_up` | A backup plan of the workload is running before the delete. |
| `deleting` | The agent is deleting the old copy. |
| `done` | The old copy is gone. |
| `rolled_back` | The move failed and the workload runs from its old folder again. |
| `kept` | The old copy stays on disk, with the reason in `errorCode`. |
| `failed` | The item ended in a state that needs attention. The old copy may still be on disk. |

A move itself is `running`, `waiting` (every workload ended, at least one old copy is still
waiting to be deleted), `done`, `failed` (no workload was moved or kept) or `cancelled` (the
root could not be committed, so nothing was stopped).

Only one workload is stopped at a time. Nothing outside the ticked workloads is stopped.

## The plan

Planning is read-only. It shows what a move would take and changes nothing.

`POST /api/data-root/{envId}/move-plan`, body `toRoot` and optional `items` (each
`{ "kind", "ref" }`). Without `items`, nothing is ticked: the plan lists everything and does
no space check.

The plan:

- validates `toRoot` on the host exactly as saving a root does (same refusals, same warnings);
- refuses a target that is, contains or sits inside the current root
  (`err.data_root.roots_overlap`);
- lists every workload that has data under the current root, with its folder, `bytes`,
  `allocBytes` (space actually used on disk), `entries`, `downtimeSeconds`, `warnings`,
  `movable` and, when it cannot move, `notMovable`;
- lists named Docker volumes under `volumes`. They stay in Docker and are not moved;
- lists the folders the allocator handed out under `allocations`;
- reports `freeBytes` on the target, `fsType`, `sameFs` and `throughputBps`.

### Sizes and downtime

The host measures each folder and writes a 256 MiB probe file on the target (removed again)
to measure copy throughput. A workload's downtime is its bytes divided by that throughput,
rounded up, in seconds. The plan's `downtimeSeconds` is the sum over the ticked workloads,
because they move one at a time. The estimate covers the copy; the stop, repoint and start
add to it. When the throughput could not be measured the downtime is 0 and the plan carries
the `throughput_unmeasured` warning.

### The free-space check

The ticked workloads need **1.2 times** their `allocBytes` free on the target. The plan
reports it as `requiredBytes`. When `requiredBytes` is more than `freeBytes`, planning and
starting both answer 409 `err.data_root.no_space`, and the plan is in `data`.

### Plan warnings

These do not stop a move. The sheet shows them.

| Code | Meaning |
|---|---|
| `cross_filesystem` | The new root is on another filesystem, so the copy cannot be a rename and takes time. |
| `network_filesystem` | The new root is on NFS, SMB or FUSE. Ownership, extended attributes and locking may not behave as on a local disk. |
| `throughput_unmeasured` | The probe could not run, so there is no downtime estimate. |
| `skipped_entries` | A workload holds entries the copy skips (devices, pipes, sockets). They are listed in the item's `skipped`. |

The target's own validation warnings (ownership, world-writable, network filesystem) are in
the plan's `warnings` too.

### Not movable

A workload is listed with `movable: false` and one reason in `notMovable`. Selecting it
answers 400 `err.data_root.not_movable`.

| Reason | Meaning |
|---|---|
| `compose_project` | A container that belongs to a Compose project McHarbor does not manage as a stack. |
| `named_volume` | Its data is in a named Docker volume. Listed under `volumes`, not as an item. |
| `binds_root` | It binds the data root folder itself, not a folder inside it. |
| `multiple_folders` | Its data spans more than one top-level folder under the root. |
| `shared_folder` | Another workload uses the same folder. A copy is per folder, so moving one would pull the data from under the other. |
| `reserved_folder` | The folder name is reserved by McHarbor (`compute`, names starting `.mcharbor`). |
| `invalid_folder` | The folder name is not one McHarbor allocates. |
| `no_folder` | It has no path beneath the root. |
| `target_exists` | The target folder already exists on the new root. |
| `compose_unparsed` | The stack's compose file cannot be rewritten safely. |
| `compose_include` | The stack's compose file uses `include`. |
| `compose_interpolated` | A bind path in the stack's compose file is written with a variable. |
| `mcharbor_container` | The container is McHarbor itself. |
| `agent_container` | The container is a McHarbor agent. |
| `auto_remove` | The container is removed when it stops, so it cannot be recreated. |
| `bind_options` | Recreating the container would lose a bind option. |
| `mount_unsupported` | The container has a mount type a move cannot recreate. |
| `pod_spec_unknown` | A Podman pod with no stored original YAML. See Podman pods and quadlets. |
| a plugin's own reason | A plugin participant's `list` route sets `movable: false` with its own reason. |
| an agent code | The host refused the folder: for example `no_space`, `in_use` (a filesystem is mounted inside the folder) or `symlink_in_path`. See Error codes. |

## Plugin workloads

A plugin can take part in a move by declaring a `data-root-participant` capability (see the
[capabilities contract](../../development/contracts/capabilities.md#data-root-participant)).
Its workloads then appear in the plan, labelled with the plugin's own name for them, and move
under the same gates G1 to G7 as stacks. The host calls the plugin **as you**, the person who
started the move: a plugin route you lack the permission for refuses the call. Starting a move
still needs only the host permissions above, but each plugin's own key decides whether that
plugin's workloads can be listed and moved.

With no participant plugin installed the plan has no plugin workloads.

### Unavailable participants

A plugin that cannot answer does not stop the plan. The plan lists it under `unavailable`
with a reason, and the move sheet and `mcharbor env data-root move plan` show it:

| Reason | Meaning |
|---|---|
| `participant_forbidden` | The plugin refused you (401 or 403): your account lacks the plugin's own permission to list its workloads (for example Compute's `compute.view`), which is separate from the data root permissions. Its workloads are not in the plan. Ask an administrator to grant that permission, then plan the move again. |
| `participant_unavailable` | The plugin failed or timed out, or it declares a delegate with no `apply` or `status` route. |

Only a plugin participant is tolerated this way. A failure of the host's own stack or container
listing still fails the plan with `err.data_root.plan_failed`. Fix the cause, then plan again.
While a lifecycle plugin still lists a path inside an old copy, gate G5 keeps that copy
(`in_use`). If it cannot answer at that point, the delete waits.

### Podman pods and quadlets

The Podman plugin moves pods and quadlets in lifecycle mode. It lists those with a host path
under the current root.

- **Pods** (started with kube play) are movable only when McHarbor stored the original YAML at
  play time and the pod's id still matches it. Repointing replays that stored YAML with the
  paths under the old root rewritten, so the pod is recreated. A pod without a matching record is
  listed not movable with the reason `pod_spec_unknown`: one that existed before the plugin kept
  specs, one created outside McHarbor, or one recreated since (its id differs). Only a play
  that produced exactly one pod and no errors is recorded. Replaying a pod again from
  McHarbor records it.
- **Quadlets** are rewritten in place: `Volume=` sources under the old root change to the new root, and a
  sibling folder that merely shares the prefix text is left alone. A pod that systemd runs from a quadlet is listed as
  that quadlet, not as a pod.
- A repoint runs through the same host-access guards as creating a pod or quadlet by hand. A path
  that reaches the host outside the root still needs `host_self.manage`, granted globally, and a quadlet also
  needs `podman.quadlets.manage` on the environment. Every Podman data-root route needs the global `data_root.move`.
  Podman's own keys gate the steps: `podman.pods.view` (list, health), `podman.pods.manage`
  (stop, start), `podman.kube.manage` (repoint).

### Compute follows the root

The Compute plugin does two things when an environment has a data root.

**Its locations follow the root.** The effective location of each of the VM, container-disk and
image folders is resolved in this order, first match wins: the environment's **data root**
(`<root>/compute/vm`, `<root>/compute/ct`, `<root>/compute/images`, shown with the source `dataRoot`),
then the environment's own setting, then the global setting, then the agent's default. A data root
therefore replaces an older per-host override. McHarbor changes nothing on the host while a
guest runs there. The new locations are then shown as **not applied**, with the reason, and they
apply once no guest runs. A per-host locations move is refused while a data root is active for the environment
(`err.compute.data_root_active`). The agent applies the same default for a host with no
McHarbor-named location: new compute state goes under `<root>/compute`, unless the old default folder already
holds data, which stays.

**It moves its own data.** Ticking Compute in a move runs a delegate: Compute's own mover copies
existing VM, container and image data to `<root>/compute/{vm,ct,images}`, and the move sheet
shows its status. Compute then does not apply the new locations itself.

1. The source stays. The agent copies and verifies the data without removing the source. An
   agent that does not report keeping it (`keepSource`) is refused with `keep_source_unsupported`.
2. **Switch.** Compute points its locations at the new folders. Every virtual machine and every
   system container that was running is shut down first, so a container is never copied while it
   writes. **Compute cannot start them again**: guests are owned by the KVM and LXC plugins.
   The status lists the guests to start, and you start them from the new location by hand. The
   move does not pass its health check until each one has run from the new location.
3. **Health window and grace.** The same 30-minute window and grace hours as other workloads.
   A guest that ran from the new location and then **crashed**, or that QEMU paused on a disk
   error, fails the window and rolls the whole compute move back. A guest you stop or delete
   yourself does not: it neither fails the window nor holds it back once it has run.
4. **Purge.** After the window, the grace and the gates, Compute asks the agent to delete the old
   location. The agent first plans, then deletes only what the move recorded. It refuses when a
   pool or guest config still references the location, when it overlaps a current location, when a
   process holds it open, or when the old copy no longer matches the move's manifest. A linked
   clone (a disk backed by a base image in the old location, in a pool or elsewhere) is repointed
   at the base's copy first, header only and never the data, so purging the old base does not
   break it; one that cannot be repointed (no copy of its base, or a running guest holds it open)
   refuses the purge. A refusal
   keeps the old copy, with a reason on the item; the purge is not retried blindly. An agent too old to
   purge also keeps it (`purge_agent_outdated`).
5. **Rollback.** A failure inside the health window switches the locations back to the kept old
   location and the item reports **rolled back**. After the purge there is nothing to switch back to.

The status phases are `copying`, `switched`, `grace`, `purging`, `purged`, `kept` and `rolled_back`. The item ends
`failed` with `delegate_failed` when Compute refuses or fails (for example `copy_failed` or
`health_failed`).

## Starting a move

`POST /api/data-root/{envId}/moves`, body `toRoot`, `items` and optional `graceHours`
(0 to 720; the environment's grace hours when omitted).

You need all three:

- `data_root.move`, granted globally;
- `environments.manage`, granted globally;
- a live **step-up** window for the scope `data_root.move`. Without it the answer is 403
  `err.auth.sudo_required`.

From an API key the server does not refuse: an API key cannot hold a step-up window, so the call
is **parked as an approval** instead (see [From an API key: parked for approval](#from-an-api-key-parked-for-approval)).

The route plans the ticked items again, exactly as `move-plan` does, so a plan that no longer
fits is refused. It answers 202 with `{ "id": "<move id>" }` and the move runs on in the
background. Audit rows, at `warning` severity: one `data_root.move.started` with the old and
new root, and one `data_root.move.workload` per ticked workload.

In the UI, saving a changed root offers the **move sheet**. It lists every workload with size,
path, downtime and warnings. **Keep where it is** is the default and nothing is ticked.
**Start move** is disabled and names `data_root.move` when you lack it. The confirmation names
the total downtime, warns that writes made during the health window are lost if the workload
is rolled back, and asks for your password or authenticator code (the step-up).

Starting a move and deleting an old copy early need a step-up window, which only a signed-in
browser session can hold. From an API key (the CLI, a script) the request is parked for approval
instead of refused.

### From an API key: parked for approval

When `POST /moves` or `POST …/items/{itemId}/delete-now` comes from an API key, the route still
checks `data_root.move` (and `environments.manage` for a start) first; a key that lacks them is
refused as before. A key that holds them is **parked**: the server stores the exact request
(body encrypted) as a pending approval and answers 202 `err.data_root.step_up_parked` with
`data`:

| Field | Meaning |
|---|---|
| `reason` | `approval_required`, the same reason a rule-held request carries |
| `approvalId` | The approval to follow |
| `category` | `data_root.move` (shown as *Move a data root or delete an old copy (asked from an API key)*) |
| `stepUpScope` | `data_root.move` |
| `requiredApprovers` | 1 |
| `expiresAt` | The parked request expiry after parking (default one hour; an administrator sets 15 minutes to 72 hours under **Approval settings**, read when the call is parked); an approved request must also be run before then |

Nothing changes on disk and the root is not committed. Sending the same call again while it is
open hands back the same approval.

To approve, an operator needs `approvals.decide` and `data_root.move`, and must step up for
`data_root.move` on their own signed-in session: the decision dialog asks for a password or an
authenticator code. That step-up stands in for the one the key could not give. Denying needs no
step-up. A service principal deciding on someone's behalf, or an API key, cannot approve one.
The requester cannot approve their own.

Once approved, the requester runs it with `POST /api/approvals/{id}/execute` **through the same
API key** that parked it (the key needs `approvals.run` or `account.self.manage`); another key or
a browser session gets 403 reason `not_requester` and the approval stays unspent. The execute
call arms a one-time replay token, bound to the approval id, the requester, the key, the method
and the path, valid for two minutes and stored only as a hash, and replays the request through
the full router. Every route gate runs again, per-user and resource-scoped denies included, and
the step-up check accepts that one replay once; a second execute, a reused or forged token, or
one past its two minutes is refused (403 `err.auth.sudo_required` for the token, 409 for a
second execute). The **Run now** button is not shown for a parked request.

Audit rows: `approval.request` when parked (details name the step-up scope),
`approval.approve` or `approval.deny`, `approval.execute` with the replay's result, and
`data_root.step_up.replayed` (warning) when the route accepts the replay, followed by the
move's own rows.

### Progress

The environment's Storage defaults card lists one row per workload with its phase, the health
window and grace countdown, and the stripped files (see below). A failed row shows its message
behind the error icon.

`GET /api/data-root/{envId}/moves` (newest first, `page` and `per_page`, default 25, maximum
1000, `X-Total-Count` carries the total) and `GET /api/data-root/{envId}/moves/{moveId}` return
the same data. Both need `environments.manage` granted globally, because they show paths,
sizes and errors.

## Rollback and continue

A workload that fails does not stop the move. It is rolled back, and the next workload
carries on. The reason is on the item as `errorCode`, with a translated `errorMessage` and the
redacted cause in `errorDetail`.

- **Before the switch** (stopping, copied, verified, before the repoint): the new copy is removed, the old
  copy gets its permissions back, and the workload starts from the old folder. Nothing is lost.
- **After the switch** (repoint failed, start failed, unhealthy during the health window): the
  workload is stopped, pointed back at the old copy, and the new copy is removed.
  **Writes the workload made to the new copy during the health window are lost.** The old copy
  does not have them.
- If McHarbor stops mid-move, the recovery job (every 30 seconds, and when an agent connects)
  finishes or undoes the work. Before the switch it rolls back (`interrupted`). At the switch,
  the agent's journal and the containers' binds decide. After it, the health window resumes.
- An item ends `failed` when the rollback itself cannot finish (`rollback_failed`) or the
  workload does not start again from the old folder (`restart_failed`). Both copies are kept.
  The workload needs your attention.

A health check that cannot run at all (the agent is unreachable) is not a verdict. The item
keeps its phase, the move pauses, and the window starts over when the workload answers.
When the checks keep failing to answer for **24 hours**, the item is kept with
`health_unknown`, the environment is released, and the old copy is never deleted
automatically. Check the workload, then delete the copy yourself.

## Deleting old copies

The old copy is deleted by the grace sweeper, or by you with **Delete now**.

### Grace

`graceHours` is a setting of the environment (0 to 720, default 24) and can be overridden for
one move. The old copy is deleted after the health window plus the grace period. With 0 the
copy is deleted at the next sweep, which runs every 30 seconds.

**Keep** (`POST …/moves/{moveId}/items/{itemId}/keep`) cancels the scheduled delete. It needs
`data_root.move` granted globally and works on an item in `healthy` or `grace`
(otherwise 409 `err.data_root.item_not_keepable`). The copy stays on disk and in the Storage
cleanup list. Audited as `data_root.old_copy.kept`, `info` severity. The CLI has the same
command.

### The delete gates

Immediately before a delete, every gate is checked again. If one fails, the copy is kept
(phase `kept`) with that gate's reason and a `warning` audit row `data_root.old_copy.kept`.

| Gate | In plain words | Reason when it fails |
|---|---|---|
| G1 | The checksum manifest of the copy matches the one the agent recorded, and the agent's journal says the workload was switched. | `manifest_mismatch` |
| G2 | The workload was healthy at every sample of the 30-minute window and is healthy now. | `unhealthy` |
| G3 | The new folder is recorded everywhere: the allocation and the stack or container itself both name it. | `paths_not_committed` |
| G4 | The agent hashes the old copy again and it still matches the manifest. Nothing changed it after the seal. | `old_copy_changed` |
| G5 | The old copy is outside the new root and no container binds anything inside it. | `in_use`, `roots_overlap` |
| G6 | If the workload had a backup plan before the move, a fresh run of each plan succeeds first. A failed run, or a plan lookup that failed, keeps the copy. | `backup_failed` |
| G7 | The grace period has ended. | (not a failure: the sweeper waits) |

When every gate passes, one `data_root.old_copy.deleted` audit row at `warning` severity, with
the manifest SHA-256, is written **before** any file is deleted. The agent deletes only
beneath the old root and refuses anything inside the new root.

**Delete now** (`POST …/moves/{moveId}/items/{itemId}/delete-now`) skips the rest of the grace
(G7) and the health re-sample (G2). It re-runs the other gates, including the backup. It needs
`data_root.move` granted globally and a live step-up window for `data_root.move` (otherwise
403 `err.auth.sudo_required`). It works on an item in `grace`, on a `kept` item, and on a
`failed` item that still holds an old copy. Anything else, or an item whose delete is already
running, answers 409 `err.data_root.item_not_deletable`. The answer is 202 with the item, and
the gates, backup and delete run in the background; the item's phase shows how far they got.

### The old copies list

`GET /api/data-root/{envId}/old-copies` lists every item whose old copy is still on disk, across
all moves, newest move first, including failed items. It takes `page` and `per_page`, returns
the total in `X-Total-Count`, and needs `environments.manage` granted globally. The **Storage
cleanup** list in the card reads it and offers **Keep** and **Delete now** per row, with the
time left in the grace period. Each row carries a kind label: Stack, Container, or the plugin's
own name for its workload kind (for example Podman pod).

## What the copy does to files

Preserved: owners, modes, modification times, extended attributes, POSIX ACLs, hard links and
sparse files (holes stay holes).

- **Symbolic links** are copied as links with the same target. They are never followed, so a
  link in a workload's data that points at a file outside the folder is not read.
- **Devices, pipes and sockets** are skipped and listed on the item.
- **A mount point inside a folder** is refused (`in_use`).
- **A target that already exists** is refused (`target_exists`). The copy never merges into
  existing data.

**Stripped:** a file capability (`security.capability`) and the setuid and setgid bits of
regular files are not copied. A container would otherwise carry privileges to the new path
that nobody reviewed there. The files are listed on the item as `stripped`, shown as a count
and an expandable list in the progress and cleanup rows. Folders keep setgid, which only
decides the group of new files. The old copy keeps its original bits.

## What is not moved

- **Named Docker volumes.** They stay in Docker. The plan lists them.
- **Containers of a Compose project McHarbor does not manage as a stack** (`compose_project`).
- **Stacks whose compose file cannot be rewritten safely**: a file McHarbor cannot parse,
  uses `include`, or writes a bind path with a variable.
- **Workloads that share a folder, bind the root itself or span several folders.**
- **McHarbor itself and agents.**
- **New workloads.** They simply go to the new root.

## Limits

- **Several local socket environments on one host share one configuration.** The local runner
  keeps one `<dataDir>/dataroot/config.json`, so two socket environments on the same machine
  cannot hold different roots.
- **`trusted.*` extended attributes are not preserved by the local helper.** The helper
  container runs without `CAP_SYS_ADMIN`, so the kernel hides those attributes from it. The
  copy cannot see them and does not copy them. It records the warning `trusted_xattrs_unseen`
  on the item. A native agent or a container agent with the capability is not affected.
- **Files compose reads at run time.** A stack's `extends`, `include` and `env_file` targets are
  read by Compose when it runs. McHarbor does not rewrite them. A stack that uses `include` is
  refused (`compose_include`).
- **Saving a changed root stores it at once.** `PUT` commits the new root without moving
  anything. A plan reads the stored root as the one to move from, so after a save the plan's
  target and source are the same folder and it answers `err.data_root.roots_overlap`. Start a
  move while the stored root is still the old one, through `move-plan` and `moves`, and let the
  move commit the new root. The move sheet that opens after a save runs into this refusal.
- **Writes during the health window are lost on rollback.** See Rollback and continue.
- **The old copy needs the space.** Until it is deleted, the data exists twice. The
  1.2 times free-space check applies to the new root only.
- **Linux only**, like the data root. Other agents report no support.

## Command line

`mcharbor env data-root move` plans, starts and follows a move, keeps an old copy and deletes
one early. `start` and `delete-now` need the step-up window, which an API key cannot hold: the
server parks them for approval, and the command prints the approval id, waits for an operator to
approve it, then runs it once and prints the result. `--no-wait` prints the id and exits; continue
later with `mcharbor approvals execute <id> --wait`. `--wait-for <duration>`
bounds the wait (default: until the request expires); a denied, expired or withdrawn request exits 1 with nothing run.

| Command | What it does | Permissions |
|---|---|---|
| `mcharbor env data-root move plan <env-id> <to-root> [--item kind:ref …]` | Prints the plan. Exits 1 when the ticked workloads do not fit the target; the plan is still printed. | `environments.manage` and `data_root.move`, both global |
| `mcharbor env data-root move status <env-id> [move-id]` | Lists the moves, or shows one move with each item's phase and countdown. `--page`, `--per-page`. | `environments.manage`, global |
| `mcharbor env data-root move keep <env-id> <move-id> <item-id>` | Cancels the scheduled delete of an old copy. | `data_root.move`, global |
| `mcharbor env data-root move start <env-id> <to-root> [--item kind:ref …] [--grace-hours 0-720] [--no-wait] [--wait-for <duration>]` | Starts the move. Disruptive: asks unless `--yes`. From an API key it waits for the approval, runs it and prints the move id. | `environments.manage` and `data_root.move`, both global; `approvals.run` to run the approved request |
| `mcharbor env data-root move delete-now <env-id> <move-id> <item-id> [--no-wait] [--wait-for <duration>]` | Deletes an old copy now. Irreversible: needs `--confirm <item-id>`. Waits for the approval as `start` does. | `data_root.move`, global; `approvals.run` to run the approved request |

## Routes

Mounted under `/api/data-root/{envId}`. Every route pins the environment in the path to the
permission check.

| Method and path | Permissions |
|---|---|
| `POST /move-plan` | `environments.manage` and `data_root.move`, both global |
| `POST /moves` | `environments.manage` and `data_root.move`, both global, plus a step-up window for `data_root.move` (an API key's call is parked for approval) |
| `GET /moves` | `environments.manage`, global |
| `GET /moves/{moveId}` | `environments.manage`, global |
| `GET /old-copies` | `environments.manage`, global |
| `POST /moves/{moveId}/items/{itemId}/keep` | `data_root.move`, global |
| `POST /moves/{moveId}/items/{itemId}/delete-now` | `data_root.move`, global, plus a step-up window for `data_root.move` (an API key's call is parked for approval) |

`data_root.move` is not in any role preset. Grant it on purpose.

In demo mode every move route is refused (`err.data_root.demo_mode`).

### Audit rows

| Action | Severity | When |
|---|---|---|
| `data_root.move.started` | warning | A move started. |
| `data_root.move.workload` | warning | One per ticked workload, at start. |
| `data_root.move.rolled_back` | warning | A workload was rolled back or its restart failed. |
| `data_root.old_copy.deleted` | warning | Before an old copy is deleted. Carries the manifest SHA-256. |
| `data_root.old_copy.kept` | warning | A gate kept the copy. |
| `data_root.old_copy.kept` | info | An operator pressed Keep. |

## Error codes added by moves

Responses carry the code in `code`. A reason on a move item (`errorCode`) uses the same text.

| Code | Meaning |
|---|---|
| `err.data_root.not_set` | The environment has no root, so there is nothing to move. 409. |
| `err.data_root.roots_overlap` | The new root is the current one, or one sits inside the other. 400. As an item reason: the old copy overlaps the new root, so it was kept. |
| `err.data_root.not_movable` | A selected workload cannot move. 400. |
| `err.data_root.nothing_ticked` | A move was started with no workload selected. 400. |
| `err.data_root.plan_failed` | The plan could not be built, for example a module failed to list its workloads. 500. |
| `err.data_root.no_space` | The ticked workloads need more than free space divided by 1.2. 409 with the plan in `data`. As an item reason: the host ran out of space. |
| `err.data_root.move_running` | A move is moving workloads on this environment. 409. Raised by `PUT`, `move-plan` and a new move. |
| `err.data_root.move_start_failed` | The move could not be started. |
| `err.data_root.move_load_failed` | The moves or old copies could not be read. |
| `err.data_root.move_not_found` | No such move on this environment. 404. |
| `err.data_root.move_item_not_found` | No such workload in this move. 404. |
| `err.data_root.item_not_keepable` | Only an old copy waiting for its scheduled delete can be kept. 409. |
| `err.data_root.item_not_deletable` | Only an old copy that is waiting or was kept can be deleted now, or its delete is already running. 409. |
| `err.data_root.delete_failed` | The old copy could not be deleted and is still on disk. 503 when McHarbor is shutting down. |
| `err.data_root.keep_failed` | The old copy could not be kept. |
| `err.data_root.target_exists` | The target folder already exists and is not empty. |
| `err.data_root.checksum_mismatch` | The copy does not match the original, so nothing was switched. |
| `err.data_root.root_mismatch` | A root bound into the local helper is not the folder its path names on the host (the path is, or passes through, a symlink). Nothing was touched. |
| `err.data_root.in_use` | A container still uses a path inside the folder, or a filesystem is mounted inside it. |
| `err.data_root.old_copy_changed` | The old copy changed after the move, so it was kept. Gate G4. |
| `err.data_root.manifest_mismatch` | The copy's manifest does not match the agent's record. Gate G1. |
| `err.data_root.paths_not_committed` | The new folder is not recorded everywhere yet. Gate G3. |
| `err.data_root.backup_failed` | The backup before the delete failed. Gate G6. |
| `err.data_root.unhealthy` | The workload was not healthy during its health window, so it was rolled back. Changes made in that window are lost. Also gate G2. |
| `err.data_root.health_unknown` | Its health could not be read for 24 hours. The copy was kept and the environment released. |
| `err.data_root.kept_by_operator` | The old copy was kept on request. |
| `err.data_root.interrupted` | McHarbor stopped while the workload was moving, so it was rolled back. |
| `err.data_root.stop_failed` | The workload could not be stopped, so it was not moved. |
| `err.data_root.repoint_failed` | The workload could not be pointed at the new folder, so it was rolled back. |
| `err.data_root.start_failed` | The workload did not start from the new folder, so it was rolled back. |
| `err.data_root.restart_failed` | The workload was rolled back but did not start again from the old folder. |
| `err.data_root.rollback_failed` | The rollback could not finish. Both copies were kept. |
| `err.data_root.participant_missing` | The module or plugin that manages this kind of workload is not available. |
| `err.data_root.delegate_failed` | A delegate plugin's own mover (Compute) refused or failed, so its item ended `failed`. |
| `err.data_root.participant_forbidden` | Your account lacks the plugin's own permission to list its workloads, so they are not in the plan. Ask an administrator to grant it, then plan the move again. |
| `err.data_root.participant_unavailable` | A plugin participant could not answer the plan. It is listed as unavailable. |
| `err.data_root.daemon_not_local` | The environment's Docker daemon does not run on the host McHarbor runs on, so a local check is refused. |
| `err.auth.sudo_required` | The route needs a live step-up window for `data_root.move`, or a replay token was reused, forged or expired. 403. |
| `err.data_root.step_up_parked` | 202, not an error: an API key's call was parked for approval; `data.approvalId` names it. |
