## mcharbor secrets sealed-storage setup

Format a TPM-encrypted disk on the host through its native agent

### Synopsis

Creates a LUKS disk file on the environment's host, unlocked by its TPM and mounted before Docker starts, then
verifies it. It does not switch the mode: run `sealed-storage set tpm` afterwards. Needs a native agent, a TPM2 device
and a fresh password check, which an API key cannot give.

```
mcharbor secrets sealed-storage setup [flags]
```

### Examples

```
  mcharbor secrets sealed-storage setup --env prod --size-gib 2
```

### Options

```
  -h, --help[=true|false]   help for setup
      --root string         folder on the host: /var/lib/mcharbor-sealed or one folder below it (default "/var/lib/mcharbor-sealed")
      --size-gib int        size of the disk file in GiB (1 to 64) (default 1)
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

* [mcharbor secrets sealed-storage](mcharbor_secrets_sealed-storage.md)	 - Where an environment keeps its sealed secret volumes

