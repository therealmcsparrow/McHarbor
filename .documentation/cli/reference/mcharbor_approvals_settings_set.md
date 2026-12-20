## mcharbor approvals settings set

Change the approvals settings

### Synopsis

--parked-expiry is 15m to 72h, whole minutes. A request already parked keeps its deadline. Needs
approvals.manage. Reversible: runs without asking.

```
mcharbor approvals settings set [flags]
```

### Examples

```
  mcharbor approvals settings set --parked-expiry 4h
```

### Options

```
  -h, --help[=true|false]        help for set
      --parked-expiry duration   how long a parked step-up request stays open, 15m to 72h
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

* [mcharbor approvals settings](mcharbor_approvals_settings.md)	 - Read or change the approvals settings

