## mcharbor settings notifications policy

The policy for everyone (settings.view / settings.manage)

```
mcharbor settings notifications policy [flags]
```

### Options

```
  -h, --help[=true|false]   help for policy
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

* [mcharbor settings notifications](mcharbor_settings_notifications.md)	 - In-app notification items: the policy for everyone and your own preferences
* [mcharbor settings notifications policy list](mcharbor_settings_notifications_policy_list.md)	 - List every item
* [mcharbor settings notifications policy set](mcharbor_settings_notifications_policy_set.md)	 - Turn an item on or off for everyone, and say whether users may change it

