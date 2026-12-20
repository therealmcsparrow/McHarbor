## mcharbor secrets policy set

Change a secret's policy (secrets.manage_policy)

### Synopsis

set changes only the parts named by flags. A policy only narrows what RBAC allows. Tightening
applies at once. Loosening a two-person or never secret is held for a second person: set prints
the approval id, and once it is approved you apply it with `secrets policy apply`.
Principal lists take role or user ids, comma-separated or repeated; none clears the list.

```
mcharbor secrets policy set <name> [flags]
```

### Examples

```
  mcharbor secrets policy set DB_ROOT --reveal two-person --approvers 2 --use-roles <ops-role-id>
  mcharbor secrets policy set API_TOKEN --on-expiry block
```

### Options

```
      --approvers int              approvals a two-person reveal needs (1 to 3) (default 1)
  -h, --help[=true|false]          help for set
      --on-expiry string           warn or block
      --reveal string              default, never or two-person
      --reveal-roles stringArray   role ids that may reveal or approve a reveal (none clears)
      --reveal-users stringArray   user ids that may reveal or approve a reveal (none clears)
      --scope string               narrow the name to one scope: global, environment or stack
      --use-roles stringArray      role ids that may link the secret (none clears)
      --use-users stringArray      user ids that may link the secret (none clears)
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

* [mcharbor secrets policy](mcharbor_secrets_policy.md)	 - A secret's own policy: reveal mode, who may reveal or link it, what expiry does

