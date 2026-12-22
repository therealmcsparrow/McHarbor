## mcharbor api-key update

Rename an API key or replace its IP allow-list

### Synopsis

update replaces the whole IP allow-list with the --allow-cidr values given; --clear-allow-cidrs lifts the restriction. The key's secret and grants do not change. The server accepts an edit from an API key only when that key signs its own requests (MCHARBOR_SIGNING_SECRET); turning signed requests on or off is done in the web interface.

```
mcharbor api-key update <id> [flags]
```

### Options

```
      --allow-cidr stringArray           IPv4/IPv6 address or CIDR the key may be used from; repeat for more, up to 32
      --clear-allow-cidrs[=true|false]   remove the IP allow-list so the key works from any address
  -h, --help[=true|false]                help for update
      --name string                      new name for the key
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

* [mcharbor api-key](mcharbor_api-key.md)	 - API keys

