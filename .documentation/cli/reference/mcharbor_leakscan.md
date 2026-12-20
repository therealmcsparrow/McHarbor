## mcharbor leakscan

Find vault secret values pasted into compose files, env vars, logs and builds

### Synopsis

The leak scanner matches keyed fingerprints of every vault secret against stack
variables, compose files, container environments, container and build logs, and
(opt-in) stored logs. A finding names the secret and where it was seen; it never
carries the text around it.

Reading findings and runs requires leakscan.view in the environment and view on the
secret; starting a run and acknowledging a finding require leakscan.manage.

```
mcharbor leakscan [flags]
```

### Options

```
  -h, --help[=true|false]   help for leakscan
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
* [mcharbor leakscan ack](mcharbor_leakscan_ack.md)	 - Accept a finding, with the reason recorded in the audit log
* [mcharbor leakscan findings](mcharbor_leakscan_findings.md)	 - Findings you may see, newest sighting first
* [mcharbor leakscan run](mcharbor_leakscan_run.md)	 - Start a scan now; it runs in the background
* [mcharbor leakscan runs](mcharbor_leakscan_runs.md)	 - Recent scans: when, how much they read, what they found

