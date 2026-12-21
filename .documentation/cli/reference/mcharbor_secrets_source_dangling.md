## mcharbor secrets source dangling

List references to a source that was removed or renamed

### Synopsis

dangling lists every stack, container or workflow that saved a reference to an external source
that no longer answers to that name; its next deploy fails. WHY is removed, renamed, or reapprove
(a source of that name exists again but the approval went with the old one). Fix one by changing the
reference or restoring the source and saving the resource again. Reads names and ids, never a value.
Needs secrets.view.

```
mcharbor secrets source dangling [flags]
```

### Examples

```
  mcharbor secrets source dangling
```

### Options

```
  -h, --help[=true|false]   help for dangling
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

* [mcharbor secrets source](mcharbor_secrets_source.md)	 - External secret managers the vault reads from

