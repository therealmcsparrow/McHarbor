## mcharbor config

Configuration as code: export to YAML, plan an import, apply it

### Synopsis

Exports update policies, alert rules, stacks, custom roles and environments (connection
redacted) as YAML documents, one per resource. An import is planned first: every
create, change and delete is listed with its field diff, and resources the files do
not mention are reported as unmanaged. They are deleted only with --prune. Secrets are
never exported; a secret field holds a ${secret:NAME} reference to the vault.

```
mcharbor config [flags]
```

### Options

```
  -h, --help[=true|false]   help for config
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
* [mcharbor config apply](mcharbor_config_apply.md)	 - Plan, confirm, then apply the files (deletes only with --prune)
* [mcharbor config export](mcharbor_config_export.md)	 - Write the configuration as YAML (stdout, a file, or a folder per kind)
* [mcharbor config git](mcharbor_config_git.md)	 - Read configuration from a Git repository: show, set, plan, apply, remove
* [mcharbor config plan](mcharbor_config_plan.md)	 - Show what importing the files would create, change and delete
* [mcharbor config runs](mcharbor_config_runs.md)	 - List the recorded configuration applies, newest first

