## mcharbor secrets source add

Add an external source

### Synopsis

add registers an external secret manager. Its login is a vault secret: name it with
--credentials (looked up among global secrets) or --credentials-id. Settings that are not
secret (address, mount, project) go in --set key=value; the server refuses a token or a
password there. --mode is copy (default: fetched once, kept sealed with the source), cache (kept for --ttl
seconds) or live (fetched on every deploy, never stored). Needs secrets.manage_global.

```
mcharbor secrets source add <name> [flags]
```

### Examples

```
  mcharbor secrets source add bao --provider vault --credentials BAO_TOKEN \
    --set address=https://bao.example.com --set mount=kv
  mcharbor secrets source add infisical --provider infisical --credentials INFISICAL_LOGIN --mode cache --ttl 600
```

### Options

```
      --credentials string      name of the global vault secret holding the source's login
      --credentials-id string   id of the vault secret holding the source's login
      --environment string      scope the source to one environment id; omitted means installation-wide
  -h, --help[=true|false]       help for add
      --mode string             copy, cache or live (default "copy")
      --provider string         provider type served by an installed secrets plugin (vault, infisical, ...)
      --set stringArray         a non-secret setting as key=value; repeatable
      --ttl int                 cache lifetime in seconds for --mode cache (10-86400, default 300)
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

* [mcharbor secrets source](mcharbor_secrets_source.md)	 - External secret managers the vault reads from

