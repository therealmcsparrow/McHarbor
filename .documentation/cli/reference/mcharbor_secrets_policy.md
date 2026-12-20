## mcharbor secrets policy

A secret's own policy: reveal mode, who may reveal or link it, what expiry does

```
mcharbor secrets policy [flags]
```

### Options

```
  -h, --help[=true|false]   help for policy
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
* [mcharbor secrets policy apply](mcharbor_secrets_policy_apply.md)	 - Apply a held policy loosening once a second person approved it
* [mcharbor secrets policy get](mcharbor_secrets_policy_get.md)	 - Show a secret's policy and any change held for approval
* [mcharbor secrets policy set](mcharbor_secrets_policy_set.md)	 - Change a secret's policy (secrets.manage_policy)

