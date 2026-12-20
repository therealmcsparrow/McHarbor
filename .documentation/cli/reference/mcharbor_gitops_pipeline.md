## mcharbor gitops pipeline

Promotion pipelines

```
mcharbor gitops pipeline [flags]
```

### Options

```
  -h, --help[=true|false]   help for pipeline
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
* [mcharbor gitops pipeline get](mcharbor_gitops_pipeline_get.md)	 - Show a pipeline and its stages
* [mcharbor gitops pipeline history](mcharbor_gitops_pipeline_history.md)	 - List a pipeline's promotions
* [mcharbor gitops pipeline list](mcharbor_gitops_pipeline_list.md)	 - List pipelines
* [mcharbor gitops pipeline promote](mcharbor_gitops_pipeline_promote.md)	 - Promote to a stage; approvals configured on the stage still apply

