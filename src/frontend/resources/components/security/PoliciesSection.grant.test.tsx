// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it } from 'vitest';
import { MemoryRouter } from 'react-router';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { PoliciesSection } from './PoliciesSection';

const policy = {
  id: 'p1',
  name: 'Office hours',
  description: '',
  effect: 'allow',
  resourceType: 'container',
  expression: 'true',
  priority: 10,
  enabled: false,
  permissions: ['containers.view'],
  createdBy: 'lead',
  createdAt: '2026-12-04T10:00:00Z',
  updatedAt: '2026-12-04T10:00:00Z',
};

const refusal = {
  success: false,
  code: 'err.rbac.policy_grant_not_held',
  error: 'You cannot write a policy that grants or guards a permission you do not hold yourself',
  data: { reason: 'grant_not_held', permission: 'containers.manage' },
};

describe('Policy editor grant refusal', () => {
  beforeEach(() => {
    grantPermissions(['rbac.policies.view', 'rbac.policies.manage', 'roles.view']);
    server.use(
      http.get('*/api/rbac/policies', () => HttpResponse.json({ success: true, data: [policy] })),
      http.get('*/api/rbac/policy-reference', () =>
        HttpResponse.json({ success: true, data: { resourceTypes: [], variables: [], helpers: [] } }),
      ),
      http.get('*/api/auth/permissions/catalog', () => HttpResponse.json({ success: true, data: [] })),
      http.put('*/api/rbac/policies/p1', () => HttpResponse.json(refusal, { status: 403 })),
    );
  });

  it('keeps the editor open and names the key the author does not hold', async () => {
    const user = userEvent.setup();
    renderWithProviders(
      <MemoryRouter>
        <PoliciesSection />
      </MemoryRouter>,
    );
    await user.click(await screen.findByRole('button', { name: 'Edit policy' }));
    const dialog = await screen.findByRole('dialog');
    await user.click(within(dialog).getByRole('button', { name: 'Save policy' }));

    const alert = await within(dialog).findByRole('alert');
    expect(alert).toHaveTextContent(
      'You do not hold containers.manage, so a policy you write cannot grant or guard it.',
    );
    expect(screen.getByRole('dialog')).toBeInTheDocument();
  });
});
