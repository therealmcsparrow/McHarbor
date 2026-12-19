// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { StatusPageItemInput } from './useStatusPages';

export const HOST_KINDS = ['stack', 'container'] as const;

export type ServiceChoice = { value: string; label: string };

export const isHostKind = (kind: string) => (HOST_KINDS as readonly string[]).includes(kind);

/**
 * Applies a change to one item. A reference only means something in the environment and
 * kind it was picked for, so changing either clears it rather than keeping a name the new
 * choice cannot resolve.
 */
export function changeItem(item: StatusPageItemInput, patch: Partial<StatusPageItemInput>): StatusPageItemInput {
  const next = { ...item, ...patch };
  const moved =
    (patch.environmentId !== undefined && patch.environmentId !== item.environmentId) ||
    (patch.kind !== undefined && patch.kind !== item.kind);
  return moved && patch.ref === undefined ? { ...next, ref: '' } : next;
}

/** Picks a service from the list; the public name is pre-filled from it only while empty. */
export function chooseService(item: StatusPageItemInput, choice: ServiceChoice): StatusPageItemInput {
  return { ...item, ref: choice.value, displayName: item.displayName.trim() === '' ? choice.label : item.displayName };
}

/** Whether ref is one of the listed choices; a ref that is not is shown in the manual field. */
export function containsRef(choices: ServiceChoice[], ref: string): boolean {
  return choices.some((c) => c.value === ref);
}

/** A container's first name without the leading slash the Docker API puts on it. */
export function containerRef(names: string[] | undefined): string {
  return (names?.[0] ?? '').replace(/^\//, '');
}
