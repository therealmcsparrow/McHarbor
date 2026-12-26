## mcharbor availability sla list

Subjects against their targets, the one closest to its limit first

```
mcharbor availability sla list [flags]
```

### Examples

```
  mcharbor availability sla list --env prod
  mcharbor availability sla list --env prod --type container --days 7 -o json
```

### Options

```
      --days int                  whole UTC days ending today (1-366) (default 30)
  -h, --help[=true|false]         help for list
      --limit int                 subjects per page (1-500) (default 100)
      --page int                  page of results (default 1)
      --type availability types   only this subject type (see availability types); default every type you may read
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

* [mcharbor availability sla](mcharbor_availability_sla.md)	 - Uptime and availability targets, and how much disruption they still allow

