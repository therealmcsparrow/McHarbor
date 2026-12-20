## mcharbor config runs

List the recorded configuration applies, newest first

```
mcharbor config runs [flags]
```

### Examples

```
  mcharbor config runs
  mcharbor config runs --status failed --limit 10 -o json
```

### Options

```
      --from string         only runs that started at or after this RFC 3339 time
  -h, --help[=true|false]   help for runs
      --limit int           how many runs to list (1-1000) (default 25)
      --status string       only runs with this status: success, failed, refused or error
      --to string           only runs that started at or before this RFC 3339 time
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

