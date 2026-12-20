## mcharbor secrets used-by

List where a vault secret is used

### Synopsis

used-by lists the credential fields and plugin settings linked to the secret (store, row name,
field) and the resources that resolve it by ${secret:NAME}. The name is looked up in the --env
environment (global secrets are always included). When the same name exists in several scopes
the candidates are listed: narrow with --scope, or pass --id.

--resource TYPE:ID turns the question round: it lists the secrets one stack, container, workflow,
module or credential link uses, with the version each runs and whether it is stale.

```
mcharbor secrets used-by <name> [flags]
```

### Examples

```
  mcharbor secrets used-by DB_PASSWORD --scope global
  mcharbor secrets used-by --id d4kq2
  mcharbor secrets used-by --resource stack:web --env prod
```

### Options

```
  -h, --help[=true|false]   help for used-by
      --id string           the secret id, instead of a name
      --resource string     list the secrets one resource uses: stack:<name>, container:<id>, workflow:<id>, module:<id> or link:<table>:<id>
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

