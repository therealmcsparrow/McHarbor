// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router';
import { describe, expect, it, vi } from 'vitest';
import MyAppsWidget, { appTone } from '@widgets/my-apps/MyAppsWidget';
import type { ContainerInfo } from '@core/types/docker';
import enBundle from '@widgets/my-apps/i18n/en.json';
import { i18n } from '../../../test/i18n';
import { renderWithProviders } from '../../../test/render';
import { BUILTIN_WIDGET_DEFINITIONS } from './catalog';

const { containers } = vi.hoisted(() => ({ containers: { current: [] as unknown[] } }));

vi.mock('@resources/hooks/useContainers', () => ({
  useContainers: () => ({ data: containers.current, isLoading: false }),
}));

function container(over: Partial<ContainerInfo>): ContainerInfo {
  return {
    Id: 'id1',
    Names: ['/grafana'],
    Image: 'grafana/grafana',
    State: 'running',
    Status: 'Up 2 hours (healthy)',
    Labels: {},
    ...over,
  } as ContainerInfo;
}

function renderWidget() {
  i18n.addResourceBundle('en', 'dashboard', enBundle, true, true);
  return renderWithProviders(
    <MemoryRouter>
      <MyAppsWidget colSpan={6} typeId="my-apps" />
    </MemoryRouter>,
  );
}

describe('my-apps widget', () => {
  it('is registered in the built-in catalog', () => {
    expect(BUILTIN_WIDGET_DEFINITIONS.some((d) => d.id === 'my-apps')).toBe(true);
  });

  it('shows only containers that declare a safe link, as new-tab anchors', async () => {
    containers.current = [
      container({ Labels: { 'mcharbor.url': 'https://g.example.com' } }),
      container({ Id: 'id2', Names: ['/evil'], Labels: { 'mcharbor.url': 'javascript:alert(1)' } }),
      container({ Id: 'id3', Names: ['/plain'] }),
    ];
    renderWidget();
    const link = await screen.findByRole('link', { name: 'Open g.example.com (running)' });
    expect(link).toHaveAttribute('href', 'https://g.example.com/');
    expect(link).toHaveAttribute('rel', 'noopener noreferrer');
    expect(screen.getAllByRole('link')).toHaveLength(1);
  });

  it('maps health and state to the dot tone', () => {
    expect(appTone({ state: 'running', status: 'Up 1h (unhealthy)' })).toBe('danger');
    expect(appTone({ state: 'running', status: 'Up 1h' })).toBe('success');
    expect(appTone({ state: 'exited', status: 'Exited (1)' })).toBe('danger');
  });
});
