## mcharbor stack sleep set

Set a stack's sleep policy; only the flags you pass change

```
mcharbor stack sleep set <stack> [flags]
```

### Examples

```
  mcharbor stack sleep set shop --on --idle 15m --wake-url http://mcharbor:8705
  mcharbor stack sleep set shop --hold 30s
  mcharbor stack sleep set shop --off
```

### Options

```
  -h, --help[=true|false]   help for set
      --hold duration       how long a request that is not a page load waits for the stack (5s to 5m) (default 1m0s)
      --idle duration       sleep after this long without a request (1m to 168h) (default 15m0s)
      --off[=true|false]    keep the stack awake; a sleeping stack is woken first
      --on[=true|false]     let the stack sleep when idle; it needs an ingress route and a wake address
      --wake-url string     the http(s) address at which the environment's proxy reaches McHarbor, with no path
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

* [mcharbor stack sleep](mcharbor_stack_sleep.md)	 - Stop a stack after a time without requests and start it again on the next one

