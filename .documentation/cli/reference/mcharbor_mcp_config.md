## mcharbor mcp config

Print the command that adds McHarbor to Claude Code

### Synopsis

Prints the endpoint and a `claude mcp add` line for the current context. The API key
is never printed; replace <api-key> with a key that holds ai_assistant.mcp.

```
mcharbor mcp config [flags]
```

### Examples

```
  mcharbor mcp config
  mcharbor mcp config --url-only
```

### Options

```
  -h, --help[=true|false]       help for config
      --url-only[=true|false]   print only the endpoint URL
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

* [mcharbor mcp](mcharbor_mcp.md)	 - The MCP endpoint for outside AI agents: client config and status

