## mcharbor host reboot schedule

Reboot the host now, or at a given time (disruptive)

### Synopsis

Without --at the reboot is queued to start now. --at takes an RFC3339 time up to
90 days ahead. The host's containers and guests are stopped first and the host
is unreachable until it is back; the command returns once the reboot is queued
and `host reboot status` follows it. --drained states that Kubernetes or a Swarm
worker on the host was drained elsewhere, without which the server refuses.

```
mcharbor host reboot schedule [flags]
```

### Examples

```
  mcharbor host reboot schedule --env prod-01 --yes
  mcharbor host reboot schedule --env prod-01 --at 2026-12-06T03:00:00Z --drained --yes
  mcharbor host reboot schedule --self --yes
```

### Options

```
      --at string              RFC3339 time to reboot at; omit to reboot now
      --drained[=true|false]   confirm that Kubernetes or a Swarm worker on the host is already drained
  -h, --help[=true|false]      help for schedule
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

