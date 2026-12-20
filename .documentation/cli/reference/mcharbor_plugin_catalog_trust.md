## mcharbor plugin catalog trust

Whether each plugin catalog source verified, and why one was refused

### Synopsis

trust shows, per catalog source, whether this host verified it against its trust list, the root, index and timestamp versions it accepted, when the signature expires, whether it is serving its last accepted copy, and the server's own message when it refused a fresh one. Needs plugins.view.

```
mcharbor plugin catalog trust [flags]
```

### Options

```
  -h, --help[=true|false]   help for trust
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

* [mcharbor plugin catalog](mcharbor_plugin_catalog.md)	 - List plugins available in the store

