## mcharbor leakscan ack

Accept a finding, with the reason recorded in the audit log

```
mcharbor leakscan ack <finding-id> [flags]
```

### Examples

```
  mcharbor leakscan ack d1x2y3 --reason "rotated at the provider on 19 Dec"
```

### Options

```
  -h, --help[=true|false]   help for ack
      --reason string       why the finding is accepted (at least 10 characters)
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

* [mcharbor leakscan](mcharbor_leakscan.md)	 - Find vault secret values pasted into compose files, env vars, logs and builds

