## mcharbor env data-root

Data root: the host folder new stacks, apps and containers keep their data under

```
mcharbor env data-root [flags]
```

### Options

```
  -h, --help[=true|false]   help for data-root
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

* [mcharbor env](mcharbor_env.md)	 - Environments: the Docker hosts McHarbor manages
* [mcharbor env data-root get](mcharbor_env_data-root_get.md)	 - Show an environment's data root
* [mcharbor env data-root move](mcharbor_env_data-root_move.md)	 - Plan, start and follow moving an environment's workload data to another data root
* [mcharbor env data-root set](mcharbor_env_data-root_set.md)	 - Set an environment's data root (an empty path clears it)
* [mcharbor env data-root validate](mcharbor_env_data-root_validate.md)	 - Check a candidate data root on the environment's host without storing it

