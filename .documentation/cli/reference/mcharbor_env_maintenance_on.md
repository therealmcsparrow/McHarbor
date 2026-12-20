## mcharbor env maintenance on

Put an environment into maintenance

```
mcharbor env maintenance on <env-id> [flags]
```

### Examples

```
  mcharbor env maintenance on k3x9 --reason "kernel update" --until 2h
  mcharbor env maintenance on k3x9 --drain --yes
```

### Options

```
      --drain[=true|false]   first move VMs and services off the host through the installed plugins (asks unless --yes)
  -h, --help[=true|false]    help for on
      --reason string        why the environment is in maintenance (shown to everyone and put on the change ticket)
      --until string         end maintenance by itself: an RFC 3339 time or a duration such as 90m or 4h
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

