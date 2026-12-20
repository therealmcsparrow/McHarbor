## mcharbor gitops repo update

Change a Git repository; only the flags you pass are sent

### Synopsis

--host-key and --known-hosts-file replace the whole pinned set. A stored key, API token
and passphrase are kept unless their flag is passed; --clear-api-token and
--clear-ssh-passphrase remove them.

```
mcharbor gitops repo update <repo-id> [flags]
```

### Examples

```
  mcharbor gitops repo update d4kq2 --known-hosts-file ./pinned_hosts
```

### Options

```
      --api-token-file string               file holding the forge API token an SSH repository opens pull requests with
      --auth string                         none, token, basic or ssh_key; ssh_key is implied by --ssh-key-file
      --branch string                       branch to sync (main when empty)
      --clear-api-token[=true|false]        remove the stored forge API token
      --clear-ssh-passphrase[=true|false]   remove the stored SSH key passphrase
  -h, --help[=true|false]                   help for update
      --host-key stringArray                a known_hosts line or SHA256 fingerprint to pin (repeatable)
      --known-hosts-file string             file of known_hosts lines or SHA256 fingerprints to pin, one per line
      --name string                         repository name
      --ssh-key-file string                 file holding an unencrypted SSH private key (deploy key)
      --ssh-passphrase-file string          file holding the passphrase of a passphrase-protected SSH key
      --url string                          clone URL: https://..., ssh://user@host/path or user@host:path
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
      --yaml[=true|false]       shorthand for --output yaml
      --yes[=true|false]        skip the prompt for disruptive but reversible changes
```

### SEE ALSO

* [mcharbor gitops repo](mcharbor_gitops_repo.md)	 - Git repositories: list, create, update, SSH host keys

