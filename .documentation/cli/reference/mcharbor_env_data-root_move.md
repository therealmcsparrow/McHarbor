## mcharbor env data-root move

Plan, start and follow moving an environment's workload data to another data root

### Synopsis

Planning, starting and reading need data_root.move and environments.manage granted globally; keeping a
copy or deleting one early needs data_root.move. Starting a move and deleting a copy early also need a
live step-up window, which an API key cannot hold: the server parks such a call for approval instead. An
operator holding data_root.move approves it in the web interface after stepping up, and the command then
runs it once (the key needs approvals.run for that). --no-wait prints the approval id and exits.

```
mcharbor env data-root move [flags]
```

### Options

```
  -h, --help[=true|false]   help for move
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

* [mcharbor env data-root](mcharbor_env_data-root.md)	 - Data root: the host folder new stacks, apps and containers keep their data under
* [mcharbor env data-root move delete-now](mcharbor_env_data-root_move_delete-now.md)	 - Delete an old copy now instead of after the grace period
* [mcharbor env data-root move keep](mcharbor_env_data-root_move_keep.md)	 - Keep an old copy instead of letting it be deleted after the grace period
* [mcharbor env data-root move plan](mcharbor_env_data-root_move_plan.md)	 - Show what moving to <to-root> would do, without changing anything
* [mcharbor env data-root move start](mcharbor_env_data-root_move_start.md)	 - Start moving the environment's workload data to <to-root>
* [mcharbor env data-root move status](mcharbor_env_data-root_move_status.md)	 - List an environment's moves, or show one with each item's phase and countdown

