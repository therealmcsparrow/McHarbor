## mcharbor env data-root move plan

Show what moving to <to-root> would do, without changing anything

### Synopsis

Exits 1 when the ticked workloads do not fit the target (the plan is still printed). Without --item every movable workload is planned.

```
mcharbor env data-root move plan <env-id> <to-root> [flags]
```

### Examples

```
  mcharbor env data-root move plan k3x9 /srv/mcharbor --item stack:web --item container:db
```

### Options

```
  -h, --help[=true|false]   help for plan
      --item stringArray    limit the plan to one workload, as kind:ref (repeatable)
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

