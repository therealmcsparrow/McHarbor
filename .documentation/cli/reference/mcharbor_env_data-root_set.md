## mcharbor env data-root set

Set an environment's data root (an empty path clears it)

### Synopsis

The path is validated on the host first. Failed checks stop the command; warnings are
printed and stop it too, until --acknowledge-warnings says you accept them. Existing
workloads keep their data where it is; --grace-hours bounds how long an old copy is kept.

```
mcharbor env data-root set <env-id> <path> [flags]
```

### Examples

```
  mcharbor env data-root set k3x9 /srv/mcharbor --grace-hours 48 --yes
  mcharbor env data-root set k3x9 /srv/mcharbor --acknowledge-warnings --yes
```

### Options

```
      --acknowledge-warnings[=true|false]   accept the validation's warnings and set the root anyway
      --grace-hours int                     hours to keep an old copy after a move, 0 to 720 (the stored value is kept when omitted)
  -h, --help[=true|false]                   help for set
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

* [mcharbor env data-root](mcharbor_env_data-root.md)	 - Data root: the host folder new stacks, apps and containers keep their data under

