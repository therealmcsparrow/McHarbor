// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { DrainReport } from '@resources/hooks/useMaintenance';
import { renderWithProviders } from '../../../test/render';
import { MaintenanceDrainReport } from './MaintenanceDrainReport';

const report: DrainReport = {
  ranAt: '2026-12-02T10:00:00Z',
  subjects: [
    {
      subjectType: 'guest',
      plugin: 'p-one',
      labelKey: '',
      labelNs: '',
      moved: [],
      failed: [{ id: 'n1', name: 'node', reason: 'The node could not be set back to active.' }],
    },
  ],
};

describe('MaintenanceDrainReport as a restore result', () => {
  it('names the restore and puts a failed restore behind the error icon', () => {
    renderWithProviders(<MaintenanceDrainReport report={report} restore />);
    expect(screen.getByText('Restore result')).toBeInTheDocument();
    expect(screen.getByText('1 could not be restored')).toBeInTheDocument();
    expect(screen.queryByText('The node could not be set back to active.')).not.toBeInTheDocument();
    expect(screen.getAllByRole('button')).toHaveLength(1);
  });

  it('keeps the drain wording for a drain report', () => {
    renderWithProviders(<MaintenanceDrainReport report={report} />);
    expect(screen.getByText('Drain result')).toBeInTheDocument();
    expect(screen.getByText('1 could not move')).toBeInTheDocument();
  });
});
