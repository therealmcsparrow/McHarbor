## mcharbor import apply

Create the approved stacks (stopped) and registries with the review's choices

### Synopsis

Creates every approved item of the session, or only the ones named with --stack, using the
choices saved in the review: credential-looking values go to the vault, bind mounts point
at the original folder. Each stack is all or nothing. Nothing is started. Needs
stacks.manage on each target, secrets.manage and secrets.use for vault rows, and
registry.manage for registries. A Swarm or Kubernetes stack is recorded, not deployed, in the
plugin chosen in the review (PROVIDER in `import show`, with its cluster and namespace), and
needs that plugin's own import key instead of stacks.manage.

```
mcharbor import apply <session> [flags]
```

### Examples

```
  mcharbor import apply c9k2l
  mcharbor import apply c9k2l --stack web --stack db
```

### Options

```
  -h, --help[=true|false]   help for apply
      --stack strings       apply only this stack or registry (name or item id; repeatable)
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

* [mcharbor import](mcharbor_import.md)	 - Import stacks and registries from Portainer, Dockge or Arcane

