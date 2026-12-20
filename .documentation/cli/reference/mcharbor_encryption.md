## mcharbor encryption

Encryption key ring: status, rotation, re-encryption, switch

```
mcharbor encryption [flags]
```

### Options

```
  -h, --help[=true|false]   help for encryption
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
* [mcharbor encryption reencrypt](mcharbor_encryption_reencrypt.md)	 - Start a re-encryption run (resume or retry what earlier runs left)
* [mcharbor encryption rotate](mcharbor_encryption_rotate.md)	 - Make a new data key active and re-encrypt every value under it in the background
* [mcharbor encryption status](mcharbor_encryption_status.md)	 - Show the key ring, the re-encryption progress and what still needs the previous master key
* [mcharbor encryption switch](mcharbor_encryption_switch.md)	 - Switch an existing install to the key ring, backing it up first

