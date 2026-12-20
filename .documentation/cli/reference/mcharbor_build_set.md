## mcharbor build set

Change a build definition setting

### Synopsis

--redeploy-stacks=true makes a successful, pushed build pull and recreate every managed stack
whose compose file names the destination repository, for each stack the definition's creator
may manage (stacks.manage). --redeploy-stacks=false turns it off.
--platforms replaces the target platforms with a comma list. Two or more build one manifest list
with docker buildx, need push on, and need a local-socket builder or an agent at 2026.12.01 or
newer with docker buildx; the server refuses otherwise and names why. --platforms "" clears them.
--builder dockerfile|railpack|nixpacks picks how the image is built: railpack and nixpacks detect the
language and need no Dockerfile. Railpack builds one platform, must push, needs a local-socket builder and
--plan-network=true (it downloads its tooling while planning; planning runs repository files in an
isolated helper container, so use a dedicated builder). The server names why it refuses a change.

```
mcharbor build set <definition-id> [flags]
```

### Examples

```
  mcharbor build set d4kq2 --redeploy-stacks=true
  mcharbor build set d4kq2 --platforms linux/amd64,linux/arm64
  mcharbor build set d4kq2 --builder railpack --plan-network=true
```

### Options

```
      --builder string                 how the image is built: dockerfile, railpack or nixpacks
  -h, --help[=true|false]              help for set
      --plan-network[=true|false]      let the Railpack or Nixpacks planning container reach the network (Railpack needs it)
      --platforms strings              target platforms as a comma list, e.g. linux/amd64,linux/arm64
      --redeploy-stacks[=true|false]   redeploy the stacks that use the pushed image after a successful build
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

* [mcharbor build](mcharbor_build.md)	 - Image builds from Git: list, run, history, logs, cancel, delete

