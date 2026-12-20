## mcharbor import

Import stacks and registries from Portainer, Dockge or Arcane

### Synopsis

Moves stacks from another tool into McHarbor in three steps: scan reads the source into a
review session that expires after 24 hours, show lists every stack with its findings, and
apply creates the stacks (stopped) and registries with every credential in the vault.
Nothing is started; deploy each stack with `mcharbor stack up`. Change a review
choice (target environment, name, mounts, vault rows) in the web UI under Stacks → Import.
Every command needs imports.manage. A Dockge or Arcane session belongs to the environment it
was read from: pass that --env to list, show, apply or discard it. A Portainer session belongs
to no environment and needs the global grant.

```
mcharbor import [flags]
```

### Options

```
  -h, --help[=true|false]   help for import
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
* [mcharbor import apply](mcharbor_import_apply.md)	 - Create the approved stacks (stopped) and registries with the review's choices
* [mcharbor import discard](mcharbor_import_discard.md)	 - Discard a session and purge its staged files and credentials (irreversible)
* [mcharbor import list](mcharbor_import_list.md)	 - List import sessions
* [mcharbor import scan](mcharbor_import_scan.md)	 - Read a source into a new review session
* [mcharbor import show](mcharbor_import_show.md)	 - List a session's stacks and registries with their state

