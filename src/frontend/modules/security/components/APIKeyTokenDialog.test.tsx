// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { renderWithProviders } from '../../../test/render';
import { APIKeyTokenDialog } from './APIKeyTokenDialog';
import type { APIKey } from '../hooks/useAPIKeys';

const base: APIKey = {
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
  requireSignedRequests: true,
  expiresAt: null,
  lastUsedAt: null,
  isActive: true,
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
  status: 'active',
  deletedAt: null,
};

describe('APIKeyTokenDialog', () => {
  it('shows the key and the signing secret, each with its own copy button', () => {
    renderWithProviders(
      <APIKeyTokenDialog
        open
        onOpenChange={() => undefined}
        keyResult={{ ...base, key: 'mch_plain', signingSecret: 'mchs_secret' }}
      />,
    );
    expect(screen.getByText('mch_plain')).toBeInTheDocument();
    expect(screen.getByText('mchs_secret')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Copy Key' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Copy signing secret' })).toBeInTheDocument();
  });

  it('shows only the signing secret after an edit turned signing on', () => {
    renderWithProviders(
      <APIKeyTokenDialog open onOpenChange={() => undefined} keyResult={{ ...base, signingSecret: 'mchs_only' }} />,
    );
    expect(screen.getByRole('heading', { name: 'Signing secret' })).toBeInTheDocument();
    expect(screen.getByText('mchs_only')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Copy Key' })).not.toBeInTheDocument();
  });
});
