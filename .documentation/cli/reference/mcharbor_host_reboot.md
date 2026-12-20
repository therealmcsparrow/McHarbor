## mcharbor host reboot

Reboot a host after OS updates: status, inventory, schedule, cancel

### Synopsis

Drives the reboot of an environment's host through the same routes as the host's
Updates tab. Name the host with --env, or pass --self for the machine McHarbor
itself runs on (a global grant, which an environment-scoped grant does not reach).

Known limits. Kubernetes is detection only: McHarbor has no cordon or drain hook,
so the reboot is refused unless you pass --drained to say the node is drained.
A Swarm worker cannot pause itself and is refused unless --drained is given.
Guests McHarbor shuts down are not restarted by McHarbor after the reboot; the
owning plugin's autostart decides.

```
mcharbor host reboot [flags]
```

### Options

```
  -h, --help[=true|false]   help for reboot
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
* [mcharbor host reboot cancel](mcharbor_host_reboot_cancel.md)	 - Cancel a reboot that is still only scheduled
* [mcharbor host reboot inventory](mcharbor_host_reboot_inventory.md)	 - What a reboot would stop on the host, as far as McHarbor can see
* [mcharbor host reboot schedule](mcharbor_host_reboot_schedule.md)	 - Reboot the host now, or at a given time (disruptive)
* [mcharbor host reboot status](mcharbor_host_reboot_status.md)	 - The host's reboot row, if any, and why a new one cannot be scheduled

