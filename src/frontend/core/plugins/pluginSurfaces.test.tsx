// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { describe, expect, it, vi } from 'vitest';
import { screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router';
import '@core/router/modules';
import { createModuleRegistry } from '@core/module/registry';
import { renderWithProviders } from '../../test/render';
import { PluginTabPanel } from './PluginTabPanel';
import { PluginTopbarBridge, contributePluginTopbar } from './bridge-topbar';
import { usePluginLoader } from './loader';
import type { PluginTopbarItem } from './loaderTypes';

vi.mock('./pluginComponent', async (orig) => ({
  ...(await orig<typeof import('./pluginComponent')>()),
  loadPluginExport: vi.fn(),
}));
import { loadPluginExport } from './pluginComponent';

const item = (over: Partial<PluginTopbarItem> = {}): PluginTopbarItem => ({
  plugin_slug: 'sample',
  slot: 'left',
  label_ns: 'common',
  label_key: 'sample',
  visibility: 'always',
  ...over,
});

describe('plugin surfaces on <Slot>', () => {
  it('mounts a built bundle tab entry through the page.pluginTab slot and passes updates', async () => {
    const mount = vi.fn((el: HTMLElement) => {
      el.textContent = 'built-bundle-tab';
    });
    const update = vi.fn();
    const unmount = vi.fn();
    vi.mocked(loadPluginExport).mockResolvedValue({ mount, update, unmount });
    const { unmount: teardown } = renderWithProviders(
      <MemoryRouter>
        <PluginTabPanel
          slug="sample"
          tabKey="overview"
          context={{ pageId: 'container', tabKey: 'overview', entityId: 'c1' }}
        />
      </MemoryRouter>,
    );
    await waitFor(() => expect(screen.getByText('built-bundle-tab')).toBeInTheDocument());
    expect(mount).toHaveBeenCalledWith(expect.any(HTMLElement), {
      pageId: 'container',
      tabKey: 'overview',
      entityId: 'c1',
    });
    expect(update).toHaveBeenCalled();
    teardown();
    expect(unmount).toHaveBeenCalled();
  });

  it('portals a topbar button into #header-slot and removes it with the item', async () => {
    usePluginLoader.setState({ topbar: [item()] });
    const { container } = renderWithProviders(
      <MemoryRouter>
        <div id="header-slot" />
        <PluginTopbarBridge />
      </MemoryRouter>,
      { container: document.body.appendChild(document.createElement('div')) },
    );
    await waitFor(() =>
      expect(document.querySelector('#header-slot [data-plugin-topbar-id="sample-sample"] button')).not.toBeNull(),
    );
    usePluginLoader.setState({ topbar: [] });
    await waitFor(() => expect(document.querySelector('[data-plugin-topbar-id]')).toBeNull());
    container.remove();
  });

  it('registers no contribution for an unknown visibility and carries the permission on the rest', () => {
    const registry = createModuleRegistry();
    const remove = contributePluginTopbar(
      [item({ label_key: 'a', visibility: 'permission:x.view' }), item({ label_key: 'b', visibility: 'never' })],
      registry,
    );
    expect(registry.slot('app.topbar').map((c) => [c.id, c.permission])).toEqual([['sample-a', 'x.view']]);
    remove();
    expect(registry.slot('app.topbar')).toEqual([]);
  });
});
