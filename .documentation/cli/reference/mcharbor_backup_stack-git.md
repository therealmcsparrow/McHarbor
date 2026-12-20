## mcharbor backup stack-git

Stack configuration backup to a Git repository

### Synopsis

A plan commits every stack's Compose file, variables (secrets as ${secret:NAME}
references) and settings to a repository folder, only when something changed. Plans are
created in the web UI under Settings, Configuration as code. A plan scoped to one environment shows
its environment id; an environment-scoped grant lists it through the context environment (--env).

```
mcharbor backup stack-git [flags]
```

### Options

```
  -h, --help[=true|false]   help for stack-git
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

* [mcharbor backup](mcharbor_backup.md)	 - Container backup plans, runs and restores
* [mcharbor backup stack-git commits](mcharbor_backup_stack-git_commits.md)	 - List the restore points (backup commits) of a plan
* [mcharbor backup stack-git list](mcharbor_backup_stack-git_list.md)	 - List stack Git backup plans
* [mcharbor backup stack-git restore](mcharbor_backup_stack-git_restore.md)	 - Restore the stack configuration from a backup commit (irreversible)
* [mcharbor backup stack-git run](mcharbor_backup_stack-git_run.md)	 - Back up the stack configuration to Git now
* [mcharbor backup stack-git runs](mcharbor_backup_stack-git_runs.md)	 - List a plan's recorded runs, newest first (at most 50)

