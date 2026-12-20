## mcharbor volume files

Browse, download, upload and delete files inside a volume

### Synopsis

Files inside a Docker volume, read through a short-lived helper container.
A target is <volume>[:<path>], the path relative to the volume root.

ls and get need volumes.browse in the environment; put and rm need volumes.write.
Symbolic links are listed but never followed. Downloads stop at 512 MiB.

```
mcharbor volume files [flags]
```

### Options

```
  -h, --help[=true|false]   help for files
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

* [mcharbor volume](mcharbor_volume.md)	 - Volumes in the selected environment
* [mcharbor volume files get](mcharbor_volume_files_get.md)	 - Download a file, or a folder as a tar (at most 512 MiB)
* [mcharbor volume files ls](mcharbor_volume_files_ls.md)	 - List one folder of a volume (at most 1,000 entries)
* [mcharbor volume files put](mcharbor_volume_files_put.md)	 - Upload local files into a folder of a volume (at most 512 MiB)
* [mcharbor volume files rm](mcharbor_volume_files_rm.md)	 - Delete a file, a link or a folder with everything in it (irreversible)

