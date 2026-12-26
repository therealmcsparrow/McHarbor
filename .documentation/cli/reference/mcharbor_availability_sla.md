## mcharbor availability sla

Uptime and availability targets, and how much disruption they still allow

### Synopsis

An SLA target promises a percentage. Uptime is time spent running, even if degraded;
availability is time spent running and healthy. What the target leaves free over the
window is the allowance; disruption uses it up. Time McHarbor could not observe never does.

A target set without a subject is the default for its whole type in the environment. A
subject's own target replaces that default as a whole.

Reading needs availability.view, `set` and `clear` need availability.manage; a plugin
type also needs the plugin's own view key.

```
mcharbor availability sla [flags]
```

### Options

```
  -h, --help[=true|false]   help for sla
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

* [mcharbor availability](mcharbor_availability.md)	 - Uptime and status history of containers, environments and plugin subjects
* [mcharbor availability sla clear](mcharbor_availability_sla_clear.md)	 - Remove the targets of a subject, or the default for its type without one
* [mcharbor availability sla list](mcharbor_availability_sla_list.md)	 - Subjects against their targets, the one closest to its limit first
* [mcharbor availability sla set](mcharbor_availability_sla_set.md)	 - Set the targets of a subject, or the default for its type without one

