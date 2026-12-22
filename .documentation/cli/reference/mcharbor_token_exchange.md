## mcharbor token exchange

Trade the current API key, or a CI job's OIDC token, for a short-lived key and print it

### Synopsis

exchange calls the server with the key in MCHARBOR_API_KEY (or the current context) and prints a new key that expires after --ttl (15 minutes by default, 60 at most). It can do no more than the key that minted it: --scope, --role, --env-scope and --allow-cidr only narrow it, and anything left out is inherited. Revoking or rotating the parent key ends it at once, and it cannot be exchanged again.

A parent that requires signed requests (MCHARBOR_SIGNING_SECRET set) mints a child with a signing secret of its own; --signing-secret-file writes it to a new file readable only by you, and is required in that case.

In CI: export MCHARBOR_API_KEY="$(mcharbor token exchange --ttl 15m --scope stacks.manage)"

With --oidc-token-file or --oidc-from-env github|gitlab it needs no key at all: it sends the CI system's OIDC token to POST /api/auth/workload/exchange, and a workload identity trust policy on the server decides what the key may do (Settings, API keys, Workload identity). --ttl then shortens the policy's lifetime; the narrowing flags do not apply.

```
mcharbor token exchange [flags]
```

### Options

```
      --allow-cidr stringArray       only accept the key from this address or CIDR, inside the parent's list; repeat for more
      --audience string              audience to request from GitHub Actions; defaults to the server address (scheme and host of MCHARBOR_URL), which is a new trust policy's default
      --env-scope stringArray        fence the key to this environment id; repeat for more
  -h, --help[=true|false]            help for exchange
      --name string                  name of the new key; defaults to the parent's name
      --oidc-from-env string         fetch the OIDC token from the CI job: github (needs permissions: id-token: write) or gitlab (reads MCHARBOR_ID_TOKEN from id_tokens)
      --oidc-token-file string       exchange the OIDC token in this file instead of an API key
      --policy string                trust policy id or name, when several policies accept the token
      --role stringArray             keep only this role id of the parent's; repeat for more
      --scope stringArray            keep only this permission, which the parent must hold; repeat for more
      --signing-secret-file string   write the child's signing secret to this new file (mode 0600); required when the parent signs its requests
      --ttl duration                 lifetime in whole minutes, 1m to 60m (default 15m0s)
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

* [mcharbor token](mcharbor_token.md)	 - Short-lived API keys for CI jobs

