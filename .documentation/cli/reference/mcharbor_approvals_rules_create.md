## mcharbor approvals rules create

Create a rule that holds a category for approval

### Synopsis

--category is a host category (see `mcharbor approvals categories`) or a plugin action written
as plugin:<permission key>, for example plugin:kvm.vm.delete. The server refuses a plugin key
that no installed plugin declares. Needs approvals.manage.

```
mcharbor approvals rules create [flags]
```

### Examples

```
  mcharbor approvals rules create --category volume.remove --approvers 2
  mcharbor approvals rules create --category plugin:kvm.vm.delete
```

### Options

```
      --allow-many-votes-per-account[=true|false]   let one service account carry several people's approvals on a request
      --approver-permission string                  permission an approver needs (server default approvals.decide)
      --approvers int                               approvals needed, 1 to 5 (server default 1)
      --category string                             host category or plugin:<permission key>
      --description string                          note shown with the rule
      --disabled[=true|false]                       create the rule switched off
      --env-id string                               limit the rule to one environment id
      --expiry int                                  minutes a request stays open, 5 to 10080 (server default 1440)
  -h, --help[=true|false]                           help for create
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

* [mcharbor approvals rules](mcharbor_approvals_rules.md)	 - Manage approval rules

