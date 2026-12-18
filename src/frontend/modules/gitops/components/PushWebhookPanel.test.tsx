// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it } from 'vitest';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { pushWebhookUrl, type PushDelivery } from '../hooks/usePushDeliveries';
import { PushWebhookPanel } from './PushWebhookPanel';

const COMPOSE_FAILURE = 'service "web": image nginx:nope not found';

const deliveries: PushDelivery[] = [
  {
    id: 'd2',
    repoId: 'repo-1',
    forgeDeliveryId: 'gh-2',
    forge: 'github',
    ref: 'refs/heads/main',
    branch: 'main',
    before: '1'.repeat(40),
    after: '2'.repeat(40),
    mode: 'diff',
    changedCount: 3,
    status: 'accepted',
    note: 'diff_failed: fetch refused',
    receivedAt: '2026-12-18T10:00:00Z',
    results: [
      {
        id: 'r1',
        stackName: 'web',
        environmentId: 'env-1',
        status: 'failed',
        actor: 'Git push (infra@22222222)',
        message: COMPOSE_FAILURE,
      },
      { id: 'r2', stackName: 'db', environmentId: 'env-1', status: 'succeeded', actor: '', message: '' },
    ],
  },
  {
    id: 'd1',
    repoId: 'repo-1',
    forgeDeliveryId: 'gh-1',
    forge: 'github',
    ref: 'refs/heads/main',
    branch: 'main',
    before: '0'.repeat(40),
    after: '1'.repeat(40),
    mode: '',
    changedCount: 0,
    status: 'ignored',
    note: 'event ping is not a push',
    receivedAt: '2026-12-18T09:00:00Z',
    results: [],
  },
];

describe('PushWebhookPanel', () => {
  let answer: () => Response = () => HttpResponse.json({ success: true, data: deliveries });

  beforeEach(() => {
    grantPermissions(['gitops.view', 'gitops.manage']);
    answer = () => HttpResponse.json({ success: true, data: deliveries });
    server.use(http.get('*/api/gitops/repos/repo-1/push-deliveries', () => answer()));
  });

  const mount = () => renderWithProviders(<PushWebhookPanel repos={[{ id: 'repo-1', name: 'infra' }]} />);

  it('shows the URL a forge must post to, with the repository id that selects the secret', async () => {
    const user = userEvent.setup();
    mount();
    await user.click(await screen.findByRole('button', { name: /infra/ }));
    const url = await screen.findByLabelText('Push webhook URL for infra');
    expect(url).toHaveValue(pushWebhookUrl(window.location.origin, 'repo-1'));
    expect((url as HTMLInputElement).value).toContain('/api/webhooks/gitops/push?repo=repo-1');
  });

  it('lists deliveries newest first and keeps a failed stack message behind its error icon, intact', async () => {
    const user = userEvent.setup();
    mount();
    await user.click(await screen.findByRole('button', { name: /infra/ }));
    expect(await screen.findByText('Redeployed')).toBeInTheDocument();
    expect(screen.getByText('Failed')).toBeInTheDocument();
    expect(screen.getByText('Ignored')).toBeInTheDocument();
    expect(screen.getByText('event ping is not a push')).toBeInTheDocument();
    // Never truncated into the row: the message only appears once the icon is opened.
    expect(screen.queryByText(COMPOSE_FAILURE)).toBeNull();
    // The first icon belongs to the delivery's own diff note, the second to the failed stack.
    const icons = screen.getAllByRole('button', { name: 'View the error' });
    expect(icons).toHaveLength(2);
    await user.click(icons[1] as HTMLElement);
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText(COMPOSE_FAILURE)).toBeInTheDocument();
  });

  it('shows a delivery that could not be dispatched as failed, with the reason behind its error icon', async () => {
    const reason = 'gitops: recording a push result: results table is read only';
    answer = () =>
      HttpResponse.json({
        success: true,
        data: [{ ...deliveries[1], status: 'failed', note: `dispatch_failed: ${reason}`, results: [] }],
      });
    const user = userEvent.setup();
    mount();
    await user.click(await screen.findByRole('button', { name: /infra/ }));
    expect(await screen.findByText('Could not be processed')).toBeInTheDocument();
    expect(screen.getByText('McHarbor could not match or queue the stacks')).toBeInTheDocument();
    expect(screen.queryByText(reason)).toBeNull();
    await user.click(screen.getByRole('button', { name: 'View the error' }));
    expect(within(await screen.findByRole('dialog')).getByText(reason)).toBeInTheDocument();
  });

  it('says so when no push has arrived', async () => {
    answer = () => HttpResponse.json({ success: true, data: [] });
    const user = userEvent.setup();
    mount();
    await user.click(await screen.findByRole('button', { name: /infra/ }));
    expect(await screen.findByText('No push has arrived for this repository yet.')).toBeInTheDocument();
  });

  it('surfaces the server message when the deliveries cannot be loaded', async () => {
    answer = () => HttpResponse.json({ success: false, error: 'database is locked' }, { status: 500 });
    const user = userEvent.setup();
    mount();
    await user.click(await screen.findByRole('button', { name: /infra/ }));
    expect(await screen.findByText(/Could not load the push deliveries.*database is locked/)).toBeInTheDocument();
  });
});
