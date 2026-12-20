## mcharbor secrets set

Set a secret's expiry, rotation interval, tags or folder

### Synopsis

set changes metadata only, never the value. --tag replaces the secret's tags (pass --tag "" to
clear them); --expires none and --rotate-every none clear those. Moving to another --folder needs
manage on the folder the secret leaves and the one it enters.

```
mcharbor secrets set <name> [flags]
```

### Examples

```
  mcharbor secrets set DB_PASSWORD --expires 2027-03-31 --rotate-every 90d --tag prod --folder prod/db
```

### Options

```
      --expires string        expiry date YYYY-MM-DD, or none
      --folder string         folder path such as prod/db; "" moves it out of every folder
  -h, --help[=true|false]     help for set
      --rotate-every string   rotation interval in days (90 or 90d), or none
      --scope string          narrow the name to one scope: global, environment or stack
      --tag stringArray       tag (repeatable); replaces the secret's tags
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

