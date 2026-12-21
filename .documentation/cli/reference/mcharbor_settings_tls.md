## mcharbor settings tls

Read and replace the HTTPS certificate

### Synopsis

Reads the certificate McHarbor serves and replaces it through the same routes as Settings, TLS.
status and ca download need settings.view; upload, import and chain fix need settings.manage.

```
mcharbor settings tls [flags]
```

### Options

```
  -h, --help[=true|false]   help for tls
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

* [mcharbor settings](mcharbor_settings.md)	 - Read and change application settings by key, and read the security posture
* [mcharbor settings tls ca](mcharbor_settings_tls_ca.md)	 - McHarbor's local root certificate authority
* [mcharbor settings tls chain](mcharbor_settings_tls_chain.md)	 - The served certificate's chain
* [mcharbor settings tls import](mcharbor_settings_tls_import.md)	 - Convert a PFX, P12, DER or PEM file on the server, then install it
* [mcharbor settings tls status](mcharbor_settings_tls_status.md)	 - Show the served certificate, its chain state and expiry
* [mcharbor settings tls upload](mcharbor_settings_tls_upload.md)	 - Replace the certificate with PEM files

