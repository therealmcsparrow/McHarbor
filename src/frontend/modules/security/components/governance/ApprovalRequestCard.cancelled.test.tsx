// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { ApprovalRequestCard } from './ApprovalRequestCard';
import type { ApprovalRequest } from '../../hooks/useApprovals';
import { renderWithProviders } from '../../../../test/render';

const superseded: ApprovalRequest = {
  id: 'ap7',
  ruleId: '',
  category: 'secret.policy',
  requesterId: 'u1',
  requesterName: 'alice',
  environmentId: null,
  method: 'SUBJECT',
  path: 'subject:secret.policy/s1',
  routePattern: '',
  resourceName: 'DB_ROOT',
  bodyRedacted: '{"secret":"DB_ROOT"}',
  status: 'cancelled',
  requiredApprovers: 1,
  approvalsCount: 0,
  approverPermission: 'secrets.manage_policy',
  expiresAt: '2026-12-20T00:00:00Z',
  decidedAt: null,
  executedAt: null,
  resultStatus: null,
  resultCode: '',
  createdAt: '2026-12-19T09:00:00Z',
  decisions: [],
  cancelledBy: 'u2',
  cancelledByName: 'bob',
};

describe('ApprovalRequestCard for a cancelled request', () => {
  it('names who cancelled it, which for a superseded change is not the requester', () => {
    renderWithProviders(
      <ul>
        <ApprovalRequestCard
          request={superseded}
          currentUserId="u3"
          onDecide={vi.fn()}
          onExecute={vi.fn()}
          onCancel={vi.fn()}
        />
      </ul>,
    );
    expect(screen.getByText('Cancelled by bob')).toBeInTheDocument();
    expect(screen.queryByText('Cancelled by alice')).not.toBeInTheDocument();
  });
});
