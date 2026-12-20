## mcharbor secrets folder access

Who a folder grants view, use, manage and reveal (secrets.manage_global)

```
mcharbor secrets folder access [flags]
```

### Options

```
  -h, --help[=true|false]   help for access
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

* [mcharbor secrets folder](mcharbor_secrets_folder.md)	 - Vault folders and who they grant access
* [mcharbor secrets folder access get](mcharbor_secrets_folder_access_get.md)	 - Show a folder's grants
* [mcharbor secrets folder access set](mcharbor_secrets_folder_access_set.md)	 - Replace a folder's grants

