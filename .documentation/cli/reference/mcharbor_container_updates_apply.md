## mcharbor container updates apply

Install an update a gate held back (disruptive)

### Synopsis

Applies the newest image of the held-back row's container past every gate, and
is audited at warning. Only a row with status skipped qualifies. Asks unless --yes.

```
mcharbor container updates apply <policy-id> <history-id> [flags]
```

### Examples

```
  mcharbor container updates apply d4kq2 d4m71 --yes
```

### Options

```
  -h, --help[=true|false]   help for apply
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

* [mcharbor container updates](mcharbor_container_updates.md)	 - Image update policies: list, run, safety gates, history, override

