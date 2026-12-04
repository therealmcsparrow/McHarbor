// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { UpdatePolicyHistory } from './UpdatePolicyHistory';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';

const held = {
  id: 'h1',
  policyId: 'p1',
  container: 'web',
  oldImage: 'nginx@sha256:old',
  newImage: 'nginx@sha256:new',
  status: 'skipped',
  message: '',
  executedAt: '2026-12-02T03:00:00Z',
  detail: {
    env: 'env1',
    envName: 'prod',
    reason: 'scan_gate',
    base: { critical: 0, high: 1 },
    cand: { critical: 2, high: 1 },
  },
};

const failed = {
  ...held,
  id: 'h2',
  status: 'failure',
  message: 'pulling image nginx:1.27: toomanyrequests: You have reached your pull rate limit',
  detail: { env: 'env1', envName: 'prod', reason: 'apply_failed', error: 'x' },
};

describe('UpdatePolicyHistory', () => {
  const applied = vi.fn();

  beforeEach(() => {
    applied.mockReset();
    grantPermissions(['updates.view', 'updates.manage']);
    server.use(
      http.get('*/api/updates/p1/history', () =>
        HttpResponse.json({ success: true, data: { items: [held, failed], total: 2, page: 1, perPage: 50 } }),
      ),
      http.post('*/api/updates/p1/history/h1/apply', () => {
        applied();
        return HttpResponse.json({ success: true, data: { ...held, id: 'h3', status: 'success' } });
      }),
    );
  });

  it('explains a held update with the scan counts and keeps a failure behind the error icon', async () => {
    renderWithProviders(<UpdatePolicyHistory policyId="p1" />);
    expect(
      await screen.findByText('Refused by the vulnerability gate: critical 0 → 2, high 1 → 1'),
    ).toBeInTheDocument();
    expect(screen.queryByText(failed.message)).not.toBeInTheDocument();
    expect(screen.getAllByRole('button', { name: 'Apply anyway' })).toHaveLength(1);
  });

  it('applies nothing without confirmation', async () => {
    const user = userEvent.setup();
    renderWithProviders(<UpdatePolicyHistory policyId="p1" />);
    await user.click(await screen.findByRole('button', { name: 'Apply anyway' }));
    const dialog = await screen.findByRole('dialog');
    await user.click(within(dialog).getByRole('button', { name: 'Cancel' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(applied).not.toHaveBeenCalled();
  });

  it('applies the held update once confirmed', async () => {
    const user = userEvent.setup();
    renderWithProviders(<UpdatePolicyHistory policyId="p1" />);
    await user.click(await screen.findByRole('button', { name: 'Apply anyway' }));
    const dialog = await screen.findByRole('dialog');
    await user.click(within(dialog).getByRole('button', { name: 'Apply anyway' }));
    await waitFor(() => expect(applied).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
  });

  it('is disabled and names the key when updates.manage is missing', async () => {
    grantPermissions(['updates.view']);
    const user = userEvent.setup();
    renderWithProviders(<UpdatePolicyHistory policyId="p1" />);
    const button = await screen.findByRole('button', { name: 'Apply anyway' });
    expect(button).toBeDisabled();
    await user.hover(button.parentElement as HTMLElement);
    expect(await screen.findAllByText('Requires the updates.manage permission')).not.toHaveLength(0);
    expect(applied).not.toHaveBeenCalled();
  });

  it("shows the server's message and keeps the dialog open when the override is refused", async () => {
    const message = 'the container is already on the newest image or no longer exists';
    server.use(
      http.post('*/api/updates/p1/history/h1/apply', () =>
        HttpResponse.json({ success: false, error: message, code: 'err.invalid_body' }, { status: 409 }),
      ),
    );
    const user = userEvent.setup();
    renderWithProviders(<UpdatePolicyHistory policyId="p1" />);
    await user.click(await screen.findByRole('button', { name: 'Apply anyway' }));
    const dialog = await screen.findByRole('dialog');
    await user.click(within(dialog).getByRole('button', { name: 'Apply anyway' }));
    expect(await within(dialog).findByRole('alert')).toHaveTextContent(message);
    expect(screen.getByRole('dialog')).toBeInTheDocument();
  });

  it('sends one request on a double click while the response is held', async () => {
    let release: () => void = () => undefined;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    server.use(
      http.post('*/api/updates/p1/history/h1/apply', async () => {
        applied();
        await gate;
        return HttpResponse.json({ success: true, data: { ...held, id: 'h3', status: 'success' } });
      }),
    );
    const user = userEvent.setup();
    renderWithProviders(<UpdatePolicyHistory policyId="p1" />);
    await user.click(await screen.findByRole('button', { name: 'Apply anyway' }));
    const dialog = await screen.findByRole('dialog');
    const confirm = within(dialog).getByRole('button', { name: 'Apply anyway' });
    await user.dblClick(confirm);
    await user.click(confirm);
    release();
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(applied).toHaveBeenCalledTimes(1);
  });
});
