## mcharbor app install

Install an app from the catalog as a stack in the current environment

```
mcharbor app install <slug> [flags]
```

### Options

```
      --env-var stringArray             KEY=VALUE for the app's environment; repeatable
  -h, --help[=true|false]               help for install
      --name string                     stack name; the catalog default when omitted
      --secret-file-mode[=true|false]   deliver ${secret:NAME} values as files under /run/secrets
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

* [mcharbor app](mcharbor_app.md)	 - The Docker app catalog

