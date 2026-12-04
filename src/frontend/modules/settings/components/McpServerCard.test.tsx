// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { McpServerCard } from './McpServerCard';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';

const held = {
  id: 'a1',
  tool: 'containers.restart',
  planJson: '{"plan":"restart web"}',
  status: 'pending',
  executedAt: '2026-12-02T14:00:00Z',
};

async function openApprove() {
  const user = userEvent.setup();
  renderWithProviders(<McpServerCard />);
  await screen.findByText('containers.restart');
  await user.click(screen.getByRole('button', { name: 'Approve and run' }));
  const dialog = await screen.findByRole('dialog');
  return { user, dialog };
}

describe('McpServerCard', () => {
  const approved = vi.fn();

  beforeEach(() => {
    approved.mockReset();
    grantPermissions(['ai_assistant.view', 'ai_assistant.manage', 'ai_assistant.act']);
    server.use(
      http.get('*/api/ai-assistant/mcp/settings', () => HttpResponse.json({ success: true, data: { enabled: true } })),
      http.get('*/api/mcp/actions', () => HttpResponse.json({ success: true, data: [held] })),
      http.post('*/api/mcp/actions/a1/approve', () => {
        approved();
        return HttpResponse.json({ success: true, data: { ...held, status: 'executed' } });
      }),
    );
  });

  it('shows the plan and runs nothing without confirmation', async () => {
    const { user, dialog } = await openApprove();
    expect(within(dialog).getByText('{"plan":"restart web"}')).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: 'Cancel' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(approved).not.toHaveBeenCalled();
  });

  it('runs the action once confirmed', async () => {
    const { user, dialog } = await openApprove();
    await user.click(within(dialog).getByRole('button', { name: 'Approve and run' }));
    await waitFor(() => expect(approved).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
  });

  it('is disabled and names the key when ai_assistant.act is missing', async () => {
    grantPermissions(['ai_assistant.view']);
    const user = userEvent.setup();
    renderWithProviders(<McpServerCard />);
    await screen.findByText('containers.restart');
    const button = screen.getByRole('button', { name: 'Approve and run' });
    expect(button).toBeDisabled();
    await user.hover(button.parentElement as HTMLElement);
    expect(await screen.findAllByText('Requires the ai_assistant.act permission')).not.toHaveLength(0);
    expect(approved).not.toHaveBeenCalled();
  });

  it("shows the server's message and keeps the dialog open when the run fails", async () => {
    const message = 'docker: container web is already restarting';
    server.use(
      http.post('*/api/mcp/actions/a1/approve', () =>
        HttpResponse.json({ success: false, error: message, code: 'err.mcp.action_failed' }, { status: 500 }),
      ),
    );
    const { user, dialog } = await openApprove();
    await user.click(within(dialog).getByRole('button', { name: 'Approve and run' }));
    expect(await within(dialog).findByRole('alert')).toHaveTextContent(message);
    expect(screen.getByRole('dialog')).toBeInTheDocument();
  });

  it('sends one request on a double click while the response is held', async () => {
    let release: () => void = () => undefined;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    server.use(
      http.post('*/api/mcp/actions/a1/approve', async () => {
        approved();
        await gate;
        return HttpResponse.json({ success: true, data: { ...held, status: 'executed' } });
      }),
    );
    const { user, dialog } = await openApprove();
    const confirm = within(dialog).getByRole('button', { name: 'Approve and run' });
    await user.dblClick(confirm);
    await user.click(confirm);
    release();
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(approved).toHaveBeenCalledTimes(1);
  });

  it('hides the connection and approvals while the endpoint is off', async () => {
    server.use(
      http.get('*/api/ai-assistant/mcp/settings', () => HttpResponse.json({ success: true, data: { enabled: false } })),
    );
    renderWithProviders(<McpServerCard />);
    expect(await screen.findByRole('switch')).not.toBeChecked();
    expect(screen.queryByText('Waiting for approval')).not.toBeInTheDocument();
  });
});
