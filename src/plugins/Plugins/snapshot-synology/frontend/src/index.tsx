// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// UMD entry for snapshot-synology. PluginFormOutlet calls mount(el, ctx) once per slot, with
// ctx.kind naming the view, and pushes later values through update().

import { type Root } from 'react-dom/client';
import { ConfigForm } from './ConfigForm';
import { SetupGuide } from './SetupGuide';
import { guardedRoot } from './mountGuard';

export type Translate = (key: string, vars?: Record<string, unknown>) => string;

export type MountCtx = {
  value: Record<string, string>;
  onChange: (next: Record<string, string>) => void;
  kind?: 'config_form' | 'setup_guide';
  mode?: 'create' | 'edit';
  t?: Translate;
};

export type MountHandle = {
  cleanup: () => void;
  update: (patch: Partial<MountCtx>) => void;
};

// The form and the guide are mounted side by side, so every mount keeps its own root.
export function mount(el: HTMLElement, ctx: MountCtx): MountHandle {
  let current = ctx;
  const root: Root = guardedRoot(el);
  const render = () => {
    const { kind, value, onChange, mode } = current;
    const t: Translate = current.t ?? ((key) => key);
    root.render(
      kind === 'setup_guide' ? (
        <SetupGuide t={t} />
      ) : (
        <ConfigForm value={value} onChange={onChange} editing={mode === 'edit'} t={t} />
      ),
    );
  };
  render();
  return {
    cleanup: () => root.unmount(),
    update: (patch) => {
      current = { ...current, ...patch };
      render();
    },
  };
}

export default { mount };
