# Move an environment to another host

Moves everything an environment runs to a new Docker host in the same McHarbor: managed stacks with
their volumes and data-root folders, standalone containers, and the secrets they use. Each stack is
down only for its own copy, every stack is verified, any stack can be rolled back, and the old host is
left untouched until you commit.

Open it from an environment's **Overview → Move to another host** (`/environments/<id>/migrate`), or use
`mcharbor env migrate`. Add the new host as an environment first, through the normal agent or direct
connection.

Moving an environment to *another McHarbor server* is not part of this; see
[What this does not do](#what-this-does-not-do).

## Permissions

| Key | Where | What for |
|---|---|---|
| `environments.migrate` | source **and** target | Every migration route. No role preset grants it. It can copy host folders outside the data root, so treat it as an administrator key. |
| `stacks.manage` | source and target | Each stack item, checked at plan, at start and again when the item runs |
| `containers.manage` | source and target | Each standalone container item |
| `secrets.manage` and `secrets.use` | target | Each environment-scoped secret the plan copies |
| `instance_backup.manage` | global | The instance backup offered before retiring the old environment |
| `environments.manage` | — | Retiring the old environment (the existing merge route) |

Starting a migration and both commit steps belong to the approvals category **`environment.migrate`**,
so an organisation can require a second person for them (Security → Governance → Approval rules).

## 1. Target

Pick the new environment, the downtime mode and two options:

| Option | Default | Effect |
|---|---|---|
| Downtime: **Per stack** | yes | Each stack stops only for its own copy. Stacks that share a volume or an external network form one group and move together. |
| Downtime: **One window** | | Everything stops, copies and starts together. |
| Roll back automatically | on | A failed step or check returns that stack (its group) to the old host by itself. Off leaves it stopped for inspection; roll it back by hand. |
| Compare a checksum of every file | off | Adds a sha256 of every file on both sides to the verification. Slow on large volumes. |

## 2. Plan (dry run)

**Plan the move** inventories the source, checks the target and changes nothing, except two throw-away
volumes for the throughput probe (removed again).

- **Stacks**: managed Compose stacks with their volumes (never a sealed secret volume: the deploy on the
  new host recreates it from the vault), bind mounts, images, published ports,
  container names and external networks.
- **Standalone containers**: containers in no Compose project; they move through the existing container
  move (image snapshot, volumes, start), the source stopped and kept.
- **Not moved**, each with its reason: plugin-managed containers (ingress, tunnel, Loki… re-install the
  plugin on the new host), Swarm workloads, containers with host devices, containers with a sealed secret
  volume (the container move refuses one; deploy it again on the new host), McHarbor and its agent, and
  Compose projects McHarbor does not manage. Kubernetes, VMs and LXC are not Docker workloads and are
  never part of a move.
- **Secrets**: environment-scoped secrets the moving stacks reference are copied to the target
  server-side under the same name (vault to vault; no value reaches the browser or the plan).
  Stack-scoped secrets move with their stack. Global secrets need nothing.
- **Host folders**: folders under the data root are always copied (to the same path, so the target's
  data root must be set and at the same path). Any other bind is listed per path and copied only when
  you tick it and plan again. `/`, `/etc`, `/proc`, `/sys`, `/dev`, `/var/lib/docker`, `/boot`, `/root`,
  `/usr`, `/run` and `/var/run` (and anything below them) and sockets are never copied, nor `/var` or
  `/var/lib` themselves. A folder with a symbolic link anywhere below its top-level directory is refused,
  on the old host at plan time and on the new host again before the copy, because the link could lead
  the copy outside the folder you ticked. A top-level directory that is itself a link is resolved on the
  host (a read-only helper that runs only `readlink` on that one name) and refused when it points into
  one of those paths; `/home` → `/var/home` is fine. A chain of links is followed hop by hop (up to eight;
  a longer chain or a loop is refused), and the folder is refused if any hop lands in one of those
  paths. The same check runs on the new host, at plan time and again before the copy, because the copy
  writes to the same path there.
- **Docker socket**: a standalone container that mounts a Docker socket is flagged: moved, it controls
  Docker on the new host instead of the old one.
- **Size and time**: every volume and copied folder is measured with a read-only helper (files and
  bytes). A 64 MiB probe copy between the two hosts measures the real throughput; each stack's
  estimated downtime is its group's size divided by that throughput.

### Findings

Blocking findings stop **Start the move**; fix them and plan again.

| Finding | Severity |
|---|---|
| A stack of that name already exists on the target | blocking |
| A published port is in use on the target | blocking |
| A container name already exists on the target | blocking |
| A volume or copied folder on the target holds data (never overwritten) | blocking |
| An external network is missing on the target | blocking |
| A local-only image built for another architecture | blocking |
| The target has no data root, or one at another path, for a data-root folder | blocking |
| A volume driver or driver options the move cannot recreate | blocking |
| A permission is missing at one of the hosts | blocking |
| Copying, or moving standalone containers, is not available on this server | blocking |
| A data-root move is running for the stack or container (or its state cannot be read); the start checks again | blocking |
| The target has another CPU architecture (images are pulled for it) | warning |
| An agent older than the pull transfer: data goes through the slower Docker copy | warning |
| A folder outside the data root that is not ticked | warning |
| The target already has a secret of that name (its value is used) | warning |
| A stack that is not running, or a probe that failed | warning |
| A standalone container that mounts a Docker socket | warning |
| A copy that would take longer than the longest allowed step | warning |
| A stack with a sealed secret volume, which is not copied and is recreated by the deploy on the new host | warning |

The plan also names the transfer each copy will take: directly between agents, the target agent pulling
from McHarbor, or Docker copy through McHarbor. These are the container move's existing transfer paths;
no new agent message is involved.

## 3. Run

The run is a leader-only job that survives a restart. Both environments are put into maintenance for
its duration (unless they already were), so alerts and auto-heal hold back on the planned stops.

Stacks that share a volume, an external network or a copied host folder form one group. Each group is
**held** from before its stop until after its start (or its rollback), on the running node and in the
database (`stack_migration_holds`) that every node of a peer-mode cluster reads: every deploy, GitOps
push, scheduled action, restart, autoscaler change, sleep and wake of those stacks is refused meanwhile with
`err.stack.migrating` (the autoscaler and sleep controller treat it as busy and try again later), so
nothing starts either copy mid-copy. A stack a deploy already holds is not stopped; that item fails and
the source keeps running.

Per stack group:

1. Images are pulled on the target (or transferred, for a local-only image) while the source still runs.
2. The stacks stop on the source (`compose stop`: the containers are kept). If any container of a stack
   still runs after the stop (a deploy on another node started it just before the hold), the group
   stops there and is rolled back; no live data is copied. Each source container's
   restart policy is set to `no` and the original recorded, so a reboot or Docker restart of the old
   host never brings the stale copy back; a rollback restores the policy before it starts the old copy.
3. Every volume and copied folder is copied. A target volume is created with the source's driver and
   labels plus `com.mcharbor.migration=<id>`; one that already holds data is refused. The file count and
   total bytes of each are then compared between the stopped source and the target (and the checksum,
   when chosen).
4. The stack record moves to the target in one transaction, with its stack-scoped secrets and its
   secret references. Id and name stay, so named-volume prefixes, schedules, hooks, GitOps links and
   recorded references keep working.
5. `compose up -d` on the target.
6. Every service must run and be healthy (or have no healthcheck) within 5 minutes, with its published
   ports bound.

A failure at any step rolls the group back when automatic rollback is on: stop on the target, the record
back to the source, restart policies restored, `compose up` on the source. The source containers and
volumes were never removed. **A rollback discards everything the stack wrote on the new host since the
move**: the old copy starts from the data it had when it stopped. If the stack cannot be stopped on the
new host, the rollback stops there and the item fails with `err.envmigrate.both_hosts_at_risk`: the old
copy is not started, so two copies never run at once; check both hosts, then roll back again. Each item
shows its progress, its verification, and a failure's full message behind the error icon.

Each copy, with its file counts and checksum, gets a deadline sized to its data: three times the time it
takes at the measured throughput (10 MiB/s when none was measured), at least 30 minutes and at most
24 hours. The plan warns when a copy would need more than the upper limit.

Every environment-scoped secret the run copies is audited as `envmigrate.secret_copied` with its name.

Once a stack's record moved, restarting a stack of that name in the old environment is refused with
`err.stack.record_elsewhere`: those containers are the stale copy. A restart whose stack record cannot be
read is refused too, since the hold cannot be ruled out. A data-root move of a held stack (its stop,
start and repoint) is refused with `err.stack.migrating`: the data-root move does not go through the
deploy hub, so nothing else would keep the two from moving the same data at once.

A rollback first confirms the old copy is whole on the old host (a stack's containers and every volume
it carried, or the standalone container itself). If it is not, nothing on the new host is stopped or
removed and the item fails with `err.envmigrate.source_gone`.

**Pause** stops after the group in flight; **Resume** carries on. **Cancel** rolls back everything the
migration moved, whether the run is still going or already ended (done or failed); the leader's worker
does the rollback and the migration ends as cancelled. Cancel is refused once the old containers were
removed. **Roll back** on an item returns that one stack or container.

After a restart, an interrupted stack restarts from its copy step: only the target volumes that carry
this migration's label are emptied first. An interrupted standalone container is started again on the
source and marked failed.

## 4. Finish

Three separate, confirmed steps:

1. **Remove the old containers**: refused while any container of a moved workload runs on the old host.
   The stopped containers of everything that moved are removed (no volumes), then the old host is read
   again: the step is recorded as done only when every one is gone. Otherwise the request answers 409 and
   each item that still has containers shows *Not removed* with the reason behind its error icon; fix it
   and run the step again. After this no rollback is offered.
2. **Remove the old volumes**: off until step 1 is done; type the old environment's name. A volume still
   used by something that did not move is kept. Each removal is verified the same way.
3. **Retire the old environment**: blocked while any stack or container ended rolled back or failed, and
   checked on the server first (`POST /envmigrate/{id}/retire-check`: old containers committed, nothing
   rolled back or failed, nothing of a moved workload running on the old host). It then offers an instance
   backup and calls the existing environment merge (old → new). Settings, schedules, access scopes, alert
   rules and history follow, and the **new environment keeps its id**. Scripts and Terraform that name the
   old id must be updated. The dialog still warns about workloads the plan never moved (plugin-managed,
   Swarm, devices), because the merge re-points them at the new environment too.

Every commit attempt, refused, incomplete or done, is audited with what it removed and what it could not.

A commit step, a manual rollback and the cancel's rollback of each item take the migration's operation
lock; a cancel is refused while one holds it, and so is a manual rollback while the cancel rolls an item
back (`err.envmigrate.op_busy`). The holder refreshes the lock every 30 seconds; a lock
without a heartbeat for two minutes, measured by the database's clock so nodes with drifting clocks
agree, is taken over by the next step, and at start-up a node releases a lock an earlier run of itself
held when it stopped. Releasing a lock never clears what a step recorded. Every write a step makes under
the lock (its item records, the commit stamp, the release) lands only while the lock is still its own.
A step whose heartbeat does not land, or that finds another node holding the lock, stops before its next
removal or start and answers `err.envmigrate.lock_lost`; check the items, then run it again. The fact
that the old host was touched is recorded even then, so a cancel stays refused.
The moment Docker confirms the removal of an old container or volume, before anything else can fail, the
item is marked and the migration recorded as having touched the old host. From then on the item shows
*Old copy removed*: it
can no longer be rolled back, and the migration can no longer be cancelled
(`err.envmigrate.source_removed`, naming the items). Finish the commit step instead.

## Audit

Every entry is at warning severity, on entity type `env_migration`:
`envmigrate.planned`, `envmigrate.started`, `envmigrate.stack_moved`, `envmigrate.stack_rolled_back`,
`envmigrate.folder_copied` (with the path), `envmigrate.secret_copied` (with the name),
`envmigrate.committed_containers` and `envmigrate.committed_volumes` (every attempt, with removed and
failed counts), `envmigrate.cancelled`.

## CLI

```bash
mcharbor env migrate plan <source-id> --to <target-id> [--mode per-stack|window] [--folder PATH]... \
    [--deep-verify] [--no-auto-rollback] [--skip-probe]   # exits 1 on a blocking finding
mcharbor env migrate start <migration-id> [--wait]       # --wait follows the progress stream
mcharbor env migrate status [<migration-id>]             # list, or one with per-item progress
mcharbor env migrate pause|resume|cancel <migration-id>
mcharbor env migrate rollback <migration-id> <item-id>
mcharbor env migrate commit <migration-id> containers    # --confirm <migration-id>
mcharbor env migrate commit <migration-id> volumes       # --confirm "<source name>"
```

## API

`POST /api/envmigrate/plan`, `GET /api/envmigrate[?env=]`, `GET /api/envmigrate/{id}`,
`GET /api/envmigrate/{id}/events` (server-sent events), `POST /api/envmigrate/{id}/start|pause|resume|cancel`,
`POST /api/envmigrate/{id}/items/{itemId}/rollback`, `POST /api/envmigrate/{id}/commit/containers|volumes`,
`POST /api/envmigrate/{id}/retire-check`, `POST /api/envmigrate/{id}/backup`. Retiring is `POST /api/environments/{newId}/merge` with
`{"sourceId": "<oldId>"}`.

## What this does not do

- **Move to another McHarbor server.** That needs an exported bundle with secrets re-sealed under a
  transfer passphrase, an import on the other server, and the agent re-enrolled; it is not built.
- **Delta sync.** Very large volumes are copied whole while their stack is down; an rsync-style delta
  would need a new agent message.
- **Different data-root paths.** A data-root folder is copied to the same path; a target whose data
  root sits elsewhere is a blocking finding.
