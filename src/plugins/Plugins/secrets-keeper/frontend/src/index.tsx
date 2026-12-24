// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { type Root } from 'react-dom/client';
import { SetupGuide } from './SetupGuide';
import { guardedRoot } from './mountGuard';

export type Translate = (key: string, vars?: Record<string, unknown>) => string;

type MountCtx = {
  value: Record<string, string>;
  onChange: (v: Record<string, string>) => void;
  kind?: 'config_form' | 'setup_guide';
  t?: Translate;
};

/**
 * Keeper keeps everything a source needs, server and keys alike, in the device configuration the
 * host stores as the credentials secret, so this form has no fields: it explains what to paste.
 */
function CredentialsHelp({ t }: { t: Translate }) {
  return (
    <div className="space-y-2 text-sm text-muted-foreground">
      <p>{t('help.credentials')}</p>
      <p>{t('help.reference')}</p>
    </div>
  );
}

// Mounted into the host's secret-source dialog for provider type "keeper". The form and the guide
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
    const { kind, t = (key: string) => key } = current;
    root.render(kind === 'setup_guide' ? <SetupGuide t={t} /> : <CredentialsHelp t={t} />);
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
