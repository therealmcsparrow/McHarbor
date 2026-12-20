## mcharbor stack hooks set

Set a stack's deploy hooks; only the flags you pass change

```
mcharbor stack hooks set <stack> [flags]
```

### Examples

```
  mcharbor stack hooks set web --before wf123 --before-timeout 10m --on-failure refuse
  mcharbor stack hooks set web --after wf456 --after-when failure
  mcharbor stack hooks set web --clear-before
```

### Options

```
      --after string                id of the workflow to start after each deploy; it is not waited for
      --after-when string           when the after-deploy workflow starts: success, failure or always (default "success")
      --before string               id of the workflow to run before each deploy; the deploy waits for it
      --before-timeout duration     how long the deploy waits for the before-deploy workflow (1s to 1h) (default 5m0s)
      --clear-after[=true|false]    remove the after-deploy hook
      --clear-before[=true|false]   remove the before-deploy hook
  -h, --help[=true|false]           help for set
      --on-failure string           when the before-deploy workflow fails or times out: refuse the deploy, or warn and continue (default "refuse")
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

* [mcharbor stack hooks](mcharbor_stack_hooks.md)	 - Workflows a stack runs before and after it deploys

