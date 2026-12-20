## mcharbor config plan

Show what importing the files would create, change and delete

### Synopsis

Changes nothing. Only kinds that appear in the files are compared, so a file of
roles never touches alert rules. Without --prune, resources missing from the files
are listed as unmanaged and left alone.

```
mcharbor config plan [flags]
```

### Examples

```
  mcharbor config plan -f mcharbor.yaml
  mcharbor config plan -f ./mcharbor-config --prune -o json
```

### Options

```
  -f, --file string          a YAML file, a zip export, or a folder of .yaml files
  -h, --help[=true|false]    help for plan
      --prune[=true|false]   plan deleting resources the files do not mention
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

