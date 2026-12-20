## mcharbor config git

Read configuration from a Git repository: show, set, plan, apply, remove

### Synopsis

The Git source is one directory of a repository registered under Git repositories.
The server polls it; in propose mode a new commit is planned and left for review, in
apply mode it is applied as the user who saved the source, unless the plan is invalid,
widens access, or that user no longer holds config_sync.manage.

```
mcharbor config git [flags]
```

### Options

```
  -h, --help[=true|false]   help for git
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

* [mcharbor config](mcharbor_config.md)	 - Configuration as code: export to YAML, plan an import, apply it
* [mcharbor config git apply](mcharbor_config_git_apply.md)	 - Plan a commit, confirm, then apply exactly that commit
* [mcharbor config git plan](mcharbor_config_git_plan.md)	 - Plan the branch head (or --commit) against the current configuration
* [mcharbor config git remove](mcharbor_config_git_remove.md)	 - Stop reading configuration from Git; nothing applied is undone
* [mcharbor config git set](mcharbor_config_git_set.md)	 - Point configuration as code at a repository directory
* [mcharbor config git show](mcharbor_config_git_show.md)	 - Show the Git source and what the watcher last saw

