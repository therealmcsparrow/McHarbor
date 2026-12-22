## mcharbor agent rotate-token

Give a connected agent a new token over its own connection

### Synopsis

McHarbor sends the agent a new token, and the old one stops working once the agent has
stored it. The token is never shown, and the agent stays connected. It needs an agent
of this release or newer; a container agent also needs a volume on its data directory.
Needs environments.manage.

```
mcharbor agent rotate-token <environment-id> [flags]
```

### Examples

```
  mcharbor agent rotate-token env_123
```

### Options

```
  -h, --help[=true|false]   help for rotate-token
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

* [mcharbor agent](mcharbor_agent.md)	 - Remote agents

