// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Secret, SecretPolicySummary } from '@core/types/secrets';
import type { ApprovalRequest } from '../../hooks/useApprovals';
import { RevealSecretDialog } from './RevealSecretDialog';
import { grantPermissions } from '../../../../test/permissions';
import { renderWithProviders } from '../../../../test/render';
import { server } from '../../../../test/server';

function secretWith(policy?: SecretPolicySummary): Secret {
  return {
    id: 's1',
    name: 'DB_ROOT',
    kind: 'password',
    scope: 'global',
    version: 1,
    generated: false,
    system: false,
    createdAt: '2026-12-01T00:00:00Z',
    updatedAt: '2026-12-01T00:00:00Z',
    referenceCount: 0,
    autoApply: false,
    staleCount: 0,
    policy,
  };
}

const twoPerson: SecretPolicySummary = {
  revealMode: 'two_person',
  revealApprovers: 1,
  onExpiry: 'warn',
  revealPrincipals: 0,
  usePrincipals: 0,
  pending: false,
};

function approval(over: Partial<ApprovalRequest>): ApprovalRequest {
  return {
    id: 'appr1',
    ruleId: '',
    category: 'secret.reveal',
    requesterId: 'u1',
    requesterName: 'alice',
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
    expiresAt: '2026-12-20T10:00:00Z',
    decidedAt: null,
    executedAt: null,
    resultStatus: null,
    resultCode: '',
    createdAt: '2026-12-19T10:00:00Z',
    decisions: [],
    ...over,
  };
}

function mine(items: ApprovalRequest[]) {
  server.use(
    http.get('*/api/approvals/mine', () =>
      HttpResponse.json({ success: true, data: { items, total: items.length, page: 1, perPage: 100 } }),
    ),
  );
}

describe('RevealSecretDialog under a per-secret policy', () => {
  beforeEach(() => {
    grantPermissions(['secrets.view', 'secrets.reveal']);
    mine([]);
  });

  it('offers no reveal at all for a never secret', async () => {
    renderWithProviders(
      <RevealSecretDialog open onOpenChange={vi.fn()} secret={secretWith({ ...twoPerson, revealMode: 'never' })} />,
    );
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText('This secret is never revealed')).toBeInTheDocument();
    expect(within(dialog).queryByRole('button', { name: 'Reveal' })).not.toBeInTheDocument();
    expect(within(dialog).queryByRole('button', { name: 'Request reveal' })).not.toBeInTheDocument();
  });

  it('asks for a reveal request first, and sends the reason with it', async () => {
    const sent = vi.fn();
    server.use(
      http.post('*/api/secrets/s1/reveal-requests', async ({ request }) => {
        sent(await request.json());
        return HttpResponse.json(
          { success: true, data: { approvalId: 'appr1', expiresAt: '2026-12-20T10:00:00Z' } },
          { status: 202 },
        );
      }),
    );
    const user = userEvent.setup();
    renderWithProviders(<RevealSecretDialog open onOpenChange={vi.fn()} secret={secretWith(twoPerson)} />);
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).queryByRole('button', { name: 'Reveal' })).not.toBeInTheDocument();
    const submit = await within(dialog).findByRole('button', { name: 'Request reveal' });
    expect(submit).toBeDisabled();
    await user.type(within(dialog).getByRole('textbox'), 'restore drill OPS-112');
    await user.click(submit);
    await waitFor(() => expect(sent).toHaveBeenCalledWith({ reason: 'restore drill OPS-112' }));
  });

  it('shows a pending request as waiting, with a way to cancel it', async () => {
    mine([approval({})]);
    renderWithProviders(<RevealSecretDialog open onOpenChange={vi.fn()} secret={secretWith(twoPerson)} />);
    const dialog = await screen.findByRole('dialog');
    expect(await within(dialog).findByText('Waiting for approval')).toBeInTheDocument();
    expect(within(dialog).getByRole('button', { name: 'Cancel request' })).toBeEnabled();
    expect(within(dialog).queryByRole('button', { name: 'Reveal' })).not.toBeInTheDocument();
  });

  it('counts down an approved request and spends its id on the reveal', async () => {
    mine([approval({ status: 'approved', approvalsCount: 1, decidedAt: new Date().toISOString() })]);
    const revealed = vi.fn();
    server.use(
      http.post('*/api/auth/sudo', () => HttpResponse.json({ success: true, data: { expiresAt: '', expiresIn: 300 } })),
      http.post('*/api/secrets/s1/reveal', async ({ request }) => {
        revealed(await request.json());
        return HttpResponse.json({ success: true, data: { value: 'hunter2' } });
      }),
    );
    const user = userEvent.setup();
    renderWithProviders(<RevealSecretDialog open onOpenChange={vi.fn()} secret={secretWith(twoPerson)} />);
    const dialog = await screen.findByRole('dialog');
    expect(await within(dialog).findByText('Approved')).toBeInTheDocument();
    expect(within(dialog).getByText(/^Reveal within 1[45]:\d\d\./)).toBeInTheDocument();
    await user.type(within(dialog).getByPlaceholderText(/Restoring the database/), 'restore drill OPS-112');
    await user.type(within(dialog).getByPlaceholderText('Your account password'), 'pw');
    await user.click(within(dialog).getByRole('button', { name: 'Reveal' }));
    await waitFor(() =>
      expect(revealed).toHaveBeenCalledWith({ reason: 'restore drill OPS-112', approvalId: 'appr1' }),
    );
  });

  it('offers a cancel for an approved request that is not yet used', async () => {
    mine([approval({ status: 'approved', approvalsCount: 1, decidedAt: new Date().toISOString() })]);
    renderWithProviders(<RevealSecretDialog open onOpenChange={vi.fn()} secret={secretWith(twoPerson)} />);
    const dialog = await screen.findByRole('dialog');
    expect(await within(dialog).findByText('Approved')).toBeInTheDocument();
    expect(within(dialog).getByRole('button', { name: 'Cancel request' })).toBeEnabled();
  });

  it('lets the requester withdraw a lapsed approval and ask again', async () => {
    const lapsed = new Date(Date.now() - 20 * 60 * 1000).toISOString();
    mine([approval({ status: 'approved', approvalsCount: 1, decidedAt: lapsed })]);
    renderWithProviders(<RevealSecretDialog open onOpenChange={vi.fn()} secret={secretWith(twoPerson)} />);
    const dialog = await screen.findByRole('dialog');
    expect(await within(dialog).findByText(/was not used within 15 minutes/)).toBeInTheDocument();
    expect(within(dialog).getByRole('button', { name: 'Cancel request' })).toBeEnabled();
    expect(within(dialog).getByRole('button', { name: 'Request reveal' })).toBeInTheDocument();
    expect(within(dialog).queryByRole('button', { name: 'Reveal' })).not.toBeInTheDocument();
  });

  it('leaves a secret without a policy on the ordinary reveal path', async () => {
    renderWithProviders(<RevealSecretDialog open onOpenChange={vi.fn()} secret={secretWith()} />);
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByRole('button', { name: 'Reveal' })).toBeInTheDocument();
    expect(within(dialog).queryByText('A second person must approve this reveal')).not.toBeInTheDocument();
  });
});
