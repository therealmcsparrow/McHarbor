## mcharbor secrets mount

Look inside the sealed secret mount of a stack or container

### Synopsis

A secret delivered as a file lives in a sealed volume owned by a stack id or a container id.
ls lists its file names and sizes, cat prints one file. Both need secrets.mount.view in the --env
environment and a fresh password check, which an API key cannot give, so with a key the server
refuses with err.auth.sudo_required. Every attempt is audited.

```
mcharbor secrets mount [flags]
```

### Options

```
  -h, --help[=true|false]   help for mount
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
* [mcharbor secrets mount cat](mcharbor_secrets_mount_cat.md)	 - Print one file of a sealed mount
* [mcharbor secrets mount ls](mcharbor_secrets_mount_ls.md)	 - List the files of a sealed mount

