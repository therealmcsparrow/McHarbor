## mcharbor container updates

Image update policies: list, run, safety gates, history, override

### Synopsis

Policies pull new images for the containers they match and recreate them on a
schedule. Nothing runs on a schedule until the runner is switched on; `run` starts
one policy at once regardless. A policy can hold a new image back for a number of
hours and refuse one whose scan adds vulnerabilities; `apply` installs an update
such a gate held back.

```
mcharbor container updates [flags]
```

### Options

```
  -h, --help[=true|false]   help for updates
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

* [mcharbor container](mcharbor_container.md)	 - Containers in the selected environment
* [mcharbor container updates apply](mcharbor_container_updates_apply.md)	 - Install an update a gate held back (disruptive)
* [mcharbor container updates history](mcharbor_container_updates_history.md)	 - What a policy updated, held back or failed on
* [mcharbor container updates list](mcharbor_container_updates_list.md)	 - The update policies and their gates
* [mcharbor container updates run](mcharbor_container_updates_run.md)	 - Run a policy now (disruptive: recreates matching containers)
* [mcharbor container updates runner](mcharbor_container_updates_runner.md)	 - Show or switch scheduled policy runs
* [mcharbor container updates set](mcharbor_container_updates_set.md)	 - Change a policy's hold time, vulnerability gate, strategy or rollback
* [mcharbor container updates webhook](mcharbor_container_updates_webhook.md)	 - Registry webhooks that queue an update check on an image push

