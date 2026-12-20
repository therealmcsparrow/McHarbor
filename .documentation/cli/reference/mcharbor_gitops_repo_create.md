## mcharbor gitops repo create

Add a Git repository

### Synopsis

An SSH repository (ssh://... or user@host:path) needs --ssh-key-file with a deploy key
and at least one pinned host key (--host-key or --known-hosts-file). Get the host key with
`gitops repo fetch-host-key <url>` and compare its fingerprint with the one your Git host
publishes. A passphrase-protected key needs --ssh-passphrase-file. Pull requests, merges and
preview comments need a forge API token beside the key: --api-token-file.

```
mcharbor gitops repo create [flags]
```

### Examples

```
  mcharbor gitops repo create --name infra --url git@github.com:team/infra.git \
    --ssh-key-file ./deploy_key --host-key "SHA256:+DiY3wvvV6TuJJhbpZisF/zLDA0zPMSvHdkr4UvCOqU"
```

### Options

```
      --api-token-file string        file holding the forge API token an SSH repository opens pull requests with
      --auth string                  none, token, basic or ssh_key; ssh_key is implied by --ssh-key-file
      --auto-sync[=true|false]       sync the repository on a schedule
      --branch string                branch to sync (main when empty)
  -h, --help[=true|false]            help for create
      --host-key stringArray         a known_hosts line or SHA256 fingerprint to pin (repeatable)
      --known-hosts-file string      file of known_hosts lines or SHA256 fingerprints to pin, one per line
      --name string                  repository name
      --ssh-key-file string          file holding an unencrypted SSH private key (deploy key)
      --ssh-passphrase-file string   file holding the passphrase of a passphrase-protected SSH key
      --url string                   clone URL: https://..., ssh://user@host/path or user@host:path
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

