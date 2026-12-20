## mcharbor secrets source remove

Remove an external source (irreversible)

### Synopsis

References to the source fail from then on. Vault copies it made stay in the vault.
Cannot be undone: pass --confirm <name|id> exactly as given. Needs secrets.manage_global.

```
mcharbor secrets source remove <name|id> [flags]
```

### Examples

```
  mcharbor secrets source remove bao --confirm bao
```

### Options

```
  -h, --help[=true|false]   help for remove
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

