## mcharbor stack autoscale

Keep a service's replica count between a minimum and a maximum by load

### Synopsis

Autoscaling is off for every service until a policy is set. The leader checks each enabled policy every
30 seconds: any target over its limit scales the service up, and it scales down only when every
configured target is below its limit, after the cooldown, never outside --min and --max.
A service with container_name or a fixed host port cannot run as replicas and is refused.
CPU is Docker's figure per replica (100 is one core), memory is a percentage of the container
limit, and the request rate needs the ingress plugin.

```
mcharbor stack autoscale [flags]
```

### Options

```
  -h, --help[=true|false]   help for autoscale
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
* [mcharbor stack autoscale get](mcharbor_stack_autoscale_get.md)	 - Show each service of a stack with its autoscaling policy
* [mcharbor stack autoscale set](mcharbor_stack_autoscale_set.md)	 - Set a service's autoscaling policy; only the flags you pass change

