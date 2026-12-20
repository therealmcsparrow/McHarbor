## mcharbor sbom search

Which environments and containers run a package (optionally below a version)

### Synopsis

Matches package names case-insensitively as a substring. --below keeps only
versions that sort before the given one. An image with no running container is
listed with an empty CONTAINERS column; environments that could not be listed
are reported on stderr. Needs scans.view.

```
mcharbor sbom search <package> [flags]
```

### Examples

```
  mcharbor sbom search log4j-core --below 2.17.1
  mcharbor sbom search openssl -o json
```

### Options

```
      --below string        only versions that sort before this one
  -h, --help[=true|false]   help for search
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

* [mcharbor sbom](mcharbor_sbom.md)	 - Search the stored SBOMs across every environment you can read

