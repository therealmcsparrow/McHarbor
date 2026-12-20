## mcharbor host service

Systemd services on a native agent host

### Synopsis

Lists and drives the .service units on the host of a native agent environment.
Name the host with --env, or pass --self for the machine McHarbor itself runs on
(a global grant of host_self.view or host_self.manage, which an environment-scoped
grant does not reach). stop and disable are refused on mcharbor-agent*, ssh/sshd,
systemd-*, dbus*, docker and containerd, by the server and again by the agent;
with --self mcharbor* units are protected as well, and restarting docker,
containerd or a mcharbor unit is queued because it takes McHarbor down with it.

```
mcharbor host service [flags]
```

### Options

```
  -h, --help[=true|false]   help for service
      --self[=true|false]   act on the machine McHarbor itself runs on instead of an environment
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

* [mcharbor host](mcharbor_host.md)	 - The host behind an environment: its systemd services, device nodes, OS updates and reboot
* [mcharbor host service cat](mcharbor_host_service_cat.md)	 - Print the effective unit (systemctl cat) and its McHarbor override
* [mcharbor host service daemon-reload](mcharbor_host_service_daemon-reload.md)	 - Run systemctl daemon-reload on the host
* [mcharbor host service disable](mcharbor_host_service_disable.md)	 - Disable a unit at boot
* [mcharbor host service edit](mcharbor_host_service_edit.md)	 - Replace the unit's drop-in override with a file, like systemctl edit
* [mcharbor host service enable](mcharbor_host_service_enable.md)	 - Enable a unit at boot
* [mcharbor host service list](mcharbor_host_service_list.md)	 - Every service unit with its state
* [mcharbor host service restart](mcharbor_host_service_restart.md)	 - Restart a unit; restarting the agent's own unit drops its connection until it reconnects
* [mcharbor host service revert](mcharbor_host_service_revert.md)	 - Delete the unit's McHarbor override and reload systemd (irreversible)
* [mcharbor host service start](mcharbor_host_service_start.md)	 - Start a unit
* [mcharbor host service stop](mcharbor_host_service_stop.md)	 - Stop a unit

