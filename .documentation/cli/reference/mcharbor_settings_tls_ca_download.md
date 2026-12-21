## mcharbor settings tls ca download

Write the root CA certificate (PEM) to stdout or --out

### Synopsis

The root a browser or host must trust to accept the self-signed chain. Compare its fingerprint with tls status.

```
mcharbor settings tls ca download [flags]
```

### Examples

```
  mcharbor settings tls ca download --out mcharbor-root-ca.pem
```

### Options

```
  -h, --help[=true|false]   help for download
      --out string          write the certificate to this file instead of stdout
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

* [mcharbor settings tls ca](mcharbor_settings_tls_ca.md)	 - McHarbor's local root certificate authority

