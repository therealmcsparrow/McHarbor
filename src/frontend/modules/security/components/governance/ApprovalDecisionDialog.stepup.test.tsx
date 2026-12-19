// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApprovalDecisionDialog } from './ApprovalDecisionDialog';
import type { ApprovalRequest } from '../../hooks/useApprovals';
import { grantPermissions } from '../../../../test/permissions';
import { renderWithProviders } from '../../../../test/render';
import { server } from '../../../../test/server';

const reveal: ApprovalRequest = {
  id: 'ap9',
  ruleId: '',
  category: 'secret.reveal',
  requesterId: 'u2',
  requesterName: 'bob',
  environmentId: null,
  method: 'SUBJECT',
  path: 'subject:secret.reveal/s1',
  routePattern: '',
  resourceName: 'DB_ROOT',
  bodyRedacted: '',
  status: 'pending',
  requiredApprovers: 1,
  approvalsCount: 0,
  approverPermission: 'secrets.approve_reveal',
  expiresAt: '2026-12-20T00:00:00Z',
  decidedAt: null,
  executedAt: null,
  resultStatus: null,
  resultCode: '',
  createdAt: '2026-12-19T09:00:00Z',
  decisions: [],
};

describe('ApprovalDecisionDialog for a secret request', () => {
  beforeEach(() => grantPermissions(['approvals.decide']));

  it('needs a step-up proof, opens the window first, then decides once', async () => {
    const order: string[] = [];
    server.use(
      http.post('*/api/auth/sudo', async ({ request }) => {
        order.push(`sudo:${JSON.stringify(await request.json())}`);
        return HttpResponse.json({ success: true, data: { expiresAt: '', expiresIn: 300 } });
      }),
      http.post('*/api/approvals/ap9/decide', async ({ request }) => {
        order.push(`decide:${JSON.stringify(await request.json())}`);
        return HttpResponse.json({ success: true, data: reveal });
      }),
    );
    const user = userEvent.setup();
    renderWithProviders(<ApprovalDecisionDialog request={reveal} approve onOpenChange={vi.fn()} />);
    const dialog = await screen.findByRole('dialog');
    const approve = within(dialog).getByRole('button', { name: 'Approve' });
    expect(approve).toBeDisabled();
    await user.type(within(dialog).getByLabelText('Password'), 'pw');
    await user.click(approve);
    await waitFor(() => expect(order).toHaveLength(2));
    expect(order[0]).toBe('sudo:{"scope":"secrets.reveal","password":"pw"}');
    expect(order[1]).toBe('decide:{"approve":true,"note":""}');
  });

  it('asks no step-up for an ordinary route request', async () => {
    renderWithProviders(
      <ApprovalDecisionDialog
        request={{ ...reveal, method: 'DELETE', category: 'container.remove' }}
        approve
        onOpenChange={vi.fn()}
      />,
    );
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).queryByLabelText('Password')).not.toBeInTheDocument();
    expect(within(dialog).getByRole('button', { name: 'Approve' })).toBeEnabled();
  });
});
