## mcharbor availability sla set

Set the targets of a subject, or the default for its type without one

### Synopsis

Writes both figures at once: one you leave out is stored as no target.

```
mcharbor availability sla set [subject] [flags]
```

### Examples

```
  mcharbor availability sla set web --env prod --uptime 99.9 --availability 99.5
  mcharbor availability sla set --type vm --env prod --uptime 99.5
```

### Options

```
      --availability float        percentage of time it must be running and healthy
  -h, --help[=true|false]         help for set
      --type availability types   subject type (see availability types) (default "container")
      --uptime float              percentage of time it must be running, even if degraded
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

* [mcharbor availability sla](mcharbor_availability_sla.md)	 - Uptime and availability targets, and how much disruption they still allow

