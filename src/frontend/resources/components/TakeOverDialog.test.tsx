// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { useState } from 'react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { renderWithProviders } from '../../test/render';
import { server } from '../../test/server';
import { TakeOverDialog } from './TakeOverDialog';

const previews = vi.fn();

function Harness() {
  const [target, setTarget] = useState<string | null>(null);
  return (
    <>
      <button onClick={() => setTarget('c1')}>open c1</button>
      <button onClick={() => setTarget('c2')}>open c2</button>
      <TakeOverDialog open={target !== null} onOpenChange={() => setTarget(null)} containerId={target ?? undefined} />
    </>
  );
}

describe('TakeOverDialog', () => {
  beforeEach(() => {
    previews.mockReset();
    server.use(
      http.post('*/api/stacks/adopt/preview', async ({ request }) => {
        const body = (await request.json()) as { containerId: string };
        previews(body);
        return HttpResponse.json({
          success: true,
          data: { name: `name-${body.containerId}`, compose: `compose-${body.containerId}` },
        });
      }),
    );
  });

  it('fills the form from the preview, keeps edits, and starts clean for the next container', async () => {
    const user = userEvent.setup();
    renderWithProviders(<Harness />);
    await user.click(screen.getByText('open c1'));
    const nameField = await screen.findByDisplayValue('name-c1');
    expect(screen.getByDisplayValue('compose-c1')).toBeVisible();
    await user.clear(nameField);
    await user.type(nameField, 'mine');
    expect(screen.getByDisplayValue('mine')).toBeVisible();
    await user.click(screen.getByRole('button', { name: 'Cancel' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());

    await user.click(screen.getByText('open c2'));
    expect(await screen.findByDisplayValue('name-c2')).toBeVisible();
    expect(screen.getByDisplayValue('compose-c2')).toBeVisible();
    expect(previews.mock.calls.map(([body]) => body.containerId)).toEqual(['c1', 'c2']);
  });
});
