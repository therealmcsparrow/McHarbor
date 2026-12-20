## mcharbor alert ack

Acknowledge a firing alert for one subject (container, stack or host)

### Synopsis

Marks the alert as acknowledged for one environment and subject, the same action as the
Acknowledge button on a push notification. An alert that is no longer firing is refused.

```
mcharbor alert ack <alert-id> [flags]
```

### Examples

```
  mcharbor alert ack 7f3k --env k3x9 --subject web-1
```

### Options

```
  -h, --help[=true|false]   help for ack
      --subject string      the subject the alert fired for (container, stack or host id)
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

* [mcharbor alert](mcharbor_alert.md)	 - Alert rules, history and firing alerts

