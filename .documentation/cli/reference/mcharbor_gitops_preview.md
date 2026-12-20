## mcharbor gitops preview

Ephemeral pull-request preview environments

```
mcharbor gitops preview [flags]
```

### Options

```
  -h, --help[=true|false]   help for preview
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
* [mcharbor gitops preview destroy](mcharbor_gitops_preview_destroy.md)	 - Destroy a preview environment now, before its TTL
* [mcharbor gitops preview list](mcharbor_gitops_preview_list.md)	 - List pull-request previews
* [mcharbor gitops preview providers](mcharbor_gitops_preview_providers.md)	 - List the hostname providers a pipeline's previews can be routed through
* [mcharbor gitops preview route](mcharbor_gitops_preview_route.md)	 - Choose the hostname provider that publishes a pipeline's preview URLs

