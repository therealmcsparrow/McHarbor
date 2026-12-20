## mcharbor tui

Browse and operate the current environment's containers on one screen

### Synopsis

tui opens a full-screen container list for the environment the context selects, refreshed while it is open. j/k move, / filters, s starts, t stops, r restarts and d removes.

The confirmation rules are the ones the commands document, not softer ones: a stop or a restart asks y/N, and a remove makes you type the container's name back, because being in front of the screen is not a reason to make an irreversible change one keystroke away. --yes and --confirm behave here exactly as they do elsewhere, which means --yes still does not cover a remove.

It needs a terminal, and containers.view plus the permission each action needs.

```
mcharbor tui [flags]
```

### Options

```
  -h, --help[=true|false]   help for tui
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

