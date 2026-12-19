// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { ApprovalRequestCard } from './ApprovalRequestCard';
import { needsStepUp, type ApprovalRequest } from '../../hooks/useApprovals';
import { renderWithProviders } from '../../../../test/render';

const reveal: ApprovalRequest = {
  id: 'ap9',
  ruleId: '',
  category: 'secret.reveal',
  requesterId: 'u1',
  requesterName: 'alice',
  environmentId: null,
  method: 'SUBJECT',
  path: 'subject:secret.reveal/s1',
  routePattern: '',
  resourceName: 'DB_ROOT',
  bodyRedacted: '{"reason":"restore drill","secret":"DB_ROOT"}',
  status: 'approved',
  requiredApprovers: 1,
  approvalsCount: 1,
  approverPermission: 'secrets.approve_reveal',
  expiresAt: '2026-12-20T00:00:00Z',
  decidedAt: '2026-12-19T10:00:00Z',
  executedAt: null,
  resultStatus: null,
  resultCode: '',
  createdAt: '2026-12-19T09:00:00Z',
  decisions: [],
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

describe('ApprovalRequestCard for a secret reveal request', () => {
  it('names the category and the secret, shows the reason, and no route', () => {
    renderCard(reveal, 'someone-else');
    expect(screen.getByText('Reveal a two-person secret')).toBeInTheDocument();
    expect(screen.getByText(/DB_ROOT · 1 of 1 approvals/)).toBeInTheDocument();
    expect(screen.getByText(/restore drill/)).toBeInTheDocument();
    expect(screen.queryByText(/SUBJECT subject:/)).not.toBeInTheDocument();
  });

  it('offers the requester no Run button: the reveal is redeemed in the vault, never replayed', () => {
    renderCard(reveal, 'u1');
    expect(screen.queryByRole('button', { name: 'Run now' })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Withdraw' })).toBeInTheDocument();
  });

  it('asks for a step-up only on secret subject requests', () => {
    expect(needsStepUp(reveal)).toBe(true);
    expect(needsStepUp({ ...reveal, category: 'secret.policy' })).toBe(true);
    expect(needsStepUp({ ...reveal, method: 'DELETE', category: 'container.remove' })).toBe(false);
    expect(needsStepUp(null)).toBe(false);
  });
});
