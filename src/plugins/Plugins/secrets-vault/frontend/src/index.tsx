// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { type Root } from 'react-dom/client';
import { ConfigForm } from './ConfigForm';
import { guardedRoot } from './mountGuard';

type MountCtx = {
  value: Record<string, string>;
  onChange: (v: Record<string, string>) => void;
  onError?: (field: string, msg: string | null) => void;
  t?: (key: string, vars?: Record<string, unknown>) => string;
};

let root: Root | null = null;
let currentCtx: MountCtx | null = null;

function render() {
  if (!root || !currentCtx) return;
  const { value, onChange, onError, t } = currentCtx;
  root.render(<ConfigForm value={value} onChange={onChange} onError={onError} t={t} />);
}

// The host's secret-source dialog mounts this into its config_form slot for provider type
// "vault"; update() pushes new values without remounting, so inputs keep focus.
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

export { ConfigForm };
export default { mount };
