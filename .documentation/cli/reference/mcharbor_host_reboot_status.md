## mcharbor host reboot status

The host's reboot row, if any, and why a new one cannot be scheduled

```
mcharbor host reboot status [flags]
```

### Examples

```
  mcharbor host reboot status --env prod-01
  mcharbor host reboot status --self -o json
```

### Options

```
  -h, --help[=true|false]   help for status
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
      --self[=true|false]       act on the machine McHarbor itself runs on instead of an environment
      --timeout duration        give up on a request after this long; 0 waits forever (default 1m0s)
      --url string              McHarbor URL, overriding the context ($MCHARBOR_URL)
      --yaml[=true|false]       shorthand for --output yaml
      --yes[=true|false]        skip the prompt for disruptive but reversible changes
```

### SEE ALSO

* [mcharbor host reboot](mcharbor_host_reboot.md)	 - Reboot a host after OS updates: status, inventory, schedule, cancel

