## mcharbor backup temp

The scratch folder backups and restores work in

```
mcharbor backup temp [flags]
```

### Options

```
  -h, --help[=true|false]   help for temp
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
* [mcharbor backup temp clean](mcharbor_backup_temp_clean.md)	 - Delete McHarbor's leftover temp files (irreversible)
* [mcharbor backup temp reset](mcharbor_backup_temp_reset.md)	 - Go back to the default temp location
* [mcharbor backup temp set](mcharbor_backup_temp_set.md)	 - Move the temp location to an absolute folder
* [mcharbor backup temp status](mcharbor_backup_temp_status.md)	 - Show the temp location, its size and the runs using it

