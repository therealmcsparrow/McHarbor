## mcharbor secrets

Vault secrets

```
mcharbor secrets [flags]
```

### Options

```
  -h, --help[=true|false]   help for secrets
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

* [mcharbor](mcharbor.md)	 - Operate McHarbor from a terminal or a CI job
* [mcharbor secrets backup-key](mcharbor_secrets_backup-key.md)	 - The passphrase sealed volumes are encrypted with in container backups
* [mcharbor secrets folder](mcharbor_secrets_folder.md)	 - Vault folders and who they grant access
* [mcharbor secrets list](mcharbor_secrets_list.md)	 - List vault secrets (metadata only, never values)
* [mcharbor secrets mount](mcharbor_secrets_mount.md)	 - Look inside the sealed secret mount of a stack or container
* [mcharbor secrets move-review](mcharbor_secrets_move-review.md)	 - Read and clear the flag on a secret that was moved while in use
* [mcharbor secrets policy](mcharbor_secrets_policy.md)	 - A secret's own policy: reveal mode, who may reveal or link it, what expiry does
* [mcharbor secrets reveal](mcharbor_secrets_reveal.md)	 - Ask for, or withdraw, a second person's approval to reveal a two-person secret
* [mcharbor secrets sealed-storage](mcharbor_secrets_sealed-storage.md)	 - Where an environment keeps its sealed secret volumes
* [mcharbor secrets set](mcharbor_secrets_set.md)	 - Set a secret's expiry, rotation interval, tags or folder
* [mcharbor secrets settings](mcharbor_secrets_settings.md)	 - Installation-wide vault settings
* [mcharbor secrets source](mcharbor_secrets_source.md)	 - External secret managers the vault reads from
* [mcharbor secrets sync](mcharbor_secrets_sync.md)	 - Refresh the vault copy of an external secret
* [mcharbor secrets unlink](mcharbor_secrets_unlink.md)	 - Unlink one credential field from a vault secret
* [mcharbor secrets used-by](mcharbor_secrets_used-by.md)	 - List where a vault secret is used

