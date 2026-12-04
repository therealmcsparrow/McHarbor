// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { MemoryRouter } from 'react-router';
import { afterEach, describe, expect, it, vi } from 'vitest';
import '@core/router/modules';
import { moduleRegistry } from '@core/module/registry';
import { usePluginLoader } from '@core/plugins/loader';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { useWidgetSync } from '../hooks/useWidgetSync';
import { useWidgetRegistryStore } from '../stores/widget-registry';
import { widgetCatalogue } from '../widgets/registry';
import { PluginWidgetBridge } from './PluginWidgetBridge';

vi.mock('@core/plugins/pluginComponent', async (orig) => ({
  ...(await orig<typeof import('@core/plugins/pluginComponent')>()),
  loadPluginComponent: vi.fn(),
}));
import { loadPluginComponent } from '@core/plugins/pluginComponent';

const ID = 'plugin:sample:tile';

afterEach(() => usePluginLoader.setState({ widgets: [] }));

describe('a built plugin bundle widget on the dashboard catalogue', () => {
  it('contributes size, category and a mounting component through the registry, and the dashboard lists it', async () => {
    const mount = vi.fn((el: HTMLElement) => {
      el.textContent = 'built-bundle-widget';
    });
    const update = vi.fn();
    const unmount = vi.fn();
    vi.mocked(loadPluginComponent).mockResolvedValue({ mount, update, unmount } as never);
    usePluginLoader.setState({
      widgets: [
        {
          plugin_slug: 'sample',
          key: 'tile',
          title: 'sample:widgets.tile.label',
          default_size: '6x3',
          settings: { description: 'sample:widgets.tile.description', min_width: 3, min_height: 2 },
        },
      ],
    });
    grantPermissions('*');
    server.use(http.get('*/api/widgets/definitions', () => HttpResponse.json({ success: true, data: [] })));

    renderWithProviders(<PluginWidgetBridge />);
    await waitFor(() => expect(moduleRegistry.slot('dashboard.widget').some((c) => c.id === ID)).toBe(true));

    const entry = widgetCatalogue().find((d) => d.id === ID);
    expect(entry).toMatchObject({ category: 'plugin', defaultSize: { w: 6, h: 3 }, minSize: { w: 3, h: 2 } });

    const Widget = entry?.component;
    if (!Widget) throw new Error('no component');
    const view = renderWithProviders(
      <MemoryRouter>
        <Widget colSpan={6} typeId={ID} />
      </MemoryRouter>,
    );
    await waitFor(() => expect(screen.getByText('built-bundle-widget')).toBeInTheDocument());
    expect(mount).toHaveBeenCalledWith(
      expect.any(HTMLElement),
      expect.objectContaining({ slug: 'sample', key: 'tile', typeId: ID }),
    );
    view.unmount();
    expect(unmount).toHaveBeenCalled();
  });
});

describe('useWidgetSync with a plugin contribution', () => {
  const contribute = () =>
    moduleRegistry.contribute(
      'dashboard.widget',
      {
        id: 'plugin:probe:one',
        meta: {
          labelKey: 'x',
          descriptionKey: 'x',
          category: 'plugin',
          icon: widgetCatalogue()[0]!.icon,
          defaultSize: { w: 4, h: 3 },
          minSize: { w: 2, h: 2 },
        },
        component: () => null,
      },
      'plugin:probe',
    );
  const Harness = () => {
    useWidgetSync();
    return null;
  };

  it('lists a contributed widget beside the built-ins', async () => {
    grantPermissions('*');
    server.use(http.get('*/api/widgets/definitions', () => HttpResponse.json({ success: true, data: [] })));
    const remove = contribute();
    renderWithProviders(<Harness />);
    await waitFor(() => expect(useWidgetRegistryStore.getState().definitionMap['plugin:probe:one']).toBeDefined());
    expect(useWidgetRegistryStore.getState().definitionMap['containers']).toBeDefined();
    remove();
  });

  it('drops it when the catalog disables it', async () => {
    grantPermissions('*');
    server.use(
      http.get('*/api/widgets/definitions', () =>
        HttpResponse.json({ success: true, data: [{ key: 'plugin:probe:one', enabled: false }] }),
      ),
    );
    const remove = contribute();
    renderWithProviders(<Harness />);
    await waitFor(() => expect(useWidgetRegistryStore.getState().definitionMap['containers']).toBeDefined());
    await waitFor(() => expect(useWidgetRegistryStore.getState().definitionMap['plugin:probe:one']).toBeUndefined());
    remove();
  });
});
