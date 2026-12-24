// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { type Root } from 'react-dom/client';
import { ConfigForm } from './ConfigForm';
import { SetupGuide } from './SetupGuide';
import { guardedRoot } from './mountGuard';

export type Translate = (key: string, vars?: Record<string, unknown>) => string;

type MountCtx = {
  value: Record<string, string>;
  onChange: (v: Record<string, string>) => void;
  onError?: (field: string, msg: string | null) => void;
  kind?: 'config_form' | 'setup_guide';
  t?: Translate;
};

// Mounted into the host's secret-source dialog for provider type "onepassword". The form and the guide
// are open side by side, so every mount keeps its own root.
export function mount(
  el: HTMLElement,
  ctx: MountCtx,
): {
  cleanup: () => void;
  update: (patch: Partial<MountCtx>) => void;
} {
  let current = ctx;
  const root: Root = guardedRoot(el);
  const render = () => {
    const { kind, value, onChange, onError, t = (key: string) => key } = current;
    root.render(
      kind === 'setup_guide' ? (
        <SetupGuide t={t} />
      ) : (
        <ConfigForm value={value} onChange={onChange} onError={onError} t={t} />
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

export { ConfigForm };
export default { mount };
