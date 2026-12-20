## mcharbor container updates webhook

Registry webhooks that queue an update check on an image push

### Synopsis

A webhook is a URL a registry calls when an image is pushed. McHarbor checks the
policies whose containers use that image, so the schedule is only the fallback.
Create and rotate print the secret once; it cannot be read again.

```
mcharbor container updates webhook [flags]
```

### Options

```
  -h, --help[=true|false]   help for webhook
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

* [mcharbor container updates](mcharbor_container_updates.md)	 - Image update policies: list, run, safety gates, history, override
* [mcharbor container updates webhook create](mcharbor_container_updates_webhook_create.md)	 - Create a webhook and print its secret once
* [mcharbor container updates webhook delete](mcharbor_container_updates_webhook_delete.md)	 - Delete a webhook
* [mcharbor container updates webhook list](mcharbor_container_updates_webhook_list.md)	 - The registry webhooks
* [mcharbor container updates webhook rotate](mcharbor_container_updates_webhook_rotate.md)	 - Replace a webhook's secret (the old one stops working)
* [mcharbor container updates webhook scope](mcharbor_container_updates_webhook_scope.md)	 - Limit a webhook to update policies and environments

