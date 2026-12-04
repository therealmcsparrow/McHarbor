// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { EnvironmentListItem } from '@resources/hooks/useEnvironmentList';
import { WORLD_OUTLINE } from './worldOutline';

export const MAP_WIDTH = 360;
export const MAP_HEIGHT = 180;

export type SiteHealth = 'online' | 'offline' | 'inactive';

export type SitePoint = { id: string; name: string; label: string; x: number; y: number; health: SiteHealth };

/** Equirectangular projection onto the 360x180 viewBox; out-of-range input is clamped. */
export function project(latitude: number, longitude: number): { x: number; y: number } {
  const lat = Math.min(90, Math.max(-90, latitude));
  const lng = Math.min(180, Math.max(-180, longitude));
  return { x: lng + 180, y: 90 - lat };
}

/** Same rule as the sidebar badge: an agent is online when connected, other types when they report a Docker version. */
export function siteHealth(env: EnvironmentListItem): SiteHealth {
  if (!env.isActive) return 'inactive';
  const connected = env.connectionType === 'agent' ? env.agentStatus === 'connected' : Boolean(env.dockerVersion);
  return connected ? 'online' : 'offline';
}

/** Splits environments into those with a location (projected) and those without. */
export function partitionSites(envs: EnvironmentListItem[]): { placed: SitePoint[]; unplaced: EnvironmentListItem[] } {
  const placed: SitePoint[] = [];
  const unplaced: EnvironmentListItem[] = [];
  for (const env of envs) {
    if (!env.location) {
      unplaced.push(env);
      continue;
    }
    const { x, y } = project(env.location.latitude, env.location.longitude);
    placed.push({ id: env.id, name: env.name, label: env.location.label ?? '', x, y, health: siteHealth(env) });
  }
  return { placed, unplaced };
}

/** SVG path data for the world outline, one closed subpath per ring. */
export const WORLD_PATH: string = WORLD_OUTLINE.map(
  (ring) =>
    ring
      .map(([lng, lat], i) => {
        const { x, y } = project(lat, lng);
        return `${i === 0 ? 'M' : 'L'}${x} ${y}`;
      })
      .join('') + 'Z',
).join('');
