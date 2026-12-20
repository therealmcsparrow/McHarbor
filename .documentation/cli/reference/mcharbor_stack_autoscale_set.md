## mcharbor stack autoscale set

Set a service's autoscaling policy; only the flags you pass change

```
mcharbor stack autoscale set <stack> <service> [flags]
```

### Examples

```
  mcharbor stack autoscale set shop web --min 2 --max 10 --cpu 70 --on
  mcharbor stack autoscale set shop web --rps 200 --down-cooldown 10m
  mcharbor stack autoscale set shop web --off
```

### Options

```
      --cpu float                CPU target per replica, Docker's percent where 100 is one core (0 leaves CPU out)
      --down-cooldown duration   wait after any scale before scaling down (10s to 24h) (default 5m0s)
  -h, --help[=true|false]        help for set
      --max int                  most replicas to run (at most 50) (default 1)
      --memory float             memory target per replica as a percentage of its limit (0 leaves memory out)
      --min int                  fewest replicas to keep running (at least 1) (default 1)
      --off[=true|false]         turn autoscaling off; the replica count stays where it is
      --on[=true|false]          turn autoscaling on; the policy needs at least one of --cpu, --memory or --rps
      --rps float                requests per second per replica, read from the ingress proxy (0 leaves it out)
      --up-cooldown duration     wait after any scale before scaling up again (10s to 24h) (default 1m0s)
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

* [mcharbor stack autoscale](mcharbor_stack_autoscale.md)	 - Keep a service's replica count between a minimum and a maximum by load

