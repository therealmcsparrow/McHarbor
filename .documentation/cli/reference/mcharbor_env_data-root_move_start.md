## mcharbor env data-root move start

Start moving the environment's workload data to <to-root>

### Synopsis

Re-plans the ticked workloads exactly as plan does, commits <to-root> as the data root at once, then moves
each workload in turn: stop, copy, verify, repoint, start and a 30-minute health window. A failing workload
is rolled back and the move continues. Without --item every movable workload moves. --grace-hours (0 to 720)
overrides the environment's grace period for this move. Disruptive: asks on a terminal, --yes skips the prompt.
From an API key the server parks the start for approval: the command prints the approval id, waits for an
operator to approve it after stepping up, then runs it once. --no-wait exits after printing the id; continue
later with `mcharbor approvals execute <id> --wait`. Read the result with move status.

```
mcharbor env data-root move start <env-id> <to-root> [flags]
```

### Examples

```
  mcharbor env data-root move start k3x9 /srv/mcharbor --item stack:web --grace-hours 48 --yes
  mcharbor env data-root move start k3x9 /srv/mcharbor --yes --no-wait
```

### Options

```
      --grace-hours int        hours the old copy is kept before it is deleted, 0 to 720 (default: the environment's)
  -h, --help[=true|false]      help for start
      --item stringArray       limit the move to one workload, as kind:ref (repeatable)
      --no-wait[=true|false]   when the server parks the request for approval, print the approval id and exit instead of waiting
      --wait-for duration      how long to wait for an approval before giving up (default: until the request expires; the request stays open)
```

### Options inherited from parent commands

```
      --ca-file string          PEM root to trust for the server certificate ($MCHARBOR_CA_FILE)
      --confirm string          name the target of an irreversible change to confirm it non-interactively
      --context string          context to use instead of the current one ($MCHARBOR_CONTEXT)
      --env string              environment id for scoped commands ($MCHARBOR_ENV)
      --insecure[=true|false]   skip certificate verification; for labs only ($MCHARBOR_INSECURE=true)
      --json[=true|false]       shorthand for --output json
  -o, --output string           output format: table, json, yaml or tsv (default "table")
      --timeout duration        give up on a request after this long; 0 waits forever (default 1m0s)
      --url string              McHarbor URL, overriding the context ($MCHARBOR_URL)
      --yaml[=true|false]       shorthand for --output yaml
      --yes[=true|false]        skip the prompt for disruptive but reversible changes
```

### SEE ALSO

* [mcharbor env data-root move](mcharbor_env_data-root_move.md)	 - Plan, start and follow moving an environment's workload data to another data root

