## mcharbor env maintenance history

Past and current maintenance periods, newest first

```
mcharbor env maintenance history [flags]
```

### Examples

```
  mcharbor env maintenance history --from 2026-11-01T00:00:00Z
  mcharbor env maintenance history --env k3x9 -o json
```

### Options

```
      --from string         only periods still running at or after this RFC 3339 time
  -h, --help[=true|false]   help for history
      --to string           only periods that started at or before this RFC 3339 time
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

* [mcharbor env maintenance](mcharbor_env_maintenance.md)	 - Maintenance mode: pause alerts, auto-heal and update policies for an environment

