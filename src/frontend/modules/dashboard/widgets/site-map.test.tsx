// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter, Route, Routes } from 'react-router';
import { describe, expect, it, vi } from 'vitest';
import SiteMapWidget from '@widgets/site-map/SiteMapWidget';
import { MAP_HEIGHT, MAP_WIDTH, partitionSites, project, siteHealth } from '@widgets/site-map/siteMapModel';
import enBundle from '@widgets/site-map/i18n/en.json';
import type { EnvironmentListItem } from '@resources/hooks/useEnvironmentList';
import { i18n } from '../../../test/i18n';
import { renderWithProviders } from '../../../test/render';
import { BUILTIN_WIDGET_DEFINITIONS } from './catalog';

const { envs } = vi.hoisted(() => ({ envs: { current: [] as unknown[] } }));

vi.mock('@resources/hooks/useEnvironmentList', () => ({
  useEnvironmentList: () => ({ data: envs.current, isLoading: false, isError: false }),
}));

function env(over: Partial<EnvironmentListItem>): EnvironmentListItem {
  return {
    id: 'e1',
    name: 'ams-prod',
    connectionType: 'agent',
    agentStatus: 'connected',
    isActive: true,
    isDefault: false,
    dockerVersion: '27.0',
    ...over,
  } as EnvironmentListItem;
}

function renderWidget() {
  i18n.addResourceBundle('en', 'dashboard', enBundle, true, true);
  return renderWithProviders(
    <MemoryRouter>
      <Routes>
        <Route path="/" element={<SiteMapWidget colSpan={8} typeId="site-map" />} />
        <Route path="/environments/:id" element={<p>environment page</p>} />
      </Routes>
    </MemoryRouter>,
  );
}

describe('site-map widget', () => {
  it('is registered in the built-in catalog', () => {
    expect(BUILTIN_WIDGET_DEFINITIONS.some((d) => d.id === 'site-map')).toBe(true);
  });

  it('projects lat/lng equirectangularly onto the viewBox and clamps out-of-range input', () => {
    expect(project(0, 0)).toEqual({ x: MAP_WIDTH / 2, y: MAP_HEIGHT / 2 });
    expect(project(90, -180)).toEqual({ x: 0, y: 0 });
    expect(project(-90, 180)).toEqual({ x: MAP_WIDTH, y: MAP_HEIGHT });
    expect(project(500, 500)).toEqual({ x: MAP_WIDTH, y: 0 });
  });

  it('derives health from the connection like the sidebar badge', () => {
    expect(siteHealth(env({}))).toBe('online');
    expect(siteHealth(env({ agentStatus: 'disconnected' }))).toBe('offline');
    expect(siteHealth(env({ connectionType: 'socket', dockerVersion: null }))).toBe('offline');
    expect(siteHealth(env({ isActive: false }))).toBe('inactive');
  });

  it('splits placed from unplaced environments', () => {
    const { placed, unplaced } = partitionSites([
      env({ location: { latitude: 52, longitude: 5 } }),
      env({ id: 'e2', name: 'nowhere' }),
    ]);
    expect(placed.map((p) => p.id)).toEqual(['e1']);
    expect(unplaced.map((u) => u.name)).toEqual(['nowhere']);
  });

  it('renders placed environments with accessible labels and lists unplaced ones in the footer', () => {
    envs.current = [
      env({ location: { latitude: 52.37, longitude: 4.9, label: 'Amsterdam' } }),
      env({
        id: 'e2',
        name: 'down-site',
        agentStatus: 'disconnected',
        location: { latitude: -33.9, longitude: 151.2 },
      }),
      env({ id: 'e3', name: 'basement-nas' }),
    ];
    renderWidget();
    expect(screen.getByRole('link', { name: 'ams-prod (Amsterdam): Online' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'down-site: Offline' })).toBeInTheDocument();
    expect(screen.getAllByRole('link')).toHaveLength(2);
    const footer = screen.getByTestId('site-map-unplaced');
    expect(footer).toHaveTextContent('basement-nas');
    expect(footer).not.toHaveTextContent('ams-prod');
  });

  it('navigates to the environment when a dot is activated', async () => {
    envs.current = [env({ location: { latitude: 1, longitude: 1 } })];
    renderWidget();
    await userEvent.click(screen.getByRole('link', { name: 'ams-prod: Online' }));
    expect(await screen.findByText('environment page')).toBeInTheDocument();
  });
});
