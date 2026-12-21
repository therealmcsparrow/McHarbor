## mcharbor settings tls upload

Replace the certificate with PEM files

### Synopsis

Sends the PEM files as they are. The server orders the chain behind the leaf and downloads a missing
intermediate, so --chain may be left out. Replacing the certificate is Disruptive: it asks on a terminal
and --yes skips the prompt.

```
mcharbor settings tls upload --cert <file> [--chain <file>] --key <file> [flags]
```

### Examples

```
  mcharbor settings tls upload --cert fullchain.pem --key privkey.pem --yes
```

### Options

```
      --cert string         the leaf certificate (or a full chain) in PEM
      --chain string        the intermediates in PEM; optional
  -h, --help[=true|false]   help for upload
      --key string          the private key in PEM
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

