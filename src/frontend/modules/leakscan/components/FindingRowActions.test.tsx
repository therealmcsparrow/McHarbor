// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { useEnvironmentStore } from '@resources/stores/environment';
import { FindingRowActions } from './FindingRowActions';
import type { LeakFinding } from '../hooks/useLeakscan';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';

const base: LeakFinding = {
  id: 'f1',
  secretId: 's1',
  secretName: 'DB_PASS',
  secretVersion: 1,
  variant: 'raw',
  kind: 'stack_env',
  environmentId: 'env1',
  resourceType: 'stack',
  resourceId: 'stk',
  resourceName: 'shop',
  location: { field: 'DB_PASS', offset: 0 },
  class: 'leak',
  status: 'open',
  history: false,
  firstSeen: '2026-12-19T09:00:00Z',
  lastSeen: '2026-12-19T09:00:00Z',
};

function Where() {
  const loc = useLocation();
  return <output aria-label="where">{loc.pathname + loc.search}</output>;
}

function renderRow(finding: LeakFinding) {
  return renderWithProviders(
    <MemoryRouter initialEntries={['/security/leaks']}>
      <Routes>
        <Route
          path="*"
          element={
            <>
              <FindingRowActions finding={finding} actions={{ onAcknowledge: vi.fn(), onReplace: vi.fn() }} />
              <Where />
            </>
          }
        />
      </Routes>
    </MemoryRouter>,
  );
}

describe('FindingRowActions', () => {
  beforeEach(() =>
    grantPermissions(['leakscan.view', 'leakscan.manage', 'secrets.manage', 'stacks.manage', 'containers.view']),
  );

  it('Rotate opens the vault rotation dialog of this secret', async () => {
    const user = userEvent.setup();
    renderRow(base);
    await user.click(screen.getByRole('button', { name: 'Rotate' }));
    expect(screen.getByRole('status', { name: 'where' })).toHaveTextContent('/security?tab=secrets&rotate=s1');
  });

  it('a container log finding opens the log viewer at its line', async () => {
    const user = userEvent.setup();
    useEnvironmentStore.getState().setCurrentId('other-env');
    renderRow({
      ...base,
      kind: 'container_logs',
      resourceId: 'abc123',
      resourceName: 'web-1',
      location: { offset: 0, timestamp: '2026-12-19T10:00:05.5Z' },
    });
    await user.click(screen.getByRole('button', { name: 'Open in the log viewer' }));
    expect(screen.getByRole('status', { name: 'where' })).toHaveTextContent(
      '/logs?container=abc123&at=2026-12-19T10%3A00%3A05.5Z',
    );
    expect(useEnvironmentStore.getState().currentId).toBe('env1');
  });

  it('offers no Replace on an old value or an external copy, and no Rotate for an external copy', () => {
    const { unmount } = renderRow({ ...base, class: 'old_value' });
    expect(screen.queryByRole('button', { name: 'Replace with reference' })).not.toBeInTheDocument();
    unmount();
    renderRow({ ...base, secretId: '', externalRef: 'ext://vault/db#pw', sourceId: 'src1' });
    expect(screen.queryByRole('button', { name: 'Replace with reference' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Rotate' })).not.toBeInTheDocument();
  });
});
