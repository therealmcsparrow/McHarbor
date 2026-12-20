## mcharbor image prune

Remove unused images, optionally only old or unlabelled ones (irreversible)

### Synopsis

Removes images no container uses. An image is kept when it is younger than --older-than days,
carries a --keep-label, or (with --dangling) has a tag. Nothing is forced: an image another image
still needs is reported and left in place. --dry-run lists what would be removed and changes nothing.

```
mcharbor image prune [flags]
```

### Examples

```
  mcharbor image prune --dry-run --older-than 30 --keep-label keep
  mcharbor image prune --older-than 30 --confirm unused-images
```

### Options

```
      --dangling[=true|false]    only images without a tag
      --dry-run[=true|false]     list the images that would be removed and remove nothing
  -h, --help[=true|false]        help for prune
      --keep-label stringArray   keep images carrying this label (key or key=value); repeatable
      --older-than int           only images created more than this many days ago; 0 means any age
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

