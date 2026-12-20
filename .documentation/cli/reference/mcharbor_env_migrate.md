## mcharbor env migrate

Move an environment's stacks, containers and data to another host

### Synopsis

plan is a dry run that changes nothing; start runs it stack by stack with verification and
automatic rollback; the source is untouched until commit. Every command needs
environments.migrate at both environments, and each item its own key (stacks.manage,
containers.manage, or secrets.manage and secrets.use at the target for a secret copy).
Retire the old environment afterwards with the environment merge in the web UI.

```
mcharbor env migrate [flags]
```

### Options

```
  -h, --help[=true|false]   help for migrate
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
* [mcharbor env migrate cancel](mcharbor_env_migrate_cancel.md)	 - Cancel a migration and roll back everything it moved
* [mcharbor env migrate commit](mcharbor_env_migrate_commit.md)	 - Remove the source containers, then the source volumes
* [mcharbor env migrate pause](mcharbor_env_migrate_pause.md)	 - Pause a running migration after the stack group in flight
* [mcharbor env migrate plan](mcharbor_env_migrate_plan.md)	 - Plan a migration without changing anything
* [mcharbor env migrate resume](mcharbor_env_migrate_resume.md)	 - Resume a paused migration
* [mcharbor env migrate rollback](mcharbor_env_migrate_rollback.md)	 - Roll one moved stack or container back to the source
* [mcharbor env migrate start](mcharbor_env_migrate_start.md)	 - Start a planned migration (stops each stack for its copy)
* [mcharbor env migrate status](mcharbor_env_migrate_status.md)	 - List migrations, or show one with each item's progress and verification

