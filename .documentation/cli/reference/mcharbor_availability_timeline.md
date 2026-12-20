## mcharbor availability timeline

Status of one subject in fixed-width buckets, worst status per bucket

```
mcharbor availability timeline <subject> [flags]
```

### Examples

```
  mcharbor availability timeline web --env prod
  mcharbor availability timeline prod --type environment --env prod --window 7d --buckets 28
```

### Options

```
      --buckets int               how many buckets to cut the window into (1-365) (default 30)
  -h, --help[=true|false]         help for timeline
      --type availability types   subject type: container, environment, or a type availability types lists (default "container")
      --window string             24h, 7d, 30d or 90d (default "30d")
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

* [mcharbor availability](mcharbor_availability.md)	 - Uptime and status history of containers, environments and plugin subjects

