## mcharbor env migrate start

Start a planned migration (stops each stack for its copy)

### Synopsis

Each stack is stopped only for its own copy (per-stack mode) and rolled back by itself when a
check fails. --wait follows the progress stream until the run ends or pauses.

```
mcharbor env migrate start <migration-id> [flags]
```

### Options

```
  -h, --help[=true|false]   help for start
      --wait[=true|false]   follow the progress stream until the run ends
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

* [mcharbor env migrate](mcharbor_env_migrate.md)	 - Move an environment's stacks, containers and data to another host

