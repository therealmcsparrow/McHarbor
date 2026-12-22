// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { WorkloadPolicyDialog } from './WorkloadPolicyDialog';
import type { WorkloadPolicy } from '../hooks/useWorkloadPolicies';

class NoopResizeObserver {
  observe() {}
  unobserve() {}
  disconnect() {}
}
globalThis.ResizeObserver ??= NoopResizeObserver;

const options = {
  roles: [{ id: 'r-deploy', name: 'Deployer', description: '', permissions: ['stacks.manage'], grantable: true }],
  environments: [{ id: 'env-a', name: 'prod' }],
  permissions: ['stacks.manage'],
  wildcard: false,
  defaultAudience: 'https://mcharbor.example',
};

const existing: WorkloadPolicy = {
  id: 'p1',
  name: 'deploy',
  description: '',
  issuerPreset: 'gitlab',
  issuer: 'https://gitlab.example.com',
  audience: 'mcharbor',
  claimRules: [{ claim: 'project_path', pattern: 'acme/infra' }],
  roleIds: ['r-deploy'],
  scopes: [],
  environmentIds: ['env-a'],
  ttlMinutes: 20,
  maxTokenAgeMinutes: 240,
  enabled: true,
  revision: 1,
  principalId: 'svc1',
  principalUsername: 'workload-p1',
  createdBy: 'u1',
  createdByUsername: 'carlo',
  lastExchangeAt: null,
  createdAt: '2026-12-21T00:00:00Z',
  updatedAt: '2026-12-21T00:00:00Z',
};

describe('WorkloadPolicyDialog', () => {
  const bodies = vi.fn();

  beforeEach(() => {
    bodies.mockReset();
    grantPermissions(['api_keys.workload.manage']);
    server.use(
      http.get('*/api/api-keys/workload-policies/options', () => HttpResponse.json({ success: true, data: options })),
    );
  });

  it('creates a GitHub policy with the preset issuer and the typed rule', async () => {
    server.use(
      http.post('*/api/api-keys/workload-policies', async ({ request }) => {
        bodies(await request.json());
        return HttpResponse.json({ success: true, data: existing }, { status: 201 });
      }),
    );
    const onOpenChange = vi.fn();
    const user = userEvent.setup();
    renderWithProviders(<WorkloadPolicyDialog open onOpenChange={onOpenChange} existing={null} />);
    await user.type(screen.getByLabelText('Name'), 'ci');
    expect(screen.getByLabelText('Issuer URL')).toHaveValue('https://token.actions.githubusercontent.com');
    expect(
      await screen.findByText(
        "Leave empty to use https://mcharbor.example, this server's address. The CI job must request the same audience.",
      ),
    ).toBeInTheDocument();
    await user.type(screen.getByLabelText('Pattern'), 'acme/*');
    const create = screen.getByRole('button', { name: 'Create' });
    expect(create).toBeDisabled();
    await user.click(await screen.findByRole('button', { name: 'Roles' }));
    await user.click(
      within(await screen.findByRole('listbox', { name: 'Roles' })).getByRole('option', { name: /Deployer/ }),
    );
    await user.keyboard('{Escape}');
    await user.click(create);
    await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
    expect(bodies).toHaveBeenCalledTimes(1);
    expect(bodies).toHaveBeenCalledWith(
      expect.objectContaining({
        name: 'ci',
        issuerPreset: 'github',
        issuer: 'https://token.actions.githubusercontent.com',
        audience: '',
        claimRules: [{ claim: 'repository', pattern: 'acme/*' }],
        roleIds: ['r-deploy'],
        scopes: [],
        ttlMinutes: 15,
        maxTokenAgeMinutes: 60,
        enabled: true,
      }),
    );
  });

  it('replaces an existing policy with PUT and warns that live keys are revoked', async () => {
    server.use(
      http.put('*/api/api-keys/workload-policies/p1', async ({ request }) => {
        bodies(await request.json());
        return HttpResponse.json({ success: true, data: existing });
      }),
    );
    const user = userEvent.setup();
    renderWithProviders(<WorkloadPolicyDialog open onOpenChange={() => undefined} existing={existing} />);
    expect(screen.getByText('Saving revokes every live key this policy minted.')).toBeInTheDocument();
    expect(screen.getByLabelText('Issuer URL')).toHaveValue('https://gitlab.example.com');
    expect(screen.getByLabelText('Maximum token age in minutes')).toHaveValue(240);
    await user.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(bodies).toHaveBeenCalledTimes(1));
    expect(bodies).toHaveBeenCalledWith(
      expect.objectContaining({
        issuer: 'https://gitlab.example.com',
        claimRules: existing.claimRules,
        ttlMinutes: 20,
        maxTokenAgeMinutes: 240,
      }),
    );
  });

  it('renders save disabled, naming api_keys.workload.manage, without the permission', async () => {
    grantPermissions([]);
    const user = userEvent.setup();
    renderWithProviders(<WorkloadPolicyDialog open onOpenChange={() => undefined} existing={existing} />);
    const save = screen.getByRole('button', { name: 'Save' });
    expect(save).toBeDisabled();
    await user.click(save);
    expect(bodies).not.toHaveBeenCalled();
    await user.hover(save.parentElement as HTMLElement);
    expect(await screen.findAllByText('Requires the api_keys.workload.manage permission')).not.toHaveLength(0);
  });
});
