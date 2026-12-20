## mcharbor widgets

Downloadable dashboard widgets

```
mcharbor widgets [flags]
```

### Options

```
  -h, --help[=true|false]   help for widgets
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
* [mcharbor widgets catalog](mcharbor_widgets_catalog.md)	 - List catalog widgets with their signature and install state
* [mcharbor widgets install](mcharbor_widgets_install.md)	 - Download and install a catalog widget
* [mcharbor widgets remove](mcharbor_widgets_remove.md)	 - Uninstall a downloaded widget (irreversible)

