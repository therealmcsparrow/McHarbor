## mcharbor alert

Alert rules, history and firing alerts

```
mcharbor alert [flags]
```

### Options

```
  -h, --help[=true|false]   help for alert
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
* [mcharbor alert ack](mcharbor_alert_ack.md)	 - Acknowledge a firing alert for one subject (container, stack or host)
* [mcharbor alert delete](mcharbor_alert_delete.md)	 - Delete a rule (irreversible)
* [mcharbor alert disable](mcharbor_alert_disable.md)	 - Disable a rule, for example during maintenance
* [mcharbor alert enable](mcharbor_alert_enable.md)	 - Enable a rule
* [mcharbor alert get](mcharbor_alert_get.md)	 - Show one alert rule
* [mcharbor alert history](mcharbor_alert_history.md)	 - Alert firings and recoveries
* [mcharbor alert list](mcharbor_alert_list.md)	 - List alert rules
* [mcharbor alert set-threshold](mcharbor_alert_set-threshold.md)	 - Change a rule's threshold
* [mcharbor alert test](mcharbor_alert_test.md)	 - Send a sample alert through the rule's real destinations

