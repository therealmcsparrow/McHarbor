## mcharbor encryption switch

Switch an existing install to the key ring, backing it up first

### Synopsis

switch moves an upgraded install to the new key format. By default an instance backup is taken first
(sealed with an instance-backup schedule's stored key, or with the passphrase in --passphrase-file when no
schedule key is usable) and the ring is created only when it succeeded. --no-backup skips the backup: a
downgrade then has no way back, so it needs --confirm key-ring. The switch runs as a job;
follow it with `mcharbor encryption status`.

```
mcharbor encryption switch [flags]
```

### Examples

```
  mcharbor encryption switch --yes
  mcharbor encryption switch --passphrase-file ./backup-pass.txt --yes
  mcharbor encryption switch --no-backup --confirm key-ring
```

### Options

```
  -h, --help[=true|false]        help for switch
      --no-backup[=true|false]   switch without taking an instance backup first (irreversible: needs --confirm key-ring)
      --passphrase-file string   file holding the backup passphrase, used when no instance-backup schedule key is usable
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

