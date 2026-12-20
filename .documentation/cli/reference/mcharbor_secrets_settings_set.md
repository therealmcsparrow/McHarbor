## mcharbor secrets settings set

Change the vault settings

### Synopsis

--solo-reveal on lets a secrets.manage_global holder reveal a value without a second person
approving an elevation; the step-up, reason, rate limit, audit and notice still apply. Turning it
on needs a step-up in the web interface, so the CLI can only turn it off.

```
mcharbor secrets settings set [flags]
```

### Examples

```
  mcharbor secrets settings set --solo-reveal off
```

### Options

```
  -h, --help[=true|false]    help for set
      --solo-reveal string   on or off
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

* [mcharbor secrets settings](mcharbor_secrets_settings.md)	 - Installation-wide vault settings

