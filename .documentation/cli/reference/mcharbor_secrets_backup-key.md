## mcharbor secrets backup-key

The passphrase sealed volumes are encrypted with in container backups

### Synopsis

Container backups encrypt sealed volumes with this passphrase; earlier passphrases are kept so older
backups still restore. Both commands need secrets.backup_key.manage. status reads metadata only and
works with an API key; set needs a fresh password check, which an API key cannot give.

```
mcharbor secrets backup-key [flags]
```

### Options

```
  -h, --help[=true|false]   help for backup-key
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
* [mcharbor secrets backup-key set](mcharbor_secrets_backup-key_set.md)	 - Set a new backup passphrase (read from stdin or a no-echo prompt)
* [mcharbor secrets backup-key status](mcharbor_secrets_backup-key_status.md)	 - Show the active backup key's id, setter and time

