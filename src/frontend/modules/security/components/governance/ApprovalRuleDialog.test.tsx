// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { PermissionCatalogEntry } from '@core/auth/usePermission';
import { pluginPermissionEntries } from '../../hooks/useApprovalCategoryLabel';
import { grantPermissions } from '../../../../test/permissions';
import { renderWithProviders } from '../../../../test/render';
import { server } from '../../../../test/server';
import { ApprovalRuleDialog } from './ApprovalRuleDialog';

class NoopResizeObserver {
  observe() {}
  unobserve() {}
  disconnect() {}
}
globalThis.ResizeObserver ??= NoopResizeObserver as unknown as typeof ResizeObserver;

const catalog: PermissionCatalogEntry[] = [
  {
    key: 'containers.view',
    category: 'containers',
    action: 'view',
    description: 'View containers',
    scope: 'environment',
  },
  { key: 'approvals.decide', category: 'approvals', action: 'decide', description: 'Decide', scope: 'global' },
  {
    key: 'demo.vm.delete',
    category: 'demo-plugin',
    action: 'delete',
    description: 'Delete a demo VM',
    scope: 'environment',
  },
];

beforeEach(() => {
  grantPermissions('*');
  server.use(
    http.get('*/api/approvals/categories', () =>
      HttpResponse.json({
        success: true,
        data: [
          { key: 'container.remove', routes: [{ method: 'DELETE', pattern: '/containers/{id}' }], permissions: [] },
        ],
      }),
    ),
    http.get('*/api/auth/permissions/catalog', () => HttpResponse.json({ success: true, data: catalog })),
    http.get('*/api/environments', () => HttpResponse.json({ success: true, data: [] })),
  );
});

describe('pluginPermissionEntries', () => {
  it('keeps only keys the host catalog does not own', () => {
    expect(pluginPermissionEntries(catalog).map((e) => e.key)).toEqual(['demo.vm.delete']);
    expect(pluginPermissionEntries(undefined)).toEqual([]);
  });
});

describe('ApprovalRuleDialog plugin categories', () => {
  it('offers the installed plugins permission keys as plugin: categories with the declared description', async () => {
    const user = userEvent.setup();
    renderWithProviders(<ApprovalRuleDialog open rule={null} onOpenChange={vi.fn()} />);
    await user.click(await screen.findByRole('button', { name: 'Risk category' }));
    expect(await screen.findByRole('button', { name: 'Remove container' })).toBeInTheDocument();
    expect(await screen.findByRole('button', { name: 'demo-plugin: Delete a demo VM' })).toBeInTheDocument();
    await waitFor(() =>
      expect(screen.queryByRole('button', { name: /containers\.view|approvals\.decide/ })).toBeNull(),
    );
  });

  it('saves the plugin: category the operator picked', async () => {
    const user = userEvent.setup();
    let body: { category?: string } = {};
    server.use(
      http.post('*/api/approvals/rules', async ({ request }) => {
        body = (await request.json()) as { category?: string };
        return HttpResponse.json({ success: true, data: { id: 'r1', ...body } });
      }),
    );
    renderWithProviders(<ApprovalRuleDialog open rule={null} onOpenChange={vi.fn()} />);
    await user.click(await screen.findByRole('button', { name: 'Risk category' }));
    await user.click(await screen.findByRole('button', { name: 'demo-plugin: Delete a demo VM' }));
    await user.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(body.category).toBe('plugin:demo.vm.delete'));
  });
});

describe('ApprovalRuleDialog one vote per service account', () => {
  const rule = {
    id: 'r1',
    category: 'container.remove',
    environmentId: null,
    enabled: true,
    requiredApprovers: 2,
    approverPermission: 'approvals.decide',
    expiryMinutes: 60,
    description: '',
    createdAt: '2026-12-22T00:00:00Z',
    oneVotePerServiceAccount: true,
  };
  const name = 'One approval per service account';

  it('is offered only when more than one approver is needed', async () => {
    renderWithProviders(<ApprovalRuleDialog open rule={{ ...rule, requiredApprovers: 1 }} onOpenChange={vi.fn()} />);
    expect(await screen.findByRole('switch', { name: 'Enabled' })).toBeInTheDocument();
    expect(screen.queryByRole('switch', { name })).not.toBeInTheDocument();
  });

  it('starts on and saves the choice to switch it off', async () => {
    const saved = vi.fn();
    server.use(
      http.put('*/api/approvals/rules/r1', async ({ request }) => {
        saved(await request.json());
        return HttpResponse.json({ success: true, data: rule });
      }),
    );
    const user = userEvent.setup();
    renderWithProviders(<ApprovalRuleDialog open rule={rule} onOpenChange={vi.fn()} />);
    const toggle = await screen.findByRole('switch', { name });
    expect(toggle).toBeChecked();
    await user.click(toggle);
    await user.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() =>
      expect(saved).toHaveBeenCalledWith(expect.objectContaining({ oneVotePerServiceAccount: false })),
    );
  });
});
