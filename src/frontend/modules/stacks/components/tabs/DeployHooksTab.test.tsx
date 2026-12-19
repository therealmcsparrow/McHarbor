// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { MemoryRouter } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { DeployHooksView, DeployRecord } from '@resources/types/stack-hooks';
import { DeployHookStatus } from '../DeployHookStatus';
import { DeployHooksTab } from './DeployHooksTab';
import { grantPermissions } from '../../../../test/permissions';
import { renderWithProviders } from '../../../../test/render';
import { server } from '../../../../test/server';

const view: DeployHooksView = {
  beforeWorkflowId: 'wf1',
  beforeWorkflowName: 'Back up the database',
  beforeTimeoutSeconds: 300,
  beforeOnFailure: 'refuse',
  afterWorkflowId: '',
  afterWorkflowName: '',
  afterWhen: 'success',
  available: true,
};

const refused: DeployRecord = {
  id: 'd1',
  action: 'up',
  actor: 'ada',
  status: 'refused',
  errorCode: 'err.stack.deploy_refused_by_hook',
  errorDetail: '',
  origin: '',
  composeHash: 'abc',
  beforeWorkflowId: 'wf1',
  beforeWorkflowName: 'Back up the database',
  beforeRunId: 'run-77',
  beforeOutcome: 'timeout',
  hookWarning: false,
  afterWorkflowId: '',
  afterWorkflowName: '',
  afterRunId: '',
  startedAt: '2026-12-17T10:00:00Z',
  finishedAt: '2026-12-17T10:05:00Z',
};

function mount(ui: React.ReactElement) {
  return renderWithProviders(<MemoryRouter>{ui}</MemoryRouter>);
}

describe('DeployHooksTab', () => {
  const saves = vi.fn();
  let hooksView = view;
  let deploys: DeployRecord[] = [];

  beforeEach(() => {
    saves.mockReset();
    hooksView = view;
    deploys = [];
    server.use(
      http.get('*/api/stacks/web/hooks', () => HttpResponse.json({ success: true, data: hooksView })),
      http.get('*/api/stacks/web/deploys', () => HttpResponse.json({ success: true, data: deploys })),
      http.get('*/api/workflows', () =>
        HttpResponse.json({ success: true, data: { items: [{ id: 'wf1', name: 'Back up the database' }], total: 1 } }),
      ),
      http.put('*/api/stacks/web/hooks', async ({ request }) => {
        saves(await request.json());
        return HttpResponse.json({ success: true, data: hooksView });
      }),
    );
  });

  it('renders Save disabled, naming stacks.hooks.manage, and sends nothing when denied', async () => {
    grantPermissions(['stacks.view', 'workflows.view']);
    const user = userEvent.setup();
    mount(<DeployHooksTab stackName="web" />);
    const save = await screen.findByRole('button', { name: 'Save hooks' });
    expect(save).toBeDisabled();
    await user.click(save);
    await user.hover(save.parentElement as HTMLElement);
    expect(await screen.findAllByText('Requires the stacks.hooks.manage permission')).not.toHaveLength(0);
    expect(saves).not.toHaveBeenCalled();
  });

  it.each([
    ['may set hooks but not list workflows', ['stacks.view', 'stacks.hooks.manage']],
    ['may list workflows but not run them', ['stacks.view', 'stacks.hooks.manage', 'workflows.view']],
  ])('disables the form, saying why, when the caller %s', async (_label, granted) => {
    grantPermissions(granted);
    mount(<DeployHooksTab stackName="web" />);
    expect(
      await screen.findByText('Choosing a workflow needs the workflows.view and workflows.run permissions.'),
    ).toBeVisible();
    expect(screen.getByRole('button', { name: 'Save hooks' })).toBeDisabled();
    expect(screen.getByLabelText('Timeout (minutes)')).toBeDisabled();
    expect(saves).not.toHaveBeenCalled();
  });

  it('counts a grant scoped to the stack environment', async () => {
    grantPermissions(['stacks.view'], { env1: ['stacks.hooks.manage', 'workflows.view', 'workflows.run'] });
    mount(<DeployHooksTab stackName="web" environmentId="env1" />);
    await waitFor(() => expect(screen.getByLabelText('Timeout (minutes)')).toBeEnabled());
  });

  it('saves the edited timeout, typed in minutes, as one request on a double click', async () => {
    grantPermissions(['stacks.view', 'workflows.view', 'workflows.run', 'stacks.hooks.manage']);
    let release: () => void = () => {};
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    server.use(
      http.put('*/api/stacks/web/hooks', async ({ request }) => {
        saves(await request.json());
        await held;
        return HttpResponse.json({ success: true, data: hooksView });
      }),
    );
    const user = userEvent.setup();
    mount(<DeployHooksTab stackName="web" />);
    const timeout = await screen.findByLabelText('Timeout (minutes)');
    await waitFor(() => expect(timeout).toHaveValue(5));
    await user.clear(timeout);
    await user.type(timeout, '10');
    await user.dblClick(screen.getByRole('button', { name: 'Save hooks' }));
    await waitFor(() => expect(saves).toHaveBeenCalled());
    expect(saves).toHaveBeenCalledTimes(1);
    expect(saves).toHaveBeenCalledWith({
      beforeWorkflowId: 'wf1',
      beforeTimeoutSeconds: 600,
      beforeOnFailure: 'refuse',
      afterWorkflowId: '',
      afterWhen: 'success',
    });
    release();
  });

  it('will not save a timeout above 60 minutes', async () => {
    grantPermissions(['stacks.view', 'workflows.view', 'workflows.run', 'stacks.hooks.manage']);
    const user = userEvent.setup();
    mount(<DeployHooksTab stackName="web" />);
    const timeout = await screen.findByLabelText('Timeout (minutes)');
    await user.clear(timeout);
    await user.type(timeout, '61');
    expect(screen.getByRole('button', { name: 'Save hooks' })).toBeDisabled();
  });

  it('says hooks are unavailable, and cannot be saved, without the workflows module', async () => {
    grantPermissions('*');
    hooksView = { ...view, available: false };
    mount(<DeployHooksTab stackName="web" />);
    expect(
      await screen.findByText('Deploy hooks need the workflows module, which is not available here.'),
    ).toBeVisible();
    expect(screen.getByRole('button', { name: 'Save hooks' })).toBeDisabled();
  });

  it('shows a refused deploy through StatusError, naming the workflow and the run, with a link to its runs', async () => {
    grantPermissions('*');
    deploys = [refused];
    const user = userEvent.setup();
    mount(<DeployHooksTab stackName="web" />);
    expect(await screen.findByText('Refused by hook')).toBeVisible();
    expect(screen.getByRole('link', { name: 'View runs of Back up the database' })).toHaveAttribute(
      'href',
      '/workflows/wf1/runs',
    );
    await user.click(screen.getByRole('button', { name: 'View the error' }));
    const message = await screen.findByText(/ended as: Timed out/);
    expect(message).toHaveTextContent('"Back up the database"');
    expect(message).toHaveTextContent('run run-77');
  });
});

describe('DeployHookStatus', () => {
  beforeEach(() => {
    grantPermissions('*');
    server.use(http.get('*/api/stacks/web/hooks', () => HttpResponse.json({ success: true, data: view })));
  });

  it('shows the before-deploy hook step while it runs', async () => {
    server.use(
      http.get('*/api/stacks/web/deploys', () =>
        HttpResponse.json({
          success: true,
          data: [{ ...refused, status: 'before_hook', errorCode: '', beforeRunId: '' }],
        }),
      ),
    );
    mount(<DeployHookStatus stackName="web" />);
    expect(await screen.findByText('Running before-deploy hook…')).toBeVisible();
  });

  it('shows a refused deploy with the link to the workflow runs', async () => {
    server.use(http.get('*/api/stacks/web/deploys', () => HttpResponse.json({ success: true, data: [refused] })));
    mount(<DeployHookStatus stackName="web" />);
    expect(await screen.findByText('Deploy refused by a hook')).toBeVisible();
    expect(screen.getByRole('link', { name: 'View workflow runs' })).toHaveAttribute('href', '/workflows/wf1/runs');
  });

  it('shows a deploy that failed after the hook, with its reason, once the background run ends', async () => {
    server.use(
      http.get('*/api/stacks/web/deploys', () =>
        HttpResponse.json({
          success: true,
          data: [
            { ...refused, status: 'failed', errorCode: 'err.stack.deploy_failed', errorDetail: 'pull access denied' },
          ],
        }),
      ),
    );
    mount(<DeployHookStatus stackName="web" />);
    expect(await screen.findByText('Deploy failed')).toBeVisible();
    expect(screen.getByRole('button', { name: 'View the error' })).toBeVisible();
  });

  it('shows nothing for a stack without a before-deploy hook', async () => {
    server.use(
      http.get('*/api/stacks/web/hooks', () =>
        HttpResponse.json({ success: true, data: { ...view, beforeWorkflowId: '' } }),
      ),
      http.get('*/api/stacks/web/deploys', () => HttpResponse.json({ success: true, data: [refused] })),
    );
    const { container } = mount(<DeployHookStatus stackName="web" />);
    await new Promise((r) => setTimeout(r, 50));
    expect(container).toBeEmptyDOMElement();
  });
});
