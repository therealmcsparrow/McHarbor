## mcharbor support bundle create

Write a support bundle and follow it to completion

### Synopsis

create writes a redacted bundle on the server and follows it until it is ready or failed. --no-follow prints the id instead. Fetch it with support bundle download. It needs support.manage.

```
mcharbor support bundle create [flags]
```

### Options

```
      --categories strings       bundle categories; repeatable or comma-separated
  -h, --help[=true|false]        help for create
      --no-follow[=true|false]   print the bundle id and return immediately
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

* [mcharbor support bundle](mcharbor_support_bundle.md)	 - Support bundles

