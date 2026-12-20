## mcharbor container updates set

Change a policy's hold time, vulnerability gate, strategy or rollback

### Synopsis

Sends only the flags you pass. --min-age is the hours a new image is held after
McHarbor first sees it (0 to 720); --scan-gate is off, no_new_critical or
no_new_high. A failed scan holds the update back as well. --rollback on keeps the
old container until the new one reports healthy (or, with no healthcheck, stays
running for --settle seconds) within --health-timeout seconds, and restores it if not.

```
mcharbor container updates set <policy-id> [flags]
```

### Examples

```
  mcharbor container updates set d4kq2 --min-age 24 --scan-gate no_new_critical
  mcharbor container updates set d4kq2 --rollback on --health-timeout 300 --settle 60
```

### Options

```
      --health-timeout int   seconds the new container has to report healthy (10 to 900)
  -h, --help[=true|false]    help for set
      --min-age int          hours a new image is held before it is applied (0 to 720)
      --rollback string      on or off: restore the old container when the new one fails its health check
      --scan-gate string     off, no_new_critical or no_new_high
      --settle int           seconds a container without a healthcheck must stay running (1 to 600)
      --strategy string      latest or digest follow new builds of the tag; semver also moves to the newest tag of the same major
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

* [mcharbor container updates](mcharbor_container_updates.md)	 - Image update policies: list, run, safety gates, history, override

