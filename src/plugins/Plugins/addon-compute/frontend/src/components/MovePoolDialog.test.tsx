// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { TooltipProvider } from '@resources/components/ui/Tooltip';
import { MovePoolDialog } from './MovePoolDialog';
import { COMPUTE_PERM } from '../permissions';
import type { Pool } from '../types';

const gate = vi.hoisted(() => ({ denied: new Set<string>() }));
const post = vi.hoisted(() => vi.fn());
const get = vi.hoisted(() => vi.fn());

vi.mock('@resources/hooks/usePermissionGate', () => ({
  usePermissionGate: (key: string | string[]) => {
    const keys = Array.isArray(key) ? key : [key];
    const denied = keys.some((k) => gate.denied.has(k));
    return { allowed: !denied, denied, reason: denied ? `Requires the ${keys.join(', ')} permission` : '' };
  },
}));
vi.mock('@core/api/client', () => ({ api: { post, get }, envelopeStatus: () => undefined }));

const pool = {
  id: 'pl1',
  name: 'fast-disks',
  backend: 'dir',
  target: '/srv/pool',
} as Pool;

const plan = {
  poolId: 'pl1',
  from: '/srv/pool',
  to: '/mnt/big/pool',
  entries: 4,
  bytes: 4096,
  runningGuests: ['vm-a'],
};

const planCalls = () => post.mock.calls.filter(([url]) => url === '/compute/pools/pl1/move/plan');
const startCalls = () => post.mock.calls.filter(([url]) => url === '/compute/pools/pl1/move');

function answer(startReply: unknown) {
  post.mockImplementation((url: string) =>
    url.endsWith('/move/plan') ? Promise.resolve({ success: true, data: plan }) : startReply,
  );
}

function mount() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <TooltipProvider>
        <MovePoolDialog pool={pool} onClose={vi.fn()} />
      </TooltipProvider>
    </QueryClientProvider>,
  );
}

async function enterNewLocation(user: ReturnType<typeof userEvent.setup>) {
  const field = screen.getByLabelText('Location');
  await user.clear(field);
  await user.type(field, '/mnt/big/pool');
  return screen.findByText('/mnt/big/pool', {}, { timeout: 3000 });
}

describe('MovePoolDialog (edit location)', () => {
  beforeEach(() => {
    gate.denied.clear();
    post.mockReset();
    get.mockReset();
    get.mockResolvedValue({ success: true, data: { poolId: 'pl1', state: 'running', percent: 5 } });
  });

  it('starts at the current path and asks the host nothing until it changes', async () => {
    answer(Promise.resolve({ success: true, data: {} }));
    mount();

    expect(screen.getByLabelText('Location')).toHaveValue('/srv/pool');
    expect(screen.getByText(/This is where the pool is now/)).toBeInTheDocument();
    await new Promise((resolve) => setTimeout(resolve, 800));
    expect(planCalls()).toHaveLength(0);
    expect(screen.getByRole('button', { name: 'Move the data' })).toBeDisabled();
  });

  it('plans a new path and moves only after the operator confirms', async () => {
    answer(Promise.resolve({ success: true, data: { poolId: 'pl1', state: 'running', percent: 0 } }));
    const user = userEvent.setup();
    mount();

    await enterNewLocation(user);
    expect(screen.getByText(/1 guest\(s\) will be shut down/)).toBeInTheDocument();
    expect(startCalls()).toHaveLength(0);

    await user.click(screen.getByRole('button', { name: 'Move the data' }));
    await waitFor(() => expect(startCalls()).toHaveLength(1));
    expect(startCalls()[0]?.[1]).toEqual({ target: '/mnt/big/pool' });
  });

  it('is disabled and names compute.manage when the permission is missing', async () => {
    gate.denied.add(COMPUTE_PERM.MANAGE);
    answer(Promise.resolve({ success: true, data: {} }));
    const user = userEvent.setup();
    mount();

    await enterNewLocation(user);
    const button = screen.getByRole('button', { name: /Move the data/ });
    expect(button).toBeDisabled();
    await user.hover(button.parentElement ?? button);
    expect((await screen.findAllByText(/compute.manage/)).length).toBeGreaterThan(0);
    expect(startCalls()).toHaveLength(0);
  });

  it('keeps the dialog open with the host message when the plan is refused', async () => {
    post.mockResolvedValue({
      success: false,
      code: 'err.compute.invalid_target',
      error: 'compute: /mnt/big/pool is not writable: permission denied',
    });
    const user = userEvent.setup();
    mount();

    const field = screen.getByLabelText('Location');
    await user.clear(field);
    await user.type(field, '/mnt/big/pool');

    expect(await screen.findByText(/is not writable: permission denied/, {}, { timeout: 3000 })).toBeInTheDocument();
    expect(screen.getByRole('dialog')).toBeInTheDocument();
    expect(within(screen.getByRole('dialog')).getByRole('button', { name: /Move the data/ })).toBeDisabled();
  });

  it('sends one request on a double click while the move is starting', async () => {
    let finish: (value: unknown) => void = () => undefined;
    answer(new Promise((resolve) => (finish = resolve)));
    const user = userEvent.setup();
    mount();

    await enterNewLocation(user);
    await user.dblClick(screen.getByRole('button', { name: 'Move the data' }));
    await waitFor(() => expect(startCalls()).toHaveLength(1));
    finish({ success: true, data: { poolId: 'pl1', state: 'running', percent: 0 } });
    await waitFor(() => expect(get).toHaveBeenCalled());
    expect(startCalls()).toHaveLength(1);
  });
});
