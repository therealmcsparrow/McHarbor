## mcharbor backup stack-git restore

Restore the stack configuration from a backup commit (irreversible)

### Synopsis

Plans the commit against the current stacks and prints the plan. --plan-only stops there.
Otherwise it applies the reviewed plan; the server re-plans and refuses if anything changed
since. It needs restore.run, and each step the stack's own permission. Stacks the backup
lacks are deleted only with --prune. Without --commit the branch tip is used.

```
mcharbor backup stack-git restore <plan-id> [flags]
```

### Examples

```
  mcharbor backup stack-git restore d4kq2 --commit 2f9c1ab --plan-only
  mcharbor backup stack-git restore d4kq2 --commit 2f9c1ab --confirm d4kq2
```

### Options

```
      --commit backup stack-git commits   backup commit to restore (see backup stack-git commits); the branch tip when empty
  -h, --help[=true|false]                 help for restore
      --plan-only[=true|false]            print the plan and change nothing
      --prune[=true|false]                delete stacks the backup does not contain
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

* [mcharbor backup stack-git](mcharbor_backup_stack-git.md)	 - Stack configuration backup to a Git repository

