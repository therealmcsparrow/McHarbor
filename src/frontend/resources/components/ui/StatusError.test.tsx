// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { PERM } from '@core/auth/permissionKeys';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { StatusError } from '@resources/components/ui/StatusError';

const longError =
  'qemu-img: Could not open /var/lib/mcharbor/imports/disk.vmdk: VMDK version 3 must be read only; ' +
  'the descriptor references an extent that is missing from the upload, so conversion cannot start.';

describe('StatusError', () => {
  it.each([undefined, null, '', '   '])('renders nothing for %p', (error) => {
    const { container } = render(<StatusError error={error} />);
    expect(container).toBeEmptyDOMElement();
  });

  it('shows an icon button, not the message, until opened', () => {
    render(<StatusError error={longError} />);
    expect(screen.getByRole('button', { name: 'View the error' })).toBeInTheDocument();
    expect(screen.queryByText(longError)).not.toBeInTheDocument();
  });

  it('opens the full, untruncated message with the default title', async () => {
    const user = userEvent.setup();
    render(<StatusError error={longError} />);
    await user.click(screen.getByRole('button', { name: 'View the error' }));
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText('Error details')).toBeInTheDocument();
    expect(within(dialog).getByText(longError)).toBeInTheDocument();
  });

  it('uses a caller-supplied title and description', async () => {
    const user = userEvent.setup();
    render(<StatusError error="boom" title="Import failed" description="What qemu-img reported." />);
    await user.click(screen.getByRole('button', { name: 'View the error' }));
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText('Import failed')).toBeInTheDocument();
    expect(within(dialog).getByText('What qemu-img reported.')).toBeInTheDocument();
  });
});

describe('StatusError explain action', () => {
  const statusCalls = vi.fn();
  const explainBodies = vi.fn();
  const actionCalls = vi.fn();
  const explanation = {
    summary: 'The container was killed for running out of memory.',
    evidence: [{ id: 'state', label: 'Container state', text: '{"oomKilled":true}', cited: true }],
    suggestions: [{ action: 'restart', label: 'Restart container', permission: 'containers.manage' }],
  };

  function provider(available: boolean) {
    server.use(
      http.get('/api/ai/explain/status', () => {
        statusCalls();
        return HttpResponse.json({ success: true, data: { available } });
      }),
      http.post('/api/ai/explain', async ({ request }) => {
        explainBodies(await request.json());
        return HttpResponse.json({ success: true, data: explanation });
      }),
      http.post('/api/containers/c1/restart', () => {
        actionCalls();
        return HttpResponse.json({ success: true, data: {} });
      }),
    );
  }

  const target = { kind: 'container' as const, envId: 'e1', id: 'c1' };

  beforeEach(() => {
    statusCalls.mockReset();
    explainBodies.mockReset();
    actionCalls.mockReset();
    grantPermissions([PERM.AI_ASSISTANT_USE, PERM.CONTAINERS_MANAGE]);
  });

  it('shows no Explain button, and asks nothing, when the caller passes no explain target', () => {
    provider(true);
    renderWithProviders(<StatusError error={longError} />);
    expect(screen.queryByRole('button', { name: 'Explain this failure' })).not.toBeInTheDocument();
    expect(statusCalls).not.toHaveBeenCalled();
  });

  it('hides Explain entirely when no AI provider is configured', async () => {
    provider(false);
    renderWithProviders(<StatusError error={longError} explain={target} />);
    await waitFor(() => expect(statusCalls).toHaveBeenCalled());
    expect(screen.queryByRole('button', { name: 'Explain this failure' })).not.toBeInTheDocument();
  });

  it('disables Explain, naming ai_assistant.use, when the permission is missing', async () => {
    provider(true);
    grantPermissions([]);
    const user = userEvent.setup();
    renderWithProviders(<StatusError error={longError} explain={target} />);
    const button = await screen.findByRole('button', { name: 'Explain this failure' });
    expect(button).toBeDisabled();
    await user.hover(button.parentElement as HTMLElement);
    expect(await screen.findAllByText('Requires the ai_assistant.use permission')).not.toHaveLength(0);
    expect(explainBodies).not.toHaveBeenCalled();
  });

  it('sends the error with the target, shows the cited answer, and runs a fix only after confirmation', async () => {
    provider(true);
    const user = userEvent.setup();
    renderWithProviders(<StatusError error={longError} explain={target} />);
    await user.click(await screen.findByRole('button', { name: 'Explain this failure' }));
    expect(await screen.findByText(explanation.summary)).toBeInTheDocument();
    expect(explainBodies).toHaveBeenCalledTimes(1);
    expect(explainBodies).toHaveBeenCalledWith({ kind: 'container', id: 'c1', error: longError });
    expect(screen.getByText('Used in the answer')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Restart container' }));
    expect(actionCalls).not.toHaveBeenCalled();
    const confirm = await screen.findAllByRole('dialog');
    await user.click(within(confirm.at(-1) as HTMLElement).getByRole('button', { name: 'Restart container' }));
    await waitFor(() => expect(actionCalls).toHaveBeenCalledTimes(1));
  });

  it('renders a suggested fix disabled when its own permission is missing', async () => {
    provider(true);
    grantPermissions([PERM.AI_ASSISTANT_USE]);
    const user = userEvent.setup();
    renderWithProviders(<StatusError error={longError} explain={target} />);
    await user.click(await screen.findByRole('button', { name: 'Explain this failure' }));
    await screen.findByText(explanation.summary);
    expect(screen.getByRole('button', { name: 'Restart container' })).toBeDisabled();
    expect(actionCalls).not.toHaveBeenCalled();
  });
});
