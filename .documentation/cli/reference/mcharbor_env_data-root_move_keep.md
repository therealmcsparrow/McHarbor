## mcharbor env data-root move keep

Keep an old copy instead of letting it be deleted after the grace period

### Synopsis

Only cancels a scheduled delete: the copy stays on disk and in Storage cleanup, so it is a reversible change and asks nothing.

```
mcharbor env data-root move keep <env-id> <move-id> <item-id> [flags]
```

### Options

```
  -h, --help[=true|false]   help for keep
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

