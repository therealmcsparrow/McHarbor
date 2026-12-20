## mcharbor stack writeback set

Link a stack to a repository, or change the link

### Synopsis

--repo is the McHarbor repository id (`mcharbor` lists them under git). --mode is off,
branch or pull_request. --env-path, when given, receives the stack's variables except
those that look like credentials.

```
mcharbor stack writeback set <stack> [flags]
```

### Examples

```
  mcharbor stack writeback set web --repo d4kq2 --branch main --compose-path deploy/compose.yml --mode branch
```

### Options

```
      --branch string         branch the stack's files live on (default "main")
      --compose-path string   compose file path inside the repository (default "docker-compose.yml")
      --env-path string       optional env file path inside the repository
  -h, --help[=true|false]     help for set
      --mode string           off, branch or pull_request (default "off")
      --repo string           McHarbor repository id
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

* [mcharbor stack writeback](mcharbor_stack_writeback.md)	 - A stack's Git source and whether saved edits are committed back to it

