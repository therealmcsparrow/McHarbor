// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { moduleRegistry, type ModuleRegistry } from '@core/module/registry';
import type { NodeCatalogueDecl } from '@core/module/types';
import { compareNodeDefinitions } from '@resources/nodes/order';
import type { NodeDefinition } from '../types';

let definitions: NodeDefinition[] = [];
let byKey = new Map<string, NodeDefinition>();
const loaded = new WeakSet<NodeCatalogueDecl>();

/**
 * Pulls every node catalogue the modules declare into the sync lookup the canvas resolves through.
 * The catalogues are lazy, so a page that reads definitions waits on this before it renders.
 */
export async function loadNodeCatalogue(registry: ModuleRegistry = moduleRegistry): Promise<void> {
  const pending = registry.nodes().filter((source) => !loaded.has(source));
  const lists = await Promise.all(pending.map((source) => source.load()));
  for (const source of pending) loaded.add(source);
  if (pending.length === 0) return;
  const merged = new Map(byKey);
  for (const def of lists.flat()) if (!merged.has(def.key)) merged.set(def.key, def);
  byKey = merged;
  definitions = [...merged.values()].sort(compareNodeDefinitions);
}

/** The built-in definition for a canvas action; undefined until `loadNodeCatalogue` resolved. */
export function builtinNodeDefinition(key: string): NodeDefinition | undefined {
  return byKey.get(key);
}

/** The built-ins plus the custom and plugin nodes whose key no built-in owns, in palette order. */
export function allNodeDefinitions(customNodes: readonly NodeDefinition[]): NodeDefinition[] {
  if (customNodes.length === 0) return definitions;
  return [...definitions, ...customNodes.filter((d) => !byKey.has(d.key))].sort(compareNodeDefinitions);
}
