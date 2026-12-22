## mcharbor unseal

Unseal McHarbor after a restart with the passphrase, a key share or the recovery key

### Synopsis

unseal opens the vault seal of the McHarbor node this command talks to. It asks for the seal passphrase
without showing it, or reads one line from standard input with --stdin. With shares, every holder runs
`mcharbor unseal --share` with their own share until enough were entered. It needs no API key: the
credential is the proof. Repeated wrong attempts are refused for a while.

```
mcharbor unseal [flags]
```

### Examples

```
  mcharbor unseal
  mcharbor unseal --share
  mcharbor unseal --recovery
  pass show mcharbor/seal | mcharbor unseal --stdin
```

### Options

```
  -h, --help[=true|false]       help for unseal
      --recovery[=true|false]   use the recovery key
      --share[=true|false]      enter one key share
      --stdin[=true|false]      read the credential from standard input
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

