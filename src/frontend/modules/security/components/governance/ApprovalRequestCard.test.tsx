// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { ApprovalRequestCard } from './ApprovalRequestCard';
import type { ApprovalRequest } from '../../hooks/useApprovals';
import { renderWithProviders } from '../../../../test/render';

const sourced: ApprovalRequest = {
  id: 'ap2',
  ruleId: '',
  category: 'plugin.vm_balance',
  requesterId: 'u1',
  requesterName: 'alice',
  environmentId: null,
  method: 'PLUGIN',
  path: 'plugin:demo-plugin/vm_balance/p1',
  routePattern: '',
  resourceName: 'rack-a',
  bodyRedacted: '{"moves":2}',
  status: 'approved',
  requiredApprovers: 1,
  approvalsCount: 1,
  approverPermission: 'approvals.decide',
  expiresAt: '2026-12-04T00:00:00Z',
  decidedAt: null,
  executedAt: null,
  resultStatus: null,
  resultCode: '',
  createdAt: '2026-12-03T00:00:00Z',
  decisions: [],
  sourcePlugin: 'demo-plugin',
  sourceSubject: 'vm_balance',
};

function renderCard(request: ApprovalRequest, currentUserId: string) {
  return renderWithProviders(
    <ul>
      <ApprovalRequestCard
        request={request}
        currentUserId={currentUserId}
        onDecide={vi.fn()}
        onExecute={vi.fn()}
        onCancel={vi.fn()}
      />
    </ul>,
  );
}

describe('ApprovalRequestCard for a plugin proposal', () => {
  it('names the proposing plugin instead of a risk category and shows no route', () => {
    renderCard(sourced, 'someone-else');
    expect(screen.getByText('Proposed by the demo-plugin plugin.')).toBeInTheDocument();
    expect(screen.queryByText(/PLUGIN plugin:/)).not.toBeInTheDocument();
  });

  it('offers the requester no Run button, because the plugin carries the action out', () => {
    renderCard(sourced, 'u1');
    expect(screen.queryByRole('button', { name: 'Run now' })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Withdraw' })).toBeInTheDocument();
  });

  it('still offers a requester of a held request the Run button', () => {
    renderCard({ ...sourced, sourcePlugin: undefined, sourceSubject: undefined, category: 'container.remove' }, 'u1');
    expect(screen.getByRole('button', { name: 'Run now' })).toBeInTheDocument();
  });
});

describe('ApprovalRequestCard decisions made through a service principal', () => {
  const held: ApprovalRequest = {
    ...sourced,
    sourcePlugin: undefined,
    sourceSubject: undefined,
    category: 'container.remove',
  };
  const decision = {
    id: 'd1',
    approverId: 'u-bob',
    approverName: 'bob',
    decision: 'approve' as const,
    note: '',
    createdAt: '2026-12-03T00:00:00Z',
  };

  it('shows "via <principal>" next to the person who decided', () => {
    renderCard({ ...held, decisions: [{ ...decision, via: 'home-assistant', viaId: 'svc1' }] }, 'someone-else');
    expect(screen.getByText('via home-assistant')).toBeInTheDocument();
    expect(screen.getByText(/Approved by bob/)).toBeInTheDocument();
  });

  it('shows no via for a person who decided for themselves', () => {
    renderCard({ ...held, decisions: [decision] }, 'someone-else');
    expect(screen.getByText(/Approved by bob/)).toBeInTheDocument();
    expect(screen.queryByText(/^via /)).not.toBeInTheDocument();
  });
});
