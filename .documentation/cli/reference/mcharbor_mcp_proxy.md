## mcharbor mcp proxy

Serve a local signing proxy to /api/mcp for MCP clients with a signed key

### Synopsis

proxy listens on a loopback address and forwards /api/mcp to the server, adding the API key
and an HMAC signature to every request with MCHARBOR_SIGNING_SECRET. Point the MCP client at
the proxy with no Authorization header: claude mcp add --transport http mcharbor http://127.0.0.1:8765/api/mcp

Any process on this machine that can reach the port acts with the key, exactly as one that can
read the two environment variables could, so it only listens on loopback.

```
mcharbor mcp proxy [flags]
```

### Options

```
  -h, --help[=true|false]   help for proxy
      --listen string       loopback address and port to listen on (default "127.0.0.1:8765")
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

