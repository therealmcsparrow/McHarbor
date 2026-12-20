## mcharbor scan digest set

Create a scan digest, or change one by id or name

### Synopsis

A name that matches no digest creates one: it needs --cron and at least one --channel (a channel id,
see `mcharbor settings channels`). An id or name that matches changes that digest, and only the flags
you pass; the others stay as they are. The schedule is five-field cron and may run at most every 15
minutes: hourly is `0 * * * *`, daily `0 8 * * *`, weekly `0 8 * * 1`. Without --environment the
digest covers every environment.

```
mcharbor scan digest set <id|name> [flags]
```

### Examples

```
  mcharbor scan digest set weekly --cron '0 8 * * 1' --channel c1 --severity high
  mcharbor scan digest set weekly --fixable-only --top-n 20
  mcharbor scan digest set weekly --enabled=false
```

### Options

```
      --channel strings                channel id to send to; repeat or comma-separate for several
      --cron string                    five-field cron; at most every 15 minutes
      --enabled[=true|false]           turn the digest on or off (default true)
      --environment strings            environment id to cover; repeat for several, leave out for all
      --fixable-only[=true|false]      count only findings that have a fixed version
  -h, --help[=true|false]              help for set
      --name string                    rename the digest
      --new[=true|false]               include what is new since the last digest (default true)
      --send-when-empty[=true|false]   send even when there is nothing to report
      --severity string                lowest severity that counts: critical, high, medium or low (default "high")
      --top-images[=true|false]        include the images with the most findings (default true)
      --top-n int                      images in the top list, 1 to 100 (default 10)
      --totals[=true|false]            include totals per severity (default true)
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

* [mcharbor scan digest](mcharbor_scan_digest.md)	 - Scheduled scan digests sent to notification channels

