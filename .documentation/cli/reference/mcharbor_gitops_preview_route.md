## mcharbor gitops preview route

Choose the hostname provider that publishes a pipeline's preview URLs

### Synopsis

Each new preview asks the provider for a hostname proxied to the preview's container, and the
URL shown is the provider's. Without a provider the URL stays informational. The provider's
routes run as the pipeline's preview owner, so that user needs the provider's own permission.
--target may carry {stack} and {number}. Needs gitops.manage.

```
mcharbor gitops preview route <pipeline-id> [flags]
```

### Examples

```
  mcharbor gitops preview route d4kq2 --provider <plugin> --environment e1 --target '{stack}-web-1' --port 8080
  mcharbor gitops preview route d4kq2 --off
```

### Options

```
      --environment string   environment id the provider publishes in
  -h, --help[=true|false]    help for route
      --off[=true|false]     stop routing previews; their URL becomes informational again
      --port int             container port the hostname proxies to
      --provider string      hostname-provider plugin to publish previews through (see: gitops preview providers)
      --target string        container the hostname proxies to; {stack} and {number} are filled in per preview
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

