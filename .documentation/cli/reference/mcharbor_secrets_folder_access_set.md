## mcharbor secrets folder access set

Replace a folder's grants

### Synopsis

set replaces every grant on the folder. A grant only narrows: access needs the role's permission
and the folder's grant. With no --grant the folder has none and inherits its parent's access.

```
mcharbor secrets folder access set <path> [flags]
```

### Examples

```
  mcharbor secrets folder access set prod/db --grant role:<ops-role-id>:view --grant role:<ops-role-id>:use
```

### Options

```
      --grant stringArray   role:<id>:<action> or user:<id>:<action> (repeatable)
  -h, --help[=true|false]   help for set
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

* [mcharbor secrets folder access](mcharbor_secrets_folder_access.md)	 - Who a folder grants view, use, manage and reveal (secrets.manage_global)

