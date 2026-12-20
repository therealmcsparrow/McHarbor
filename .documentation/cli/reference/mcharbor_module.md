## mcharbor module

Modules the server booted

### Synopsis

The modules this McHarbor process booted, in boot order, with the values each one
provides, requires and uses when present. An edition built without a module does
not list it.

Requires the system.view permission.

```
mcharbor module [flags]
```

### Options

```
  -h, --help[=true|false]   help for module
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

* [mcharbor](mcharbor.md)	 - Operate McHarbor from a terminal or a CI job
* [mcharbor module dev](mcharbor_module_dev.md)	 - Author a host module locally: scaffold the backend and frontend skeleton
* [mcharbor module list](mcharbor_module_list.md)	 - Modules in boot order with their dependencies

