// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useSyncExternalStore } from 'react';

// The page mounts outside the host router, so the query string the search
// palette links with (?pod=<name>) arrives through mount/onNavigate instead.
let search = '';
const listeners = new Set<() => void>();

export function setNavSearch(next: string): void {
  if (next === search) return;
  search = next;
  listeners.forEach((l) => l());
}

function subscribe(l: () => void): () => void {
  listeners.add(l);
  return () => listeners.delete(l);
}

export function useNavParam(param: string): string {
  const current = useSyncExternalStore(subscribe, () => search);
  return new URLSearchParams(current).get(param) ?? '';
}
