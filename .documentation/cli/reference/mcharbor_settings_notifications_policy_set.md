## mcharbor settings notifications policy set

Turn an item on or off for everyone, and say whether users may change it

### Synopsis

Pass --on or --off, and --user-changeable or --locked. --user-changeable and --locked
are ignored while the item is off. A flag you leave out keeps the item's current value.

```
mcharbor settings notifications policy set <item> [flags]
```

### Examples

```
  mcharbor settings notifications policy set containers.deleted --off
  mcharbor settings notifications policy set alerts.fired --on --locked
```

### Options

```
  -h, --help[=true|false]              help for set
      --locked[=true|false]            keep the item on for everyone, whatever a user chose
      --off[=true|false]               hide the item for everyone
      --on[=true|false]                show the item in everyone's bell
      --user-changeable[=true|false]   let each user hide the item for themselves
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

* [mcharbor settings notifications policy](mcharbor_settings_notifications_policy.md)	 - The policy for everyone (settings.view / settings.manage)

