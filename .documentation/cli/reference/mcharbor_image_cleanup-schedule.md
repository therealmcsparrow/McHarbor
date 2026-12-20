## mcharbor image cleanup-schedule

The scheduled cleanup of unused images in the selected environment

```
mcharbor image cleanup-schedule [flags]
```

### Options

```
  -h, --help[=true|false]   help for cleanup-schedule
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

* [mcharbor image](mcharbor_image.md)	 - Images in the selected environment
* [mcharbor image cleanup-schedule delete](mcharbor_image_cleanup-schedule_delete.md)	 - Delete the cleanup schedule
* [mcharbor image cleanup-schedule get](mcharbor_image_cleanup-schedule_get.md)	 - Show the cleanup schedule, if the environment has one
* [mcharbor image cleanup-schedule set](mcharbor_image_cleanup-schedule_set.md)	 - Create or replace the cleanup schedule

