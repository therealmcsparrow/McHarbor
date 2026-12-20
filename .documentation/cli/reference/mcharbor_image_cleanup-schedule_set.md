## mcharbor image cleanup-schedule set

Create or replace the cleanup schedule

### Synopsis

Sets when unused images are removed on the selected environment and which ones are spared.
The cron is five fields in the server's time zone. Each scheduled run is audited as images.prune_scheduled.

```
mcharbor image cleanup-schedule set --cron <expression> [flags]
```

### Examples

```
  mcharbor image cleanup-schedule set --cron '0 3 * * 0' --older-than 14 --keep-label keep
```

### Options

```
      --cron string              five-field cron expression, such as '0 3 * * 0'
      --dangling[=true|false]    only images without a tag
      --disable[=true|false]     save the schedule turned off
  -h, --help[=true|false]        help for set
      --keep-label stringArray   keep images carrying this label (key or key=value); repeatable
      --older-than int           only images created more than this many days ago; 0 means any age (default 14)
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

* [mcharbor image cleanup-schedule](mcharbor_image_cleanup-schedule.md)	 - The scheduled cleanup of unused images in the selected environment

