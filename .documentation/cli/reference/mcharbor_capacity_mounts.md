## mcharbor capacity mounts

Usage of every real filesystem mounted on a host

### Synopsis

One row per mounted filesystem, from the same reading the host disk alerts use.

Pseudo filesystems (tmpfs, overlay, squashfs) and network mounts are not listed, and a
bind mount of a disk already shown is listed once. An agent that predates per-mount
stats lists nothing here; the root figure stays in `mcharbor capacity list`.

Requires the host.view permission.

```
mcharbor capacity mounts [flags]
```

### Examples

```
  mcharbor capacity mounts --env prod
  mcharbor capacity mounts --env prod -o json
```

### Options

```
  -h, --help[=true|false]   help for mounts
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

* [mcharbor capacity](mcharbor_capacity.md)	 - Disk and storage headroom, and what can be reclaimed

