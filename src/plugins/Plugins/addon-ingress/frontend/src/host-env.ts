// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useSyncExternalStore } from 'react';

type HostEnvironmentBridge = {
  snapshot: () => string;
  subscribe: (listener: (environmentId: string) => void) => () => void;
};

// The bundle carries its own copy of the host's environment store, so the
// selected environment is read through the bridge the host publishes instead.
function bridge(): HostEnvironmentBridge | null {
  return (
    (window as Window & { McharborHost?: { environment?: HostEnvironmentBridge } }).McharborHost?.environment ?? null
  );
}

function subscribeToHost(onChange: () => void): () => void {
  const host = bridge();
  if (!host) return () => undefined;
  return host.subscribe(() => onChange());
}

function currentEnvironmentId(): string {
  return bridge()?.snapshot() ?? '';
}

/** The environment selected in the host, or '' when the bridge is absent. */
export function useCurrentEnvironmentId(): string {
  return useSyncExternalStore(subscribeToHost, currentEnvironmentId, currentEnvironmentId);
}
