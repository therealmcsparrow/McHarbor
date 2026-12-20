## mcharbor container updates webhook scope

Limit a webhook to update policies and environments

### Synopsis

Replaces the webhook's scope: only the named policies run and only the named environments are
checked. With no --policy or --env-scope the limit is lifted on that axis.

```
mcharbor container updates webhook scope <webhook-id> [flags]
```

### Examples

```
  mcharbor container updates webhook scope d4kq2 --policy p1 --env-scope e1
```

### Options

```
      --env-scope stringArray   environment id the webhook may check; repeat for more
  -h, --help[=true|false]       help for scope
      --policy stringArray      update policy id the webhook may run; repeat for more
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

