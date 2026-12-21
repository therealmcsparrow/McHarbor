## mcharbor settings tls chain fix

Download the intermediates the served certificate is missing

### Synopsis

Follows the certificate's issuer links and stores what it finds, so a client that trusts the root
can verify the chain. Reversible: the previous chain is replaced, the certificate and key are not touched.

```
mcharbor settings tls chain fix [flags]
```

### Options

```
  -h, --help[=true|false]   help for fix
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

* [mcharbor settings tls chain](mcharbor_settings_tls_chain.md)	 - The served certificate's chain

