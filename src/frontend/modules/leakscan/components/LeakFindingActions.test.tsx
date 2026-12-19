// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { AcknowledgeFindingDialog } from './AcknowledgeFindingDialog';
import { ReplaceLiteralDialog } from './ReplaceLiteralDialog';
import type { LeakFinding } from '../hooks/useLeakscan';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';

const finding: LeakFinding = {
  id: 'f1',
  secretId: 's1',
  secretName: 'DB_PASS',
  secretVersion: 2,
  variant: 'raw',
  kind: 'stack_env',
  environmentId: 'env1',
  resourceType: 'stack',
  resourceId: 'stk1',
  resourceName: 'shop',
  location: { field: 'POSTGRES_PASSWORD', path: 'POSTGRES_PASSWORD', offset: 0 },
  class: 'leak',
  status: 'open',
  history: false,
  firstSeen: '2026-12-19T09:00:00Z',
  lastSeen: '2026-12-19T09:00:00Z',
};

const sent = vi.fn();

describe('AcknowledgeFindingDialog', () => {
  beforeEach(() => {
    sent.mockReset();
    grantPermissions(['leakscan.view', 'leakscan.manage']);
  });

  it('needs a reason of ten characters, posts it once and closes', async () => {
    let release: () => void = () => undefined;
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    server.use(
      http.post('*/api/leakscan/findings/f1/acknowledge', async ({ request }) => {
        sent(await request.json());
        await held;
        return HttpResponse.json({ success: true });
      }),
    );
    const onOpenChange = vi.fn();
    const user = userEvent.setup();
    renderWithProviders(<AcknowledgeFindingDialog finding={finding} onOpenChange={onOpenChange} />);
    const dialog = await screen.findByRole('dialog');
    const confirm = within(dialog).getByRole('button', { name: 'Acknowledge' });
    expect(confirm).toBeDisabled();
    await user.type(within(dialog).getByRole('textbox', { name: 'Reason' }), 'too short');
    expect(confirm).toBeDisabled();
    await user.type(within(dialog).getByRole('textbox', { name: 'Reason' }), ' still');
    expect(confirm).toBeEnabled();
    await user.dblClick(confirm);
    release();
    await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
    expect(sent).toHaveBeenCalledTimes(1);
    expect(sent).toHaveBeenCalledWith({ reason: 'too short still' });
  });

  it('keeps the dialog open and shows the server message on a refusal', async () => {
    server.use(
      http.post('*/api/leakscan/findings/f1/acknowledge', () =>
        HttpResponse.json(
          { success: false, error: 'Finding not found', code: 'err.leakscan.finding_not_found' },
          { status: 404 },
        ),
      ),
    );
    const onOpenChange = vi.fn();
    const user = userEvent.setup();
    renderWithProviders(<AcknowledgeFindingDialog finding={finding} onOpenChange={onOpenChange} />);
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByRole('textbox', { name: 'Reason' }), 'rotated at the provider');
    await user.click(within(dialog).getByRole('button', { name: 'Acknowledge' }));
    expect(await within(dialog).findByRole('alert')).toHaveTextContent('Finding not found');
    expect(onOpenChange).not.toHaveBeenCalledWith(false);
  });

  it('is disabled without leakscan.manage and names the key', async () => {
    grantPermissions(['leakscan.view']);
    const user = userEvent.setup();
    renderWithProviders(<AcknowledgeFindingDialog finding={finding} onOpenChange={vi.fn()} />);
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByRole('textbox', { name: 'Reason' }), 'rotated at the provider');
    const confirm = within(dialog).getByRole('button', { name: 'Acknowledge' });
    expect(confirm).toHaveAttribute('aria-disabled', 'true');
    await user.hover(confirm);
    expect(await screen.findAllByText(/leakscan\.manage/)).not.toHaveLength(0);
  });
});

describe('ReplaceLiteralDialog', () => {
  beforeEach(() => {
    sent.mockReset();
    grantPermissions(['leakscan.view', 'stacks.manage']);
  });

  it('rewrites only the leaked variable to a vault reference through the stack save', async () => {
    server.use(
      http.get('*/api/stacks/shop/env-vars', ({ request }) => {
        expect(new URL(request.url).searchParams.get('env')).toBe('env1');
        return HttpResponse.json({ success: true, data: { POSTGRES_PASSWORD: '••••••••', APP_MODE: 'prod' } });
      }),
      http.put('*/api/stacks/shop/env-vars', async ({ request }) => {
        expect(new URL(request.url).searchParams.get('env')).toBe('env1');
        sent(await request.json());
        return HttpResponse.json({ success: true });
      }),
    );
    const onOpenChange = vi.fn();
    const user = userEvent.setup();
    renderWithProviders(<ReplaceLiteralDialog finding={finding} onOpenChange={onOpenChange} />);
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText(/\$\{secret:DB_PASS\}/)).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: 'Replace' }));
    await waitFor(() => expect(sent).toHaveBeenCalledTimes(1));
    expect(sent).toHaveBeenCalledWith({ POSTGRES_PASSWORD: '${secret:DB_PASS}', APP_MODE: 'prod' });
  });

  it('shows the stack save refusal and stays open', async () => {
    server.use(
      http.get('*/api/stacks/shop/env-vars', () =>
        HttpResponse.json({ success: true, data: { POSTGRES_PASSWORD: 'x' } }),
      ),
      http.put('*/api/stacks/shop/env-vars', () =>
        HttpResponse.json(
          { success: false, error: 'You may not use secret DB_PASS here', code: 'err.stack.secret_reference_denied' },
          { status: 403 },
        ),
      ),
    );
    const onOpenChange = vi.fn();
    const user = userEvent.setup();
    renderWithProviders(<ReplaceLiteralDialog finding={finding} onOpenChange={onOpenChange} />);
    const dialog = await screen.findByRole('dialog');
    await user.click(within(dialog).getByRole('button', { name: 'Replace' }));
    expect(await within(dialog).findByText('You may not use secret DB_PASS here')).toBeInTheDocument();
    expect(onOpenChange).not.toHaveBeenCalledWith(false);
  });
});
