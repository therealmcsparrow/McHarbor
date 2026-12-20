## mcharbor backup temp clean

Delete McHarbor's leftover temp files (irreversible)

### Synopsis

With no backup or restore running, clean removes every McHarbor-named temp entry at any age; while one is running it removes only unowned entries older than one hour. It needs backups.manage (global), and --confirm backup-temp when not run at a terminal.

```
mcharbor backup temp clean [flags]
```

### Options

```
  -h, --help[=true|false]   help for clean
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

* [mcharbor backup temp](mcharbor_backup_temp.md)	 - The scratch folder backups and restores work in

