## mcharbor secrets sealed-storage

Where an environment keeps its sealed secret volumes

### Synopsis

plain keeps them as Docker volumes owned by root; tpm keeps them in a TPM-protected folder on a Linux host
that has one. Changing the mode marks every sealed volume there for rematerialisation at its next deploy.
All of them need secrets.sealed_storage.manage and the --env environment; status and verify work with an API key,
set and setup need a fresh password check, which an API key cannot give. setup formats a new encrypted
disk file on the host through its native agent; the root must be /var/lib/mcharbor-sealed, the one sealed root a host has.

```
mcharbor secrets sealed-storage [flags]
```

### Options

```
  -h, --help[=true|false]   help for sealed-storage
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

* [mcharbor secrets](mcharbor_secrets.md)	 - Vault secrets
* [mcharbor secrets sealed-storage set](mcharbor_secrets_sealed-storage_set.md)	 - Change where the environment keeps sealed volumes
* [mcharbor secrets sealed-storage setup](mcharbor_secrets_sealed-storage_setup.md)	 - Format a TPM-encrypted disk on the host through its native agent
* [mcharbor secrets sealed-storage status](mcharbor_secrets_sealed-storage_status.md)	 - Show the storage mode and whether the TPM opt-in is available
* [mcharbor secrets sealed-storage verify](mcharbor_secrets_sealed-storage_verify.md)	 - Check the sealed root and show whether the agent verified it

