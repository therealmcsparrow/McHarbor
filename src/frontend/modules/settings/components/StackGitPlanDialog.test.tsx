// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { StackGitPlanDialog } from './StackGitPlanDialog';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';

const saved = vi.fn();

class ResizeObserverStub {
  observe() {}
  unobserve() {}
  disconnect() {}
}

beforeEach(() => {
  vi.stubGlobal('ResizeObserver', ResizeObserverStub);
  saved.mockReset();
  grantPermissions(['backups.view', 'backups.manage']);
  server.use(
    http.get('*/api/git', () =>
      HttpResponse.json({
        success: true,
        data: { items: [{ id: 'r1', name: 'backups' }], total: 1 },
      }),
    ),
    http.get('*/api/environments', () => HttpResponse.json({ success: true, data: [{ id: 'e1', name: 'prod' }] })),
    http.post('*/api/gitops/stack-backups', async ({ request }) => {
      saved({ url: request.url, body: await request.json() });
      return HttpResponse.json({ success: true, data: { id: 'p9' } });
    }),
  );
});

describe('StackGitPlanDialog scope', () => {
  it('creates a plan scoped to the chosen environment and names it in ?env= for the route gate', async () => {
    const user = userEvent.setup();
    renderWithProviders(<StackGitPlanDialog isOpen plan={null} onOpenChange={() => undefined} />);
    await user.type(screen.getAllByRole('textbox')[0] as HTMLElement, 'prod stacks');
    await user.click(screen.getByRole('button', { name: 'Choose a repository' }));
    await user.click(await screen.findByRole('button', { name: 'backups' }));
    await user.click(screen.getByRole('button', { name: 'Environment' }));
    await user.click(await screen.findByRole('button', { name: 'prod' }));
    await user.click(screen.getByRole('button', { name: 'Save' }));

    await vi.waitFor(() => expect(saved).toHaveBeenCalledTimes(1));
    const call = saved.mock.calls[0]?.[0] as { url: string; body: { environmentId: string } };
    expect(new URL(call.url).searchParams.get('env')).toBe('e1');
    expect(call.body.environmentId).toBe('e1');
  });

  it('sends an unscoped plan with no ?env=, as a global grant is required for it', async () => {
    const user = userEvent.setup();
    renderWithProviders(<StackGitPlanDialog isOpen plan={null} onOpenChange={() => undefined} />);
    await user.type(screen.getAllByRole('textbox')[0] as HTMLElement, 'everything');
    await user.click(screen.getByRole('button', { name: 'Choose a repository' }));
    await user.click(await screen.findByRole('button', { name: 'backups' }));
    await user.click(screen.getByRole('button', { name: 'Save' }));

    await vi.waitFor(() => expect(saved).toHaveBeenCalledTimes(1));
    const call = saved.mock.calls[0]?.[0] as { url: string };
    expect(new URL(call.url).searchParams.has('env')).toBe(false);
  });

  it('does not let an existing plan change its environment', async () => {
    renderWithProviders(
      <StackGitPlanDialog
        isOpen
        plan={{
          id: 'p1',
          name: 'prod stacks',
          repoId: 'r1',
          environmentId: 'e1',
          branch: 'main',
          pathPrefix: '',
          cron: '',
          enabled: true,
        }}
        onOpenChange={() => undefined}
      />,
    );
    expect(await screen.findByRole('button', { name: 'Environment' })).toBeDisabled();
  });
});
