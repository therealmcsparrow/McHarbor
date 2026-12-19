// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { MemoryRouter } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { DeployRecord } from '@resources/types/stack-hooks';
import type { AutoscaleStackView } from '@resources/types/stack-autoscale';
import { AutoscalingTab } from './AutoscalingTab';
import { grantPermissions } from '../../../../test/permissions';
import { renderWithProviders } from '../../../../test/render';
import { server } from '../../../../test/server';

const policy = {
  stackName: 'shop',
  service: 'web',
  enabled: true,
  minReplicas: 2,
  maxReplicas: 8,
  cpuTarget: 70,
  memoryTarget: 0,
  rpsTarget: 0,
  scaleUpCooldownSeconds: 60,
  scaleDownCooldownSeconds: 300,
};

const view: AutoscaleStackView = {
  stack: 'shop',
  environmentId: 'env1',
  services: [
    {
      name: 'web',
      refusal: '',
      policy,
      configured: true,
      lastScaledAt: '',
      lastDecision: 'hold: within the targets',
      ingressError: 'the proxy rejected the configuration',
      ingressNotice: 'controller_upgrade',
    },
    {
      name: 'api',
      refusal: 'container_name',
      policy: { ...policy, service: 'api', enabled: false, minReplicas: 1, maxReplicas: 1, cpuTarget: 0 },
      configured: false,
      lastScaledAt: '',
      lastDecision: '',
      ingressError: '',
      ingressNotice: '',
    },
  ],
};

const scale = (over: Partial<DeployRecord>): DeployRecord => ({
  id: 's1',
  action: 'scale',
  actor: 'autoscaler',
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
  startedAt: '2026-12-18T10:00:00Z',
  finishedAt: '2026-12-18T10:00:05Z',
  detail: 'web 2 -> 4: cpu 140% against a target of 70%',
  ...over,
});

function mount() {
  return renderWithProviders(
    <MemoryRouter>
      <AutoscalingTab stackName="shop" />
    </MemoryRouter>,
  );
}

describe('AutoscalingTab', () => {
  const saves = vi.fn();
  let deploys: DeployRecord[] = [];

  beforeEach(() => {
    saves.mockReset();
    deploys = [];
    server.use(
      http.get('*/api/autoscaler/stacks/shop', () => HttpResponse.json({ success: true, data: view })),
      http.get('*/api/stacks/shop/deploys', () => HttpResponse.json({ success: true, data: deploys })),
      http.put('*/api/autoscaler/stacks/shop/services/:service', async ({ request }) => {
        saves(await request.json());
        return HttpResponse.json({ success: true, data: {} });
      }),
    );
  });

  it('renders Save disabled, naming stacks.autoscale.manage, and sends nothing when denied', async () => {
    grantPermissions(['stacks.view']);
    const user = userEvent.setup();
    mount();
    const card = await screen.findByRole('region', { name: 'web' });
    const save = within(card).getByRole('button', { name: 'Save policy' });
    expect(save).toBeDisabled();
    await user.click(save);
    await user.hover(save.parentElement as HTMLElement);
    expect(await screen.findAllByText('Requires the stacks.autoscale.manage permission')).not.toHaveLength(0);
    expect(saves).not.toHaveBeenCalled();
  });

  it('saves the edited policy with the cooldowns converted to seconds, once on a double click', async () => {
    grantPermissions(['stacks.view', 'stacks.autoscale.manage']);
    let release: () => void = () => {};
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    server.use(
      http.put('*/api/autoscaler/stacks/shop/services/:service', async ({ request }) => {
        saves(await request.json());
        await held;
        return HttpResponse.json({ success: true, data: {} });
      }),
    );
    const user = userEvent.setup();
    mount();
    const max = await screen.findByLabelText('Maximum replicas', { selector: '#autoscale-web-max' });
    await user.clear(max);
    await user.type(max, '12');
    const down = screen.getByLabelText('Scale-down cooldown (minutes)', { selector: '#autoscale-web-down' });
    await user.clear(down);
    await user.type(down, '10');
    const card = screen.getByRole('region', { name: 'web' });
    await user.dblClick(within(card).getByRole('button', { name: 'Save policy' }));
    await waitFor(() => expect(saves).toHaveBeenCalled());
    expect(saves).toHaveBeenCalledTimes(1);
    expect(saves).toHaveBeenCalledWith({ ...policy, maxReplicas: 12, scaleDownCooldownSeconds: 600 });
    release();
  });

  it('will not save a minimum above the maximum', async () => {
    grantPermissions(['stacks.view', 'stacks.autoscale.manage']);
    const user = userEvent.setup();
    mount();
    const min = await screen.findByLabelText('Minimum replicas', { selector: '#autoscale-web-min' });
    await user.clear(min);
    await user.type(min, '9');
    expect(await screen.findByText(/The minimum must be at least 1/)).toBeVisible();
    const card = screen.getByRole('region', { name: 'web' });
    expect(within(card).getByRole('button', { name: 'Save policy' })).toBeDisabled();
    expect(saves).not.toHaveBeenCalled();
  });

  it('will not save an enabled policy with no target', async () => {
    grantPermissions(['stacks.view', 'stacks.autoscale.manage']);
    const user = userEvent.setup();
    mount();
    const cpu = await screen.findByLabelText('CPU target (% per replica)', { selector: '#autoscale-web-cpu' });
    await user.clear(cpu);
    await user.type(cpu, '0');
    expect(await screen.findByText('An enabled policy needs a CPU, memory or request-rate target.')).toBeVisible();
    const card = screen.getByRole('region', { name: 'web' });
    expect(within(card).getByRole('button', { name: 'Save policy' })).toBeDisabled();
  });

  it('says why a service with container_name cannot be autoscaled and keeps it off', async () => {
    grantPermissions(['stacks.view', 'stacks.autoscale.manage']);
    mount();
    const card = await screen.findByRole('region', { name: 'api' });
    expect(within(card).getByText(/sets container_name, so it can only run one container/)).toBeVisible();
    expect(within(card).getByRole('switch', { name: 'Autoscale api' })).toBeDisabled();
  });

  it('shows why the proxy could not be told about the replicas, behind the error button of that service only', async () => {
    grantPermissions(['stacks.view']);
    const user = userEvent.setup();
    mount();
    const web = await screen.findByRole('region', { name: 'web' });
    expect(
      within(screen.getByRole('region', { name: 'api' })).queryByRole('button', { name: 'View the error' }),
    ).toBeNull();
    await user.click(within(web).getByRole('button', { name: 'View the error' }));
    expect(await screen.findByText('the proxy rejected the configuration')).toBeVisible();
  });

  it('warns that request-rate metrics need a controller upgrade once a request-rate target is set', async () => {
    grantPermissions(['stacks.view', 'stacks.autoscale.manage']);
    const user = userEvent.setup();
    mount();
    const warning = /Request-rate metrics need a controller upgrade/;
    await screen.findByRole('region', { name: 'web' });
    // The saved policy has no request-rate target, so there is nothing to warn about yet.
    expect(screen.queryByText(warning)).toBeNull();
    const rps = screen.getByLabelText('Requests per second per replica', { selector: '#autoscale-web-rps' });
    await user.clear(rps);
    await user.type(rps, '100');
    expect(await screen.findByText(warning)).toBeVisible();
    // The other service has no notice from the server.
    expect(within(screen.getByRole('region', { name: 'api' })).queryByText(warning)).toBeNull();
  });

  it('lists only the scales of the stack history, with what changed and why', async () => {
    grantPermissions(['stacks.view']);
    deploys = [scale({}), scale({ id: 'd1', action: 'up', detail: '' })];
    mount();
    expect(await screen.findByText('web 2 -> 4: cpu 140% against a target of 70%')).toBeVisible();
    expect(screen.getAllByText('autoscaler')).toHaveLength(1);
  });

  it('counts a grant scoped to the stack environment only through the permission gate', async () => {
    grantPermissions(['stacks.view'], { env1: ['stacks.autoscale.manage'] });
    mount();
    const card = await screen.findByRole('region', { name: 'web' });
    expect(within(card).getByRole('button', { name: 'Save policy' })).toBeDisabled();
  });
});
