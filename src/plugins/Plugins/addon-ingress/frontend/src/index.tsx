// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { type Root } from 'react-dom/client';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { I18nextProvider } from 'react-i18next';
import type { ComponentProps } from 'react';
import { TooltipProvider } from '@resources/components/ui/Tooltip';
import { createPluginMutationCache } from '@resources/utils/pluginMutationCache';
import { guardedRoot } from './mountGuard';
import IngressPage from './pages/IngressPage';

// The bundle carries its own react-i18next, so it binds to the host's live
// i18next instance to get this plugin's namespace, `common` and language switches.
type HostI18n = ComponentProps<typeof I18nextProvider>['i18n'];

function hostI18n(): HostI18n | null {
  return (window as Window & { McharborHost?: { i18n?: HostI18n } }).McharborHost?.i18n ?? null;
}

let root: Root | null = null;
let queryClient: QueryClient | null = null;

export function mount(el: HTMLElement) {
  queryClient = new QueryClient({
    mutationCache: createPluginMutationCache('ingress'),
    defaultOptions: { queries: { refetchOnWindowFocus: false, retry: 1 } },
  });
  const tree = (
    <QueryClientProvider client={queryClient}>
      <TooltipProvider delayDuration={200}>
        <IngressPage />
      </TooltipProvider>
    </QueryClientProvider>
  );
  const i18n = hostI18n();
  root = guardedRoot(el);
  root.render(i18n ? <I18nextProvider i18n={i18n}>{tree}</I18nextProvider> : tree);
}

// A single page: in-plugin navigation has nothing to re-render.
export function onNavigate() {}

export function unmount() {
  root?.unmount();
  queryClient?.clear();
  root = null;
  queryClient = null;
}

export default { mount, unmount, onNavigate };
