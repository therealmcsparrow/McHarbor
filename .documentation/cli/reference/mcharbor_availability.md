## mcharbor availability

Uptime and status history of containers, environments and plugin subjects

### Synopsis

Availability history recorded from state changes: a container, an environment or a
subject a loaded plugin declares is up, degraded, down or unknown. `mcharbor
availability types` lists the subject types this environment answers for.

Unknown is time McHarbor was not watching; it is left out of every percentage.

Requires availability.view in the environment; a plugin subject also needs the
plugin's own view key.

```
mcharbor availability [flags]
```

### Options

```
  -h, --help[=true|false]   help for availability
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

* [mcharbor](mcharbor.md)	 - Operate McHarbor from a terminal or a CI job
* [mcharbor availability list](mcharbor_availability_list.md)	 - Subjects with their current status and availability, and the ids uptime and timeline take
* [mcharbor availability sla](mcharbor_availability_sla.md)	 - Uptime and availability targets, and how much disruption they still allow
* [mcharbor availability timeline](mcharbor_availability_timeline.md)	 - Status of one subject in fixed-width buckets, worst status per bucket
* [mcharbor availability types](mcharbor_availability_types.md)	 - Subject types this environment answers for, including those loaded plugins declare
* [mcharbor availability uptime](mcharbor_availability_uptime.md)	 - Availability and health percentage of one subject over a window

