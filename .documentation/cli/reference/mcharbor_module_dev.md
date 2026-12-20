## mcharbor module dev

Author a host module locally: scaffold the backend and frontend skeleton

### Synopsis

module dev is the host module author's local toolchain. It talks to no server: there is no API key, no context and no permission key involved, and nothing it does is audited.

A host module is a feature compiled into McHarbor (src/backend/modules/<name>). To add a feature at runtime, without rebuilding the host, write a plugin instead (plugin dev new).

```
mcharbor module dev [flags]
```

### Options

```
  -h, --help[=true|false]   help for dev
      --repo string         McHarbor checkout to write into; found from the working directory when omitted ($MCHARBOR_REPO_ROOT)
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

* [mcharbor module](mcharbor_module.md)	 - Modules the server booted
* [mcharbor module dev new](mcharbor_module_dev_new.md)	 - Scaffold src/backend/modules/<name> and src/frontend/modules/<name>/module.ts

