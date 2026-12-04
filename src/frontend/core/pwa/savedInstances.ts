// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { create } from 'zustand';
import { persist } from 'zustand/middleware';

export type SavedInstance = { id: string; name: string; url: string };

export type AddResult = 'added' | 'invalid' | 'duplicate';

/** Reduces input to an origin so a pasted page URL, a trailing slash or a path cannot create a second entry. */
export function normalizeInstanceUrl(raw: string): string | null {
  const text = raw.trim();
  if (!text) return null;
  try {
    const url = new URL(/^[a-z][a-z0-9+.-]*:\/\//i.test(text) ? text : `https://${text}`);
    if (url.protocol !== 'https:' && url.protocol !== 'http:') return null;
    if (url.username || url.password) return null;
    return url.origin;
  } catch {
    return null;
  }
}

type SavedInstancesState = {
  instances: SavedInstance[];
  add: (label: string, rawUrl: string) => AddResult;
  remove: (id: string) => void;
};

/** Only a label and an origin are kept, in this browser: no credentials, tokens or session data. */
export const useSavedInstances = create<SavedInstancesState>()(
  persist(
    (set, get) => ({
      instances: [],
      add: (label, rawUrl) => {
        const url = normalizeInstanceUrl(rawUrl);
        if (!url) return 'invalid';
        if (get().instances.some((i) => i.url === url)) return 'duplicate';
        const shown = label.trim() || new URL(url).host;
        set((s) => ({ instances: [...s.instances, { id: crypto.randomUUID(), name: shown, url }] }));
        return 'added';
      },
      remove: (id) => set((s) => ({ instances: s.instances.filter((i) => i.id !== id) })),
    }),
    { name: 'mcharbor-saved-instances', version: 1 },
  ),
);
