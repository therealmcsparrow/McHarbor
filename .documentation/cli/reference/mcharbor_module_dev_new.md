## mcharbor module dev new

Scaffold src/backend/modules/<name> and src/frontend/modules/<name>/module.ts

### Synopsis

Writes module.go, routes.go, handler.go, service.go, permissions.go and codes.go under src/backend/modules/<name>, and module.ts under src/frontend/modules/<name>. The module registers itself from init(), declares <name>.view and <name>.manage, and serves GET /api/<name> (underscores become hyphens in the path). Nothing is edited outside those two folders; the command prints the two generators to run next. The name is lowercase snake_case and becomes the Go package, the permission category and the frontend module id.

```
mcharbor module dev new <name> [flags]
```

### Examples

```
  mcharbor module dev new inventory
  mcharbor module dev new asset_tags --repo ~/src/mcharbor
```

### Options

```
  -h, --help[=true|false]   help for new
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
      --repo string             McHarbor checkout to write into; found from the working directory when omitted ($MCHARBOR_REPO_ROOT)
      --timeout duration        give up on a request after this long; 0 waits forever (default 1m0s)
      --url string              McHarbor URL, overriding the context ($MCHARBOR_URL)
      --yaml[=true|false]       shorthand for --output yaml
      --yes[=true|false]        skip the prompt for disruptive but reversible changes
```

### SEE ALSO

* [mcharbor module dev](mcharbor_module_dev.md)	 - Author a host module locally: scaffold the backend and frontend skeleton

