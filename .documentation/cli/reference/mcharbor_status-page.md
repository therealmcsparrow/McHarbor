## mcharbor status-page

Public status pages: list, publish, unpublish

### Synopsis

A status page shows chosen services and their uptime at /status/<address> to anyone
with the link, with no login. Only pages that are published are reachable; the
public body carries only the names you typed for the services.

```
mcharbor status-page [flags]
```

### Options

```
  -h, --help[=true|false]   help for status-page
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

* [mcharbor](mcharbor.md)	 - Operate McHarbor from a terminal or a CI job
* [mcharbor status-page domain](mcharbor_status-page_domain.md)	 - Serve a status page on its own hostname: set, clear
* [mcharbor status-page list](mcharbor_status-page_list.md)	 - The status pages and whether each is public
* [mcharbor status-page publish](mcharbor_status-page_publish.md)	 - Make a status page reachable by anyone with the link (asks unless --yes)
* [mcharbor status-page unpublish](mcharbor_status-page_unpublish.md)	 - Withdraw a status page at once (asks unless --yes)

