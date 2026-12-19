// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { MemoryRouter } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { DeployRecord } from '@resources/types/stack-hooks';
import type { SleepView } from '@resources/types/stack-sleep';
import { SleepTab } from './SleepTab';
import { grantPermissions } from '../../../../test/permissions';
import { renderWithProviders } from '../../../../test/render';
import { server } from '../../../../test/server';

const base: SleepView = {
  id: 'p1',
  stackName: 'shop',
  enabled: true,
  idleMinutes: 15,
  holdSeconds: 60,
  wakeUrl: 'http://mcharbor:8705',
  environmentId: 'env1',
  state: 'asleep',
  lastRequestAt: '2026-12-18T10:00:00Z',
  sleptAt: '2026-12-18T10:15:00Z',
  wokeAt: '',
  lastError: '',
  updatedBy: 'u1',
  updatedAt: '2026-12-18T09:00:00Z',
  configured: true,
  hosts: ['shop.example.com'],
  ingressAvailable: true,
  self: false,
  defaultWakeUrl: '',
};

const record = (over: Partial<DeployRecord>): DeployRecord => ({
  id: 'd1',
  action: 'sleep',
  actor: 'stack-sleep',
  status: 'succeeded',
  errorCode: '',
  errorDetail: '',
  origin: '',
  composeHash: '',
  beforeWorkflowId: '',
  beforeWorkflowName: '',
  beforeRunId: '',
  beforeOutcome: '',
  hookWarning: false,
  afterWorkflowId: '',
  afterWorkflowName: '',
  afterRunId: '',
  startedAt: '2026-12-18T10:15:00Z',
  finishedAt: '2026-12-18T10:15:03Z',
  detail: 'no requests for 15 minutes',
  ...over,
});

function mount() {
  return renderWithProviders(
    <MemoryRouter>
      <SleepTab stackName="shop" />
    </MemoryRouter>,
  );
}

describe('SleepTab', () => {
  const saves = vi.fn();
  const wakes = vi.fn();
  let view: SleepView = base;
  let deploys: DeployRecord[] = [];

  beforeEach(() => {
    saves.mockReset();
    wakes.mockReset();
    view = base;
    deploys = [];
    server.use(
      http.get('*/api/stack-sleep/stacks/shop', () => HttpResponse.json({ success: true, data: view })),
      http.get('*/api/stacks/shop/deploys', () => HttpResponse.json({ success: true, data: deploys })),
      http.put('*/api/stack-sleep/stacks/shop', async ({ request }) => {
        saves(await request.json());
        return HttpResponse.json({ success: true, data: {} });
      }),
      http.post('*/api/stack-sleep/stacks/shop/wake', () => {
        wakes();
        return HttpResponse.json({ success: true, data: null });
      }),
    );
  });

  it('renders Save and Wake disabled, naming stacks.sleep.manage, and sends nothing when denied', async () => {
    grantPermissions(['stacks.view']);
    const user = userEvent.setup();
    mount();
    const save = await screen.findByRole('button', { name: 'Save sleep policy' });
    const wake = screen.getByRole('button', { name: 'Wake now' });
    expect(save).toBeDisabled();
    expect(wake).toBeDisabled();
    await user.click(save);
    await user.click(wake);
    await user.hover(save.parentElement as HTMLElement);
    expect(await screen.findAllByText('Requires the stacks.sleep.manage permission')).not.toHaveLength(0);
    expect(saves).not.toHaveBeenCalled();
    expect(wakes).not.toHaveBeenCalled();
  });

  it('shows the state, the last request and the hostnames that front the stack', async () => {
    grantPermissions(['stacks.view']);
    mount();
    const status = await screen.findByRole('region', { name: 'Sleep status' });
    expect(within(status).getByText('Asleep')).toBeVisible();
    expect(within(status).getByText(/Last request/)).toBeVisible();
    expect(within(status).getByText('shop.example.com')).toBeVisible();
  });

  it('saves the edited policy once on a double click', async () => {
    grantPermissions(['stacks.view', 'stacks.sleep.manage']);
    let release: () => void = () => {};
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    server.use(
      http.put('*/api/stack-sleep/stacks/shop', async ({ request }) => {
        saves(await request.json());
        await held;
        return HttpResponse.json({ success: true, data: {} });
      }),
    );
    const user = userEvent.setup();
    mount();
    const idle = await screen.findByLabelText('Sleep after (minutes without requests)');
    await user.clear(idle);
    await user.type(idle, '30');
    await user.dblClick(screen.getByRole('button', { name: 'Save sleep policy' }));
    await waitFor(() => expect(saves).toHaveBeenCalled());
    expect(saves).toHaveBeenCalledTimes(1);
    expect(saves).toHaveBeenCalledWith({
      stackName: 'shop',
      enabled: true,
      idleMinutes: 30,
      holdSeconds: 60,
      wakeUrl: 'http://mcharbor:8705',
    });
    release();
  });

  it('will not save an idle time out of range or a wake address with a path', async () => {
    grantPermissions(['stacks.view', 'stacks.sleep.manage']);
    const user = userEvent.setup();
    mount();
    const idle = await screen.findByLabelText('Sleep after (minutes without requests)');
    await user.clear(idle);
    await user.type(idle, '0');
    expect(await screen.findByText('Sleep after 1 to 10080 minutes.')).toBeVisible();
    expect(screen.getByRole('button', { name: 'Save sleep policy' })).toBeDisabled();
    await user.clear(idle);
    await user.type(idle, '20');
    const wakeUrl = screen.getByLabelText('Wake address');
    await user.clear(wakeUrl);
    await user.type(wakeUrl, 'http://mcharbor:8705/api');
    expect(await screen.findByText(/Enter the wake address as http:\/\/host or https:\/\/host/)).toBeVisible();
    expect(screen.getByRole('button', { name: 'Save sleep policy' })).toBeDisabled();
    expect(saves).not.toHaveBeenCalled();
  });

  it('keeps sleep off for a stack no route fronts and says why', async () => {
    grantPermissions(['stacks.view', 'stacks.sleep.manage']);
    view = { ...base, enabled: false, state: 'awake', hosts: [] };
    mount();
    expect(await screen.findByText(/No ingress route points at this stack/)).toBeVisible();
    expect(screen.getByRole('switch', { name: 'Let shop sleep when idle' })).toBeDisabled();
  });

  it('keeps McHarbor’s own stack awake and says why', async () => {
    grantPermissions(['stacks.view', 'stacks.sleep.manage']);
    view = { ...base, enabled: false, state: 'awake', self: true };
    mount();
    expect(await screen.findByText('This stack runs McHarbor itself and can never sleep.')).toBeVisible();
    expect(screen.getByRole('switch', { name: 'Let shop sleep when idle' })).toBeDisabled();
  });

  it('wakes a sleeping stack once on a double click, and offers no wake for an awake one', async () => {
    grantPermissions(['stacks.view', 'stacks.sleep.manage']);
    let release: () => void = () => {};
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    server.use(
      http.post('*/api/stack-sleep/stacks/shop/wake', async () => {
        wakes();
        await held;
        return HttpResponse.json({ success: true, data: null });
      }),
    );
    const user = userEvent.setup();
    const { unmount } = mount();
    await user.dblClick(await screen.findByRole('button', { name: 'Wake now' }));
    await waitFor(() => expect(wakes).toHaveBeenCalled());
    expect(wakes).toHaveBeenCalledTimes(1);
    release();
    unmount();
    view = { ...base, state: 'awake' };
    mount();
    expect(await screen.findByRole('button', { name: 'Wake now' })).toBeDisabled();
  });

  it('shows a failed wake’s cause behind the error button and translates a note code', async () => {
    grantPermissions(['stacks.view']);
    view = { ...base, lastError: 'compose start of stack shop: port 8080 is already allocated' };
    const user = userEvent.setup();
    const { unmount } = mount();
    await user.click(await screen.findByRole('button', { name: 'View the error' }));
    expect(await screen.findByText('compose start of stack shop: port 8080 is already allocated')).toBeVisible();
    unmount();
    view = { ...base, state: 'awake', lastError: 'deploy_in_progress' };
    mount();
    expect(await screen.findByText(/A deploy was running when the stack was due to sleep/)).toBeVisible();
  });

  it('lists only the sleeps and wakes of the stack history', async () => {
    grantPermissions(['stacks.view']);
    deploys = [
      record({}),
      record({ id: 'd2', action: 'wake', actor: 'stack-sleep', detail: 'woken by stack-sleep' }),
      record({ id: 'd3', action: 'up', actor: 'admin', detail: '' }),
    ];
    mount();
    expect(await screen.findByText('no requests for 15 minutes')).toBeVisible();
    expect(screen.getByText('woken by stack-sleep')).toBeVisible();
    expect(screen.queryByText('admin')).toBeNull();
  });
});
