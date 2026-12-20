## mcharbor env maintenance

Maintenance mode: pause alerts, auto-heal and update policies for an environment

### Synopsis

While an environment is in maintenance its alerts are suppressed, auto-heal stops
restarting its containers and container update policies skip it. --drain first asks
every installed plugin that can (VMs, Swarm services) to move its workloads away and
prints what moved and what could not. --until ends maintenance by itself.

```
mcharbor env maintenance [flags]
```

### Options

```
  -h, --help[=true|false]   help for maintenance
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

* [mcharbor env](mcharbor_env.md)	 - Environments: the Docker hosts McHarbor manages
* [mcharbor env maintenance history](mcharbor_env_maintenance_history.md)	 - Past and current maintenance periods, newest first
* [mcharbor env maintenance list](mcharbor_env_maintenance_list.md)	 - Every environment currently in maintenance
* [mcharbor env maintenance off](mcharbor_env_maintenance_off.md)	 - Take an environment out of maintenance
* [mcharbor env maintenance on](mcharbor_env_maintenance_on.md)	 - Put an environment into maintenance
* [mcharbor env maintenance plan](mcharbor_env_maintenance_plan.md)	 - Preview what --drain would move
* [mcharbor env maintenance show](mcharbor_env_maintenance_show.md)	 - Show whether an environment is in maintenance

