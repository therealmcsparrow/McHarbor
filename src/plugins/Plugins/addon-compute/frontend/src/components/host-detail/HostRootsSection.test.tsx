// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { render, screen } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { TooltipProvider } from '@resources/components/ui/Tooltip';
import { HostRootsSection } from './HostRootsSection';
import type { DataRootFollow, EnvironmentLocationsView, OverviewEntry } from '../../types';

const get = vi.hoisted(() => vi.fn());

vi.mock('@resources/hooks/usePermissionGate', () => ({
  usePermissionGate: () => ({ allowed: true, denied: false, reason: '' }),
}));
vi.mock('@core/api/client', () => ({ api: { get }, envelopeStatus: () => undefined }));

const entry = { environmentId: 'env1', name: 'host one' } as OverviewEntry;

function view(dataRoot: DataRootFollow | undefined, applied: boolean): EnvironmentLocationsView {
  const fromRoot =
    dataRoot &&
    dataRoot.state !== 'pending_move' &&
    dataRoot.state !== 'rolled_back' &&
    dataRoot.state !== 'move_required';
  return {
    stored: { scopeId: 'env1' },
    global: { scopeId: 'global' },
    agentDefaults: { scopeId: 'env1' },
    dataRoot,
    effective: {
      environmentId: 'env1',
      vmPath: fromRoot ? '/srv/data/compute/vm' : '/var/lib/mcharbor/compute/vm',
      diskPath: fromRoot ? '/srv/data/compute/ct' : '/var/lib/mcharbor/compute/ct',
      imagePath: fromRoot ? '/srv/data/compute/images' : '/var/lib/mcharbor/compute/images',
      vmSource: fromRoot ? 'dataRoot' : 'agent',
      diskSource: fromRoot ? 'dataRoot' : 'agent',
      imageSource: fromRoot ? 'dataRoot' : 'agent',
      applied,
    },
  };
}

function mount() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <TooltipProvider>
        <HostRootsSection entry={entry} />
      </TooltipProvider>
    </QueryClientProvider>,
  );
}

describe('HostRootsSection data root', () => {
  beforeEach(() => get.mockReset());

  it('names the data root as the source and says why it is not applied', async () => {
    get.mockResolvedValue({
      success: true,
      data: view({ path: '/srv/data', state: 'not_applied', reason: 'guests_running' }, false),
    });
    mount();

    expect(await screen.findByText("Follows the environment's data root /srv/data.")).toBeInTheDocument();
    expect(screen.getAllByText('Environment data root')).toHaveLength(3);
    expect(screen.getByText('Not applied on the host')).toBeInTheDocument();
    expect(
      screen.getByText('Not applied: guests are running on this host. Stop them, then retry.'),
    ).toBeInTheDocument();
  });

  it('shows an applied data root without a not-applied state', async () => {
    get.mockResolvedValue({ success: true, data: view({ path: '/srv/data', state: 'applied' }, true) });
    mount();

    expect(await screen.findByText("Follows the environment's data root /srv/data.")).toBeInTheDocument();
    expect(screen.queryByText('Not applied on the host')).not.toBeInTheDocument();
  });

  it('says a delegated move is still relocating the data', async () => {
    get.mockResolvedValue({ success: true, data: view({ path: '/srv/data', state: 'pending_move' }, true) });
    mount();

    expect(
      await screen.findByText(
        "A data-root move is relocating this host's compute data. The new locations apply once it switches.",
      ),
    ).toBeInTheDocument();
    expect(screen.queryByText('Environment data root')).not.toBeInTheDocument();
  });

  it('says a rolled-back move left the data at the old locations', async () => {
    get.mockResolvedValue({ success: true, data: view({ path: '/srv/data', state: 'rolled_back' }, true) });
    mount();

    expect(
      await screen.findByText('The data-root move was rolled back. Compute data stays at the old locations.'),
    ).toBeInTheDocument();
    expect(screen.queryByText('Environment data root')).not.toBeInTheDocument();
  });

  it('says a root moved without compute is not applied until compute moves', async () => {
    get.mockResolvedValue({ success: true, data: view({ path: '/srv/data', state: 'move_required' }, true) });
    mount();

    expect(
      await screen.findByText(
        "Not applied — move compute to apply. Guests or images still live at this host's current compute locations, so the data root /srv/data takes effect only once a data-root move includes compute.",
      ),
    ).toBeInTheDocument();
    expect(screen.queryByText('Environment data root')).not.toBeInTheDocument();
  });

  it('says a cleared root keeps deciding while compute data lives under it', async () => {
    get.mockResolvedValue({
      success: true,
      data: view({ path: '/srv/data', state: 'not_applied', reason: 'root_cleared' }, false),
    });
    mount();

    expect(
      await screen.findByText(
        'Not applied — move compute to apply. The data root was cleared, but guests or images still live under it, so compute keeps using it until a data-root move includes compute.',
      ),
    ).toBeInTheDocument();
  });

  it('shows nothing about a data root when the environment has none', async () => {
    get.mockResolvedValue({ success: true, data: view(undefined, true) });
    mount();

    expect(await screen.findAllByText('Agent default')).toHaveLength(3);
    expect(screen.queryByText(/data root/)).not.toBeInTheDocument();
  });
});
