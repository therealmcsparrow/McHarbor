## mcharbor config git set

Point configuration as code at a repository directory

### Synopsis

You become the source's owner: an unattended apply never holds more than you do.

```
mcharbor config git set [flags]
```

### Examples

```
  mcharbor config git set --repo d1abc --branch main --path mcharbor --enabled
  mcharbor config git set --repo d1abc --mode apply --interval 30 --enabled
```

### Options

```
      --branch string             the branch to read; the repository's own branch when empty
      --enabled[=true|false]      poll the repository
  -h, --help[=true|false]         help for set
      --interval int              minutes between polls (5-1440) (default 15)
      --mode string               propose (plan and wait for review) or apply (apply unattended) (default "propose")
      --path string               the folder inside the repository holding the YAML files
      --prune[=true|false]        delete resources the files do not mention
      --repo mcharbor git repos   the Git repository id (see mcharbor git repos)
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

