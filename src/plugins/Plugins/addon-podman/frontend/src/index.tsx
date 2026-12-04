// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { type Root } from 'react-dom/client';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { I18nextProvider } from 'react-i18next';
import type { ComponentProps } from 'react';
import { TooltipProvider } from '@resources/components/ui/Tooltip';
import { createPluginMutationCache } from '@resources/utils/pluginMutationCache';
import { guardedRoot } from './mountGuard';
import { setNavSearch } from './nav';
import PodmanPage from './pages/PodmanPage';

// The bundle carries its own react-i18next, so it binds to the host's live
// i18next instance to get this plugin's namespace, `common` and language switches.
type HostI18n = ComponentProps<typeof I18nextProvider>['i18n'];
type NavContext = { search?: string };

function hostI18n(): HostI18n | null {
  return (window as Window & { McharborHost?: { i18n?: HostI18n } }).McharborHost?.i18n ?? null;
}

let root: Root | null = null;
let queryClient: QueryClient | null = null;

export function mount(el: HTMLElement, ctx?: NavContext) {
  setNavSearch(ctx?.search ?? '');
  queryClient = new QueryClient({
    mutationCache: createPluginMutationCache('podman'),
    defaultOptions: { queries: { refetchOnWindowFocus: false, retry: 1 } },
  });
  const tree = (
    <QueryClientProvider client={queryClient}>
      <TooltipProvider delayDuration={200}>
        <PodmanPage />
      </TooltipProvider>
    </QueryClientProvider>
  );
  const i18n = hostI18n();
  root = guardedRoot(el);
  root.render(i18n ? <I18nextProvider i18n={i18n}>{tree}</I18nextProvider> : tree);
}

export function onNavigate(ctx?: NavContext) {
  setNavSearch(ctx?.search ?? '');
}

export function unmount() {
  root?.unmount();
  queryClient?.clear();
  root = null;
  queryClient = null;
}

export default { mount, unmount, onNavigate };
