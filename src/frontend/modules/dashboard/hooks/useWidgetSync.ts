// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useEffect, useSyncExternalStore } from 'react';
import { moduleRegistry } from '@core/module/registry';
import { useWidgetCatalogDefinitions, type WidgetCatalogDefinition } from '@resources/hooks/useWidgetCatalog';
import { useWidgetRegistryStore } from '../stores/widget-registry';
import { useDashboardLayoutStore } from '../stores/dashboard-layout';
import { widgetCatalogue } from '../widgets/registry';
import { DOWNLOADED_PREFIX } from '../widgets/downloaded-loader';

/**
 * Fetches widget definitions from the backend API and filters the dashboard
 * registry down to currently enabled built-in, plugin and downloaded widgets.
 */
export function useWidgetSync() {
  const setDefinitions = useWidgetRegistryStore((s) => s.setDefinitions);
  const mergeDownloaded = useWidgetRegistryStore((s) => s.mergeDownloaded);
  const pruneUnavailable = useDashboardLayoutStore((s) => s.pruneUnavailable);
  const query = useWidgetCatalogDefinitions();
  // A plugin bridge contributes widgets as its bundles resolve; each one re-runs the merge below.
  const contributed = useSyncExternalStore(
    (onChange) => moduleRegistry.subscribe(onChange),
    () => moduleRegistry.version(),
  );

  useEffect(() => {
    const catalogue = widgetCatalogue();
    if (!query.data) {
      const downloaded = useWidgetRegistryStore
        .getState()
        .definitions.filter((d) => String(d.id).startsWith(DOWNLOADED_PREFIX));
      setDefinitions([...catalogue, ...downloaded]);
      return;
    }

    const enabledLookup = new Map(query.data.map((definition) => [definition.key, definition.enabled !== false]));
    // Built-in and plugin widgets are one list; the catalog's availability override drops a disabled one here.
    setDefinitions(catalogue.filter((definition) => enabledLookup.get(String(definition.id)) !== false));

    // Downloaded widgets come from the same catalog response; the store only
    // registers the ones the server reports verified.
    mergeDownloaded(
      query.data.filter((definition) => definition.source === 'downloaded' && definition.enabled !== false),
    );
    pruneUnavailable(new Set(useWidgetRegistryStore.getState().definitions.map((definition) => definition.id)));
  }, [query.data, contributed, pruneUnavailable, setDefinitions, mergeDownloaded]);

  return query;
}

export type WidgetDefinitionWithI18n = WidgetCatalogDefinition;
