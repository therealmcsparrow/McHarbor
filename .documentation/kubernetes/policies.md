# Policy packs (Pod Security and network policies)

The **Policies** entry in the Kubernetes section shows, per namespace, which Pod Security level its pods meet and whether a default-deny network policy covers it. A pack applies either with one action, after a server-side dry run, and reverts cleanly.

The check is read live through the cluster's own credential and cached for 60 seconds per cluster and target level. Applying or reverting a pack clears that cluster's cache.

## What it shows

One row per namespace (at most 200 namespaces and 5,000 pods per check; past that the page says the view is partial):

| Column | Meaning |
|---|---|
| Pod Security (enforce / audit / warn) | the namespace's `pod-security.kubernetes.io/{enforce,audit,warn}` labels; **not set** when a label is absent |
| Violations now | pods that break the level the namespace enforces today, at its `enforce-version` |
| Violations at target | pods that would break the target level picked at the top of the page (**Restricted** by default, or **Baseline**), at the cluster's own minor version |
| Ingress, Egress | **Default-deny** when a NetworkPolicy selects every pod (`podSelector: {}`) for that direction, otherwise **Open** |
| Packs | the McHarbor packs applied to the namespace |
| Drift | **Drifted** when the live labels or pack objects no longer match what McHarbor applied |

The list button opens the namespace: the strictest level every pod meets, each failing pod with its failing checks (host path volumes, privileged containers, capabilities, and so on), and what drifted.

Pods are judged by `k8s.io/pod-security-admission`'s own evaluator, the code the API server's admission plugin runs, so a finding here is the finding the cluster makes. A pod that already succeeded or failed is not judged. An `enforce` label value Pod Security Admission cannot parse is shown, and judged, as Restricted, because that is what the API server enforces for it.

**Exemptions are not known here.** The API server's `AdmissionConfiguration` can exempt usernames, runtime classes and namespaces from Pod Security. McHarbor cannot read that file, so a pod the API server exempts is still listed as violating, and the dry-run warnings in the preview are the authority on what the cluster will actually refuse.

### The network plugin caveat

A NetworkPolicy only has an effect on a cluster whose network plugin enforces it. The page always says so. When a known network plugin's DaemonSet is found in `kube-system` (Calico, Cilium, Canal, Weave Net, Antrea, kube-router, Flannel, the Amazon VPC CNI) it is named, and Flannel and the Amazon VPC CNI are called out as not enforcing NetworkPolicy on their own. This is a heuristic: a renamed DaemonSet is not recognised, and an embedded controller (k3s) has no DaemonSet to find.

## Packs

### Pod Security

| Pack | enforce | audit | warn |
|---|---|---|---|
| **Baseline enforced, Restricted warned and audited** (recommended) | baseline | restricted | restricted |
| **Restricted enforced** | restricted | restricted | restricted |
| **Observe only** | unchanged | restricted | restricted |

Every level label is pinned to the cluster's minor version at apply time (`v1.NN`), never `latest`, so a cluster upgrade does not silently tighten the namespace. Only `privileged`, `baseline` and `restricted` and a version of the form `v1.NN` ever reach a label.

### Network policies

| Pack | Objects |
|---|---|
| **Default-deny ingress** | one policy selecting every pod, type Ingress, no rules |
| **Default-deny egress, allow DNS** | a default-deny egress policy, plus one allowing UDP and TCP 53 to the pods labelled `k8s-app: kube-dns` in `kube-system` (CoreDNS keeps that label on kubeadm, k3s, EKS, GKE and AKS). Everything else outgoing is cut, including the Kubernetes API server, other namespaces and external hosts. **NodeLocal DNSCache:** pods there send DNS to a node-local address (usually `169.254.20.10`) served by a host-network pod, which this allowance does not cover on most network plugins; add your own policy for it before applying the pack |
| **Allow from the same namespace** | ingress from every pod in the namespace |
| **Allow from labelled namespaces** | ingress from namespaces carrying a label you choose, for example the ingress controller's namespace |

Each object is named `mcharbor-pack-<pack>-<n>` and labelled `app.kubernetes.io/managed-by=mcharbor` and `mcharbor.io/policy-pack=<pack>`. It is written with server-side apply under the field manager `mcharbor`. If an object with the pack's name exists without those labels, the apply is refused rather than taking it over.

Several network packs can be applied to one namespace; they are recorded together.

## Applying a pack

1. **Apply pack** on a row, pick the pack (and, for labelled namespaces, the label key and value), then **Preview**.
2. The preview runs the change as a server-side dry run. It lists the labels or objects it would write, the API server's own warnings (Pod Security Admission names the existing pods that would break an enforced level there) and the pods that violate the level.
3. **Apply** writes it. The apply carries the preview's token, a hash of what the preview showed (the namespace's `resourceVersion`, every NetworkPolicy in it, the pack and its parameters, the pinned version and the violating pods). If any of it moved since the preview, the apply is refused and you preview again. A Pod Security change is also a merge patch with a `resourceVersion` precondition.

Two cases are destructive and need the namespace name typed (the request carries `acknowledgeViolations` and `confirmNamespace`, and the server refuses without both):

- **Enforcing a level over violating pods**, or over a namespace with more pods than one check reads (then not every violation is known). Existing pods keep running, but the next rollout of a violating workload is refused, and the dialog says so.
- **Every default-deny pack.** The confirm shows the pack, how many running pods it reaches, the network plugin caveat, and what it cuts: for egress, traffic to the Kubernetes API server, other namespaces and external hosts (DNS stays allowed); for ingress, traffic from other pods, other namespaces, ingress controllers and outside the cluster.

### What happens if an apply fails part way

McHarbor records the assignment as **applying** before it touches the cluster, and marks it **applied** only when every write succeeded. A network pack writes its allow objects (the DNS allowance) before its deny objects, so a failure never leaves a namespace denied without DNS. On any failure the objects this attempt created are deleted again, deny first, on a fresh 30 second context, so a timed-out request does not stop the rollback; a Pod Security patch whose record cannot be completed is patched back to the labels it replaced. The record is then left **failed** (or still **applying** when the store itself is failing), and **Revert** works from it either way. When the pack replaces one that was applied before, the last good pack, templates and labels stay in the record and the failed attempt is kept beside it; **Revert** deletes the objects of both. The Policies table shows **Applying** or **Apply failed** in the drift column, and the namespace dialog explains it.

**Refused:** enforcing a level, and the two default-deny packs, on `kube-system`, `kube-public`, `kube-node-lease` and McHarbor's own `mcharbor-*` namespaces. **Observe only** and the allow packs are permitted there.

A held apply goes through the approvals queue like any other plugin action (`plugin:<key>` category).

## Reverting

**Revert** on a row picks what to undo:

- **Pod Security labels** put the six `pod-security.kubernetes.io/*` labels back the way they were before McHarbor first applied a pack to the namespace: a label that was absent is removed, one that was present gets its old value. Changing from one PSS pack to another keeps that original record.
- **A network pack** deletes only the policies the stored record renders (`mcharbor-pack-<pack>-<n>`), and only while they still carry both McHarbor pack labels for that pack. Labels alone never select an object: a policy with copied labels but another name survives, and so does a recorded name whose labels someone removed. The default-deny objects are deleted before the allow objects, and a record that failed on a re-apply also clears whatever the failed attempt left behind.

## Drift and alerts

McHarbor stores what it applied (`plugin_kubernetes_policy_assignments`, plugin migration `0003_policy_packs.sql`). A namespace is drifted when a label the pack set has another value, or a pack object is missing, lost a label or has a different spec. The alert condition **Namespace policy drift** (`namespace_policy_drift`, source Kubernetes) fires per drifted namespace; only namespaces with a pack are subjects. Drift is measured only for an **applied** record: a failed or applying one is shown as its state and never counts as drift or fires the alert.

## Reports and runbooks

- The reports `exposure` facet lists, per namespace, **no ingress default-deny** and **pss below baseline** (pods that do not all meet Baseline), read through `kubernetes.view`.
- Runbook diagnostic step **k8s.policy.check** returns the same check for a cluster.

## Permissions

| Key | Scope | What it allows |
|---|---|---|
| `kubernetes.view` | env | the check, the pack list and the preview (a dry run changes nothing) |
| `kubernetes.policy.manage` | env | applying and reverting packs. The operator preset includes it |

Audit actions: `plugin.kubernetes.policy.applied` (at warning when it enforces a level or applies a default-deny) and `plugin.kubernetes.policy.reverted` (warning).

## What the cluster credential needs

On top of what the rest of the plugin reads, the connection's credential needs:

| Verb | Resource | For |
|---|---|---|
| list, get | namespaces, pods, networkpolicies.networking.k8s.io | the check |
| list | daemonsets.apps in `kube-system` | the network plugin heuristic (optional; without it the plugin is shown as unknown) |
| patch | namespaces | applying and reverting Pod Security packs |
| patch, delete | networkpolicies.networking.k8s.io | applying (server-side apply) and reverting network packs |

A refusal from the cluster's RBAC names the verb and the resource it lacks.

## API

| Method | Path | Body |
|---|---|---|
| GET | `/api/kubernetes/policies?cluster=&target=baseline\|restricted` | |
| GET | `/api/kubernetes/policies/packs` | |
| POST | `/api/kubernetes/policies/preview?cluster=` | `{namespace, pack, params?}` |
| POST | `/api/kubernetes/policies/apply?cluster=` | `{namespace, pack, params?, previewToken, acknowledgeViolations?, confirmNamespace?}` |
| POST | `/api/kubernetes/policies/revert?cluster=` | `{namespace, kind: "pss"\|"netpol", pack?}` |

`params` is only for **Allow from labelled namespaces**: `{namespaceLabelKey, namespaceLabelValue}`.

## Known limits

- No CLI commands yet.
- The check reads at most 200 namespaces and 5,000 pods per cluster.
- Coverage is what the policies say. Whether traffic is actually blocked depends on the network plugin.
