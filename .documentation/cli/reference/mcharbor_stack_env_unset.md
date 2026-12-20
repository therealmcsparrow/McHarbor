## mcharbor stack env unset

Remove one or more environment variables from a stack

### Synopsis

Remove variables from a stack. The value is deleted from McHarbor and cannot be read back, so
this asks for confirmation (--yes to skip). Like set, it rewrites the stack's variables as a
whole and takes effect on the next deploy. Needs stacks.manage.

```
mcharbor stack env unset <name> KEY... [flags]
```

### Options

```
  -h, --help[=true|false]   help for unset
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

* [mcharbor stack env](mcharbor_stack_env.md)	 - Show a stack's environment variables, or change them with set and unset

