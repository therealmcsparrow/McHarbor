## mcharbor backup restore

Restore a backup run over its container (irreversible)

### Synopsis

restore replaces the container's current state with the backup. It needs restore.run, and --confirm <run-id> when not run at a terminal.

```
mcharbor backup restore <run-id> [flags]
```

### Options

```
  -h, --help[=true|false]               help for restore
      --item backup run get             restore only this archive item; repeatable (see backup run get)
      --no-follow[=true|false]          print the run id and return immediately
      --secret-key-stdin[=true|false]   read the backup's secret key from stdin, for archives that need one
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

* [mcharbor backup](mcharbor_backup.md)	 - Container backup plans, runs and restores

