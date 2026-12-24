// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { PluginCardActions } from './PluginCardActions';
import type { PluginEntry } from '../types/plugins';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';

const plugin = {
  slug: 'sample-tool',
  name: 'Slack',
  version: '2026.09.02',
  installed: true,
  versions: [],
} as unknown as PluginEntry & { installed: boolean };

function mount(installedEnabled = true) {
  return renderWithProviders(
    <PluginCardActions plugin={plugin} installedEnabled={installedEnabled} onInstall={vi.fn()} onUpdate={vi.fn()} />,
  );
}

describe('PluginCardActions without a build for this processor', () => {
  const release = { version: '2026.12.01', download_url: 'https://c.invalid/x.tar.gz' };
  const entry = (installed: boolean, unsupported: boolean) => ({
    ...plugin,
    installed,
    versions: [{ ...release, unsupported_platform: unsupported }],
  });

  beforeEach(() => grantPermissions(['plugins.manage']));

  it('says so in place of Install and starts nothing', async () => {
    const onInstall = vi.fn();
    const user = userEvent.setup();
    renderWithProviders(<PluginCardActions plugin={entry(false, true)} onInstall={onInstall} onUpdate={vi.fn()} />);
    const button = screen.getByRole('button', { name: 'Not for this processor' });
    expect(button).toBeDisabled();
    await user.click(button);
    expect(onInstall).not.toHaveBeenCalled();
    expect(screen.queryByRole('button', { name: 'Install' })).not.toBeInTheDocument();
  });

  it('offers Install and Update when there is a build, and no Update when there is none', () => {
    const { unmount } = renderWithProviders(
      <PluginCardActions plugin={entry(false, false)} onInstall={vi.fn()} onUpdate={vi.fn()} />,
    );
    expect(screen.getByRole('button', { name: 'Install' })).toBeEnabled();
    unmount();
    const update = (unsupported: boolean) => (
      <PluginCardActions plugin={entry(true, unsupported)} hasUpdate onInstall={vi.fn()} onUpdate={vi.fn()} />
    );
    const second = renderWithProviders(update(false));
    expect(screen.getByTestId('plugin-update-sample-tool')).toBeEnabled();
    second.unmount();
    renderWithProviders(update(true));
    expect(screen.queryByTestId('plugin-update-sample-tool')).not.toBeInTheDocument();
  });
});

describe('PluginCardActions reconcile', () => {
  const calls = vi.fn();

  beforeEach(() => {
    calls.mockReset();
    server.use(
      http.get('*/api/appstore/plugins/*', () => HttpResponse.json({ success: true, data: [] })),
      http.get('*/api/plugins/loader/:kind', () => HttpResponse.json({ success: true, data: [] })),
      http.post('*/api/appstore/plugins/sample-tool/reconcile', async ({ request }) => {
        calls(await request.json());
        return HttpResponse.json({
          success: true,
          data: { slug: 'sample-tool', version: '2026.09.02', action: 'kept' },
        });
      }),
    );
  });

  it('disables reconcile and names plugins.manage when it is missing', async () => {
    grantPermissions([]);
    const user = userEvent.setup();
    mount();
    const button = screen.getByRole('button', { name: 'Reconcile' });
    expect(button).toBeDisabled();
    await user.hover(button.parentElement as HTMLElement);
    expect(await screen.findAllByText('Requires the plugins.manage permission')).not.toHaveLength(0);
    expect(calls).not.toHaveBeenCalled();
  });

  it('sends one request pinning the catalog version and keeping the enabled flag', async () => {
    grantPermissions(['plugins.manage']);
    const user = userEvent.setup();
    mount(false);
    await user.click(screen.getByRole('button', { name: 'Reconcile' }));
    await waitFor(() => expect(calls).toHaveBeenCalledTimes(1));
    expect(calls).toHaveBeenCalledWith({ version: '2026.09.02', enabled: false });
  });
});
