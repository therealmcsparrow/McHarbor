// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// `handle.scroll` declares each route's scroll behaviour, read by AppLayout
// through `useMatches()`; see `resources/layout/PageShell.tsx` for the contract.
export type RouteHandle = {
  scroll: 'data' | 'page';
  padded?: boolean;
  sidebar?: boolean;
  onPhone?: boolean;
};

/** The four handle shapes routes use, so a module declares `SCROLL.data` rather than restating the object. */
export const SCROLL = {
  data: { scroll: 'data' },
  page: { scroll: 'page' },
  dataFlush: { scroll: 'data', padded: false },
  pageFlush: { scroll: 'page', padded: false },
} as const satisfies Record<string, RouteHandle>;
