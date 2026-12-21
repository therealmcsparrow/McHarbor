## mcharbor secrets move-review

Read and clear the flag on a secret that was moved while in use

### Synopsis

A secret moved to another folder while something uses it is flagged, and `secrets list` marks it REVIEW.
The folder's access does not follow the secret, so check what uses it (`secrets used-by`), then clear the flag.
get needs secrets.view; done needs secrets.manage. The name is looked up in the --env environment plus global
secrets; narrow a name found in several scopes with --scope, or pass --id.

```
mcharbor secrets move-review [flags]
```

### Options

```
  -h, --help[=true|false]   help for move-review
      --id string           the secret id, instead of a name
      --scope string        narrow the name to one scope: global, environment or stack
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
* [mcharbor secrets move-review done](mcharbor_secrets_move-review_done.md)	 - Clear a secret's move review once its links were checked
* [mcharbor secrets move-review get](mcharbor_secrets_move-review_get.md)	 - Show a secret's open move review, if it has one

