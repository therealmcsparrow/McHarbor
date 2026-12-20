## mcharbor stack git

Redeploy a stack on push and set the vault secrets its repository may use

### Synopsis

A push redeploys only the stacks that opted in with --redeploy-on-push=true and whose
branch, compose file, env file or compose folder the push changed. --watch adds a glob
(repeatable); --clear-watch removes them. Needs gitops.manage and stacks.manage on the stack.
--allow-secret NAME (repeatable) sets the whole list of vault secrets the repository's compose
and env files may reference; a deploy from the repository that references any other is refused.
--clear-allowed-secrets empties it. Each newly allowed secret also needs secrets.use at its scope.
The stack must already be linked to a repository (stack writeback set).

```
mcharbor stack git <stack> [flags]
```

### Examples

```
  mcharbor stack git web --redeploy-on-push=true --watch 'shared/**'
  mcharbor stack git web --redeploy-on-push=false
  mcharbor stack git web --allow-secret DB_PASSWORD --allow-secret API_KEY
```

### Options

```
      --allow-secret stringArray             vault secret the repository's files may reference; sets the whole list (repeatable)
      --clear-allowed-secrets[=true|false]   allow no vault secret in the repository's files
      --clear-watch[=true|false]             remove the extra watched globs
  -h, --help[=true|false]                    help for git
      --redeploy-on-push string              true or false: redeploy this stack when a push changes its files
      --watch stringArray                    extra glob whose change redeploys the stack (repeatable)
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

