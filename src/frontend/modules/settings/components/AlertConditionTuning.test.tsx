// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { AlertCondition } from '@resources/hooks/useAlertConditions';
import { renderWithProviders } from '../../../test/render';
import { AlertConditionTuning } from './AlertConditionTuning';

function updatesWaiting(overrides: Partial<AlertCondition> = {}): AlertCondition {
  return {
    key: 'updates_waiting',
    displayName: 'Updates waiting',
    kind: 'event',
    operators: [],
    supportsFor: false,
    targetKind: 'none',
    i18nKey: 'alerts.condition.platform.updates_waiting',
    fields: [
      {
        key: 'min_hours',
        type: 'string',
        label: 'declared label',
        help: 'declared help',
      },
    ],
    ...overrides,
  };
}

function renderTuning(activeCondition: AlertCondition) {
  return renderWithProviders(
    <AlertConditionTuning
      activeCondition={activeCondition}
      condition={{ params: {} }}
      target=""
      onConditionChange={vi.fn()}
      onTargetChange={vi.fn()}
    />,
  );
}

describe('Alert condition tuning field text', () => {
  it('shows a built-in condition field label and help from the bundle, not the declared English', () => {
    renderTuning(updatesWaiting());
    expect(screen.getByText('Waiting for at least (hours)')).toBeInTheDocument();
    expect(screen.getByText(/Only alert once an update has waited this many hours/)).toBeInTheDocument();
    expect(screen.queryByText('declared label')).not.toBeInTheDocument();
  });

  it('never shows the raw key when a built-in condition has no bundle entry', () => {
    renderTuning(updatesWaiting({ i18nKey: 'alerts.condition.platform.no_such_condition' }));
    expect(screen.getByText('declared label')).toBeInTheDocument();
    expect(screen.getByText('declared help')).toBeInTheDocument();
    expect(screen.queryByText(/no_such_condition/)).not.toBeInTheDocument();
  });

  it('shows a plugin condition field exactly as the plugin declared it', () => {
    renderTuning(updatesWaiting({ i18nKey: undefined }));
    expect(screen.getByText('declared label')).toBeInTheDocument();
    expect(screen.getByText('declared help')).toBeInTheDocument();
  });
});
