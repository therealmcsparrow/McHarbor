## mcharbor env data-root move delete-now

Delete an old copy now instead of after the grace period

### Synopsis

Skips the rest of the grace period, or deletes a kept copy or one a failed item still holds. The delete gates
(manifest, committed paths, nothing binding the old copy, a fresh backup when the workload has a plan) run in the
background and a failing gate keeps the copy: read the item's phase with move status. Irreversible: the files go.
Pass --confirm <item-id> when not at a terminal. From an API key the server parks the delete for approval, as
move start does: the command waits for the approval and then runs it once, or exits at once with --no-wait.

```
mcharbor env data-root move delete-now <env-id> <move-id> <item-id> [flags]
```

### Examples

```
  mcharbor env data-root move delete-now k3x9 c1a2b3 i7d8e9 --confirm i7d8e9
```

### Options

```
  -h, --help[=true|false]      help for delete-now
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

