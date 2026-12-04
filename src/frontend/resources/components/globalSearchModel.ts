// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { ContainerInfo, ContainerState, ImageInfo } from '@core/types/docker';
import type { SourcedLink } from '@resources/hooks/serviceLinkSources';
import type { NavItem } from '@core/contracts/navigation';
import { moduleRegistry, type ModuleRegistry } from '@core/module/registry';

// ── Navigation commands ─────────────────────────────────────────────

/** navCommands is read at render time: the registry is filled by the composition root at boot. */
export function navCommands(registry: ModuleRegistry = moduleRegistry): NavItem[] {
  return registry.commands();
}

// ── State dot colors ────────────────────────────────────────────────

export const CONTAINER_DOT: Record<ContainerState, string> = {
  running: 'bg-success',
  paused: 'bg-warning',
  restarting: 'bg-warning',
  created: 'bg-muted',
  exited: 'bg-danger',
  removing: 'bg-danger',
  dead: 'bg-danger',
};

export const DEFAULT_DOT = 'bg-muted';

export const STACK_DOT: Record<string, string> = {
  running: 'bg-success',
  partial: 'bg-warning',
  stopped: 'bg-danger',
};

// ── Types ───────────────────────────────────────────────────────────

export type StackSvc = {
  name: string;
  containerId?: string;
  status: string;
  image: string;
};
export type StackInfo = {
  id: string;
  name: string;
  status: string;
  services: StackSvc[];
  description?: string;
  type: 'managed' | 'discovered';
};

// ── Helpers ─────────────────────────────────────────────────────────

export function containerName(c: ContainerInfo): string {
  const itemName = c.Names?.[0] ?? c.Id.slice(0, 12);
  return itemName.startsWith('/') ? itemName.slice(1) : itemName;
}

export function imageLabel(img: ImageInfo): string {
  const firstTag = img.RepoTags?.[0];
  if (firstTag && firstTag !== '<none>:<none>') return firstTag;
  return img.Id.replace('sha256:', '').slice(0, 12);
}

/** One launcher row of the palette's Apps group. */
export type SearchApp = {
  envId: string;
  envName: string;
  containerId: string;
  containerName: string;
  state?: ContainerState;
  label: string;
  url: string;
};

/**
 * Appends the links plugins report to the label-derived apps. A row that names a container
 * borrows its environment and state; one that does not is listed without an environment tag.
 * A URL a label already advertises is never listed twice.
 */
export function withSourcedApps(
  apps: SearchApp[],
  containers: (ContainerInfo & { envId: string; envName: string })[],
  rows: SourcedLink[],
): SearchApp[] {
  const known = new Set(apps.map((a) => a.url));
  const extra: SearchApp[] = [];
  for (const row of rows) {
    if (known.has(row.url)) continue;
    known.add(row.url);
    const c = row.containerId
      ? containers.find((x) => x.Id === row.containerId && (!row.environmentId || x.envId === row.environmentId))
      : undefined;
    extra.push({
      envId: c?.envId ?? row.environmentId ?? '',
      envName: c?.envName ?? '',
      containerId: row.containerId ?? '',
      containerName: c ? containerName(c) : '',
      state: c?.State,
      label: row.name,
      url: row.url,
    });
  }
  return [...apps, ...extra];
}
