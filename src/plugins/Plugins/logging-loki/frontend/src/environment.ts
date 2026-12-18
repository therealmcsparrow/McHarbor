// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useSyncExternalStore } from 'react';

type EnvironmentBridge = {
  snapshot: () => string;
  subscribe: (listener: (environmentId: string) => void) => () => void;
};

// The bundle has its own copy of the host's stores, so the selected environment comes over the
// bridge the host publishes on window.
const readBridge = (): EnvironmentBridge | undefined =>
  (window as Window & { McharborHost?: { environment?: EnvironmentBridge } }).McharborHost?.environment;

const selected = (): string => readBridge()?.snapshot() ?? '';

const listen = (notify: () => void): (() => void) => readBridge()?.subscribe(() => notify()) ?? (() => undefined);

/** The environment the host has selected; '' before the bridge exists. */
export function useSelectedEnvironment(): string {
  return useSyncExternalStore(listen, selected, selected);
}
