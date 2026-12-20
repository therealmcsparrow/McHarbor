# Deploy from a template, and the data root

The **Deploy** entry in the Kubernetes section creates a workload from a McHarbor template: one container, one replica and a volume for its data. It is the one place McHarbor itself generates a volume on a cluster, and it is where a cluster's **data root** is used.

## The template

| Field | Meaning |
|---|---|
| Name | the Deployment's name, a lowercase DNS label of at most 54 characters. Its claim is `<name>-data` |
| Namespace | an existing namespace. System namespaces (`kube-system`, `kube-public`, `kube-node-lease`) are refused, and a namespace is never created for you |
| Image | the container image |
| Container port | optional; adds a `containerPort` and nothing else, there is no Service |
| Storage size | a Kubernetes quantity such as `5Gi` |
| Mount path | where the volume is mounted in the container; not `/`, not under `/proc`, `/sys`, `/dev` or `/run/secrets` |
| Environment variables | optional `NAME=value` lines. They are plain values; there are no secret references, so do not put secrets here |

**Preview** asks the server for a dry run and opens a confirm that lists the objects and the generated manifest. Nothing exists on the cluster until you confirm. A name that is already taken (the Deployment, the claim or, with a data root, the volume) is refused and nothing is changed. If a step of the create fails, the objects that call already made are removed again.

The container runs with `allowPrivilegeEscalation: false`, every capability dropped, the `RuntimeDefault` seccomp profile and no service-account token. The Deployment uses the `Recreate` strategy, because the volume is `ReadWriteOnce`.

## Where the data lives

| Cluster has | The claim is |
|---|---|
| no data root | a plain `ReadWriteOnce` claim with no storage class, so the cluster's default StorageClass provisions it. The manifest is the same as before the data root existed |
| a data root | bound to a `hostPath` PersistentVolume at `<root>/k8s/<namespace>/<claim>` (type `DirectoryOrCreate`), reclaim policy `Retain`, with node affinity on `kubernetes.io/hostname` to the node the root was checked on. The claim names the volume and the volume names the claim, so nothing else can bind to it |

The volume is kept when the claim or the Deployment is deleted, and so is the folder on the node. Deleting the data is a separate step on the node. A container that runs as a non-root user may need `<root>/k8s/<namespace>/<claim>` prepared on the node, because a `hostPath` folder is created owned by root.

## The data root

A volume lives on one node, so a cluster's root is a folder **and** the node it was checked on. It is stored by the plugin per cluster (`plugin_kubernetes_data_roots`), not in the host's environment data root: a cluster is not a McHarbor environment, and the host only accepts a root for an environment reached through an agent or the local socket.

Setting a root needs `kubernetes.data_root.manage`, which is global. McHarbor then:

1. refuses a path that is not absolute, climbs with `.` or `..`, holds characters outside letters, digits and `. _ @ + - /`, or is, holds or lies inside a system folder (`/`, `/etc`, `/usr`, `/var`, `/var/lib/kubelet`, `/var/lib/containerd` and the like);
2. checks the node exists and is Ready;
3. runs a short-lived Pod pinned to that node (`nodeName`, in `kube-system` unless you name a namespace) that mounts the folder as a `hostPath` of type `Directory`, creates `<root>/k8s`, writes a marker file with a random value, reads it back, removes it and exits. The Pod runs as root with every capability dropped, a read-only root filesystem and `activeDeadlineSeconds: 60`, and is deleted on every path out, including a cancelled request;
4. stores the root, the node and the node's `kubernetes.io/hostname` label only if that passes. A failure is returned with the Pod's own output or the pod event that explains it.

The check image defaults to `busybox:1.37.0`; an air-gapped cluster names its own in the request. A namespace that enforces Pod Security on `hostPath` volumes refuses the check Pod, so name one that does not. Clearing the root leaves existing volumes and their data where they are; only new workloads change.

Moving existing Kubernetes data to a new root is not supported. The environment-wide **move** of the [data root](../environments/data-root/README.md) does not include Kubernetes.

## Permissions

| Action | Key |
|---|---|
| See the root and preview a template | `kubernetes.view` |
| Deploy a template | `kubernetes.deploy` (env) |
| Set or clear the root | `kubernetes.data_root.manage` (global) |

Setting the root is audited as `plugin.kubernetes.data_root.changed` at warning severity, with the old and new root and the node. A deploy is audited as `plugin.kubernetes.template.deployed` (warning severity when the volume is a `hostPath`) with the image, the objects and the data path; the environment values are never written to the audit row. The cluster credential needs to create PersistentVolumes, claims and Deployments, and pods in the namespace the check uses.

Applying manifests another plugin generates still goes through the [manifest applier](./README.md), whose allow-list is unchanged: it creates neither volumes nor Deployments.

## From the command line

```bash
mcharbor k8s data-root get
mcharbor k8s data-root set --root /srv/mcharbor --node worker-1 --yes
mcharbor k8s deploy preview --name notes --namespace apps --image ghcr.io/example/notes:1.4.2 --storage-size 5Gi --mount-path /data
mcharbor k8s deploy template --name notes --namespace apps --image ghcr.io/example/notes:1.4.2 --storage-size 5Gi --mount-path /data --yes
```

Environment variables go in `--data` as `{"env": [{"name": "LOG_LEVEL", "value": "info"}]}`. `data-root set` with an empty `--root` clears the root.

## Errors

| Code | Meaning |
|---|---|
| `err.kubernetes.template_invalid` | a field is not valid; the detail names it |
| `err.kubernetes.template_namespace_missing` | the namespace does not exist |
| `err.kubernetes.template_exists` | an object of that name already exists |
| `err.kubernetes.template_failed` | the create failed; the detail carries the cluster's reason |
| `err.kubernetes.data_root_invalid` | the folder cannot be a root |
| `err.kubernetes.data_root_node_not_found`, `data_root_node_not_ready` | the node is unknown or not Ready |
| `err.kubernetes.data_root_check_failed` | the check Pod could not write; the detail has its output or event |
| `err.kubernetes.data_root_check_timeout` | the check Pod did not finish within 90 seconds |
