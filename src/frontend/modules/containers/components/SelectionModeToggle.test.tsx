// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { fireEvent, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { renderWithProviders } from '../../../test/render';
import { SelectionModeToggle } from './SelectionModeToggle';

describe('SelectionModeToggle', () => {
  // An absolutely positioned radio with no positioned label resolves against the app shell,
  // and focusing it scrolls the whole app out of view. jsdom has no layout, so assert the class.
  it('keeps every hidden radio inside its own label', () => {
    renderWithProviders(<SelectionModeToggle value="full" onChange={vi.fn()} label="Config" />);
    const radios = screen.getAllByRole('radio');
    expect(radios).toHaveLength(3);
    for (const radio of radios) {
      expect(radio).toHaveClass('sr-only');
      expect(radio.parentElement).toHaveClass('relative');
    }
  });

  it('reports the chosen mode', () => {
    const onChange = vi.fn();
    renderWithProviders(<SelectionModeToggle value="full" onChange={onChange} label="Config" />);
    fireEvent.click(screen.getAllByRole('radio')[1]!);
    expect(onChange).toHaveBeenCalledWith('choose');
  });
});
