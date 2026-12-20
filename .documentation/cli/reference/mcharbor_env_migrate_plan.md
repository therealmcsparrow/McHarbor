## mcharbor env migrate plan

Plan a migration without changing anything

### Synopsis

Prints the stacks with their measured size and estimated downtime, and every finding. Exits 1 when a
finding blocks the start. A host folder outside the data root is copied only when named with --folder.

```
mcharbor env migrate plan <source-env-id> --to <target-env-id> [flags]
```

### Examples

```
  mcharbor env migrate plan k3x9 --to p7q2 --mode per-stack --folder /opt/app/config
```

### Options

```
      --deep-verify[=true|false]        also compare a sha256 of every file (slow)
      --folder stringArray              copy this host folder outside the data root (repeatable)
  -h, --help[=true|false]               help for plan
      --mode string                     per-stack (each stack down only for its own copy) or window (everything at once) (default "per-stack")
      --no-auto-rollback[=true|false]   leave a failed stack stopped for inspection instead of rolling it back
      --skip-probe[=true|false]         skip the 64 MiB throughput probe (no downtime estimate)
      --to string                       target environment id (required)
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

