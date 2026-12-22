// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { stubPasskeys } from '../../test/passkeys';
import { renderWithProviders } from '../../test/render';
import { StepUpCodeInput } from './StepUpCodeInput';

const seen = vi.fn();

function Field() {
  const [value, setValue] = useState('');
  return (
    <StepUpCodeInput
      aria-label="Code"
      value={value}
      onValueChange={(next) => {
        seen(next);
        setValue(next);
      }}
    />
  );
}

describe('StepUpCodeInput', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    seen.mockReset();
  });

  it('puts the proof of a passkey check where the code goes', async () => {
    stubPasskeys();
    renderWithProviders(<Field />);
    await userEvent.setup().click(await screen.findByRole('button', { name: 'Use a passkey instead' }));
    expect(await screen.findByText('Confirmed with your passkey')).toBeInTheDocument();
    expect(seen).toHaveBeenLastCalledWith('pk_proof');
    expect(screen.queryByText('pk_proof')).toBeNull();
  });

  it('is an ordinary code field where passkeys do not work', async () => {
    renderWithProviders(<Field />);
    await userEvent.setup().type(screen.getByLabelText('Code'), '123456');
    expect(seen).toHaveBeenLastCalledWith('123456');
    expect(screen.queryByRole('button')).toBeNull();
  });
});
