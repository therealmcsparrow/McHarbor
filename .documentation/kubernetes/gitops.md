# Argo CD and Flux (GitOps view)

The **GitOps** entry in the Kubernetes section shows whether what Git says is what runs. It lists the cluster's Argo CD applications and Flux Kustomizations and HelmReleases with their sync state, health and drift, and lets an operator nudge them: sync and refresh for Argo CD, reconcile, suspend and resume for Flux.

Everything is read live from the cluster through the connection's own credential. Nothing is stored except an optional Argo CD API token per cluster. Each list is cached for 15 seconds per cluster, and any action clears that cluster's cache.

## What it shows

### Argo CD

One row per `applications.argoproj.io` object, in every namespace:

| Column | From |
|---|---|
| Name, namespace, project | the Application |
| Source | `spec.source` (repository, then path or chart); a multi-source application shows its first source and how many more it has |
| Revision | `spec.source.targetRevision`, and the revision Argo CD last compared (`status.sync.revision`) |
| Sync status, health | `status.sync.status` and `status.health.status`, as Argo CD reports them |
| Drift | resources Argo CD reports as `OutOfSync`, and, counted apart, live-only resources a prune would delete (`requiresPruning`). Hook resources are never drift |
| Last operation | `status.operationState.phase`; a failed operation's message is behind the error icon |

The list button on a row opens the out-of-sync resources. **Show field differences** asks Argo CD's API for the application's managed resources and lists, per resource, each field Git declares whose live value differs. This needs the cluster's Argo CD API token (below). Without one, the drawer says so and lists the resources only.

The field diff is computed by McHarbor from Argo CD's `targetState` and `liveState`. Fields that only exist on the live object (defaults, status, server-written metadata) are not listed. A Secret is reported as differing or not, and its values are never shown. Helm values are listed by path as changed, never with their content: `spec.source(s).helm.values`, `valuesObject`, `parameters` and `fileParameters` of an Argo CD Application, and `spec.values` and `valuesFrom` of a Flux HelmRelease, because they routinely carry credentials.

**Reveal Helm values** (shown beside **Show field differences** when some values are hidden) asks for the same diff with the Helm values shown. It needs `kubernetes.gitops.manage`, is a `POST .../diff/reveal` and is audited every time. Values under keys whose name reads as a credential (password, token, secret, key, certificate and similar) stay hidden even then, in `valuesObject`, in `spec.values`, in the text of `helm.values` and in `parameters` whose name is such a key. A `helm.values` document that does not parse as YAML stays hidden whole. `mcharbor k8s argocd diff-reveal <namespace> <name>` is the CLI form.

### Flux

One row per `kustomizations.kustomize.toolkit.fluxcd.io` and `helmreleases.helm.toolkit.fluxcd.io` object:

| Column | From |
|---|---|
| Ready | the `Ready` condition; a failure's message is behind the error icon |
| Revision | `status.lastAppliedRevision`, and the source's artifact revision when it differs |
| Source | `spec.sourceRef` (Kustomization) or `status.helmChart` / `spec.chartRef` (HelmRelease) |
| Drift | **Not ready** (`Ready=False`), **Applied revision is behind the source**, or **Helm drift detected** (the HelmRelease `Drifted` condition, present when drift detection is on) |

A suspended object carries a **Suspended** badge wherever it is listed.

For a HelmRelease the revision is a chart version, so it is compared with the HelmChart's artifact revision only when both read as a chart version. Any other format is not compared, so it never shows false drift.

### Empty and refused states

- A cluster that does not serve the CRD shows **Argo CD (or Flux) is not installed on this cluster**. This is an empty state, not an error.
- When the cluster's credential is refused, the page names the verb and resource it lacks (for example `list applications.argoproj.io`). McHarbor does not retry with anything else.

## Actions

| Action | What McHarbor writes | Key |
|---|---|---|
| Argo CD **Refresh** | annotation `argocd.argoproj.io/refresh: normal` | `kubernetes.gitops.manage` |
| Argo CD **Sync** | see below | `kubernetes.gitops.manage`, plus `kubernetes.delete` with prune |
| Flux **Reconcile** | annotation `reconcile.fluxcd.io/requestedAt: <RFC 3339 with nanoseconds>` | `kubernetes.gitops.manage` |
| Flux **Suspend** / **Resume** | `spec.suspend: true` / `false` | `kubernetes.gitops.manage` |

Sync and Suspend ask for confirmation first.

### Two ways to sync an Argo CD application

The sync dialog lets the operator choose, every time, how the sync runs. A cluster has a default (set in its Argo CD connection), and without a token only the Kubernetes API is offered.

| Through | What applies | Needs |
|---|---|---|
| **Argo CD's API** (`POST /api/v1/applications/{name}/sync`) | Argo CD's own RBAC, sync windows, source checks and "one operation at a time" rule. Argo CD can refuse, and its message is shown | The cluster's Argo CD API token with `sync` on the application |
| **The Kubernetes API** | McHarbor's permissions only. **This bypasses Argo CD's sync windows and RBAC**, and the dialog says so | The cluster credential with `patch` on applications |

On the Kubernetes path McHarbor applies Argo CD's rule itself: a sync is refused while an operation is running or the application is being deleted. It writes the top-level `operation` with a JSON patch whose first step tests the `resourceVersion` it read, so two syncs cannot race; the loser is told the application changed. `operation.initiatedBy.username` is the McHarbor user, so Argo CD's history names who asked.

Both paths take an optional revision (a branch, tag, commit or chart version). A multi-source application takes no single revision: the dialog syncs each source at its own target revision, and the API takes `revisions`, one per source in order (written as `operation.sync.revisions` on the Kubernetes path); a single `revision`, or the wrong number of `revisions`, is refused.

When Argo CD refuses a request, its own message is shown only to holders of `kubernetes.clusters.manage`; everyone else sees McHarbor's message, and "another operation is already in progress" maps to its own message. **Prune** is off by default; turning it on also needs `kubernetes.delete`, checked on the server whatever the browser sends.

## Argo CD connection (optional)

Open **Argo CD connection** on the GitOps page. It needs `kubernetes.clusters.manage`.

| Field | Notes |
|---|---|
| Server URL | `https` only, with no credentials, query or fragment. A path prefix is kept (`https://example.com/argocd`). Changing the scheme, host or port removes the stored token unless a new one is saved at the same time, so a token is never sent to a server it was not issued for; the dialog says so |
| API token | Write-only: stored sealed with the host's encryption key, never returned, logged or audited. An empty field keeps the stored token |
| CA certificate | PEM. Empty trusts the system's certificate authorities. TLS is always verified |
| Default sync path | Argo CD's API (needs a token) or the Kubernetes API |

The token must be a **local-account API token or a project-role token**. Argo CD's `/api/v1/session` returns a token only for local accounts with a password and the `login` capability, so a single sign-on user cannot create one that way. A minimal role:

```csv
p, role:mcharbor, applications, get, */*, allow
p, role:mcharbor, applications, sync, */*, allow
```

Drop the `sync` line if every sync should go through the Kubernetes path. Narrow `*/*` to the projects McHarbor may see.

McHarbor calls only the URL stored here. Requests go direct (no proxy), refuse link-local and cloud-metadata addresses after name resolution, and do not follow redirects, so the token reaches no other host. Removing a cluster removes its connection at the next plugin start.

## Minimal cluster permissions

The cluster connection's credential needs:

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata:
  name: mcharbor-gitops
rules:
  - apiGroups: ["argoproj.io"]
    resources: ["applications"]
    verbs: ["get", "list", "watch", "patch"]
  - apiGroups: ["kustomize.toolkit.fluxcd.io"]
    resources: ["kustomizations"]
    verbs: ["get", "list", "watch", "patch"]
  - apiGroups: ["helm.toolkit.fluxcd.io"]
    resources: ["helmreleases"]
    verbs: ["get", "list", "watch", "patch"]
  - apiGroups: ["source.toolkit.fluxcd.io"]
    resources: ["gitrepositories", "ocirepositories", "buckets", "helmcharts"]
    verbs: ["get", "list", "watch"]
```

Leave out `patch` for a read-only view.

## Permissions

| Key | Scope | Presets | Gates |
|---|---|---|---|
| `kubernetes.view` | env | viewer, editor, operator | Every read, including the field diff |
| `kubernetes.gitops.manage` | env | operator | Sync, refresh, reveal Helm values in the diff, reconcile, suspend, resume. Separate from `kubernetes.manage`: a role that may scale a deployment does not thereby push Git's state or stop reconciliation |
| `kubernetes.delete` | env | operator | Also required for a sync with prune |
| `kubernetes.clusters.manage` | global | none | The Argo CD connection |

## Audit

| Action | Severity |
|---|---|
| `plugin.kubernetes.argocd.synced` | warning with prune, otherwise success; records the path (`via`), prune and revision |
| `plugin.kubernetes.argocd.refreshed` | success |
| `plugin.kubernetes.argocd.values_revealed` | warning; records the cluster, application and how many Helm-value fields were shown, never a value |
| `plugin.kubernetes.flux.reconciled` | success |
| `plugin.kubernetes.flux.suspended` | warning |
| `plugin.kubernetes.flux.resumed` | success |
| `plugin.kubernetes.argocd.settings_updated` | success; records whether the token or CA changed, never their value |
| `plugin.kubernetes.argocd.settings_removed` | success |

## Elsewhere in McHarbor

- **Runbooks**: `k8s.argocd.sync` (the cluster's default path, prune off) and `k8s.flux.reconcile`, both gated by `kubernetes.gitops.manage`.
- **Search** (Ctrl+K): Argo CD applications on every cluster, opening the application's drawer.
- **Reports**: each application and Flux object joins the `health` facet. Healthy and synced is up; out of sync, progressing or suspended is degraded; degraded, missing or not ready is down.
- **CLI**: none yet. The planned `k8s argocd` and `k8s flux` commands are recorded for a later release.

## API

| Method | Path | Key |
|---|---|---|
| GET | `/api/kubernetes/gitops/argocd/applications?cluster=` | `kubernetes.view` |
| GET | `/api/kubernetes/gitops/argocd/applications/{namespace}/{name}` | `kubernetes.view` |
| GET | `/api/kubernetes/gitops/argocd/applications/{namespace}/{name}/diff` | `kubernetes.view` |
| POST | `/api/kubernetes/gitops/argocd/applications/{namespace}/{name}/sync` body `{via, revision, prune}` | `kubernetes.gitops.manage` |
| POST | `/api/kubernetes/gitops/argocd/applications/{namespace}/{name}/refresh` body `{hard}` | `kubernetes.gitops.manage` |
| GET / PUT / DELETE | `/api/kubernetes/gitops/argocd/settings?cluster=` | `kubernetes.view` / `kubernetes.clusters.manage` |
| GET | `/api/kubernetes/gitops/flux?cluster=` | `kubernetes.view` |
| POST | `/api/kubernetes/gitops/flux/{kind}/{namespace}/{name}/reconcile\|suspend\|resume` | `kubernetes.gitops.manage` |

`kind` is `kustomizations` or `helmreleases`; namespace and name must be valid Kubernetes names.

## Known limits

- Whether Argo CD's application controller re-checks sync windows for an `operation` written through the Kubernetes API was not verified. Treat the Kubernetes path as bypassing them.
- The `diff` field of Argo CD's `ResourceDiff` is not used; the field diff is computed from the live and target manifests.
- Alerts on an application that stays out of sync or degraded are not part of this release.
