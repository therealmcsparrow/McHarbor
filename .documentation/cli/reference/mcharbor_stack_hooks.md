## mcharbor stack hooks

Workflows a stack runs before and after it deploys

### Synopsis

A before-deploy hook is a workflow the deploy waits for; when it fails or times out the deploy is
refused (--on-failure refuse, the default) or goes ahead with a warning (warn). An after-deploy hook
starts in the background on success, on failure or always. The hook workflow starts at its Stack Deploy
trigger node and receives the stack, environment, action, actor and compose hash.

```
mcharbor stack hooks [flags]
```

### Options

```
  -h, --help[=true|false]   help for hooks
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
* [mcharbor stack hooks get](mcharbor_stack_hooks_get.md)	 - Show a stack's deploy hooks
* [mcharbor stack hooks set](mcharbor_stack_hooks_set.md)	 - Set a stack's deploy hooks; only the flags you pass change

