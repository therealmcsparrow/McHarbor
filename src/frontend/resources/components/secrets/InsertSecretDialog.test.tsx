// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { afterEach, beforeEach, describe, expect, it, vi, type MockInstance } from 'vitest';
import type { Secret } from '@core/types/secrets';
import { Button } from '@resources/components/ui/Button';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';
import { InsertSecretDialog } from './InsertSecretDialog';

const secret: Secret = {
  id: 's1',
  name: 'DB_PASSWORD',
  kind: 'password',
  scope: 'global',
  version: 1,
  generated: false,
  system: false,
  createdAt: '2026-12-16T00:00:00Z',
  updatedAt: '2026-12-16T00:00:00Z',
  referenceCount: 0,
  autoApply: false,
  staleCount: 0,
};

function Harness() {
  const [open, setOpen] = useState(true);
  return (
    <>
      <Button type="button" onClick={() => setOpen(true)}>
        reopen
      </Button>
      <InsertSecretDialog open={open} onOpenChange={setOpen} onSelect={vi.fn()} />
    </>
  );
}

describe('InsertSecretDialog', () => {
  let errors: MockInstance<typeof console.error>;

  beforeEach(() => {
    grantPermissions(['secrets.view', 'secrets.manage']);
    server.use(
      http.get('*/api/secrets', () =>
        HttpResponse.json({
          success: true,
          data: { items: [secret], total: 1, page: 1, per_page: 100, total_pages: 1 },
        }),
      ),
    );
    errors = vi.spyOn(console, 'error').mockImplementation(() => undefined);
  });

  afterEach(() => {
    errors.mockRestore();
  });

  it('starts with an empty search each time it opens, without updating state while rendering', async () => {
    const user = userEvent.setup();
    renderWithProviders(<Harness />);

    const search = await screen.findByRole('textbox', { name: 'Search by name, description or stack' });
    await user.type(search, 'DB');
    expect(search).toHaveValue('DB');

    await user.keyboard('{Escape}');
    await user.click(screen.getByRole('button', { name: 'reopen' }));

    expect(await screen.findByRole('textbox', { name: 'Search by name, description or stack' })).toHaveValue('');
    const renderPhaseUpdates = errors.mock.calls.filter((call) => String(call[0]).includes('while rendering'));
    expect(renderPhaseUpdates).toHaveLength(0);
  });
});
