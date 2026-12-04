// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useSyncExternalStore } from 'react';

type EnvironmentBridge = {
  snapshot: () => string;
  subscribe: (listener: (environmentId: string) => void) => () => void;
};

// The bundle compiles its own copy of the host's stores, so the selected
// environment can only be read through the bridge the host publishes.
function bridge(): EnvironmentBridge | null {
  return (window as Window & { McharborHost?: { environment?: EnvironmentBridge } }).McharborHost?.environment ?? null;
}

function subscribe(onChange: () => void): () => void {
  const host = bridge();
  return host ? host.subscribe(() => onChange()) : () => undefined;
}

function snapshot(): string {
  return bridge()?.snapshot() ?? '';
}

export function useEnvironmentId(): string {
  return useSyncExternalStore(subscribe, snapshot, snapshot);
}
