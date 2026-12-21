## mcharbor secrets move-review get

Show a secret's open move review, if it has one

```
mcharbor secrets move-review get [name] [flags]
```

### Examples

```
  mcharbor secrets move-review get DB_PASSWORD --scope global
```

### Options

```
  -h, --help[=true|false]   help for get
```

### Options inherited from parent commands

```
      --ca-file string          PEM root to trust for the server certificate ($MCHARBOR_CA_FILE)
      --confirm string          name the target of an irreversible change to confirm it non-interactively
      --context string          context to use instead of the current one ($MCHARBOR_CONTEXT)
      --env string              environment id for scoped commands ($MCHARBOR_ENV)
      --id string               the secret id, instead of a name
      --insecure[=true|false]   skip certificate verification; for labs only ($MCHARBOR_INSECURE=true)
      --json[=true|false]       shorthand for --output json
  -o, --output string           output format: table, json, yaml or tsv (default "table")
      --scope string            narrow the name to one scope: global, environment or stack
      --timeout duration        give up on a request after this long; 0 waits forever (default 1m0s)
      --url string              McHarbor URL, overriding the context ($MCHARBOR_URL)
      --yaml[=true|false]       shorthand for --output yaml
      --yes[=true|false]        skip the prompt for disruptive but reversible changes
```

### SEE ALSO

* [mcharbor secrets move-review](mcharbor_secrets_move-review.md)	 - Read and clear the flag on a secret that was moved while in use

