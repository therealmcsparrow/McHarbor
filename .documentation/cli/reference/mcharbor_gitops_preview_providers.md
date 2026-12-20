## mcharbor gitops preview providers

List the hostname providers a pipeline's previews can be routed through

### Synopsis

Each row is an installed plugin that declares a hostname provider. Pick one for a pipeline
with `gitops preview route`. Needs gitops.view.

```
mcharbor gitops preview providers [flags]
```

### Options

```
  -h, --help[=true|false]   help for providers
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

* [mcharbor gitops preview](mcharbor_gitops_preview.md)	 - Ephemeral pull-request preview environments

