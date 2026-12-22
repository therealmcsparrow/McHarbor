// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import { BackupSelectionOptionRow } from './BackupSelectionOptionRow';
import { renderWithProviders } from '../../../test/render';
import type { ContainerBackupInput, ContainerBackupOption } from '@resources/hooks/useContainerBackups';

const value: ContainerBackupInput = {
  name: 'nightly',
  storageLocationIds: [],
  includeConfig: true,
  includeLogs: false,
  includeFilesystem: true,
  includeImage: false,
  selectedMounts: [],
  retentionCount: 3,
  retentionDays: 0,
};

const sealed: ContainerBackupOption = {
  key: 'mount:/run/secrets',
  type: 'volume',
  label: 'Sealed secrets',
  description: 'Secret files',
  default: false,
  required: false,
  partial: false,
  sealed: true,
};

function renderRow(option: ContainerBackupOption, onChange = vi.fn()) {
  renderWithProviders(
    <BackupSelectionOptionRow
      value={value}
      options={[option]}
      option={option}
      configSections={[]}
      onChange={onChange}
    />,
  );
  return onChange;
}

describe('BackupSelectionOptionRow with a sealed volume', () => {
  it('locks the row without a backup key and puts the reason behind StatusError', async () => {
    const onChange = renderRow({ ...sealed, disabled: true, disabledReason: 'err.sealed.backup_key_missing' });
    const user = userEvent.setup();

    for (const radio of screen.getAllByRole('radio')) expect(radio).toBeDisabled();
    expect(screen.queryByText(/No sealed backup passphrase is set/)).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'View the error' }));
    expect(await screen.findByText(/No sealed backup passphrase is set/)).toBeInTheDocument();
    expect(onChange).not.toHaveBeenCalled();
  });

  it('with a key the row is selectable and says it is captured encrypted', () => {
    renderRow(sealed);

    for (const radio of screen.getAllByRole('radio')) expect(radio).toBeEnabled();
    expect(
      screen.getByText('Captured only in encrypted form, under the sealed backup passphrase.'),
    ).toBeInTheDocument();
  });
});
