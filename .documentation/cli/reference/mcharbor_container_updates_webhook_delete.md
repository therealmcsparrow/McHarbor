## mcharbor container updates webhook delete

Delete a webhook

### Synopsis

The URL stops working. Irreversible: name the id with --confirm, or type it at the prompt.

```
mcharbor container updates webhook delete <webhook-id> [flags]
```

### Examples

```
  mcharbor container updates webhook delete d4kq2 --confirm d4kq2
```

### Options

```
  -h, --help[=true|false]   help for delete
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

* [mcharbor container updates webhook](mcharbor_container_updates_webhook.md)	 - Registry webhooks that queue an update check on an image push

