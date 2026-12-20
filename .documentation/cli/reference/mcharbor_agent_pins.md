## mcharbor agent pins

List agents that are pinned or excluded from updates, with the last return failure

### Synopsis

Reads the agent inventory and keeps the agents that are pinned or on the exclusion list.
A pinned agent whose move failed shows its reason. Needs updates.view.

```
mcharbor agent pins [flags]
```

### Examples

```
  mcharbor agent pins
  mcharbor agent pins -o json
```

### Options

```
  -h, --help[=true|false]   help for pins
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

* [mcharbor agent](mcharbor_agent.md)	 - Remote agents

