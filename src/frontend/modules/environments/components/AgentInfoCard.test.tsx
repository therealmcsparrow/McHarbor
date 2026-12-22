// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import type { ComponentProps } from 'react';
import { AgentInfoCard } from './ConnectionDetailsCard';

type Environment = ComponentProps<typeof AgentInfoCard>['env'];

const agent = { id: 'env_1', name: 'edge', connectionType: 'agent', agentStatus: 'connected' } as Environment;
const rotated = vi.fn();

function renderCard(env: Environment = agent) {
  renderWithProviders(<AgentInfoCard env={env} onRegenerateToken={vi.fn()} isRegenerating={false} />);
  return screen.getByRole('button', { name: 'Rotate token' });
}

describe('AgentInfoCard token rotation', () => {
  beforeEach(() => {
    rotated.mockReset();
    grantPermissions(['environments.view', 'environments.manage']);
    server.use(
      http.post('*/api/agents/env_1/rotate-token', () => {
        rotated();
        return HttpResponse.json({ success: true });
      }),
    );
  });

  it('rotates the token of a connected agent', async () => {
    await userEvent.setup().click(renderCard());
    await waitFor(() => expect(rotated).toHaveBeenCalledTimes(1));
  });

  it('is disabled while the agent is not connected', () => {
    expect(renderCard({ ...agent, agentStatus: 'disconnected' })).toBeDisabled();
  });

  it('is disabled without environments.manage', () => {
    grantPermissions(['environments.view']);
    expect(renderCard()).toBeDisabled();
  });
});
