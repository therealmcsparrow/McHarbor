## mcharbor secrets backup-key set

Set a new backup passphrase (read from stdin or a no-echo prompt)

```
mcharbor secrets backup-key set [flags]
```

### Examples

```
  printf '%s' "$PASSPHRASE" | mcharbor secrets backup-key set --passphrase-stdin
```

### Options

```
  -h, --help[=true|false]               help for set
      --key-id string                   name this key (letters, digits, dot, dash, underscore); a fresh id is made when empty
      --passphrase-stdin[=true|false]   read the passphrase from stdin instead of prompting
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

* [mcharbor secrets backup-key](mcharbor_secrets_backup-key.md)	 - The passphrase sealed volumes are encrypted with in container backups

