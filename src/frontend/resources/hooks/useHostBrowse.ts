// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';

export type HostBrowseEntry = {
  name: string;
  /** A symbolic link that leads to a folder. */
  link?: boolean;
};

/** Mirrors `BrowseResult` in modules/dataroot/wire.go (and src/agent/dataroot_wire.go). */
export type HostBrowseResult = {
  path: string;
  /** Empty at "/". */
  parent: string;
  entries: HostBrowseEntry[];
  truncated: boolean;
  /** The agent runs in a container and sees its own filesystem plus its mounts, not the whole host. */
  containerView: boolean;
};

export const hostBrowseQueryKey = (envId: string, path: string) => ['data-root', envId, 'browse', path] as const;

/** Lists the sub-folders of `path` on the environment's host; an empty path opens the data root or "/". */
export function useHostBrowse(envId: string, path: string, enabled = true) {
  return useQuery({
    queryKey: hostBrowseQueryKey(envId, path),
    queryFn: () =>
      api.get<HostBrowseResult>(`/data-root/${envId}/browse`, path === '' ? undefined : { path }).then(assertSuccess),
    enabled: enabled && envId !== '',
    // The previous folder stays on screen while the next one loads, so the list does not flash empty.
    placeholderData: keepPreviousData,
    retry: false,
    staleTime: 15_000,
  });
}

/** The host path of a folder entry under `dir`. */
export function joinHostPath(dir: string, entry: string): string {
  return dir === '/' ? `/${entry}` : `${dir.replace(/\/+$/, '')}/${entry}`;
}
