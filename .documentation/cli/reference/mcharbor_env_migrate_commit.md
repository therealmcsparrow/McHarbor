## mcharbor env migrate commit

Remove the source containers, then the source volumes

### Synopsis

containers removes the stopped source containers of everything that moved (no rollback afterwards);
confirm with --confirm <migration-id>. volumes removes the source volumes and needs the source
environment's name, with --confirm <name> or typed at the prompt.

```
mcharbor env migrate commit <migration-id> <containers|volumes> [flags]
```

### Options

```
  -h, --help[=true|false]   help for commit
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

* [mcharbor env migrate](mcharbor_env_migrate.md)	 - Move an environment's stacks, containers and data to another host

