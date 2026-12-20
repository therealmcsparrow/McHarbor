## mcharbor approvals

Approval rules that hold destructive actions for a second person

```
mcharbor approvals [flags]
```

### Options

```
  -h, --help[=true|false]   help for approvals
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
* [mcharbor approvals categories](mcharbor_approvals_categories.md)	 - List the host risk categories a rule can name
* [mcharbor approvals execute](mcharbor_approvals_execute.md)	 - Run your own approved request once
* [mcharbor approvals get](mcharbor_approvals_get.md)	 - Show one approval request and its status
* [mcharbor approvals rules](mcharbor_approvals_rules.md)	 - Manage approval rules
* [mcharbor approvals settings](mcharbor_approvals_settings.md)	 - Read or change the approvals settings

