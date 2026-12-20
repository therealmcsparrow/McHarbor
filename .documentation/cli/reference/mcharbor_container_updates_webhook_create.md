## mcharbor container updates webhook create

Create a webhook and print its secret once

### Synopsis

--kind is generic (HMAC-SHA256 over "<X-Mcharbor-Timestamp>.<body>" in X-Mcharbor-Signature), dockerhub (the secret is the
?token= of the URL), github (GHCR package events) or harbor (Authorization header).

```
mcharbor container updates webhook create <name> [flags]
```

### Examples

```
  mcharbor container updates webhook create registry --kind github
```

### Options

```
      --env-scope stringArray   limit the webhook to this environment id; repeat for more
  -h, --help[=true|false]       help for create
      --kind string             generic, dockerhub, github or harbor (default "generic")
      --policy stringArray      limit the webhook to this update policy id; repeat for more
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

