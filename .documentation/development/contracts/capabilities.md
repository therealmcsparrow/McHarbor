# Capability Declarations

A **capability** is a fact a plugin states in `plugin.yaml` so the host can find it without
knowing the plugin's slug. The host never names a plugin
([host-plugin-boundary](../../../.claude/rules/host-plugin-boundary.md)). When a host page needs
something only a plugin can supply, such as the page a VM links to or the route an LDAP sign-in
posts to, it asks the capability registry which loaded plugin declares it.

Capabilities are **manifest-only**. There is no Go interface to implement and no `.so` symbol,
so adding or changing one never changes a plugin's ABI. The loader reads them from
`<install dir>/plugin.yaml` after the plugin finishes loading. The host-only package
`src/backend/core/plugincaps` validates and holds them, and no plugin links that package.

## Declaring one

```yaml
contributes:
  capabilities:
    - kind: runbook-provider
      domain: vm
    - kind: lifecycle-subject
      subject_type: vm
      page: "/plugins/addon-kvm"
  routes:
    # …
```

Each entry has a `kind` and the fields that kind uses. Any other field is refused. A `runbook-provider` may also carry `i18n_ns`, `targets` and `steps` (see [Runbook providers](#runbook-providers)).

## Kinds

| `kind` | Fields (all required) | Keyed by | Host consumer |
|---|---|---|---|
| `runbook-provider` | `domain`; optional `i18n_ns`, `targets`, `steps` | `domain` | Runbook catalog (`modules/runbooks`). The plugin declares the steps and selector lists of its domain (`vm`, `ct`, `compute`, `swarm`, `k8s` today) and serves the routes they call. |
| `backup-row-actions` | `source_kind`, `pages` {`open`, `restore`, `edit_plan`}, `routes` {`delete_run`, `delete_plan`}, `permissions` {`view`, `manage`, `delete`, `restore`} | `source_kind` | Row actions on Backups → Runs and Backups → Schedules for rows whose `sourceKind` matches and whose `sourceSlug` is the declaring plugin. |
| `estate-source` | `metric`, `path`, `environment_field` (unless `env_scoped`); optional card fields `label_key` + `i18n_ns`, `icon`, `env_scoped`, `running_field` + `running_values`, `link` | `metric` | Dashboard estate summary and environment cards. `vms` is the only metric the dashboard reads. It counts the items `GET path` returns, and the distinct values of `environment_field`. A source with `label_key` also adds a tile to each environment card (see below). |
| `lifecycle-subject` | `subject_type`, `page` | `subject_type` | Link target for lifecycle events of that subject type. |
| `document-export` | `formats`, `permission`, `generate_path`, `export_path` | — | Runbook export offers PDF and DOCX while a plugin declaring both formats is loaded and the caller holds `permission`. `generate_path` is the `POST` route that renders a report and `export_path` the `GET` route that downloads it (`{id}` is the report id); each must be a route the manifest declares. |
| `login-endpoint` | `provider_type`, `path` | `provider_type` | The sign-in form posts a directory provider's credentials to `path`. |
| `picker-source` | `target` | `target` | The workflow editor's `plugin-select` field. Exposes one of the plugin's own runbook-provider `targets[]` lists as a picker (see [Picker sources](#picker-sources)). |
| `workflow-node-alias` | `alias`, and exactly one of `node` or `channel_type` | `alias` | The workflow executor, the trigger-binding scan and the canvas. Resolves a bare action a saved canvas still carries to `plugin:<slug>:<node>`, or to the host's `send-communication` node on the plugin's own channel type (see [Workflow node aliases](#workflow-node-aliases)). |
| `email-channel` | `channel_type` | `channel_type` | The workflow `send-email` node's server field, its default-channel resolution, and `supportsEmail` on `GET /api/communication-channels/adapters` (the security email picker). Says the plugin's channel type delivers addressed email (see [Email channels](#email-channels)). |
| `console-subject` | `subject_type`, `consoles`, `permission` | `subject_type` | The host console gateway (`modules/compute_console`). Names a guest kind, the console kinds the agent may open for it (`vnc`, `spice`, `serial`, `tty`, `exec`) and the gate key, which must be in the plugin's `adds_permissions`. See [Console subjects](#console-subjects). |
| `agent-rpc` | `send`, optional `observe` | — | The agent bridge (`core/agentrpc`). Narrows the host's ceiling to the message types the plugin may send and the unsolicited frames it may observe. See [Agent RPC](./agent-rpc/README.md). |
| `reboot-drain` | `subject_type`, `routes` {`running`, `stop`} | `subject_type` | The host reboot (`modules/system`). Two plugin routes that list and stop running guests. See [Reboot drain](./reboot-drain/README.md). |
| `approval-source` | `subject_type`, `routes` {`pending`, `decided`} | `subject_type` | The approvals queue (`modules/approvals`). Two plugin routes through which the plugin's own proposed actions appear in the queue and it is told each verdict. See [Approval source](#approval-source). |
| `secret-source` | `provider_type`, `i18n_ns`, `label_key`, `routes` {`get`, `test`} | `provider_type` | External secret references (`core/secrets` resolver, `modules/secrets`). Two plugin `POST` routes gated on `secrets.use` through which the host fetches a value for `${secret:ext://...}` and tests a source's login. See [Secret source](#secret-source). |
| `hostname-provider` | `routes` {`request`, `status`, `release`} | none | Status pages (`modules/statuspages`). Three plugin routes that publish a public hostname proxied to McHarbor, report its provisioning state and give it back. See [Hostname provider](#hostname-provider). |
| `service-link-source` | `path`, `label_key`, `i18n_ns` | `path` | The launcher surfaces (`useLinkedContainers`, the Ctrl+K Apps group, the My apps widget, `mcharbor links list`). One plugin `GET` route, called with `?env=`, that returns `[{name, url, containerId?, environmentId?}]`. See [Service link source](#service-link-source). |
| `ingress-metrics` | `routes` {`metrics`, `upstream`} | none | Compose autoscaling (`modules/autoscaler`) and scale-to-zero (`modules/stacksleep`). A `GET` of the proxy's request counters per hostname and a `POST` that puts the replicas of one compose service behind a single upstream name. See [Ingress metrics](#ingress-metrics). |
| `ingress-sleep` | `routes` {`sleep`} | none | Scale-to-zero (`modules/stacksleep`). A `POST` that parks every route of one compose project behind the host's wake handler, or gives them back. See [Ingress sleep](#ingress-sleep). |
| `hook-subscriber` | `events` | — (one per plugin) | The host event bus (`core/pluginhooks`). Lists the bus events the plugin's `SubscribeHooks` may subscribe to; each arrives as JSON. See [Hook subscriber](#hook-subscriber). |
| `data-root-participant` | `mode`, `i18n_ns`, `label_key`, `routes` | — (one per plugin) | The data-root move (`modules/dataroot`). Makes the plugin's workloads, or its own mover, part of a move to a new data root. See [Data-root participant](#data-root-participant). |
| `availability-source` | `subject_type`, `label_key`, `i18n_ns`, `permission` | `subject_type` | Availability history (`modules/availability`). The subject type the plugin reports spans for through the recorder on its Lifecycle handle, the label the history shows it under, and the plugin's own key that gates reading it. See [Availability history](../../observability/availability/README.md#for-plugin-authors). |
| `search-source` | `i18n_ns`, `sources` | — (one per plugin) | The Ctrl+K palette (`GlobalSearch`). Lists the palette searches while open, one group per source. See [Search palette](./search/README.md). |
| `search-action` | `i18n_ns`, `actions` | — (one per plugin) | The Ctrl+K palette's Actions group. Navigation-only entries into the plugin's own pages, each gated on a key the plugin owns or consumes. See [Search palette](./search/README.md). |
| `log-store` | `i18n_ns`, `label_key`, `routes` {`query`, `labels`, optional `manifest`}, `filters` | — (one per plugin; the first slug wins) | The Logs page's Stored mode (`modules/logs`, `GET /api/logs/stored`, `/stored/labels`). Searches stored container and pod logs through the plugin, as the requester. See [Log store](#log-store). |
| `stack-import` | `subject_type`, `i18n_ns`, `label_key`, `routes` {`import`, `targets`} | `subject_type` | The stack importer (`modules/importer`). Records a Portainer Swarm or Kubernetes stack in the plugin without starting it. See [Stack import](#stack-import). |
| `kubernetes-apply` | `routes` {`apply`, `targets`} | — (one per plugin; the first slug wins) | The pod-log shipper broker (`POST /api/logs/stored/shipper/apply`, `GET /api/logs/stored/shipper/targets`). Applies a manifest another plugin generated to a cluster, as the requester. See [Log store](#log-store). |
| `encrypted-columns` | `table`, `columns`; optional `keys` | `table` | The encryption key ring (`modules/encryptionkeys`). Names one of the plugin's own tables and the columns, and JSON paths inside them, that hold values sealed with the host encryption service, so a key rotation re-seals them and a retiring key waits for them. See [Encrypted columns](#encrypted-columns). |

Placeholders in `pages` and `routes`: `{subject}` is the backed-up object's id and `{id}` is the
run or schedule id. The host path-escapes every value.

## Runbook providers

A `runbook-provider` states which runbook steps a plugin offers and how to run them, so the
runbook engine holds no route, parameter or permission of any plugin. `domain` is required;
`i18n_ns`, `targets` and `steps` are optional, and a provider that declares none of them offers
nothing to runbooks.

```yaml
- kind: runbook-provider
  domain: vm
  i18n_ns: vm
  targets:
    - kind: vm
      label_key: runbook.targets.vm
      path: "/api/vms"
      query: {env: "$env"}
      id: id
      name: [name]
      detail: [state]
  steps:
    - key: vm.shutdown
      description_key: runbook.steps.vm_shutdown
      kind: action
      target: vm
      destructive: true
      permissions: [vm.manage]
      params:
        - {name: vm, type: target, target: vm}
        - {name: graceSeconds, type: int, min: 0, max: 3600}
      call:
        method: POST
        path: "/api/vms/{vm}/shutdown"
        body: [{json: graceSeconds, param: graceSeconds, type: int}]
```

**`i18n_ns`** is the plugin's own i18n namespace (its `i18n/<lang>/<ns>.json` file), required
whenever `steps` or `targets` is present. Each step's `description_key` is a dotted key in that namespace, and
the runbook editor resolves it there. Ship the key in all six locales.

**`targets[]`** describe the selector lists the editor fills from the plugin. A kind the host has never heard of renders like any other: the catalog answer carries each loaded kind with its `label_key` and the provider's `i18n_ns`, and the editor titles the selector with that text.

| Field | Meaning |
|---|---|
| `kind` | The selector kind. Must be the `domain` or start with `<domain>_`, so a plugin cannot claim another provider's kind. |
| `label_key` | Dotted key in `i18n_ns` naming the kind itself (`Virtual machine`), used as the selector's title. Ship it in all six locales. |
| `path` | A `GET` route the plugin declares, with no placeholders. |
| `query` | Query parameters, each from `$env` (the run's environment), `cluster` (the request's `cluster`) or `=literal`. |
| `id` or `id_join` | The JSON field holding the id, or the fields joined with `/` into a composite id (a pod is `namespace/name`). Exactly one. |
| `items` | The response field holding the list, when the list is wrapped in an object. |
| `name`, `detail` | The fields read for the label and the detail line. `name` takes the first non-empty. |
| `attach` | Optional block that lets a runbook be attached to the objects this target lists (see [Attach kinds](#attach-kinds)). |

**`steps[]`** are the actions and diagnostics.

| Field | Meaning |
|---|---|
| `key` | The step key stored in runbooks. It must start with `<domain>.` and is never renamed: a stored runbook names it. |
| `description_key` | Key in `i18n_ns`. |
| `kind` | `action` or `diagnostic`. A diagnostic is read-only, so its `call.method` must be `GET`, and only an action can be `destructive`. |
| `target` | `environment` for a step that acts on the run's environment, or one of this provider's `targets[].kind`. |
| `permissions` | Keys checked against the operator before the call. Each is in `adds_permissions` or `consumes_permissions`, and must include the `requires_permission` of the route the step calls. |
| `params[]` | `name`, `type` (`target`, `enum`, `int`, `string`, `bool`), and `target`, `options`, `min` and `max`, `required` where the type uses them. A step with a `target` other than `environment` has exactly one `target` param of that kind. |
| `call` | `method`, `path`, `query`, `body`, `pick_id`, `text`. |

In `call.path`, `{name}` is a step param, `{$env}` is the run's environment, and
`{param.namespace}` and `{param.name}` split a `namespace/name` value. Every value is
path-escaped, so a param can never add a path segment. `call.query` values are `$env`,
`=literal` or a param name. `call.body` maps a JSON field to a param and its type. `pick_id`
names the param that selects one item out of a list response, and `text` names a response
field printed as-is, for logs. The two are exclusive. `call.path` is a route the plugin declares
under `contributes.routes`, with that method.

The host calls the route in-process as the operator, so the plugin's own permission middleware
still decides. A provider that is not loaded contributes no steps: the editor does not offer
them, a runbook cannot be saved with one, and a stored step fails with
`no installed plugin serves <domain> steps`.

A step key is a contract with every runbook already stored.
`TestEveryFormerStepIsProvidedByExactlyOnePlugin` (`modules/runbooks/plugin_catalog_test.go`)
reads the list in `former_steps_test.go`, which names the keys that shipped, literally, with their target, params, permissions and call, and fails
when a manifest drops, renames or changes one. Add a new key to that list in the same change.

### Attach kinds

The runbook editor's **Attach to** list is the four host kinds (`alert_condition`, `container`,
`stack`, `environment`) plus whatever loaded plugins declare. The host holds no plugin attach
kind, so a plugin that owns attachable objects says so on the target that lists them:

```yaml
targets:
  - kind: k8s_deployment
    label_key: runbook.targets.k8s_deployment
    path: "/api/kubernetes/deployments"
    id_join: [namespace, name]
    name: [name]
    attach:
      kind: k8s_workload
      label_key: runbook.attach.k8s_workload
      subject_targets: [k8s_pod, k8s_deployment]
```

| Field | Meaning |
|---|---|
| `kind` | The attach kind stored in runbooks. A token that is the `domain` or starts with `<domain>_`, and is not one of the four host kinds. It is a contract with every runbook already stored, so it is never renamed. |
| `label_key` | Dotted key in `i18n_ns` that titles the kind in the editor, the list and the run page. Ship it in all six locales. |
| `subject_targets` | The target kinds whose steps a run for this subject may execute. Each must be a `kind` under this manifest's `targets`. Empty means the target that carries the block. |

An attach kind is declared once per manifest, and across plugins the first slug to declare it
wins. The same shared cases run in `plugincaps` and in `mcharbor plugin dev validate`.

The catalog (`GET /api/runbooks/catalog`) carries `attachKinds` for every loaded provider. A
runbook that names a kind no loaded plugin declares is shown as **Provider not installed:
&lt;kind&gt;** and cannot be saved with that kind (`err.plugin.not_installed`), so uninstalling a
plugin never deletes a runbook, and reinstalling it restores the label.

The shipped declarations are `vm` (`addon-kvm`), `ct` (`addon-lxc`), `swarm_service`
(`addon-swarm`) and `k8s_workload` (`addon-kubernetes`).

## Picker sources

A `picker-source` lets a workflow node offer a pick list of the plugin's objects without the host
naming the plugin's route. It does not describe a list of its own: `target` names one of the same
manifest's runbook-provider `targets[]`, and the list is read exactly as the runbook editor reads
that target.

```yaml
- kind: runbook-provider
  domain: vm
  i18n_ns: vm
  targets:
    - {kind: vm, label_key: runbook.targets.vm, path: "/api/vms", query: {env: "$env"}, id: id, name: [name], detail: [state]}
- kind: picker-source
  target: vm
```

The target's `GET` route must declare `requires_permission`, and that key must be one the plugin
adds or consumes. The picker is gated on that key, which is the key the plugin's own permission
middleware checks when the list is fetched. The loader endpoint serves the capability with a
resolved `picker` object: `path`, `query`, `items`, `id` or `idJoin`, `name`, `detail`,
`labelKey`, `i18nNs` and `permission`.

A node uses it from its descriptor with the `plugin-select` field type:

```go
{"key": "vm", "label": "Virtual Machine", "type": "plugin-select", "allowCustom": true,
    "source": map[string]any{"plugin": "addon-kvm", "target": "vm"}}
```

The loader pins `source.plugin` to the plugin registering the node, whatever it says, so a node
can list only through its own plugin's pickers. A `target` the manifest does not declare is
logged at registration (`workflow node field names an undeclared picker source`), and the field
then renders disabled. In the editor, `$env` in `query` is the node's environment and is left out
when the node has none. `cluster` is ignored, and `=literal` is sent as written. Items map to ids,
titles and details exactly as `parseTargets` in `modules/runbooks` maps them.

The shipped declarations are `vm` (`addon-kvm`, used by the VM trigger), `ct` (`addon-lxc`), `swarm_service` and
`swarm_node` (`addon-swarm`), and `k8s_deployment` and `k8s_pod` (`addon-kubernetes`). The
`ct-*`, `swarm-*` and `kubernetes-*` workflow nodes use them with `allowCustom`, so a typed id
still works and a workflow saved before the picker existed runs unchanged. The Kubernetes nodes
also accept a `namespace/name` value, which a Kubernetes name can never contain. A test in
`core/plugincaps/picker_nodes_test.go` fails when a node names a source its plugin does not
declare.

When the declaring plugin is not installed, not enabled or not loaded, the field stays on the
form, disabled, reading "The plugin that provides this list is not installed or not enabled."
When the operator lacks the list's permission, the field is disabled with the usual "Requires the
`<key>` permission" tooltip, and no list request is made.

## Workflow node aliases

A node that moved from the host into a plugin keeps the bare action every saved canvas stores
(`vm-trigger`, for example), while a plugin node's action is `plugin:<slug>:<key>`. A
`workflow-node-alias` bridges the two without a data migration:

```yaml
- kind: workflow-node-alias
  alias: vm-trigger
  node: vm-trigger
```

`alias` matches the node-key alphabet `^[a-z0-9][a-z0-9-]{0,62}$`, so a composite key can never
be aliased. `node` must be listed under the same manifest's `contributes.nodes`. While the plugin
is loaded, the host resolves the alias in three places: `ExecuteNode` runs the node as the
plugin's node (on a copy, so the stored canvas keeps its action), `PluginTriggerBindings` counts
the aliased placement when the plugin fires its trigger, and the canvas resolves the node's
definition to the plugin node. A built-in node always wins over an alias, because the executor's
switch and the canvas's built-in catalogue are consulted first.

With the plugin absent, the alias does not resolve. The node stays on the canvas with its stored
label and configuration and no definition, and a run treats it as an unknown action, passing the
message through. Reinstalling the plugin restores it.

### Channel-type aliases

The host once shipped one send node per messenger (`send-slack`, `send-discord`, `send-teams`,
`send-telegram`, `send-whatsapp`, `send-signal`, `send-ntfy`, `send-gotify`); all of them were
folded into the generic `send-communication` node. Each comm plugin now claims its own former
key, pointing at its channel type instead of at a node:

```yaml
- kind: workflow-node-alias
  alias: send-slack
  channel_type: slack
```

`channel_type` must be the `key` of one of the same manifest's `contributes.forms` entries with
`resource: channel`, so a plugin can only speak for the channel type it registers. While the
plugin is loaded, `ExecuteNode` runs the stored node as `send-communication` with that
`channel_type` (a `channel_type` already in the node's config wins), so an empty channel picks the
default channel of that provider, exactly as the host's old rewrite table did; the canvas shows
it as the Send Message node. With the plugin absent it degrades like any unresolved alias: shown
without a definition, passed through as an unknown action. The host's own rename table
(`modules/workflows/legacy_aliases.go`, `resources/nodes/legacyAliases.ts`) keeps only
host-to-host renames and names no provider.

## Email channels

An `email-channel` says that the channel type the plugin registers delivers addressed email (a
sender, recipients, a subject), rather than a chat post or a push notification:

```yaml
- kind: email-channel
  channel_type: smtp
```

The same `contributes.forms` rule as a channel-type alias applies. comm-smtp, comm-gmail and
comm-exchange declare it. The consumers:

- The **Email Server** field of the `send-email` node (`email-server-select`) lists the enabled
  channels whose type an active plugin declares. With none loaded it renders disabled, reading
  "No installed communication plugin can send email."
- With no server picked, the node sends through the default channel among those types, and fails
  with `no installed communication plugin can send email` when there are none, instead of
  falling back to whichever channel is the estate default. A stored `server_id` resolves by id,
  as before.
- `supportsEmail` on `GET /api/communication-channels/adapters` reads the same declaration, so the
  security module's email picker and the workflow node cannot disagree. It used to be inferred
  from the adapter's config schema (a `from_address` plus a `to`).

## Estate sources

An `estate-source` always feeds the dashboard's estate summary. When it also names a `label_key`, each environment card on the Environments page shows one tile for it, under the container counts. The host reads these fields and never names the plugin:

| Field | Meaning |
|---|---|
| `label_key` + `i18n_ns` | The tile's title, a key in the plugin's own namespace. They come together, and every other card field needs them. |
| `icon` | Required with `label_key`. One of the names in `src/contracts/plugincaps/search_icons.yaml`, the list the search palette uses. |
| `env_scoped` | When `true` the card requests `GET path?env=<environment id>` and counts every item returned; `environment_field` is then optional. Otherwise the list is requested once for all cards and the card counts the items whose `environment_field` equals its environment id. |
| `running_field` + `running_values` | Optional, together, at most eight values. The tile reads `running/total`, counting items whose field equals one of the values; without them it shows the total. |
| `link` | Optional `/plugins/<slug>` path the tile links to. `{environmentId}` is the only placeholder allowed. |

The route has to be a `GET` the manifest declares with a `requires_permission` the plugin owns, because the card requests it for every viewer. A source whose request fails (the viewer lacks the key, the plugin is disabled, the agent is offline, the environment is not of that kind) or that lists nothing for the environment is left off that card, never shown as zero. Cards only ask while the environment is active and connected, and refresh every 30 seconds.

## Console subjects

A `console-subject` tells the host's console gateway which guest kinds a plugin owns:

```yaml
- kind: console-subject
  subject_type: vm
  consoles: [vnc, serial, spice]
  permission: vm.console
```

`consoles` are agent console kinds, each listed once. `permission` must be a key the plugin adds
itself, since opening a console is root in the guest. The gateway (`POST /api/compute/console/ticket`,
then the `GET /api/compute/console/{ticket}` WebSocket) reads the guest kind, the allowed console kinds
and the gate key from these declarations and calls the agent bridge directly. `addon-kvm` declares `vm`
with `vnc`, `serial`, `spice` gated by `vm.console`; `addon-lxc` declares `ct` with `tty`, `exec`
gated by `ct.console`.

## Agent RPC and reboot drain

Both kinds have a page of their own: [Agent RPC](./agent-rpc/README.md) (what a plugin may send to
an agent, and how it calls) and [Reboot drain](./reboot-drain/README.md) (the two routes a host
reboot calls).

## Validation

`plugincaps.Parse` checks each entry against the rest of the same manifest:

- `kind` is one of the kinds in the table above. The fields are exactly the ones the kind uses.
- `domain`, `source_kind`, `subject_type`, `metric`, `provider_type` and each `formats` item
  match `^[a-z][a-z0-9_]{0,62}$`.
- A page (`page`, `pages.*`) is `/plugins/<own slug>` or a path under it. A plugin cannot point a
  host link at another plugin or at a host page.
- A route (`path`, `routes.*`) is a route the plugin declares under `contributes.routes`, with the
  right method. `estate-source` needs `GET`, `backup-row-actions` needs `DELETE`, `login-endpoint`
  needs a `POST` marked `public: true`, and `document-export` needs a `POST` for `generate_path`
  and a `GET` for `export_path`.
- A permission (`permission`, `permissions.*`) is in the plugin's `adds_permissions` or
  `consumes_permissions`.
- A `runbook-provider` is held to the rules in [Runbook providers](#runbook-providers): step keys carry the domain prefix, every route is one the plugin declares, every permission is one it owns, a diagnostic is a `GET`, and every placeholder, query source and body field names a param.
- A `picker-source` names a runbook-provider target of the same manifest, declared in any order,
  whose `GET` route declares a `requires_permission` the plugin owns.
- A `console-subject` lists known console kinds once each and a `permission` in `adds_permissions`.
- An `agent-rpc` lists `send` types inside the host ceiling and `observe` types the host can observe, each once.
- A `hostname-provider` names a `POST` `request`, a `GET` `status` and a `DELETE` `release` route the plugin declares, with no placeholders, not public, each with a `requires_permission` the plugin adds or consumes.
- A `service-link-source` names a `GET` `path` the plugin declares, without placeholders, not public, with a `requires_permission` the plugin adds or consumes, plus `label_key` and `i18n_ns` together.
- An `ingress-metrics` names a `GET` `metrics` and a `POST` `upstream` route the plugin declares, with no placeholders, not public, each with a `requires_permission` the plugin adds or consumes.
- An `ingress-sleep` names one `POST` `sleep` route the plugin declares, with no placeholders, not public, with a `requires_permission` the plugin adds or consumes.
- An `approval-source` names a `GET` `pending` route gated on `approvals.view` and a `POST` `decided` route gated on `approvals.decide`, no placeholders, not public, both keys listed under the plugin's `consumes_permissions`.
- A `secret-source` names a `provider_type` token, `i18n_ns` and `label_key`, and two `POST` routes `get` and `test` gated on `secrets.use`, no placeholders, not public, with `secrets.use` under the plugin's `consumes_permissions`.
- A `reboot-drain` names a `GET` `running` route and a `POST` `stop` route the plugin declares, with no placeholders, not public, each with a `requires_permission` the plugin adds or consumes.
- A `search-source` names `GET` routes the plugin declares, without placeholders, each with a `requires_permission` the plugin adds or consumes; so does a source's optional `fan_out` list, which is exclusive with `env_scoped`. A `search-action` names a `permission` the plugin adds or consumes. Both link only into `/plugins/<own slug>` and use icons from `src/contracts/plugincaps/search_icons.yaml` (see [Search palette](./search/README.md)).
- A `hook-subscriber` lists `events` from the closed set in [Hook subscriber](#hook-subscriber), each once, and carries no other field.
- A `data-root-participant` is held to the rules in [Data-root participant](#data-root-participant): a mode, its exact set of routes, each declared, not public and gated by a key the plugin adds, and `data_root.move` under `consumes_permissions`.
- A `log-store` names a `POST` `query` and a `GET` `labels` route, and optionally a `GET` `manifest` route, each declared, without placeholders, not public and gated by a key the plugin adds; lists `logs.view` under `consumes_permissions`; and declares one to five `filters`, each a distinct key from `stack`, `service`, `container`, `namespace`, `pod` with a `label_key`.
- A `kubernetes-apply` names a `POST` `apply` and a `GET` `targets` route, each declared, without placeholders, not public and gated by a key the plugin adds.
- A `stack-import` has a `subject_type` of `swarm` or `kubernetes` (a compose stack is the host's own), an `i18n_ns`, a `label_key` that is an i18n key, and a `POST` `import` route, plus a `GET` `targets` route that a `kubernetes` import must name; each declared, without placeholders, not public and gated by a key the plugin adds.
- An `availability-source` has a token `subject_type`, a `label_key` that is an i18n key, an `i18n_ns`, and a `permission` the plugin adds itself. The recorder also refuses the host's own types, `container` and `environment`, at report time.
- A `workflow-node-alias` names a bare `alias` and exactly one of a `node` listed under
  `contributes.nodes` or a `channel_type`.
- A `channel_type` (`email-channel`, channel-type alias) matches `^[a-z][a-z0-9_]{0,62}$` and is
  the `key` of a `contributes.forms` entry with `resource: channel` in the same manifest.
- An `encrypted-columns` names a `table` under the plugin's own table prefix (never the bare prefix), up to 4 distinct `keys` and 1 to 16 distinct `columns` that are not keys, each identifier matching `^[a-z][a-z0-9_]{0,62}$`, and per column up to 32 distinct `json_paths` of at most 8 `.`-separated segments, each a member name or `*`. See [Encrypted columns](#encrypted-columns).
- One plugin declares each `kind` and key pair only once.

A declaration that fails is **dropped whole** and logged
(`plugin capabilities refused; the plugin itself is unaffected`). The plugin still loads and
works. Only the host surfaces that depend on the capability stay hidden.

The CLI applies the same rules without importing the host: `mcharbor plugin dev validate`
(`src/cli/internal/cli/plugin_validate_caps.go`) carries its own copy. The two are kept in step by
`src/contracts/plugincaps/cases.yaml`, a set of accept and refuse manifests with the message text
each refusal must contain. `core/plugincaps` (`TestParseSharedCases`) and the CLI
(`TestCapabilitiesSharedCases`) both run every case, and `TestCapabilitiesInTreeManifestsPass` runs
the CLI rules over each in-tree `plugin.yaml`. A rule changed in one place fails the other suite
until both agree; add a case there for any new rule.

## Resolution and lifecycle

- The registry holds a plugin's capabilities from a successful load until `UnloadOne`
  (uninstall, or a rescan that drops it). A failed load publishes nothing.
- When two loaded plugins claim the same key, the first slug in sort order wins, so the result
  never depends on load order.
- The frontend also treats a **disabled** plugin as absent. A disabled plugin keeps running until
  restart, but the host has always hidden its surfaces, so the capability hooks join each entry
  against the installed list's `enabled && loaded`.
- With no provider, every consumer falls back to its absent state. The runbook entries and target
  kinds are hidden, and a step already saved fails with
  `no installed plugin serves <domain> steps`. Backup rows show no actions, lifecycle links point
  nowhere, and the estate summary leaves out the VM segment. Runbook export offers JSON only, and
  a directory sign-in fails without posting the credentials. A `plugin-select` field renders
  disabled with its reason, and an aliased workflow node stays on the canvas unresolved. The
  `send-email` server field renders disabled, and a `send-email` run with no server picked fails.

## Reading them

| Route | Auth | Returns |
|---|---|---|
| `GET /api/plugins/loader/capabilities` | Signed in, no permission key, like every other loader table | Every capability of every loaded plugin, `{plugin, kind, …camelCase fields}` |
| `GET /api/plugins/loader/login-endpoints` | Public, since the login screen runs before a session exists | `[{providerType, path}]` for `login-endpoint` capabilities only |

In the browser, `@core/plugins/capabilities` provides `usePluginCapabilities(kind)`,
`usePluginCapability(kind, key)`, `usePickerSource(source)`, `resolveNodeAliasAction`,
`resolveChannelAlias`, `useEmailChannelTypes`, `apiClientPath`, `fillPath` and
`fetchLoginEndpoint`. The
loader store fetches the table once at boot, next to the menu and widgets.

In Go, a host module reads `plugincaps.Default.Provider(kind, key)` or `OfKind(kind)`, or has the
lookup injected as a narrow interface the way `runbooks.RouterGateway` does. The workflow engine
resolves aliases through `plugincaps.Default.NodeAliasAction` (replaceable with
`Service.SetNodeAliasResolver` in tests) and `ChannelNodeAlias`, and the email types through
`EmailChannelTypes` / `IsEmailChannel`. The key ring reads `plugincaps.Default.EncryptedColumns()`.

## Adding a kind

A kind always has a host consumer. To add one:

1. Add the `Kind` constant, its entry in `kindFields`, its `discriminator` and its validation in
   `core/plugincaps/capabilities.go`. Add the name to `PluginCapabilityKind` (and `KEY_FIELD`) in
   `src/frontend/core/plugins/capabilities.ts`.
2. Cover it in `core/plugincaps/capabilities_test.go`, port the rule to `src/cli/internal/cli/plugin_validate_caps.go`, and add a case to `src/contracts/plugincaps/cases.yaml`. `TestShippedManifestsDeclareValidCapabilities`
   parses every in-tree `plugin.yaml`, so a shipped declaration that stops validating fails there.
3. Document it in the table above.

## Tests

`core/plugincaps` (parsing, validation, registry, shipped manifests),
`core/pluginruntime/capabilities_test.go` (publish on load, withdraw on a refused declaration or
on unload), `modules/runbooks/plugin_catalog_test.go` (domains resolve from the manifests and
through the registry, every former step key is still provided by exactly one manifest, a
descriptor alone makes a step runnable, every description key exists in six locales), `modules/plugin_runtime/capabilities_test.go` (the public route's slice),
and one frontend test per consumer: `core/plugins/capabilities.test.ts`,
`modules/lifecycle/components/lifecycle-format.test.ts`,
`modules/dashboard/hooks/useEstateSummary.test.tsx`,
`modules/containers/pages/plugin-backup-actions.test.tsx`,
`modules/runbooks/components/RunbookExportMenu.test.tsx`, `core/auth/useAuth.test.ts`,
`modules/workflows/components/PluginSelect.test.tsx`, `modules/workflows/nodes/resolve.test.ts` and
`resources/components/GlobalSearch.plugins.test.tsx` (the two search kinds, with `core/plugincaps/search_test.go`).
The two workflow kinds are also covered by `core/plugincaps/picker_test.go`,
`core/pluginruntime/node_picker_source_test.go` (the loader pins a field's source to its own
plugin) and `modules/workflows/node_alias_test.go` (a stored bare action executes and binds as
the plugin node). The channel kinds are covered by `core/plugincaps/channel_test.go`,
`core/notify/anyof_test.go` (an any-of-types send never falls back to another type),
`modules/workflows/channel_caps_test.go` (a stored `send-<provider>` runs on the claiming
plugin's channel; `send-email` uses only declared email channels),
`modules/communications/email_capability_test.go` and, in the browser,
`modules/workflows/components/EmailChannelSelect.test.tsx`. `encrypted-columns` is covered by the shared cases and by `modules/encryptionkeys/plugin_json_test.go` (in-place JSON rewrite, census, retire). It has no browser consumer, so it is not in `PluginCapabilityKind`.

## Data-root participant

A `data-root-participant` makes a plugin's data part of a move to a new data root (see [moving workloads](../../environments/data-root/move.md)), without the host naming the plugin. Two modes:

- `lifecycle`: the host's move engine drives the plugin's workloads one at a time exactly as it drives a stack's: stop, copy, verify, seal, repoint, start, health window, grace, delete gates. The plugin lists the workloads, and stops, repoints and starts them. The host copies the files.
- `delegate`: the plugin moves its own data. The host calls `apply`, then polls `status` and shows it on the move item. The host copies nothing.

```yaml
consumes_permissions:
  - "data_root.move"
contributes:
  capabilities:
    - kind: data-root-participant
      mode: lifecycle
      i18n_ns: podman
      label_key: dataRoot.participant
      routes:
        list: "/api/podman/data-root"
        stop: "/api/podman/data-root/stop"
        repoint: "/api/podman/data-root/repoint"
        start: "/api/podman/data-root/start"
        health: "/api/podman/data-root/health"
    - kind: data-root-participant
      mode: delegate
      i18n_ns: compute
      label_key: dataRoot.participant.label
      routes:
        apply: "/api/compute/data-root/apply"
        status: "/api/compute/data-root/status"
```

The two blocks show both modes; a plugin declares one. `label_key` is a key in `i18n_ns`, in six locales, and names the participant on the move sheet.

| Mode | Routes (method) |
|---|---|
| `lifecycle` | `list` (GET), `stop` (POST), `repoint` (POST), `start` (POST), `health` (GET) |
| `delegate` | `apply` (POST), `status` (GET) |

### How the host calls

The host calls each route in-process, through the plugin router, as the operator who started the move. The plugin's own permission middleware judges that person, and a call with no requester is refused. The environment is `?env=<id>`. Every reply is the usual `{ success, data }` envelope; a failed envelope or an HTTP status of 400 or more is a refusal. A reply larger than 4 MiB is refused.

| Route | Request | `data` |
|---|---|---|
| `list` | `GET ?env=&root=<abs path>` | `[{ref, name, paths[], movable, reason?}]`: each workload with data under `root`. `reason` says why `movable` is false. |
| `stop`, `start` | `POST {ref, name, paths}` | ignored |
| `repoint` | `POST {ref, name, paths, oldPrefix, newPrefix}` | ignored. Rewrite only paths under `oldPrefix`; a sibling that shares the prefix text is not under it. |
| `health` | `GET ?env=&ref=` | `{healthy: bool}` |
| `apply` | `POST {moveId, itemId, fromRoot, toRoot}` | ignored. The host sends it again when `status` answers `pending`, so it must be safe to repeat for one `moveId`. |
| `status` | `GET ?env=&moveId=&itemId=` | `{state, message?, progress?}` with `state` one of `pending`, `running`, `done`, `failed`. `pending` means the plugin has no record of the apply. |

The host stamps each listed workload with the kind `plugin:<slug>`, whatever the plugin sent, and reads only `ref`, `name`, `paths`, `movable` and `reason`. A delegate participant appears as one item with no folder. When its `status` answers 4xx, or `failed`, the item ends `failed` with the reason `delegate_failed`; a status that cannot be read pauses the move, because the plugin's mover may still be running. When the move commits, the slugs of the ticked delegate participants go into `delegated` on `environment.data_root_changed`.

A participant that cannot answer does not stop the plan. A `list` that fails with 401 or 403 lists the plugin under `unavailable` with the reason `participant_forbidden`; any other failure, or a delegate with no `apply` or `status` route, gives `participant_unavailable`. With no participant plugin loaded, a move plans and runs without plugin workloads.

### Validation

`plugincaps.Parse` refuses the declaration, in this order, with messages that contain:

| Message | Cause |
|---|---|
| `mode "<x>" must be lifecycle or delegate` | `mode` is missing or unknown. |
| `label_key "<x>" is not an i18n key` | `label_key` is not a dotted i18n key. |
| `i18n_ns "<x>" must match <pattern>` | `i18n_ns` is not a valid namespace. |
| `consumes_permissions must include data_root.move; the host calls the participant as the move's requester` | The manifest does not consume `data_root.move`. |
| a `routes` error naming the missing or extra key | `routes` is not exactly the set for the mode. |
| `routes.<name>: path "<p>" must not carry placeholders; the host passes the environment as ?env=` | A `{` in a route path. |
| `routes.<name>: …` from the route lookup | The path with that method is not declared under `contributes.routes`. |
| `routes.<name>: <METHOD> <path> is public; a data-root route must carry the caller's identity` | The route is `public: true`. |
| `routes.<name>: <METHOD> <path> declares no requires_permission, so nothing gates the participant` | The route has no gate. |
| `routes.<name>: …` from the permission check | The gate is not a key in the plugin's own `adds_permissions`. A host key is refused. |

The rules sit in `core/plugincaps/data_root_participant.go` and are mirrored in `plugin dev validate`; both run the shared cases in `src/contracts/plugincaps/cases.yaml`. A declaration that fails is dropped whole and the plugin still loads, but its data is left out of every move. `data_root.move` is not in any role preset, and `consumes_permissions` is why the plugin may use it.

Declare `audit_action` on each mutating route, and `audit_severity: warning` on the ones that rewrite or copy data (`repoint`, `apply`). A plugin that follows the root without being moved also declares a [hook subscriber](#hook-subscriber) for `environment.data_root_changed`.

## Hostname provider

The host calls the three routes in-process as the operator editing a status page, so the plugin's
own permission middleware judges each call. The environment is passed as `?env=`; it is the local
environment McHarbor's own container runs on.

| Route | Request | Answer (`data`) |
|---|---|---|
| `request` (`POST`) | `{"hostname": "status.example.com", "upstream": {"target": "<McHarbor container name>", "port": 8705}}` | `{"hostname", "status", "detail"}` |
| `status` (`GET`) | `?hostname=` | `{"hostname", "status", "detail"}` |
| `release` (`DELETE`) | `?hostname=` | any object; releasing a hostname that is not held succeeds |

`status` is `pending`, `active` or `failed`; `detail` is shown to the operator verbatim after
redaction. A `request` for a hostname the plugin already serves to a different upstream must be
refused, never overwritten.

## Ingress metrics

An `ingress-metrics` lets a reverse-proxy plugin give the host the request counters of its proxy and a way to put the replicas of one compose service behind a single upstream name, so the autoscaler (`modules/autoscaler`) can scale by request rate without naming the plugin.

```yaml
capabilities:
  - kind: ingress-metrics
    routes:
      metrics: "/api/ingress/metrics"
      upstream: "/api/ingress/upstreams"
```

`routes` has exactly the keys `metrics` (a `GET`) and `upstream` (a `POST`). Each names a route the plugin declares, with no placeholders, not public, with a `requires_permission` the plugin owns. The host calls them in-process, with `?env=`, as the operator who last saved an autoscaling policy, so the plugin's own permission middleware judges each call; only the first loaded plugin that declares the kind is used.

- `metrics` answers `{ running, hosts: [{ host, requests, targets }] }`. `requests` is a cumulative counter, so the host differences two reads for a rate and treats a drop as a restart; `targets` are the upstream names the host's routes use. A plugin with no proxy installed answers `running: false`.
- `upstream` takes `{ project, service }` and answers `{ alias, replicas, routes }`. The host remembers the `alias` and matches it against `targets`; it never builds the name itself.
- Each host may also carry `projects`: the compose projects its targets belong to. Scale-to-zero ties a hostname's requests to a stack through it, so the host never has to know how the plugin names an upstream. A plugin that leaves it out simply has no hostname that fronts any stack.

Validation lives in `core/plugincaps/ingress_metrics.go`, is mirrored in `plugin dev validate`, and runs the shared cases in `src/contracts/plugincaps/cases.yaml`. Older hosts reject the unknown kind, so a plugin that declares it needs a host from this release.

## Ingress sleep

An `ingress-sleep` lets a reverse-proxy plugin park the routes of a sleeping compose project behind the host's wake handler, so scale-to-zero (`modules/stacksleep`) can stop an idle stack and start it on the next request without naming the plugin. The host uses it only together with an `ingress-metrics` of the **same** plugin, because the request counts that say a stack is idle must come from the proxy whose routes it parks.

```yaml
capabilities:
  - kind: ingress-sleep
    routes:
      sleep: "/api/ingress/sleep"
```

`routes` has exactly the key `sleep` (a `POST`), a route the plugin declares, with no placeholders, not public, with a `requires_permission` the plugin owns. The host calls it in-process, with `?env=`, as the operator who saved the stack's sleep policy.

- `{ project, wakeUrl, token }` parks every route whose target belongs to `project`: the upstream stays as it is, and the proxy asks `wakeUrl` (method `GET`, the path of the URL, the token in the `X-McHarbor-Wake` header, the client's `Cookie` and `Authorization` removed) before it proxies. A `2xx` lets the request through; anything else is the visitor's answer. `wakeUrl` is `http(s)://host[:port]/path` with nothing that could be read as proxy configuration, and the token is 32 to 128 URL-safe characters; a plugin refuses anything else with `400`. A project no route fronts is `409`.
- `{ project, release: true }` gives the routes back. It is idempotent.
- `{ project, probe: true }` changes nothing and answers `ready` (whether every parked route's target accepts a connection from the proxy) and `unsupported` (the proxy cannot probe at all). The host waits for it (and for the stack's healthchecks) before it reports a wake done.
- `{ members: true }` changes nothing and needs no project: `wake: [{ containerId, ip, name, project }]` lists who is on the network the proxy reaches the wake host over, as the runtime reports it now. The host guards its own current address there and refuses a stack that sits on it. The wake host must never be joined to the network the routed workloads use.
- The answer is `{ routes, hosts }`: how many routes changed and their hostnames.

Validation lives in `core/plugincaps/ingress_sleep.go`, is mirrored in `plugin dev validate`, and runs the shared cases in `src/contracts/plugincaps/cases.yaml`. Older hosts reject the unknown kind, so a plugin that declares it needs a host from this release.

## Service link source

A `service-link-source` lets a plugin put named URLs beside the ones containers declare through `mcharbor.url` labels, without the host naming the plugin.

```yaml
capabilities:
  - kind: service-link-source
    path: "/api/ingress/links"
    label_key: "links.group"
    i18n_ns: "ingress"
```

The route is a `GET` the plugin declares with a `requires_permission` it owns. The host calls it as the signed-in operator with `?env=<environment id>` and expects `{ success, data: [{ name, url, containerId?, environmentId? }] }`. A row whose URL is not plain http or https (or carries credentials) is dropped; at most 200 rows are read.

- `useLinkedContainers` (and with it the My apps widget): a row naming a container of the current environment joins that container's entry; any other row becomes one entry per source, titled with `label_key` in `i18n_ns` and shown without a state dot. A URL a label already advertises is not listed twice, and a row for another environment is skipped.
- Ctrl+K Apps group: the same rows for every environment the palette searches, fetched only while it is open.
- `mcharbor links list`: reads `GET /api/plugins/loader/capabilities`, calls each declared route with the current environment, and adds the rows to the table. A route the caller may not read is reported as a warning on stderr and skipped.

A route the operator may not read, or a plugin that is down, simply contributes nothing. Validation lives in `core/plugincaps/service_link_source.go` and is mirrored in `plugin dev validate`; both run the shared cases in `src/contracts/plugincaps/cases.yaml`.

## Approval source

An `approval-source` lets a plugin put an action it proposes into the host approvals queue (Security, Approvals), without the host naming the plugin and without a new plugin ABI field.

```yaml
consumes_permissions: ["approvals.view", "approvals.decide"]
contributes:
  capabilities:
    - kind: approval-source
      subject_type: vm_balance
      routes:
        pending: "/api/vm-balancing/approvals/pending"
        decided: "/api/vm-balancing/approvals/decided"
```

The host pulls; a plugin cannot call the host. When someone holding `approvals.view` reads the queue (at most once per 15 seconds), the host calls the `pending` route as that person and expects `{ success, data: { items: [{ key, title, summary, requesterId?, requesterName?, environmentId?, requiredApprovers?, expiresInMinutes? }] } }`. Each new `key` becomes a pending request with category `plugin.<subject_type>`, `summary` (a JSON object, redacted like a held body) shown to approvers, 1 approver and 24 hours unless the item says otherwise (1 to 5 approvers, 5 minutes to 7 days). A `requesterId` is kept as the requester, so that person cannot approve their own proposal; without one the requester is `plugin:<slug>`. A key already filed is never filed twice, whatever its status.

When a request is approved, denied, expired or withdrawn, the host calls the `decided` route as the approver with `{ key, requestId, decision }` (`approved`, `denied`, `expired` or `cancelled`) and expects a success envelope. It is delivered when the approver decides, and retried on later queue reads by a reader holding `approvals.decide`, up to ten failed attempts; a refusal for lack of permission is not an attempt. A delivered approval is recorded as executed. The route must treat a repeated verdict as a no-op. The host never replays a plugin-sourced request itself, and the requester has no Run button.

Because the calls are made as the reader or approver, each plugin route is gated on the host key that person already holds. Proposals therefore surface when an approver has the queue open (the on-call page refreshes every 30 seconds) and the host's push notification to approvers goes out when one is first filed. Validation lives in `core/plugincaps/approval_source.go` and is mirrored in `plugin dev validate`; both run the shared cases in `src/contracts/plugincaps/cases.yaml`. The KVM plugin uses it for balancing groups with `requireApproval`.


## Secret source

A `secret-source` lets a plugin serve `${secret:ext://<source>/<path>[#field]}` references for one kind
of external secret manager, without the host naming the plugin.

```yaml
consumes_permissions: ["secrets.use"]
contributes:
  forms:
    - {resource: secret_source, kind: config_form, key: vault}
  capabilities:
    - kind: secret-source
      provider_type: vault
      i18n_ns: secrets_vault
      label_key: source.label
      routes:
        get: "/api/secrets-vault/get"
        test: "/api/secrets-vault/test"
```

An operator adds a source of that `provider_type` under Security → Secrets → External sources; the
plugin's `config_form` for `secret_source` keyed by the provider type renders its non-secret settings.
When a deploy resolves a reference, the host finds the source by name, reads its login from the vault
and calls `get` in-process (as the person deploying, or as the system for a background deploy) with
`{ config, credentials, path, field }`. The plugin answers `{ success, data: { value } }`. `test`
receives `{ config, credentials }` and answers a success envelope when the login works.

A failure should answer a fixed code with `404` (not found), `401`/`403` (refused) or `504` (timeout);
the host maps the status to its own fixed reasons and never shows the plugin's text. The host bounds a
fetch at 10 seconds, so a plugin should answer within about 9. Validation lives in
`core/plugincaps/secret_source.go` and is mirrored in `plugin dev validate`; both run the shared cases
in `src/contracts/plugincaps/cases.yaml`. See [External secret managers](../../plugins/secret-managers/README.md).

## Hook subscriber

A `hook-subscriber` lets a plugin react to events on the host bus without the host naming the plugin and without a new field on `HostContext`.

```yaml
contributes:
  capabilities:
    - kind: hook-subscriber
      events: [environment.deleted, container.state_changed]
```

The plugin also implements `SubscribeHooks`, an optional interface the loader asserts after `Init` (`contract.HookSubscriber`; existing plugins gain no method):

```go
SubscribeHooks(subscribe func(event string, handler func(payload []byte)) error) error
```

`subscribe` refuses an event the manifest does not list (`pluginhooks.ErrNotDeclared`) and an event subscribed twice. Implementing the interface grants nothing; the manifest does. A refused subscription is logged and the plugin keeps loading.

Events, each delivered as a JSON object of builtin values (keys are only ever added):

| Event | Keys |
|---|---|
| `environment.deleted` | `id` |
| `environment.merged` | `sourceId`, `targetId` |
| `container.state_changed` | `environmentId`, `containerId`, `name`, `action` |
| `image.pulled` | `environmentId`, `ref`, `action` |
| `alert.state_changed` | `alertId`, `name`, `title`, `message`, `severity`, `state`, `sourceType`, `environmentId`, `subjectId`, `subjectName` |
| `itsm.status_changed` | `channelId`, `state`, `payload` |
| `environment.data_root_changed` | `environmentId`, `dataRoot`, `previousRoot`, `moveId`, `reason`, `delegated` |

`environment.data_root_changed` is published after an environment's data root is committed: set, cleared or moved. `dataRoot` is the new root, empty when cleared; `previousRoot` and `moveId` are empty when there is none. `reason` says why it was sent: `replay` is a start-up (and plugin-load) replay of every environment that has a root, so a plugin that was not running at the change catches up; the others are `set`, `cleared` and `moved`. `delegated` is always an array, never `null`: the slugs of delegate participants that move their own data in this move. A plugin whose own slug is in `delegated` leaves the roots alone, because its mover applies them.

Delivery never blocks the bus. Each plugin has its own queue of 256 events and one worker. When a handler cannot keep up, further events for that plugin are dropped and counted, and a log line names the plugin. A panic in a handler is recovered and counted. The plugin is unsubscribed when it unloads, is disabled or is uninstalled, and a reload replaces its subscriptions. Events are not replayed after a restart, with one exception: `environment.data_root_changed` is replayed with reason `replay`.

The event list is `plugincaps.HookEvents`; `pluginhooks.Events()` must equal it (a test holds them together), and `mcharbor plugin dev validate` carries the same list, checked by the shared cases in `src/contracts/plugincaps/cases.yaml`.

## Stack import

A `stack-import` lets the [stack importer](../../importers/README.md) take a Portainer stack the host cannot create itself. The importer asks `plugincaps.Default.StackImporters(subject)` for every loaded declaration of the stack's type and never names a plugin.

```yaml
  capabilities:
    - kind: stack-import
      subject_type: kubernetes        # or swarm
      i18n_ns: kubernetes
      label_key: stackImport.label    # the provider's name in the review
      routes:
        import: "/api/kubernetes/stacks/import"
        targets: "/api/kubernetes/clusters"   # required for kubernetes
```

- The review lists each provider with its label, the key its `import` route requires (`routePermissions.import`, resolved by Parse), and whether the operator holds it at the item's target environment; a provider they may not use is shown disabled with that key. For a `kubernetes` provider the review reads the `targets` route at that environment, as the operator, and expects `[{id, name}]`.
- On apply the importer re-checks the `import` key, then calls `POST <import>?env=<target>` in-process as the operator (the route must be served by the declaring plugin) with `{name, content, env, namespace, target, origin}`: `content` is the stack file as read (a compose file, or the manifests), `env` its `KEY=VALUE` text (Swarm only), `namespace` and `target` the namespace and target id (Kubernetes only). The plugin answers `{ref, name}`, the reference of what it stored, which the importer shows as the result.
- **The plugin stores; it never deploys or applies on import.** It keeps what it needs for a later explicit deploy on its own pages, gated by its own key. A refusal (4xx with the plugin's code and message) fails that item with the plugin's own message; a 403 reads as the operator lacking the key.
- With no provider loaded, a stack of that type starts skipped with `stack_import_unavailable`; a chosen provider that is uninstalled later blocks the item with `stack_import_provider_missing`.

## Log store

A `log-store` puts a **Live | Stored** toggle on the Logs page. Without one the toggle is absent and `/api/logs/stored*` answer `404 err.logs.store_missing`.

```yaml
  capabilities:
    - kind: log-store
      i18n_ns: loki
      label_key: capability.label
      routes:
        query: "/api/loki/query"
        labels: "/api/loki/labels"
        manifest: "/api/loki/kubernetes-manifest"
      filters:
        - {key: container, label_key: filters.container}
```

The host routes require `logs.view` on `?env=`. `Parse` resolves each named route's `requires_permission` into the capability's `routePermissions`, and the host checks the requester holds that key in the environment before calling anything (the Logs page also hides the Stored toggle without the `query` key). The host then calls the plugin routes in-process **as the requester**, with that environment as `?env=`, so the plugin checks its own key (for `logging-loki`, `loki.query`) again. The host bounds a search before the plugin sees it: at most 1000 lines, a range of at most 30 days, a 15 s timeout, text up to 1024 characters (a regex up to 256, and it must compile), and only the declared filter keys.

- `query` takes `POST` `{start, end, labels: {<filter key>: value}, text, mode: contains|exact|regex, limit, cursor}` and answers `{lines: [{ts, line, labels}], nextCursor}`. The host returns lines newest first, caps each at 16 KiB and drops labels that are not declared filters.
- `labels` takes `GET ?start=&end=` and answers `{labels: {<filter key>: [values]}}`.
- `manifest` (optional) takes `GET` and answers `{manifest, target}`: a Kubernetes manifest for this environment's pod-log shipper and the cluster it is for.

A `kubernetes-apply` is the other half. `POST /api/logs/stored/shipper/apply?env=` checks the store's `manifest` key and the applier's `apply` key, then makes the host fetch the store's `manifest` and post `{manifest, target}` to the applier's `apply` route, both as the requester, so the manifest (it carries a push token) never reaches the browser and each plugin checks its own key. `GET /api/logs/stored/shipper/targets?env=` lists the applier's `targets` route as `[{id, name}]`, dropping any other field. The host audits the apply as `logs.stored.shipper_applied`.

## Encrypted columns

An `encrypted-columns` tells the [encryption key ring](../../settings/system/encryption/README.md) where a plugin keeps values it sealed with `HostContext.Encryption`. The key ring already finds a whole-cell sealed value in any `plugin_*` table by itself. It cannot find a value sealed *inside* a larger JSON cell, which is what this kind is for. A plugin that only stores whole sealed values does not need it.

```yaml
  capabilities:
    - kind: encrypted-columns
      table: plugin_addon_demo_targets
      keys: [id]                    # optional
      columns:
        - name: token_enc           # whole cell is one sealed value
        - name: settings            # JSON; the sealed strings are at these paths
          json_paths: ["auth.password", "headers.*.value"]
```

- **`table`** is one of the plugin's own tables. It must start with the plugin's table prefix, which is `plugin_<slug with - as _>_`, or the manifest's `table_prefix` (which must itself start with `plugin_`). It may not be the bare prefix. One declaration per table.
- **`keys`** (optional, at most 4) are the columns that identify a row. The sweep uses the table's own primary key when it has one (or `rowid` on SQLite), and uses `keys` only for a table that has neither. The columns must exist and be unique together. A table that can be walked by neither stays skipped and counted, as before.
- **`columns`** (1 to 16) each name a column. Without `json_paths` the whole cell is one sealed value. With `json_paths` the cell is JSON, and each path names the strings in it that hold sealed values.
- **A JSON path** is a list of member names separated by `.` (`A-Z a-z 0-9 _ -`, at most 64 characters each), at most 8 segments deep, at most 32 per column. `*` matches every member of an object or every element of an array; a member name never indexes into an array. `$`, brackets and empty segments are refused.
- Table, key and column names match `^[a-z][a-z0-9_]{0,62}$`. They are never quoted into meaning something else, and a declaration naming a host table or another plugin's table is refused.

**What the host does with it.** On each re-encryption run, discovery reads the declarations of every loaded plugin (`plugincaps.Default.EncryptedColumns()`). For a declared JSON column it opens every sealed string at the declared paths and seals it again under the active data key. The rest of the cell keeps its bytes: the new value is spliced in for the old string literal. Where that is not possible (a writer escaped a character inside the literal), the cell is re-encoded with its numbers kept as written. A whole sealed value found in a declared JSON column is re-sealed as one. A plaintext string at a declared path is left alone. A cell that is not JSON fails as `declared JSON column is not JSON` and is counted as failed. The census and the retire check count every cell that still names a retiring key anywhere in the cell, declared path or not. A stale value at an undeclared path therefore keeps the key retiring and is counted as unconverted on the status page. A declared column the live table does not have as a text column is logged and ignored. Undeclared text columns of a declared table are still swept the usual way.

**Disabled plugins.** Only loaded plugins are in the registry. A disabled plugin's declared JSON values are not rewritten until it is enabled again, but the census still counts them, so no key they use is retired in the meantime.

**Older hosts.** A released host before this kind refuses an unknown `kind` and drops the plugin's whole capability set (see [Resolution and lifecycle](#resolution-and-lifecycle)). Do not declare `encrypted-columns` in a plugin that may be installed on a host older than the release that added it. No bundled plugin declares it today, because none seals a value inside a JSON cell.
