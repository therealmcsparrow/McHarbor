## mcharbor image

Images in the selected environment

```
mcharbor image [flags]
```

### Options

```
  -h, --help[=true|false]   help for image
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
* [mcharbor image cleanup-schedule](mcharbor_image_cleanup-schedule.md)	 - The scheduled cleanup of unused images in the selected environment
* [mcharbor image get](mcharbor_image_get.md)	 - Show one image
* [mcharbor image list](mcharbor_image_list.md)	 - List images
* [mcharbor image prune](mcharbor_image_prune.md)	 - Remove unused images, optionally only old or unlabelled ones (irreversible)
* [mcharbor image pull](mcharbor_image_pull.md)	 - Pull an image, such as nginx:1.27
* [mcharbor image remove](mcharbor_image_remove.md)	 - Remove an image (irreversible)
* [mcharbor image sbom](mcharbor_image_sbom.md)	 - Download an image's SBOM (CycloneDX or SPDX JSON)

