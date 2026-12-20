## mcharbor import scan

Read a source into a new review session

### Synopsis

dockge and arcane find the tool's container on --env and read its stacks folders through
read-only helpers; --root reads a host folder directly (for a tool that is gone) and is
audited. portainer reads a Portainer 2.x API: the access token comes from stdin with
--token-stdin or a no-echo prompt, is used for this scan only and never stored.
portainer-backup uploads a backup file (at most 256 MiB): its password comes from stdin
with --password-stdin or a prompt, and an encrypted portainer.edb needs the content of
Portainer's secret key file through --secret-key-file.

```
mcharbor import scan <dockge|arcane|portainer|portainer-backup> [url|file] [flags]
```

### Examples

```
  mcharbor import scan dockge --env homelab
  mcharbor import scan arcane --env homelab --root /srv/projects --depth 2
  mcharbor import scan portainer https://portainer.lan:9443 --token-stdin < token.txt
  mcharbor import scan portainer-backup portainer-backup.tar.gz.encrypted --password-stdin < pw.txt
```

### Options

```
      --ca-file string                PEM file of the CA that signed Portainer's certificate
      --depth int                     Arcane only: how deep project folders sit below a root (1-5)
  -h, --help[=true|false]             help for scan
      --host-folder[=true|false]      read --root without looking for the tool's container
      --password-stdin[=true|false]   read the backup password from stdin
      --root strings                  host folder to read instead of the detected one (repeatable)
      --secret-key-file string        file holding Portainer's secret key, for an encrypted portainer.edb
      --token-stdin[=true|false]      read the Portainer access token from stdin
```

### Options inherited from parent commands

```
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

* [mcharbor import](mcharbor_import.md)	 - Import stacks and registries from Portainer, Dockge or Arcane

