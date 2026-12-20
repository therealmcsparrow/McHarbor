## mcharbor approvals execute

Run your own approved request once

### Synopsis

Replays the request exactly as it was held, once; every permission is checked again now. Only the
requester may run it, and a request parked because an API key could not step up runs only through that
same key. Needs approvals.run (or account.self.manage) on the key. --wait first waits for the decision.
Disruptive: asks on a terminal, --yes skips the prompt.

```
mcharbor approvals execute <approval-id> [flags]
```

### Examples

```
  mcharbor approvals execute cq1a2b3 --yes
  mcharbor approvals execute cq1a2b3 --wait --yes
```

### Options

```
  -h, --help[=true|false]   help for execute
      --wait[=true|false]   wait for the request to be approved, then run it
      --wait-for duration   how long --wait waits before giving up (default: until the request expires; the request stays open)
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

