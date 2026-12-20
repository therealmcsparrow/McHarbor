## mcharbor build delete

Delete a build definition and its history

### Synopsis

Irreversible: name the id with --confirm, or type it at the prompt. Pushed images stay in the registry.

```
mcharbor build delete <definition-id> [flags]
```

### Examples

```
  mcharbor build delete d4kq2 --confirm d4kq2
```

### Options

```
  -h, --help[=true|false]   help for delete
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

* [mcharbor build](mcharbor_build.md)	 - Image builds from Git: list, run, history, logs, cancel, delete

