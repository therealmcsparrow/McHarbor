## mcharbor secrets reveal request

Ask a second person to approve revealing a two-person secret

### Synopsis

request queues the reveal for approval and prints the approval id. Revealing itself happens in
the browser, in a signed-in session with a step-up: an API key cannot reveal. Reveal within
15 minutes of the last approval.

```
mcharbor secrets reveal request <name> [flags]
```

### Examples

```
  mcharbor secrets reveal request DB_ROOT --reason "restore drill, ticket OPS-112"
```

### Options

```
  -h, --help[=true|false]   help for request
      --reason string       why you need the value (at least 10 characters)
      --scope string        narrow the name to one scope: global, environment or stack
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

* [mcharbor secrets reveal](mcharbor_secrets_reveal.md)	 - Ask for, or withdraw, a second person's approval to reveal a two-person secret

