# Kubernetes

Manages Kubernetes clusters from McHarbor: workloads, services and networking, storage, config, namespaces, nodes and events, with pod logs, deployment scaling and rolling restarts. Cluster connections belong to the plugin, and their kubeconfig and bearer-token credentials are encrypted at rest with the host's own key.

- **Slug** `addon-kubernetes`, **version** 2026.12.03
- **Host range** `>=2026.10.01`
- **Where it appears** its own section in the sidebar, and its own pages under `/plugins/<slug>`
- **Gated by** the permission keys it declares (see below)

## How it works

- Clusters are the plugin's own records, in `plugin_kubernetes_*` tables created by its migration. They are not McHarbor environments; a Docker environment and a Kubernetes cluster are separate connections.
- Credentials are write-only on the API. The cluster list returns names and ids and never a kubeconfig, a bearer token or a CA certificate.
- A kubeconfig that would run a program or read a file on the McHarbor host is refused, on save and when stored. Inline data is accepted. See [Cluster credentials](./configuration.md#cluster-credentials).
- `kubernetes.logs` is separate from `kubernetes.view` on purpose: a pod's stdout routinely carries connection strings and tokens, so reading logs is a privileged read rather than part of the general view.
- No view returns container environment values, Secret data or ConfigMap data. Secrets and config maps are listed by name, namespace, type and age; pod and deployment detail carry status, images and conditions. There is no YAML, describe or apply view, so there is nothing to mask and no reveal route. A regression test fails the build if a read surface starts returning one of those values.
- **Imported stacks.** A Portainer Kubernetes stack imported through the [stack importer](../importers/README.md) arrives through the plugin's `stack-import` capability (`POST /api/kubernetes/stacks/import`, `kubernetes.stacks.manage`), which records its manifests for the cluster and namespace chosen in the review and applies nothing. The review picks the cluster from `GET /api/kubernetes/clusters` (`kubernetes.view`). **Imported stacks** in the sidebar lists them per cluster; **Apply** server-side applies every object with conflicts forced (field manager `mcharbor-import`), creating the namespace when it is missing, and removes the record once it succeeds; a failed apply keeps it. Namespaced objects land in the chosen namespace; an object naming another one is refused at import; a kind the cluster does not serve stops the apply before anything is written. **Discard** deletes the record. Both need `kubernetes.stacks.manage`; the CLI is `mcharbor k8s stack-import list|apply|delete`.
- The seven sidebar entries render as one **Kubernetes** section, grouped by the job a resource does for an application rather than by API group, the same split the Kubernetes Dashboard, Lens and Rancher settle on.

## Capabilities it advertises

| Capability | Set | Meaning |
|---|---|---|
| `SupportsFor` | Yes |  |

## What it contributes

| | |
|---|---|
| Routes | 39, thirteen of them for the [GitOps view](./gitops.md), five for [policy packs](./policies.md), four for [templates and the data root](./deploy.md) and four for imported stacks |
| Sidebar entries | 11 |
| Dashboard widgets | `cluster-health`, `workloads`, `events` |
| Workflow nodes | `kubernetes-scale-deployment`, `kubernetes-deployment-action`, `kubernetes-delete-pod`, `kubernetes-pod-logs`, `kubernetes-summary`, `kubernetes-event`. The deployment and pod fields are pick lists, and a typed name or `namespace/name` is still accepted |
| Availability history | Every minute, each active cluster linked to an environment reports its pods as `k8s_pod` spans (Ready is up, Running but not Ready or in a crash loop is degraded, Pending, Failed or Terminating is down; an unreachable or switched-off cluster's pods are unknown; a deleted, unlinked or relinked cluster's pods are closed in the environment it left; pods are listed page by page, so any cluster size reconciles). Only the node holding the availability reconcile lease polls. Reading them needs `availability.view` and `kubernetes.view`. See [Availability history](../observability/availability/README.md) |
| Migrations | `0001_init.sql`, `0002_argocd.sql` (the optional per-cluster Argo CD connection), `0003_policy_packs.sql` (the packs applied per namespace), `0004_data_root.sql` (each cluster's data root and its node), `0005_stack_imports.sql` (imported stacks waiting to be applied) |
| Alert conditions | eight, among them `namespace_policy_drift` for [policy packs](./policies.md) |
| Backend | 14 Go files, ~5,745 lines |

## Permissions it adds

| Key | Scope | What it allows |
|---|---|---|
| `kubernetes.view` | env | View Kubernetes |
| `kubernetes.logs` | env | Read Kubernetes pod logs |
| `kubernetes.manage` | env | Manage Kubernetes workloads |
| `kubernetes.delete` | env | Delete Kubernetes workloads |
| `kubernetes.clusters.manage` | global | Manage Kubernetes clusters |
| `kubernetes.gitops.manage` | env | Sync and refresh Argo CD applications; reconcile, suspend and resume Flux objects |
| `kubernetes.policy.manage` | env | Apply and revert Pod Security and network-policy packs on a namespace |
| `kubernetes.deploy` | env | Deploy a workload from a McHarbor template |
| `kubernetes.data_root.manage` | global | Set or clear the folder on a node that template workloads keep their data under |
| `kubernetes.stacks.manage` | env | Record a stack the stack importer read without applying it, apply it to its cluster and namespace, and discard it (preset: operator) |

## In this section

| Page | What it covers |
|---|---|
| [Configuration](./configuration.md) | Prerequisites, every field, and the setup order |
| [Argo CD and Flux](./gitops.md) | The GitOps view: sync state and drift, sync, refresh, reconcile, suspend and resume, the optional Argo CD token |
| [Policy packs](./policies.md) | Pod Security levels and default-deny coverage per namespace; apply a pack after a dry run, revert it, drift alerts |
| [Deploy and the data root](./deploy.md) | The deployment template with its volume claim, and the per-cluster data root checked on a node |
| [Troubleshooting](./troubleshooting.md) | Symptoms, causes and fixes |
| [Developer](../development/add-ons/kubernetes.md) | The adapter it registers, its Go layout, and how to build, sign and fork it |

## Related

- [Add-ons](../plugins/addons.md): what the six have in common, and what the plugin runtime does with them
- [Plugin catalog](../plugins/catalog.md): every shipped plugin
