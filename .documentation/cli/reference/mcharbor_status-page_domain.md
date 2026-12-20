## mcharbor status-page domain

Serve a status page on its own hostname: set, clear

### Synopsis

A hostname is published through whichever installed plugin provides hostnames, and
serves only the page itself. Point the hostname at this server in DNS first.

```
mcharbor status-page domain [flags]
```

### Options

```
  -h, --help[=true|false]   help for domain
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

* [mcharbor status-page](mcharbor_status-page.md)	 - Public status pages: list, publish, unpublish
* [mcharbor status-page domain clear](mcharbor_status-page_domain_clear.md)	 - Release a status page's hostname (asks unless --yes)
* [mcharbor status-page domain set](mcharbor_status-page_domain_set.md)	 - Serve a status page on a hostname such as status.example.com (asks unless --yes)

