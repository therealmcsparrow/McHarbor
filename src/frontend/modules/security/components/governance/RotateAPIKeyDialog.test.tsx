// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { RotateAPIKeyDialog } from './RotateAPIKeyDialog';
import type { APIKey } from '../../hooks/useAPIKeys';
import { describeDestructiveDialog } from '../../../../test/destructive';
import { grantPermissions } from '../../../../test/permissions';
import { renderWithProviders } from '../../../../test/render';

const key: APIKey = {
  id: 'k1',
  userId: 'u1',
  username: 'carlo',
  name: 'ci',
  keyPrefix: 'mch_abc...',
  scopes: [],
  roles: [],
  environmentIds: [],
  environmentNames: [],
  allowedCidrs: [],
  parentId: null,
  ephemeral: false,
  requireSignedRequests: false,
  expiresAt: null,
  lastUsedAt: null,
  isActive: true,
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
  status: 'active',
  deletedAt: null,
};

describeDestructiveDialog({
  name: 'RotateAPIKeyDialog',
  method: 'post',
  path: '*/api/api-keys/k1/rotate',
  permission: 'api_keys.manage',
  confirmLabel: 'Rotate key',
  render: ({ onOpenChange, onSuccess }) => (
    <RotateAPIKeyDialog apiKey={key} onOpenChange={onOpenChange} onRotated={onSuccess} />
  ),
});

describe('RotateAPIKeyDialog allow-list note', () => {
  it('says the IP allow-list is kept only when the key has one', () => {
    grantPermissions(['api_keys.manage']);
    const { unmount } = renderWithProviders(
      <RotateAPIKeyDialog
        apiKey={{ ...key, allowedCidrs: ['10.0.0.0/8'] }}
        onOpenChange={() => undefined}
        onRotated={() => undefined}
      />,
    );
    expect(screen.getByText(/Its IP allow-list is kept/)).toBeInTheDocument();
    unmount();

    renderWithProviders(<RotateAPIKeyDialog apiKey={key} onOpenChange={() => undefined} onRotated={() => undefined} />);
    expect(screen.queryByText(/Its IP allow-list is kept/)).not.toBeInTheDocument();
  });
});
