// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { DeleteVolumeFileDialog } from './DeleteVolumeFileDialog';
import { describeDestructiveDialog } from '../../../test/destructive';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';

describeDestructiveDialog({
  name: 'DeleteVolumeFileDialog',
  method: 'delete',
  path: '*/api/volumes/pgdata/files',
  permission: 'volumes.write',
  confirmLabel: 'Delete',
  render: ({ onOpenChange, onSuccess }) => (
    <DeleteVolumeFileDialog
      volumeName="pgdata"
      path="conf/app.yml"
      runningContainers={[]}
      onOpenChange={onOpenChange}
      onSuccess={onSuccess}
    />
  ),
});

describe('DeleteVolumeFileDialog warning', () => {
  it('names the running containers before the delete', async () => {
    grantPermissions(['volumes.write']);
    renderWithProviders(
      <DeleteVolumeFileDialog
        volumeName="pgdata"
        path="conf/app.yml"
        runningContainers={['postgres', 'backup']}
        onOpenChange={() => {}}
      />,
    );
    expect(await screen.findByText(/postgres, backup/)).toBeInTheDocument();
    expect(screen.getByText(/conf\/app\.yml/)).toBeInTheDocument();
  });
});
