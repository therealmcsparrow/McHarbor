## mcharbor stack writeback

A stack's Git source and whether saved edits are committed back to it

### Synopsis

Links a stack to a Git repository registered in McHarbor. With --mode branch, a saved
Compose or env edit is committed to the branch; with pull_request it is pushed to a new
mcharbor/<stack>-<time> branch and a pull request is opened. Nothing is ever force-pushed.

```
mcharbor stack writeback [flags]
```

### Options

```
  -h, --help[=true|false]   help for writeback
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

* [mcharbor stack](mcharbor_stack.md)	 - Compose stacks in the selected environment
* [mcharbor stack writeback set](mcharbor_stack_writeback_set.md)	 - Link a stack to a repository, or change the link
* [mcharbor stack writeback show](mcharbor_stack_writeback_show.md)	 - Show a stack's Git source
* [mcharbor stack writeback unlink](mcharbor_stack_writeback_unlink.md)	 - Unlink a stack from Git (the repository is untouched)

