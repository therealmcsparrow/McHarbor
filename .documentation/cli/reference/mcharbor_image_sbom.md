## mcharbor image sbom

Download an image's SBOM (CycloneDX or SPDX JSON)

### Synopsis

Writes the stored software bill of materials of the image to stdout, or to --out.
--generate asks an installed scanner to produce it first, replacing any stored
document of the same image and format. SPDX needs a scanner that emits it (Trivy).

```
mcharbor image sbom <ref|id> [flags]
```

### Examples

```
  mcharbor image sbom nginx:1.27 --format cyclonedx --generate > nginx.cdx.json
  mcharbor image sbom nginx:1.27 --format spdx --env prod --out nginx.spdx.json
```

### Options

```
      --format string           cyclonedx or spdx (default "cyclonedx")
      --generate[=true|false]   generate (or regenerate) the SBOM before downloading it; needs scans.manage
  -h, --help[=true|false]       help for sbom
      --out string              write the document to this file instead of stdout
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

* [mcharbor image](mcharbor_image.md)	 - Images in the selected environment

