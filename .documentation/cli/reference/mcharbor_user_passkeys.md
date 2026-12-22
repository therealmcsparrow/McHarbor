## mcharbor user passkeys

A user's passkeys: list them, or remove one when a device is lost

```
mcharbor user passkeys [flags]
```

### Options

```
  -h, --help[=true|false]   help for passkeys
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

* [mcharbor user](mcharbor_user.md)	 - User accounts
* [mcharbor user passkeys list](mcharbor_user_passkeys_list.md)	 - List a user's passkeys
* [mcharbor user passkeys remove](mcharbor_user_passkeys_remove.md)	 - Remove a user's passkey (irreversible); open sessions stay open

