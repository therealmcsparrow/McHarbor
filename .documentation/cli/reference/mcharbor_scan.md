## mcharbor scan

Vulnerability scans: list, SARIF export and scheduled digests

### Synopsis

Lists the scans of the selected environment, newest first. --fixable keeps scans that have a
finding with a fixed version and counts only those findings; --fixable=false keeps the ones with
findings that have no fix.

```
mcharbor scan [flags]
```

### Examples

```
  mcharbor scan --fixable
  mcharbor scan --status completed --search nginx
  mcharbor scan sarif d4kq2 --out scan.sarif
```

### Options

```
      --fixable[=true|false]   keep only findings with a fixed version (--fixable=false: only those without)
  -h, --help[=true|false]      help for scan
      --search string          substring of the image reference or scanner
      --status string          pending, running, completed or failed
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
* [mcharbor scan digest](mcharbor_scan_digest.md)	 - Scheduled scan digests sent to notification channels
* [mcharbor scan sarif](mcharbor_scan_sarif.md)	 - Download a scan as SARIF 2.1.0

