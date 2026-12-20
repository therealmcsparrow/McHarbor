## mcharbor gitops push-deliveries

List the last 50 push webhook deliveries of a repository and what each redeployed

### Synopsis

Each row is one push the repository's webhook received: when, branch and commit, how the
changed paths were found (payload, diff or every opted-in stack) and the outcome per stack.
A failed stack's message is in the FAILURES column. Needs gitops.view.

```
mcharbor gitops push-deliveries <repo-id> [flags]
```

### Examples

```
  mcharbor gitops push-deliveries d4kq2
```

### Options

```
  -h, --help[=true|false]   help for push-deliveries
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

