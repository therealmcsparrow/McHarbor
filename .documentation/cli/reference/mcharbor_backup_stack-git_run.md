## mcharbor backup stack-git run

Back up the stack configuration to Git now

### Synopsis

Commits only when the export differs from the branch tip; an unchanged run says so and pushes nothing.

```
mcharbor backup stack-git run <plan-id> [flags]
```

### Examples

```
  mcharbor backup stack-git run d4kq2
```

### Options

```
  -h, --help[=true|false]   help for run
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

