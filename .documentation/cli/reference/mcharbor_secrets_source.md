## mcharbor secrets source

External secret managers the vault reads from

```
mcharbor secrets source [flags]
```

### Options

```
  -h, --help[=true|false]   help for source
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

* [mcharbor secrets](mcharbor_secrets.md)	 - Vault secrets
* [mcharbor secrets source add](mcharbor_secrets_source_add.md)	 - Add an external source
* [mcharbor secrets source dangling](mcharbor_secrets_source_dangling.md)	 - List references to a source that was removed or renamed
* [mcharbor secrets source list](mcharbor_secrets_source_list.md)	 - List external sources
* [mcharbor secrets source remove](mcharbor_secrets_source_remove.md)	 - Remove an external source (irreversible)
* [mcharbor secrets source test](mcharbor_secrets_source_test.md)	 - Check a source's address and login

