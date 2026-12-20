## mcharbor scan digest

Scheduled scan digests sent to notification channels

### Synopsis

A digest sends the latest scan findings to the chosen channels on a schedule: what is new since
the last digest, totals per severity and the images with the most findings. Reading needs scans.view;
set and delete need scans.digests.manage.

```
mcharbor scan digest [flags]
```

### Options

```
  -h, --help[=true|false]   help for digest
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

* [mcharbor scan](mcharbor_scan.md)	 - Vulnerability scans: list, SARIF export and scheduled digests
* [mcharbor scan digest delete](mcharbor_scan_digest_delete.md)	 - Delete a scan digest
* [mcharbor scan digest list](mcharbor_scan_digest_list.md)	 - The scan digests, their schedule and last result
* [mcharbor scan digest set](mcharbor_scan_digest_set.md)	 - Create a scan digest, or change one by id or name

