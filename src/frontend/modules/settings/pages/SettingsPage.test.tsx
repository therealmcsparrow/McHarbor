// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router';
import { expect, it } from 'vitest';
import { renderWithProviders } from '../../../test/render';
import SettingsPage from './SettingsPage';

function Where() {
  const { pathname, search } = useLocation();
  return <output>{pathname + search}</output>;
}

it('forwards links to the old Security section', async () => {
  renderWithProviders(
    <MemoryRouter initialEntries={['/settings?tab=security']}>
      <Routes>
        <Route path="/settings" element={<SettingsPage />} />
        <Route path="/security" element={<Where />} />
      </Routes>
    </MemoryRouter>,
  );
  expect(await screen.findByText('/security?tab=encryption')).toBeInTheDocument();
});
