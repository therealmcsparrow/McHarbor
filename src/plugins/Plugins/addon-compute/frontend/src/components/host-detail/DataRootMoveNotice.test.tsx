// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { render, screen } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { TooltipProvider } from '@resources/components/ui/Tooltip';
import { DataRootMoveNotice } from './DataRootMoveNotice';
import type { DataRootMoveStatus } from '../../types';

const get = vi.hoisted(() => vi.fn());

vi.mock('@core/api/client', () => ({ api: { get }, envelopeStatus: () => undefined }));

function status(overrides: Partial<DataRootMoveStatus>): DataRootMoveStatus {
  return {
    state: 'running',
    phase: 'switched',
    progress: 100,
    environmentId: 'env1',
    moveId: 'm1',
    dataRoot: '/srv/data',
    from: { vmRoot: '/var/lib/mcharbor/compute/vm' },
    to: { vmRoot: '/srv/data/compute/vm' },
    stoppedGuests: [],
    guestsToStart: [],
    graceHours: 24,
    sourceKept: true,
    bytesMoved: 0,
    bytesTotal: 0,
    ...overrides,
  };
}

function mount() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <TooltipProvider>
        <DataRootMoveNotice envId="env1" />
      </TooltipProvider>
    </QueryClientProvider>,
  );
  return client;
}

describe('DataRootMoveNotice', () => {
  beforeEach(() => get.mockReset());

  it('reads the status of the environment it is given', async () => {
    get.mockResolvedValue({ success: true, data: status({ phase: 'purged', state: 'done', sourceKept: false }) });
    mount();

    expect(await screen.findByText('The old copy was deleted.')).toBeInTheDocument();
    expect(get).toHaveBeenCalledWith('/compute/data-root/status?env=env1');
  });

  it('tells the operator to start the stopped guests from the new location before the purge', async () => {
    get.mockResolvedValue({
      success: true,
      data: status({ guestsToStart: ['vm-101', 'ct-7'], message: 'dataRoot.move.phase.guestsToStart' }),
    });
    mount();

    expect(
      await screen.findByText(
        'Start these guests from the new location. The old copy is deleted only after they have run there for 30 minutes and the grace period has passed:',
      ),
    ).toBeInTheDocument();
    expect(screen.getByText('vm-101')).toBeInTheDocument();
    expect(screen.getByText('ct-7')).toBeInTheDocument();
    expect(
      screen.getByText(
        'Waiting for the guests to be started from the new location. Compute cannot start virtual machines or containers itself.',
      ),
    ).toBeInTheDocument();
  });

  it('says why an old copy was kept and keeps the agent detail behind the error control', async () => {
    get.mockResolvedValue({
      success: true,
      data: status({
        phase: 'kept',
        state: 'done',
        reason: 'purge_referenced',
        error: '/var/lib/mcharbor/compute/vm; pool tank names it',
      }),
    });
    mount();

    expect(
      await screen.findByText('Old copy kept: a storage pool or guest configuration still refers to it.'),
    ).toBeInTheDocument();
    expect(screen.queryByText('/var/lib/mcharbor/compute/vm; pool tank names it')).not.toBeInTheDocument();
  });

  it('reports a rollback and the guests to start again from the old location', async () => {
    get.mockResolvedValue({
      success: true,
      data: status({
        phase: 'rolled_back',
        state: 'failed',
        reason: 'health_failed',
        stoppedGuests: ['vm-101'],
        sourceKept: false,
      }),
    });
    mount();

    expect(
      await screen.findByText(
        'The host did not stay healthy on the new location, so the roots were switched back to the old copy. Changes made since the switch stay behind at the new location.',
      ),
    ).toBeInTheDocument();
    expect(
      screen.getByText('These guests were stopped for the rollback. Start them again from the old location:'),
    ).toBeInTheDocument();
    expect(screen.getByText('vm-101')).toBeInTheDocument();
  });

  it('shows nothing when the host never had a data-root move', async () => {
    get.mockResolvedValue({ success: true, data: status({ phase: 'idle', state: 'pending' }) });
    const client = mount();

    await vi.waitFor(() => expect(client.getQueryState(['compute', 'data-root-move', 'env1'])?.status).toBe('success'));
    expect(screen.queryByText(/old copy/i)).not.toBeInTheDocument();
    expect(screen.queryByText('Data-root move')).not.toBeInTheDocument();
    expect(screen.queryByText(/guests/i)).not.toBeInTheDocument();
  });
});
