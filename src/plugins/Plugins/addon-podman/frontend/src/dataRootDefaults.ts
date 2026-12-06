// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { dataRootPreview } from '@resources/hooks/useDataRoot';

/** Where a default folder is mounted inside the container. */
export const DATA_MOUNT = '/data';

/** A pod or container name Podman and Kubernetes both accept (an RFC 1123 label). */
const KUBE_NAME = /^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$/;

/** The quadlet unit grammar the agent enforces; only .container and .pod units mount folders. */
const UNIT_NAME = /^([a-zA-Z0-9][a-zA-Z0-9_.-]{0,99})\.(container|pod)$/;

/** `<root>/<pod>/<container>/data`, the layout the move engine relocates as one folder per pod. */
export function kubeDefaultPath(root: string, pod: string, container: string): string | null {
  if (root === '' || !KUBE_NAME.test(pod) || !KUBE_NAME.test(container)) return null;
  return dataRootPreview(root, pod, `${container}/data`);
}

/** A .container unit is its own pod and container (`<root>/<unit>/<unit>/data`); a .pod unit has no container. */
export function quadletDefaultPath(root: string, unitName: string): string | null {
  const match = UNIT_NAME.exec(unitName);
  const base = match?.[1];
  if (root === '' || base === undefined) return null;
  return dataRootPreview(root, base, match?.[2] === 'container' ? `${base}/data` : 'data');
}

export function quadletTemplate(unitName: string, hostPath: string): string {
  if (unitName.endsWith('.container')) return `[Container]\nImage=\nVolume=${hostPath}:${DATA_MOUNT}\n`;
  if (unitName.endsWith('.pod')) return `[Pod]\nVolume=${hostPath}:${DATA_MOUNT}\n`;
  return '';
}

export function kubeTemplate(pod: string, container: string, hostPath: string): string {
  return `apiVersion: v1
kind: Pod
metadata:
  name: ${pod}
spec:
  containers:
  - name: ${container}
    image: 
    volumeMounts:
    - name: data
      mountPath: ${DATA_MOUNT}
  volumes:
  - name: data
    hostPath:
      path: ${hostPath}
      type: DirectoryOrCreate
`;
}
