## mcharbor gitops repo fetch-host-key

Show an SSH Git server's host keys and fingerprints; pin one with --pin

### Synopsis

Connects to the server (through McHarbor's egress rules) and prints each host key it
offers with its SHA256 fingerprint. Nothing is stored. Compare the fingerprint with the
one your Git host publishes, then pin it on a repository with
--repo <id> --pin <fingerprint>, which adds that key to the repository's pinned set.

```
mcharbor gitops repo fetch-host-key <ssh-url> [flags]
```

### Examples

```
  mcharbor gitops repo fetch-host-key git@github.com:team/infra.git
  mcharbor gitops repo fetch-host-key git@github.com:team/infra.git --repo d4kq2 --pin SHA256:+DiY3wvvV6TuJJhbpZisF/zLDA0zPMSvHdkr4UvCOqU --yes
```

### Options

```
  -h, --help[=true|false]   help for fetch-host-key
      --pin string          fingerprint (SHA256:...) of the offered key to pin; needs --repo
      --repo string         repository id to pin the key on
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

* [mcharbor gitops repo](mcharbor_gitops_repo.md)	 - Git repositories: list, create, update, SSH host keys

