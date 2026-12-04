// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { TooltipProvider } from '@resources/components/ui/Tooltip';
import { MoveLocationsDialog } from './MoveLocationsDialog';
import { COMPUTE_PERM } from '../../permissions';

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

const draft = { vmPath: '/mnt/big/vm', diskPath: '', imagePath: '' };
const plan = {
  environmentId: 'env1',
  moves: [{ kind: 'vm', from: '/var/lib/mcharbor/compute/vm', to: '/mnt/big/vm' }],
  entries: 12,
  bytes: 2048,
  runningGuests: ['vm-a'],
};

function answerPlan(startReply: unknown) {
  post.mockImplementation((url: string) =>
    url.endsWith('/move/plan') ? Promise.resolve({ success: true, data: plan }) : startReply,
  );
}

function mount(onSaveOnly = vi.fn(), onClose = vi.fn()) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <TooltipProvider>
        <MoveLocationsDialog envId="env1" draft={draft} onSaveOnly={onSaveOnly} onClose={onClose} />
      </TooltipProvider>
    </QueryClientProvider>,
  );
  return { onSaveOnly, onClose };
}

const startCalls = () => post.mock.calls.filter(([url]) => url === '/compute/locations/env1/move');

describe('MoveLocationsDialog', () => {
  beforeEach(() => {
    gate.denied.clear();
    post.mockReset();
    get.mockReset();
    get.mockResolvedValue({ success: true, data: { poolId: 'locations:env1', state: 'running', percent: 10 } });
  });

  it('shows the plan and moves nothing until the operator confirms', async () => {
    answerPlan(Promise.resolve({ success: true, data: { state: 'running', percent: 0 } }));
    const user = userEvent.setup();
    mount();

    expect(await screen.findByText('/mnt/big/vm')).toBeInTheDocument();
    expect(screen.getByText('/var/lib/mcharbor/compute/vm')).toBeInTheDocument();
    expect(screen.getByText(/1 guest\(s\) will be shut down/)).toBeInTheDocument();
    expect(startCalls()).toHaveLength(0);

    await user.click(screen.getByRole('button', { name: 'Move the data' }));
    await waitFor(() => expect(startCalls()).toHaveLength(1));
    expect(startCalls()[0]?.[1]).toEqual(draft);
  });

  it('only stores the location when the operator declines the move', async () => {
    answerPlan(Promise.resolve({ success: true, data: {} }));
    const user = userEvent.setup();
    const { onSaveOnly } = mount();
    await screen.findByText('/mnt/big/vm');

    await user.click(screen.getByRole('button', { name: 'Only change the location' }));
    expect(onSaveOnly).toHaveBeenCalledTimes(1);
    expect(startCalls()).toHaveLength(0);
  });

  it('is disabled and names compute.manage when the permission is missing', async () => {
    gate.denied.add(COMPUTE_PERM.MANAGE);
    answerPlan(Promise.resolve({ success: true, data: {} }));
    const user = userEvent.setup();
    mount();
    await screen.findByText('/mnt/big/vm');

    const button = screen.getByRole('button', { name: /Move the data/ });
    expect(button).toBeDisabled();
    await user.hover(button.parentElement ?? button);
    expect((await screen.findAllByText(/compute.manage/)).length).toBeGreaterThan(0);
    expect(startCalls()).toHaveLength(0);
  });

  it('keeps the dialog open with the host message when the plan fails', async () => {
    post.mockResolvedValue({
      success: false,
      code: 'err.compute.agent_failed',
      error: 'compute: /mnt/big/vm is not writable: permission denied',
    });
    mount();

    expect(await screen.findByText(/is not writable: permission denied/)).toBeInTheDocument();
    expect(screen.getByRole('dialog')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /Move the data/ })).toBeDisabled();
  });

  it('sends one request on a double click while the move is starting', async () => {
    let finish: (value: unknown) => void = () => undefined;
    answerPlan(new Promise((resolve) => (finish = resolve)));
    const user = userEvent.setup();
    mount();
    await screen.findByText('/mnt/big/vm');

    await user.dblClick(screen.getByRole('button', { name: 'Move the data' }));
    await waitFor(() => expect(startCalls()).toHaveLength(1));
    finish({ success: true, data: { state: 'running', percent: 0 } });
    await waitFor(() => expect(get).toHaveBeenCalled());
    expect(startCalls()).toHaveLength(1);
  });
});
