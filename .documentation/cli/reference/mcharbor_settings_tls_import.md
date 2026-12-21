## mcharbor settings tls import

Convert a PFX, P12, DER or PEM file on the server, then install it

### Synopsis

The server splits the file into certificate, chain and key (POST /api/settings/tls/convert), then the
result is installed as with upload. A file without a certificate or without a key is refused before
anything is installed. --password-stdin reads the PFX password from the first line of stdin.

```
mcharbor settings tls import <file> [flags]
```

### Examples

```
  mcharbor settings tls import site.pfx --password-stdin --yes < pfx-password.txt
```

### Options

```
  -h, --help[=true|false]             help for import
      --password-stdin[=true|false]   read the PFX password from the first line of stdin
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

* [mcharbor settings tls](mcharbor_settings_tls.md)	 - Read and replace the HTTPS certificate

