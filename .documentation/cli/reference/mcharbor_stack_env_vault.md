## mcharbor stack env vault

Move stored stack variables into the vault and replace them with references

### Synopsis

vault moves each KEY's stored value into a new vault secret (named NAME, or <STACK>_<KEY> by
default) and replaces the variable with ${secret:NAME}. The value is read on the server and never
reaches this terminal. With --link, an existing secret of that name is linked instead; when it
holds a different value the link is refused unless --accept-different. NAME is sent as typed
(vault names are uppercase). All or nothing: when the stack cannot be saved, every secret this
call created is removed again.

```
mcharbor stack env vault <stack> KEY[=NAME]... [flags]
```

### Examples

```
  mcharbor stack env vault web DB_PASSWORD API_TOKEN=WEB_API
  mcharbor stack env vault web DB_PASSWORD --scope environment
```

### Options

```
      --accept-different[=true|false]   with --link, link even when the secret holds a different value; the stack then runs the secret's value
  -h, --help[=true|false]               help for vault
      --link[=true|false]               link an existing secret of that name instead of creating one
      --scope string                    where the new secrets live: stack or environment (default "stack")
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

* [mcharbor stack env](mcharbor_stack_env.md)	 - Show a stack's environment variables, or change them with set and unset

