## mcharbor stack sleep

Stop a stack after a time without requests and start it again on the next one

### Synopsis

Scale-to-zero for a stack served through the ingress plugin. The leader reads the proxy's request
counters every 30 seconds; after --idle without a request the stack's routes are parked behind
McHarbor's wake handler and its containers are stopped. The next request starts it: a browser sees
a starting page that reloads itself, anything else waits up to --hold and then gets 503 with
Retry-After. McHarbor's own stack is refused, and so is a stack no ingress route points at.

```
mcharbor stack sleep [flags]
```

### Options

```
  -h, --help[=true|false]   help for sleep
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
* [mcharbor stack sleep get](mcharbor_stack_sleep_get.md)	 - Show a stack's sleep policy and whether it is awake, asleep or waking
* [mcharbor stack sleep set](mcharbor_stack_sleep_set.md)	 - Set a stack's sleep policy; only the flags you pass change
* [mcharbor stack sleep wake](mcharbor_stack_sleep_wake.md)	 - Start a sleeping stack now and wait until it is up

