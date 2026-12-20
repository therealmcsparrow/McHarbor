## mcharbor settings notifications

In-app notification items: the policy for everyone and your own preferences

### Synopsis

An item is an area and an action, written area.action (containers.started,
alerts.fired). The policy turns an item on or off for everyone and says whether
users may change it; it only means something while the item is on. Preferences are
your own choices and are refused for an item the policy turned off or locked.
Hidden items keep their history and return when turned on again.

```
mcharbor settings notifications [flags]
```

### Options

```
  -h, --help[=true|false]   help for notifications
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
* [mcharbor settings notifications policy](mcharbor_settings_notifications_policy.md)	 - The policy for everyone (settings.view / settings.manage)
* [mcharbor settings notifications prefs](mcharbor_settings_notifications_prefs.md)	 - Your own choices, where the policy allows them

