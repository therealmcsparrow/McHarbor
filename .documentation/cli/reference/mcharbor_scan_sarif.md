## mcharbor scan sarif

Download a scan as SARIF 2.1.0

### Synopsis

Writes the SARIF document of the scan to stdout, or to --out, for GitHub code scanning,
DefectDojo and other tools that read SARIF. Needs scans.view in the scan's environment.

```
mcharbor scan sarif <scan-id> [flags]
```

### Examples

```
  mcharbor scan sarif d4kq2 --out scan.sarif
```

### Options

```
  -h, --help[=true|false]   help for sarif
      --out string          write the document to this file instead of stdout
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

