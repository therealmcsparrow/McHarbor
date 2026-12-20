## mcharbor gitops repo

Git repositories: list, create, update, SSH host keys

```
mcharbor gitops repo [flags]
```

### Options

```
  -h, --help[=true|false]   help for repo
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

* [mcharbor gitops](mcharbor_gitops.md)	 - GitOps pipelines and promotions
* [mcharbor gitops repo create](mcharbor_gitops_repo_create.md)	 - Add a Git repository
* [mcharbor gitops repo fetch-host-key](mcharbor_gitops_repo_fetch-host-key.md)	 - Show an SSH Git server's host keys and fingerprints; pin one with --pin
* [mcharbor gitops repo list](mcharbor_gitops_repo_list.md)	 - List Git repositories; credentials are never shown
* [mcharbor gitops repo update](mcharbor_gitops_repo_update.md)	 - Change a Git repository; only the flags you pass are sent

