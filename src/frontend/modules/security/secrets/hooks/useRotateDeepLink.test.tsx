// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router';
import { describe, expect, it, vi } from 'vitest';
import type { Secret } from '../types';
import { useRotateDeepLink, useRotateWanted } from './useRotateDeepLink';

const secret = { id: 's1', name: 'DB_PASS' } as Secret; // eslint-disable-line mcharbor/no-restricted-syntax -- unavoidable cast: the hook reads only id

function Probe({ secrets, open }: { secrets: Secret[]; open: (s: Secret) => void }) {
  useRotateDeepLink(secrets, open);
  const loc = useLocation();
  return <output aria-label="search">{loc.search}</output>;
}

function WantedProbe() {
  const wanted = useRotateWanted();
  return <output aria-label="wanted">{wanted ?? 'none'}</output>;
}

describe('useRotateWanted', () => {
  it('names the pending secret, so the vault lists system secrets until it opens', () => {
    const { unmount } = render(
      <MemoryRouter initialEntries={['/security?tab=secrets&rotate=sys1']}>
        <WantedProbe />
      </MemoryRouter>,
    );
    expect(screen.getByRole('status', { name: 'wanted' })).toHaveTextContent('sys1');
    unmount();
    render(
      <MemoryRouter initialEntries={['/security?tab=secrets']}>
        <WantedProbe />
      </MemoryRouter>,
    );
    expect(screen.getByRole('status', { name: 'wanted' })).toHaveTextContent('none');
  });
});

describe('useRotateDeepLink', () => {
  it('opens the rotation dialog for ?rotate=<id> once the secret is listed, then drops the parameter', async () => {
    const open = vi.fn();
    const { rerender } = render(
      <MemoryRouter initialEntries={['/security?tab=secrets&rotate=s1']}>
        <Probe secrets={[]} open={open} />
      </MemoryRouter>,
    );
    expect(open).not.toHaveBeenCalled();
    rerender(
      <MemoryRouter initialEntries={['/security?tab=secrets&rotate=s1']}>
        <Probe secrets={[secret]} open={open} />
      </MemoryRouter>,
    );
    await waitFor(() => expect(open).toHaveBeenCalledWith(secret));
    expect(screen.getByRole('status', { name: 'search' })).toHaveTextContent('?tab=secrets');
    expect(screen.getByRole('status', { name: 'search' })).not.toHaveTextContent('rotate');
  });

  it('opens nothing for a secret the reader cannot see', async () => {
    const open = vi.fn();
    render(
      <MemoryRouter initialEntries={['/security?tab=secrets&rotate=hidden']}>
        <Probe secrets={[secret]} open={open} />
      </MemoryRouter>,
    );
    await waitFor(() => expect(screen.getByRole('status', { name: 'search' })).toHaveTextContent('rotate=hidden'));
    expect(open).not.toHaveBeenCalled();
  });
});
