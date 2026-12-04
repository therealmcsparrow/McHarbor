// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { ComponentType } from 'react';
import { moduleRegistry, type ModuleRegistry } from '@core/module/registry';
import {
  BUILTIN_WIDGET_DEFINITIONS,
  WIDGET_CATEGORIES,
  type WidgetCategory,
  type WidgetDefinitionMeta,
  type WidgetProps,
  type WidgetTypeId,
} from './catalog';
import { useWidgetRegistryStore } from '../stores/widget-registry';

export type WidgetDefinition = WidgetDefinitionMeta & {
  component: ComponentType<WidgetProps>;
};

/**
 * Every widget type the registry's `dashboard.widget` slot holds: the dashboard module's built-ins
 * and whatever a plugin bridge contributed. A contribution with no metadata cannot be placed, so it is skipped.
 */
export function widgetCatalogue(registry: ModuleRegistry = moduleRegistry): WidgetDefinition[] {
  return registry
    .slot('dashboard.widget')
    .flatMap((c) => (c.meta ? [{ ...c.meta, id: c.id, component: c.component }] : []));
}

useWidgetRegistryStore.getState().setDefinitions(widgetCatalogue());

export const useWidgetDefinitions = () => useWidgetRegistryStore((s) => s.definitions);

export const useWidgetDefinitionMap = () => useWidgetRegistryStore((s) => s.definitionMap);

export function getWidgetDefinitionMap(): Record<string, WidgetDefinition> {
  return useWidgetRegistryStore.getState().definitionMap;
}

export { BUILTIN_WIDGET_DEFINITIONS, WIDGET_CATEGORIES, type WidgetCategory, type WidgetProps, type WidgetTypeId };
