## mcharbor encryption status

Show the key ring, the re-encryption progress and what still needs the previous master key

### Synopsis

status shows whether this node holds the key ring (or waits for the switch), the active data key id,
where the master key came from (env, file or datadir), the latest re-encryption run, legacy fingerprints
still on the pre-ring key, and whether ENCRYPTION_KEY_PREVIOUS is still needed. Key material is never shown.

```
mcharbor encryption status [flags]
```

### Options

```
  -h, --help[=true|false]   help for status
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

