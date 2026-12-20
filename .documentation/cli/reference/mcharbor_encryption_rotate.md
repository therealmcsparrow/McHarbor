## mcharbor encryption rotate

Make a new data key active and re-encrypt every value under it in the background

### Synopsis

rotate is refused while a re-encryption run is in progress and before the switch to the key ring.
A result with complete=false means the rotation committed and a later step is retried: do not rotate again.

```
mcharbor encryption rotate [flags]
```

### Options

```
  -h, --help[=true|false]   help for rotate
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

* [mcharbor encryption](mcharbor_encryption.md)	 - Encryption key ring: status, rotation, re-encryption, switch

