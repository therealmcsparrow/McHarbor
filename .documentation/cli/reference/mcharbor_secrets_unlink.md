## mcharbor secrets unlink

Unlink one credential field from a vault secret

### Synopsis

Clears the credential link one reference records, so the registry, repository, location, provider or channel
field stops reading this secret and stays empty until a credential is set there again. The reference id is the
id column of `secrets used-by <name> -o json`. Only a credential link can be unlinked here; a stack or container
that uses the secret by name is edited in that resource (the server answers 400 err.secret.reference_not_link).
Needs secrets.manage. The name is looked up in the --env environment plus global secrets; narrow it with
--scope, or pass --id and only the reference id.

```
mcharbor secrets unlink [name] <reference-id> [flags]
```

### Examples

```
  mcharbor secrets unlink REGISTRY_GHCR ref1 --scope global
  mcharbor secrets unlink --id d4kq2 ref1 --yes
```

### Options

```
  -h, --help[=true|false]   help for unlink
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

