// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { describeDestructiveDialog } from '../../../test/destructive';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import type { SealNode } from '../hooks/useSeal';
import { HandOverDialog, SealNodesCard } from './SealNodesCard';

const node = (id: string, over: Partial<SealNode> = {}): SealNode => ({
  id,
  state: 'sealed',
  since: '2026-12-22T10:00:00Z',
  alive: true,
  self: false,
  ...over,
});

describeDestructiveDialog({
  name: 'HandOverDialog',
  method: 'post',
  path: '*/api/seal/nodes/node-b/handover',
  permission: 'seal.manage',
  confirmLabel: 'Hand over',
  body: { code: 'AB12CD34' },
  fill: async (user, dialog) => {
    await user.type(within(dialog).getByLabelText('Pairing code'), 'AB12CD34');
  },
  render: ({ onOpenChange, onSuccess }) => (
    <HandOverDialog node={node('node-b')} onOpenChange={onOpenChange} onSuccess={onSuccess} />
  ),
});

describe('SealNodesCard', () => {
  it('offers the key only to a running sealed node, and never when handovers are automatic', () => {
    grantPermissions(['seal.manage']);
    const nodes = [node('node-a', { state: 'unsealed', self: true }), node('node-b'), node('node-c', { alive: false })];
    const { rerender } = renderWithProviders(<SealNodesCard nodes={nodes} canHandOver onHandOver={vi.fn()} />);
    const offers = screen.getAllByRole('button', { name: 'Hand over the key' });
    expect(offers).toHaveLength(1);
    expect(within(offers[0]!.closest('li')!).getByText('node-b')).toBeInTheDocument();
    expect(screen.getByText('Not running')).toBeInTheDocument();
    rerender(<SealNodesCard nodes={nodes} canHandOver={false} onHandOver={vi.fn()} />);
    expect(screen.queryByRole('button', { name: 'Hand over the key' })).toBeNull();
  });
});
