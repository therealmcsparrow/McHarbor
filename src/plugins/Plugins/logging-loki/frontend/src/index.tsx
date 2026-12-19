// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { type Root } from 'react-dom/client';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { I18nextProvider } from 'react-i18next';
import type { ComponentProps } from 'react';
import { TooltipProvider } from '@resources/components/ui/Tooltip';
import { createPluginMutationCache } from '@resources/utils/pluginMutationCache';
import { guardedRoot } from './mountGuard';
import LokiPage from './pages/LokiPage';

// The bundle ships its own react-i18next, so it binds to the host's live i18next instance.
type HostI18n = ComponentProps<typeof I18nextProvider>['i18n'];

const hostI18n = (): HostI18n | null =>
  (window as Window & { McharborHost?: { i18n?: HostI18n } }).McharborHost?.i18n ?? null;

let root: Root | null = null;
let client: QueryClient | null = null;

export function mount(el: HTMLElement) {
  client = new QueryClient({
    mutationCache: createPluginMutationCache('loki'),
    defaultOptions: { queries: { refetchOnWindowFocus: false, retry: 1 } },
  });
  const page = (
    <QueryClientProvider client={client}>
      <TooltipProvider delayDuration={200}>
        <LokiPage />
      </TooltipProvider>
    </QueryClientProvider>
  );
  const i18n = hostI18n();
  root = guardedRoot(el);
  root.render(i18n ? <I18nextProvider i18n={i18n}>{page}</I18nextProvider> : page);
}

// One page: in-plugin navigation has nothing to re-render.
export function onNavigate() {}

export function unmount() {
  root?.unmount();
  client?.clear();
  root = null;
  client = null;
}

export default { mount, unmount, onNavigate };
