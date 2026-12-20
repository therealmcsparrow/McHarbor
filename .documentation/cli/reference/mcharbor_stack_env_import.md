## mcharbor stack env import

Import a .env file into a stack's environment, optionally storing credentials in the vault

### Synopsis

Read a .env file (--file -, for standard input) and merge it into a stack's variables; --replace makes the
file the stack's whole set instead. The server parses it strictly and the command shows a preview first
(values are never printed); --yes skips the confirmation. Credential-looking keys are stored in the vault by
default under <STACK>_<KEY> and the stack keeps a ${secret:NAME} reference; --no-vault turns that off and
--vault KEY[=NAME] vaults any key, optionally under another name. An existing vault secret is never
overwritten: rename the row, or pass --link-existing to link it. Needs stacks.manage; vault rows also need
secrets.manage and secrets.use. The change is stored and takes effect on the next deploy.

```
mcharbor stack env import <name> --file <path> [flags]
```

### Examples

```
  mcharbor stack env import web --file .env
  mcharbor stack env import web --file .env --replace --vault API_KEY=WEB_PROD_API_KEY --yes
```

### Options

```
      --file string                  the .env file to import (- for standard input)
  -h, --help[=true|false]            help for import
      --link-existing[=true|false]   link a vault secret that already has the name instead of refusing
      --no-vault[=true|false]        do not vault credential-looking keys automatically
      --replace[=true|false]         make the file the stack's whole set, dropping other variables
      --vault stringArray            store KEY in the vault, optionally as KEY=NAME (repeatable)
      --vault-scope string           where new vault secrets live: stack or environment (default "stack")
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

