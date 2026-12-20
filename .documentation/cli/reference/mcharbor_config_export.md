## mcharbor config export

Write the configuration as YAML (stdout, a file, or a folder per kind)

```
mcharbor config export [flags]
```

### Examples

```
  mcharbor config export > mcharbor.yaml
  mcharbor config export --kind UpdatePolicy --kind AlertRule --output-file rules.yaml
  mcharbor config export --output-dir ./mcharbor-config
```

### Options

```
      --force[=true|false]   overwrite files that already exist
      --format string        yaml (one multi-document stream) or zip (one file per resource) (default "yaml")
  -h, --help[=true|false]    help for export
      --kind stringArray     kind to export (UpdatePolicy, AlertRule, Stack, Role, Environment); repeatable, all by default
      --output-dir string    folder to write one <kind>/<name>.yaml file per resource into
      --output-file string   file to write; - or omitted writes to stdout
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

