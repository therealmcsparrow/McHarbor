## mcharbor stack push

Commit a stack's saved compose and env to its Git source

### Synopsis

Uses the stack's writeback mode. Exits 6 when the branch moved on the remote since the
stack's recorded commit, printing the remote-vs-local diff; review it, then rerun with
--on-top-of <remote commit> to commit after it. Nothing is ever force-pushed.

```
mcharbor stack push <stack> [flags]
```

### Examples

```
  mcharbor stack push web -m "Bump nginx"
  mcharbor stack push web --on-top-of 2f9c...e1
```

### Options

```
  -h, --help[=true|false]   help for push
  -m, --message string      commit message (default: Update <stack> from McHarbor)
      --on-top-of string    remote commit a previous conflict named; commit after it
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

* [mcharbor stack](mcharbor_stack.md)	 - Compose stacks in the selected environment

