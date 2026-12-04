// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { SummaryReason } from '../types';
import { DisconnectedWidget } from './DisconnectedWidget';

describe('DisconnectedWidget', () => {
  it('renders the matching title for a known reason', () => {
    render(<DisconnectedWidget reason="unreachable" />);
    expect(screen.getByText('Cluster unreachable')).toBeInTheDocument();
  });

  it('renders a generic fallback instead of throwing for a reason the bundle does not know', () => {
    render(<DisconnectedWidget reason={'from_a_newer_backend' as SummaryReason} />);
    expect(screen.getByText('Cluster state unavailable')).toBeInTheDocument();
  });
});
