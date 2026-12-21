## mcharbor secrets list

List vault secrets (metadata only, never values)

### Synopsis

list shows the secrets you may see in the --env environment plus the global ones. Folders whose
access does not include you are left out. --due rotation|expiring|expired keeps the secrets past
their rotation interval, expiring within 14 days, or expired. REVIEW says "review links" for a secret moved
while in use (see secrets move-review).

```
mcharbor secrets list [flags]
```

### Examples

```
  mcharbor secrets list --due rotation
  mcharbor secrets list --folder prod/db --tag pci
```

### Options

```
      --due string          rotation, expiring or expired
      --folder string       keep one folder and everything below it
  -h, --help[=true|false]   help for list
      --search string       search name, description, folder, tag, kind, environment, stack and used-by names
      --tag stringArray     keep secrets carrying this tag (repeatable)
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

