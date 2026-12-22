## mcharbor mcp

The MCP endpoint for outside AI agents: client config and status

### Synopsis

McHarbor serves its AI tools over the Model Context Protocol at /api/mcp to API keys
holding ai_assistant.mcp. Reads run at once; a tool that changes something is held
until a person approves it under Settings, AI, MCP server.

Approving, denying and listing held actions, and switching the endpoint on or off, are
refused to every API key so an agent cannot approve its own actions. The CLI signs in
with an API key (login --device mints one too), so those steps are done in the browser.

```
mcharbor mcp [flags]
```

### Options

```
  -h, --help[=true|false]   help for mcp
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
* [mcharbor mcp config](mcharbor_mcp_config.md)	 - Print the command that adds McHarbor to Claude Code
* [mcharbor mcp proxy](mcharbor_mcp_proxy.md)	 - Serve a local signing proxy to /api/mcp for MCP clients with a signed key
* [mcharbor mcp status](mcharbor_mcp_status.md)	 - Whether the MCP endpoint is switched on

