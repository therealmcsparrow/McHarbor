## mcharbor container to-compose

Convert running containers to a Compose project, optionally adopting them as a stack

### Synopsis

Prints one Compose file for the named containers, with shared networks and named
volumes declared once, and lists on stderr everything Compose could not express.
Credential-looking environment values never appear in the file: they become
${NAME} references and are stored as the stack's environment on --adopt.

--adopt creates the stack and recreates the containers under it. The originals are
renamed and stopped first and put back if the stack fails to start; volumes are
never removed. --dry-run only saves the stack and its file and leaves the
containers running as they are.

```
mcharbor container to-compose <id|name>... [flags]
```

### Examples

```
  mcharbor container to-compose web db > docker-compose.yml
  mcharbor container to-compose web db --adopt --stack-name shop --dry-run
  mcharbor container to-compose web db --adopt --stack-name shop --confirm shop
```

### Options

```
      --adopt[=true|false]     create a stack from the containers and recreate them under it
      --dry-run[=true|false]   with --adopt, save the stack and its file without touching the containers
  -h, --help[=true|false]      help for to-compose
      --stack-name string      name of the stack to create (lowercase letters, digits, - and _)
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

* [mcharbor container](mcharbor_container.md)	 - Containers in the selected environment

