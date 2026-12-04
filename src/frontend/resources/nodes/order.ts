// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { NodeDefinition } from '@resources/types/workflows';

const categoryOrder = ['trigger', 'action', 'logic', 'utility', 'integration'];

/** The palette order: by category, then by key. Kept apart from the registry so an eager importer does not pull the whole catalogue. */
export function compareNodeDefinitions(a: NodeDefinition, b: NodeDefinition): number {
  const catDiff = categoryOrder.indexOf(a.category) - categoryOrder.indexOf(b.category);
  return catDiff !== 0 ? catDiff : a.key.localeCompare(b.key);
}
