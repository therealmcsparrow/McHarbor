// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApprovalDecisionDialog } from './ApprovalDecisionDialog';
import { ApprovalRequestCard } from './ApprovalRequestCard';
import { needsStepUp, stepUpScopeOf, type ApprovalRequest } from '../../hooks/useApprovals';
import { grantPermissions } from '../../../../test/permissions';
import { renderWithProviders } from '../../../../test/render';
import { server } from '../../../../test/server';

const parked: ApprovalRequest = {
  id: 'ap7',
  ruleId: '',
  category: 'data_root.move',
  requesterId: 'u2',
  requesterName: 'ci-bot',
  environmentId: 'env-1',
  method: 'POST',
  path: '/api/data-root/env-1/moves?env=env-1',
  routePattern: '/api/data-root/{envId}/moves',
  resourceName: '/srv/new',
  bodyRedacted: '{"toRoot":"/srv/new"}',
  status: 'pending',
  requiredApprovers: 1,
  approvalsCount: 0,
  approverPermission: 'data_root.move',
  expiresAt: '2026-12-20T16:00:00Z',
  decidedAt: null,
  executedAt: null,
  resultStatus: null,
  resultCode: '',
  createdAt: '2026-12-20T15:00:00Z',
  decisions: [],
  stepUpScope: 'data_root.move',
};

describe('ApprovalDecisionDialog for a call parked from an API key', () => {
  beforeEach(() => grantPermissions(['approvals.decide']));

  it('approving steps up for the parked scope first, then decides once', async () => {
    const order: string[] = [];
    server.use(
      http.post('*/api/auth/sudo', async ({ request }) => {
        order.push(`sudo:${JSON.stringify(await request.json())}`);
        return HttpResponse.json({ success: true, data: { expiresAt: '', expiresIn: 300 } });
      }),
      http.post('*/api/approvals/ap7/decide', async ({ request }) => {
        order.push(`decide:${JSON.stringify(await request.json())}`);
        return HttpResponse.json({ success: true, data: parked });
      }),
    );
    const user = userEvent.setup();
    renderWithProviders(<ApprovalDecisionDialog request={parked} approve onOpenChange={vi.fn()} />);
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText(/needs a step-up for data_root\.move/)).toBeInTheDocument();
    const approve = within(dialog).getByRole('button', { name: 'Approve' });
    expect(approve).toBeDisabled();
    await user.type(within(dialog).getByLabelText('Authentication code'), '123456');
    await user.click(approve);
    await waitFor(() => expect(order).toHaveLength(2));
    expect(order[0]).toBe('sudo:{"scope":"data_root.move","totpCode":"123456"}');
    expect(order[1]).toBe('decide:{"approve":true,"note":""}');
  });

  it('denying asks no step-up', async () => {
    renderWithProviders(<ApprovalDecisionDialog request={parked} approve={false} onOpenChange={vi.fn()} />);
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).queryByLabelText('Password')).not.toBeInTheDocument();
    expect(within(dialog).getByRole('button', { name: 'Deny' })).toBeEnabled();
  });

  it('steps up for the parked scope only when approving, and for secrets otherwise', () => {
    expect(needsStepUp(parked, true)).toBe(true);
    expect(needsStepUp(parked, false)).toBe(false);
    expect(stepUpScopeOf(parked)).toBe('data_root.move');
    expect(stepUpScopeOf({ stepUpScope: undefined })).toBe('secrets.reveal');
  });

  it('offers the requester no Run button in the browser and says where it runs', () => {
    renderWithProviders(
      <ul>
        <ApprovalRequestCard
          request={{ ...parked, status: 'approved' }}
          currentUserId="u2"
          onDecide={vi.fn()}
          onExecute={vi.fn()}
          onCancel={vi.fn()}
        />
      </ul>,
    );
    expect(screen.queryByRole('button', { name: 'Run now' })).not.toBeInTheDocument();
    expect(screen.getByText(/runs once from that key \(mcharbor approvals execute\)/)).toBeInTheDocument();
    expect(screen.getByText('Move a data root or delete an old copy (asked from an API key)')).toBeInTheDocument();
  });
});
