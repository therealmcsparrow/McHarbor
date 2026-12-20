## mcharbor stack

Compose stacks in the selected environment

```
mcharbor stack [flags]
```

### Options

```
  -h, --help[=true|false]   help for stack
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
* [mcharbor stack autoscale](mcharbor_stack_autoscale.md)	 - Keep a service's replica count between a minimum and a maximum by load
* [mcharbor stack cancel-deploy](mcharbor_stack_cancel-deploy.md)	 - Cancel a running deploy of a stack (the newest running one when no id is given); compose is stopped where it is
* [mcharbor stack compose](mcharbor_stack_compose.md)	 - Print a stack's compose file
* [mcharbor stack down](mcharbor_stack_down.md)	 - Stop and remove a stack's containers; the stack definition stays
* [mcharbor stack env](mcharbor_stack_env.md)	 - Show a stack's environment variables, or change them with set and unset
* [mcharbor stack get](mcharbor_stack_get.md)	 - Show one stack
* [mcharbor stack git](mcharbor_stack_git.md)	 - Redeploy a stack on push and set the vault secrets its repository may use
* [mcharbor stack hooks](mcharbor_stack_hooks.md)	 - Workflows a stack runs before and after it deploys
* [mcharbor stack list](mcharbor_stack_list.md)	 - List stacks
* [mcharbor stack pr](mcharbor_stack_pr.md)	 - Work with a stack's open pull request
* [mcharbor stack push](mcharbor_stack_push.md)	 - Commit a stack's saved compose and env to its Git source
* [mcharbor stack remove](mcharbor_stack_remove.md)	 - Delete a stack from McHarbor (irreversible)
* [mcharbor stack restart](mcharbor_stack_restart.md)	 - Restart a stack's containers
* [mcharbor stack sleep](mcharbor_stack_sleep.md)	 - Stop a stack after a time without requests and start it again on the next one
* [mcharbor stack stop](mcharbor_stack_stop.md)	 - Stop a stack's containers, keeping them
* [mcharbor stack up](mcharbor_stack_up.md)	 - Deploy a stack: create and start its services
* [mcharbor stack writeback](mcharbor_stack_writeback.md)	 - A stack's Git source and whether saved edits are committed back to it

