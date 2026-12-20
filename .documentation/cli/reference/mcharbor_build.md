## mcharbor build

Image builds from Git: list, run, history, logs, cancel, delete

### Synopsis

A build fetches a Git ref, builds it (its Dockerfile, or Railpack/Nixpacks) on a builder environment and
pushes the tags to a registry. Definitions are created in the UI under Builds;
these commands run and inspect them.

```
mcharbor build [flags]
```

### Options

```
  -h, --help[=true|false]   help for build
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
* [mcharbor build cancel](mcharbor_build_cancel.md)	 - Stop a running build (disruptive)
* [mcharbor build delete](mcharbor_build_delete.md)	 - Delete a build definition and its history
* [mcharbor build history](mcharbor_build_history.md)	 - The runs of a build, newest first
* [mcharbor build list](mcharbor_build_list.md)	 - The build definitions and their last outcome
* [mcharbor build logs](mcharbor_build_logs.md)	 - Print a run's build log
* [mcharbor build run](mcharbor_build_run.md)	 - Start a build now
* [mcharbor build set](mcharbor_build_set.md)	 - Change a build definition setting

