## mcharbor container logs

Print, or with -f follow, a container's log

```
mcharbor container logs <id|name> [flags]
```

### Options

```
  -f, --follow[=true|false]       keep streaming new lines until interrupted
  -h, --help[=true|false]         help for logs
      --tail int                  lines from the end to start with (default 100)
      --timestamps[=true|false]   prefix each line with its timestamp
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

* [mcharbor container](mcharbor_container.md)	 - Containers in the selected environment

