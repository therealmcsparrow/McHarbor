// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useEnvironmentList, type EnvironmentCapabilities } from '@resources/hooks/useEnvironmentList';
import { useEnvironmentStore } from '@resources/stores/environment';

export const FULL_CAPABILITIES: EnvironmentCapabilities = { swarm: true, buildCachePrune: true };

type WithCapabilities = { capabilities?: Partial<EnvironmentCapabilities> };

/** An environment that reports no capabilities (an older server, a row still loading) keeps every feature, so Docker never loses one by omission. */
export function capabilitiesOf(target: WithCapabilities | undefined | null): EnvironmentCapabilities {
  return { ...FULL_CAPABILITIES, ...target?.capabilities };
}

/** Capabilities of the given environment, or the current one when no id is passed. */
export function useEnvironmentCapabilities(envId?: string): EnvironmentCapabilities {
  const currentId = useEnvironmentStore((s) => s.currentId);
  const { data } = useEnvironmentList();
  const id = envId || currentId;
  const found = data?.find((e) => e.id === id) ?? data?.find((e) => e.isDefault);
  return capabilitiesOf(found);
}
