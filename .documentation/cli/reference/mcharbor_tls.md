## mcharbor tls

Read and replace the HTTPS certificate

### Synopsis

Reads the certificate McHarbor serves and replaces it through the same routes as Settings, TLS.
status and ca download need settings.view; upload, import and chain fix need settings.manage.

```
mcharbor tls [flags]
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

* [mcharbor](mcharbor.md)	 - Operate McHarbor from a terminal or a CI job
* [mcharbor tls ca](mcharbor_tls_ca.md)	 - McHarbor's local root certificate authority
* [mcharbor tls chain](mcharbor_tls_chain.md)	 - The served certificate's chain
* [mcharbor tls import](mcharbor_tls_import.md)	 - Convert a PFX, P12, DER or PEM file on the server, then install it
* [mcharbor tls status](mcharbor_tls_status.md)	 - Show the served certificate, its chain state and expiry
* [mcharbor tls upload](mcharbor_tls_upload.md)	 - Replace the certificate with PEM files

