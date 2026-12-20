## mcharbor approvals rules

Manage approval rules

```
mcharbor approvals rules [flags]
```

### Options

```
  -h, --help[=true|false]   help for rules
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

* [mcharbor approvals](mcharbor_approvals.md)	 - Approval rules that hold destructive actions for a second person
* [mcharbor approvals rules create](mcharbor_approvals_rules_create.md)	 - Create a rule that holds a category for approval
* [mcharbor approvals rules delete](mcharbor_approvals_rules_delete.md)	 - Delete a rule; its category runs ungated again
* [mcharbor approvals rules list](mcharbor_approvals_rules_list.md)	 - List approval rules; plugin actions show as plugin:<permission key>

