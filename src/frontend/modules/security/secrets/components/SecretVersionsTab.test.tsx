// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Secret } from '@core/types/secrets';
import { grantPermissions } from '../../../../test/permissions';
import { renderWithProviders } from '../../../../test/render';
import { server } from '../../../../test/server';
import { SecretVersionsTab } from './SecretVersionsTab';

const secret: Secret = {
  id: 's1',
  name: 'DB_PASSWORD',
  kind: 'password',
  scope: 'global',
  version: 3,
  generated: false,
  system: false,
  createdAt: '2026-12-01T00:00:00Z',
  updatedAt: '2026-12-20T00:00:00Z',
  referenceCount: 0,
  autoApply: false,
  staleCount: 0,
};

const revealed = vi.fn();

beforeEach(() => {
  revealed.mockReset();
  grantPermissions(['secrets.view']);
  server.use(
    http.post('*/api/secrets/s1/reveal', () => {
      revealed();
      return HttpResponse.json({ success: true, data: { value: 'never-shown' } });
    }),
  );
});

describe('secret version history', () => {
  it('lists the current version first, then every archived one, without fetching a value', async () => {
    server.use(
      http.get('*/api/secrets/s1/versions', () =>
        HttpResponse.json({
          success: true,
          data: [
            { id: 'v2', secretId: 's1', version: 2, createdAt: '2026-12-19T10:00:00Z' },
            { id: 'v1', secretId: 's1', version: 1, createdAt: '2026-12-10T10:00:00Z' },
          ],
        }),
      ),
    );
    renderWithProviders(<SecretVersionsTab secret={secret} />);

    const items = await screen.findAllByRole('listitem');
    expect(items.map((item) => item.textContent?.split(' · ')[0])).toEqual(['v3', 'v2', 'v1']);
    expect(items[0]?.textContent).toBe('v3 · current');
    expect(items[1]?.textContent).toMatch(/^v2 · replaced /);
    expect(revealed).not.toHaveBeenCalled();
    expect(screen.queryByText(/never-shown/)).toBeNull();
  });

  it('says a secret that was never rotated has no history', async () => {
    server.use(http.get('*/api/secrets/s1/versions', () => HttpResponse.json({ success: true, data: [] })));
    renderWithProviders(<SecretVersionsTab secret={secret} />);

    expect(await screen.findByText('Never rotated.')).toBeTruthy();
  });

  it("shows the server's message when the history cannot be read", async () => {
    server.use(
      http.get('*/api/secrets/s1/versions', () =>
        HttpResponse.json(
          { success: false, error: 'Secret versions could not be listed', code: 'err.secret.list_failed' },
          { status: 500 },
        ),
      ),
    );
    renderWithProviders(<SecretVersionsTab secret={secret} />);

    expect(await screen.findByText('Secret versions could not be listed')).toBeTruthy();
  });
});
