## mcharbor config apply

Plan, confirm, then apply the files (deletes only with --prune)

### Synopsis

Plans first and prints the plan, then asks. A plan that deletes anything needs
--confirm config, since a delete cannot be undone; otherwise --yes skips the prompt.
The server re-plans and refuses if anything changed since, and skips every step you
lack the kind's own permission for.

```
mcharbor config apply [flags]
```

### Examples

```
  mcharbor config apply -f mcharbor.yaml --yes
  mcharbor config apply -f ./mcharbor-config --prune --confirm config
```

### Options

```
      --accept-widening[=true|false]   apply steps that widen access (ABAC allow policies, weakened deny policies)
  -f, --file string                    a YAML file, a zip export, or a folder of .yaml files
  -h, --help[=true|false]              help for apply
      --prune[=true|false]             delete resources the files do not mention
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

* [mcharbor config](mcharbor_config.md)	 - Configuration as code: export to YAML, plan an import, apply it

