## mcharbor config git apply

Plan a commit, confirm, then apply exactly that commit

### Synopsis

The plan names the commit it read; apply sends that commit and the plan's fingerprint,
so a push between the two is never applied unreviewed.

```
mcharbor config git apply [flags]
```

### Examples

```
  mcharbor config git apply --yes
  mcharbor config git apply --commit 3f2a9c1 --confirm config
```

### Options

```
      --accept-widening[=true|false]   apply steps that widen access (ABAC allow policies, weakened deny policies)
      --commit string                  apply this commit instead of the branch head
  -h, --help[=true|false]              help for apply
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

* [mcharbor config git](mcharbor_config_git.md)	 - Read configuration from a Git repository: show, set, plan, apply, remove

