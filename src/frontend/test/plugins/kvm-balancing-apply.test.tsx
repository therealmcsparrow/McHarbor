// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import { BalancePlanPanel } from '../../../plugins/Plugins/addon-kvm/frontend/src/components/BalancePlanPanel';
import type { BalanceGroup } from '../../../plugins/Plugins/addon-kvm/frontend/src/types-balance';
import vmBundle from '../../../plugins/Plugins/addon-kvm/i18n/en/vm.json';
import { i18n } from '../i18n';
import { grantPermissions } from '../permissions';
import { renderWithProviders } from '../render';
import { server } from '../server';

const group: BalanceGroup = {
  id: 'g1',
  name: 'rack',
  environmentIds: ['env-1', 'env-2'],
  mode: 'approval',
  windowCron: '',
  enabled: true,
  imbalanceThreshold: 10,
  maxMoves: 3,
  cpuWeightPct: 50,
  requireApproval: false,
  createdAt: '2026-12-02T10:00:00Z',
  updatedAt: '2026-12-02T10:00:00Z',
};

const plan = {
  groupId: 'g1',
  mode: 'approval',
  hosts: [
    { id: 'env-1', name: 'rack-a', cpuThreads: 16, memoryMb: 65536, eligible: true, noTarget: false },
    { id: 'env-2', name: 'rack-b', cpuThreads: 16, memoryMb: 65536, eligible: true, noTarget: false },
  ],
  scoreBefore: 20,
  scoreAfter: 4,
  moves: [
    {
      vmId: 'vm-1',
      vmName: 'web',
      from: 'env-1',
      to: 'env-2',
      live: true,
      reason: 'balance',
      scoreBefore: 20,
      scoreAfter: 4,
    },
  ],
  skipped: [],
  violations: [],
  hostsBefore: [
    { hostId: 'env-1', cpuPercent: 50, memoryPercent: 60, load: 55 },
    { hostId: 'env-2', cpuPercent: 0, memoryPercent: 0, load: 0 },
  ],
  hostsAfter: [
    { hostId: 'env-1', cpuPercent: 25, memoryPercent: 30, load: 27 },
    { hostId: 'env-2', cpuPercent: 25, memoryPercent: 30, load: 27 },
  ],
  noHistory: [],
};

const applyLabel = 'Apply 1 move';
const confirmLabel = 'Start moves';

describe('addon-kvm BalancePlanPanel apply', () => {
  const applies = vi.fn();

  beforeAll(() => {
    i18n.addResourceBundle('en', 'vm', vmBundle, true, true);
  });

  function answer(respond: () => Response | Promise<Response>) {
    server.use(
      http.post('*/api/vm-balancing/groups/g1/apply', async ({ request }) => {
        applies(await request.json());
        return respond();
      }),
    );
  }

  beforeEach(() => {
    applies.mockReset();
    grantPermissions(['compute.balance.view', 'compute.balance.manage', 'vm.migrate']);
    server.use(http.get('*/api/vm-balancing/groups/g1/plan', () => HttpResponse.json({ success: true, data: plan })));
    answer(() => HttpResponse.json({ success: true, data: { accepted: plan.moves, stale: [] } }, { status: 202 }));
  });

  function mount() {
    renderWithProviders(<BalancePlanPanel group={group} hostName={(id) => id} vmName={(id) => id} />);
  }

  it('sends nothing until the confirmation is confirmed', async () => {
    const user = userEvent.setup();
    mount();
    await user.click(await screen.findByRole('button', { name: applyLabel }));
    const dialog = await screen.findByRole('dialog');
    expect(applies).not.toHaveBeenCalled();
    await user.click(within(dialog).getByRole('button', { name: 'Cancel' }));
    expect(applies).not.toHaveBeenCalled();
  });

  it('sends exactly the moves that were shown', async () => {
    const user = userEvent.setup();
    mount();
    await user.click(await screen.findByRole('button', { name: applyLabel }));
    await user.click(await within(await screen.findByRole('dialog')).findByRole('button', { name: confirmLabel }));
    await waitFor(() => expect(applies).toHaveBeenCalledTimes(1));
    expect(applies.mock.calls[0]?.[0]).toEqual({ moves: [{ vmId: 'vm-1', to: 'env-2' }] });
    expect(await screen.findByText('1 move started.')).toBeInTheDocument();
  });

  it('renders the apply button disabled when the keys are not held', async () => {
    grantPermissions(['compute.balance.view']);
    const user = userEvent.setup();
    mount();
    const button = await screen.findByRole('button', { name: applyLabel });
    expect(button).toBeDisabled();
    await user.click(button);
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(applies).not.toHaveBeenCalled();
    await user.hover(button.parentElement as HTMLElement);
    expect(
      (await screen.findAllByText(/Requires the (compute\.balance\.manage|vm\.migrate) permission/)).length,
    ).toBeGreaterThan(0);
  });

  it('keeps the dialog open and shows the server message intact when the apply is refused', async () => {
    const detail = 'host rack-b went offline';
    answer(() => HttpResponse.json({ success: false, code: 'err.vm.balance_busy', error: detail }, { status: 409 }));
    const user = userEvent.setup();
    mount();
    await user.click(await screen.findByRole('button', { name: applyLabel }));
    await user.click(await within(await screen.findByRole('dialog')).findByRole('button', { name: confirmLabel }));

    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent('This group is already applying moves.');
    expect(alert).toHaveTextContent(detail);
    expect(screen.getByRole('dialog')).toBeInTheDocument();
  });

  it('sends one request on a double click, with the response held open', async () => {
    let release: () => void = () => undefined;
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    answer(async () => {
      await held;
      return HttpResponse.json({ success: true, data: { accepted: plan.moves, stale: [] } }, { status: 202 });
    });
    const user = userEvent.setup();
    mount();
    await user.click(await screen.findByRole('button', { name: applyLabel }));
    const button = await within(await screen.findByRole('dialog')).findByRole('button', { name: confirmLabel });
    await user.dblClick(button);
    release();
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
    expect(applies).toHaveBeenCalledTimes(1);
  });
});
