// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { type Root } from 'react-dom/client';
import { guardedRoot } from './mountGuard';

type MountCtx = {
  value: Record<string, string>;
  onChange: (v: Record<string, string>) => void;
  t?: (key: string, vars?: Record<string, unknown>) => string;
};

let root: Root | null = null;
let currentCtx: MountCtx | null = null;

/**
 * Keeper keeps everything a source needs, server and keys alike, in the device configuration the
 * host stores as the credentials secret, so this form has no fields: it explains what to paste.
 */
function render() {
  if (!root || !currentCtx) return;
  const t = (key: string) => currentCtx?.t?.(key) ?? key;
  root.render(
    <div className="space-y-2 text-sm text-muted-foreground">
      <p>{t('help.credentials')}</p>
      <p>{t('help.reference')}</p>
    </div>,
  );
}

// Mounted into the host's secret-source dialog for provider type "keeper".
export function mount(
  el: HTMLElement,
  ctx: MountCtx,
): {
  cleanup: () => void;
  update: (patch: Partial<MountCtx>) => void;
} {
  root = guardedRoot(el);
  currentCtx = ctx;
  render();
  return {
    cleanup: () => {
      root?.unmount();
      root = null;
      currentCtx = null;
    },
    update: (patch) => {
      if (!currentCtx) return;
      currentCtx = { ...currentCtx, ...patch };
      render();
    },
  };
}

export default { mount };
