## mcharbor volume files get

Download a file, or a folder as a tar (at most 512 MiB)

```
mcharbor volume files get <volume>:<path> [flags]
```

### Examples

```
  mcharbor volume files get data:config/app.yml --env prod
  mcharbor volume files get data:config --output-file config.tar
  mcharbor volume files get data:app.yml --output-file - | less
```

### Options

```
      --force[=true|false]   overwrite a file that already exists
  -h, --help[=true|false]    help for get
      --output-file string   file to write; - writes to stdout; the server's file name when omitted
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

* [mcharbor volume files](mcharbor_volume_files.md)	 - Browse, download, upload and delete files inside a volume

