## mcharbor settings notifications prefs set

Show or hide an item in your own bell

### Synopsis

Refused for an item the policy turned off for everyone or locked.

```
mcharbor settings notifications prefs set <item> [flags]
```

### Examples

```
  mcharbor settings notifications prefs set containers.started --off
```

### Options

```
  -h, --help[=true|false]   help for set
      --off[=true|false]    hide the item from your bell
      --on[=true|false]     show the item in your bell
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

* [mcharbor settings notifications prefs](mcharbor_settings_notifications_prefs.md)	 - Your own choices, where the policy allows them

