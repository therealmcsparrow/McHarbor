// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Frontend entry for storage-azure-blob. The host mounts this bundle into the
// storage_location config_form and setup_guide slots declared in plugin.yaml, as
// window.McharborPlugin_storage_azure_blob.mount(el, ctx).

import { type Root } from 'react-dom/client';
import { ConfigForm } from './ConfigForm';
import { SetupGuide } from './SetupGuide';
import { guardedRoot } from './mountGuard';

type MountCtx = {
  value: Record<string, string>;
  onChange: (v: Record<string, string>) => void;
  onError?: (field: string, msg: string | null) => void;
  kind?: 'config_form' | 'setup_guide';
  mode?: 'create' | 'edit';
  t?: (key: string, vars?: Record<string, unknown>) => string;
};

let root: Root | null = null;
let currentCtx: MountCtx | null = null;

function render() {
  if (!root || !currentCtx) return;
  const { kind, value, onChange, t } = currentCtx;
  root.render(
    kind === 'setup_guide' ? (
      <SetupGuide value={value} t={t} />
    ) : (
      <ConfigForm value={value} onChange={onChange} t={t} />
    ),
  );
}

// mount returns a handle so the host can push new values without remounting.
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

export { ConfigForm, SetupGuide };
export default { mount };
