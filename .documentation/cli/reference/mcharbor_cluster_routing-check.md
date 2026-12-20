## mcharbor cluster routing-check

Forward a real call to every agent another node holds and report each result

### Synopsis

Proves cross-node agent routing instead of asserting it: one Docker ping per agent held elsewhere, all the way to the remote daemon and back. The readiness gate reads what this records.

```
mcharbor cluster routing-check [flags]
```

### Options

```
  -h, --help[=true|false]   help for routing-check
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

* [mcharbor cluster](mcharbor_cluster.md)	 - Inspect a multi-node installation

