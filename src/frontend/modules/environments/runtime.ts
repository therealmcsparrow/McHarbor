// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

/** Key under `runtime.*` in the environments namespace; a runtime the UI does not know reads as Docker, never as a raw key. */
export function runtimeLabelKey(runtime: string | undefined): 'runtime.docker' | 'runtime.podman' {
  return runtime === 'podman' ? 'runtime.podman' : 'runtime.docker';
}
