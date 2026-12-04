// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useSyncExternalStore, type ComponentType } from 'react';
import { usePermissionGate } from '@resources/hooks/usePermissionGate';
import { moduleRegistry, type ModuleRegistry } from './registry';
import type { SlotContribution, SlotMap, SlotName } from './types';

type SlotOwnProps<K extends SlotName> = {
  name: K;
  /** The host registry unless a test or an isolated surface passes its own. */
  registry?: ModuleRegistry;
};

export type SlotElementProps<K extends SlotName> = SlotOwnProps<K> &
  (Record<string, never> extends SlotMap[K] ? { props?: SlotMap[K] } : { props: SlotMap[K] });

const isActionSlot = (slotName: string) => slotName.endsWith('.actions');

function SlotEntry({
  slot,
  contribution,
  props,
}: {
  slot: string;
  contribution: SlotContribution;
  props: Record<string, unknown>;
}) {
  const gate = usePermissionGate(contribution.permission);
  const Component = contribution.component as ComponentType<Record<string, unknown>>;
  if (isActionSlot(slot)) return <Component {...props} gate={gate} />;
  if (gate.denied) return null;
  return <Component {...props} />;
}

/**
 * Slot renders every contribution to a named UI point in registry order. An empty slot renders
 * nothing. Gating follows the permissions rule: a region drops a denied contribution, a `*.actions`
 * slot renders it with `gate.denied` and the reason naming the missing key.
 */
export function Slot<K extends SlotName>({ name: slotName, registry = moduleRegistry, props }: SlotElementProps<K>) {
  // Subscribing re-renders the slot when a runtime contribution (a plugin bridge) arrives or leaves.
  useSyncExternalStore(
    (listener) => registry.subscribe(listener),
    () => registry.version(),
    () => registry.version(),
  );
  const entries = registry.slot(slotName);
  const shared = (props ?? {}) as Record<string, unknown>;
  return (
    <>
      {entries.map((c) => (
        <SlotEntry key={c.id} slot={slotName} contribution={c as SlotContribution} props={shared} />
      ))}
    </>
  );
}
