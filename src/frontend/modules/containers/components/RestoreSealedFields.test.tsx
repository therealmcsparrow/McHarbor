// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import { RestoreSealedFields } from './RestoreSealedFields';
import { renderWithProviders } from '../../../test/render';

const item = {
  key: 'mount:/run/secrets',
  type: 'mount' as const,
  label: 'Sealed secrets',
  description: '',
  default: false,
  required: false,
  sealed: true,
  keyId: 'bk-old',
  keyStored: false,
};

describe('RestoreSealedFields', () => {
  it('asks for the passphrase of a key this instance no longer stores', () => {
    renderWithProviders(
      <RestoreSealedFields items={[item]} passphrase="" onPassphrase={() => {}} skip={false} onSkip={() => {}} />,
    );

    expect(screen.getByText('Key bk-old is not stored on this instance. Type its passphrase.')).toBeInTheDocument();
    expect(screen.getByLabelText('Backup passphrase')).toBeEnabled();
  });

  it('skipping sealed volumes disables the passphrase field and reports the choice', async () => {
    const onSkip = vi.fn();
    const user = userEvent.setup();
    const { rerender } = renderWithProviders(
      <RestoreSealedFields items={[item]} passphrase="" onPassphrase={() => {}} skip={false} onSkip={onSkip} />,
    );

    await user.click(screen.getByRole('switch', { name: /Skip sealed volumes/ }));
    expect(onSkip).toHaveBeenCalledWith(true);

    rerender(<RestoreSealedFields items={[item]} passphrase="" onPassphrase={() => {}} skip onSkip={onSkip} />);
    expect(screen.getByLabelText('Backup passphrase')).toBeDisabled();
  });
});
