// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { TooltipProvider } from '@resources/components/ui/Tooltip';
import { PoolsPage } from './PoolsPage';
import type { Pool } from '../types';

const get = vi.hoisted(() => vi.fn());
const del = vi.hoisted(() => vi.fn());

vi.mock('@resources/hooks/usePermissionGate', () => ({
  usePermissionGate: () => ({ allowed: true, denied: false, reason: '' }),
}));
vi.mock('@core/api/client', () => ({
  api: { get, del, post: vi.fn(), put: vi.fn() },
  envelopeStatus: () => undefined,
}));

const pool: Pool = {
  id: 'pl1',
  environmentId: 'env1',
  name: 'fast-disks',
  backend: 'dir',
  target: '/srv/pool',
  isDefault: false,
  capacityBytes: 1000,
  usedBytes: 100,
  allocatedBytes: 0,
  volumeCount: 0,
  instant: false,
  state: 'ready',
  createdAt: '2026-11-27T00:00:00Z',
  updatedAt: '2026-11-27T00:00:00Z',
};

function mount() {
  const onOpenPool = vi.fn();
  const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <TooltipProvider>
        <PoolsPage environments={[{ id: 'env1', name: 'host-1' }]} onOpenPool={onOpenPool} />
      </TooltipProvider>
    </QueryClientProvider>,
  );
  return onOpenPool;
}

describe('PoolsPage row actions', () => {
  beforeEach(() => {
    window.localStorage.clear();
    get.mockReset();
    del.mockReset();
    get.mockImplementation((url: string) =>
      Promise.resolve({ success: true, data: url === '/compute/pools' ? [pool] : { filters: [] } }),
    );
  });

  it('opens the delete dialog instead of the pool, and deletes on confirm', async () => {
    del.mockResolvedValue({ success: true });
    const user = userEvent.setup();
    const onOpenPool = mount();

    const row = (await screen.findByText('fast-disks')).closest('tr');
    expect(row).not.toBeNull();
    await user.click(within(row as HTMLElement).getByRole('button', { name: 'Delete' }));

    expect(onOpenPool).not.toHaveBeenCalled();
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText('Delete fast-disks?')).toBeInTheDocument();

    await user.click(within(dialog).getByRole('button', { name: /Delete/ }));
    expect(del).toHaveBeenCalledWith('/compute/pools/pl1', undefined);
  });

  it('opens the edit-location dialog instead of the pool', async () => {
    const user = userEvent.setup();
    const onOpenPool = mount();

    const row = (await screen.findByText('fast-disks')).closest('tr');
    await user.click(within(row as HTMLElement).getByRole('button', { name: 'Edit location' }));

    expect(onOpenPool).not.toHaveBeenCalled();
    expect(await screen.findByRole('dialog')).toBeInTheDocument();
  });

  it('still opens the pool when the row itself is clicked', async () => {
    const user = userEvent.setup();
    const onOpenPool = mount();

    await user.click(await screen.findByText('fast-disks'));
    expect(onOpenPool).toHaveBeenCalledWith('pl1');
  });
});
