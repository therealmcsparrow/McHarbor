// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { AppToaster } from '@resources/components/AppToaster';
import { createHostMutationCache } from '@resources/utils/hostMutationCache';
import { AuthProvider } from '@core/auth/AuthProvider';
import { PermissionsBridge } from '@core/auth/PermissionsBridge';
import { shouldRetryQuery } from '@core/api/queryRetry';
import { publishEnvironmentBridge } from '@core/plugins/environmentBridge';
import { publishToastBridge } from '@core/plugins/toastBridge';
import { ThemeProvider } from '@resources/hooks/useTheme';
import { TooltipProvider } from '@resources/components/ui/Tooltip';
import { initializeI18n } from '@core/i18n/i18n';
import { useMotionStore } from '@resources/stores/motion';
import { applyInitialTheme } from './src/themes';
import { captureInstallPrompt } from '@core/pwa/installPrompt';
import { registerServiceWorker } from '@core/pwa/register';
import App from './App';
import './app.css';

// Apply the motion preference before the first paint, so a user who has
// turned motion down never sees the one frame of animation that would
// otherwise land between hydration and the store rehydrating.
useMotionStore.getState().sync();

// Same reasoning for the theme: link the persisted theme's stylesheet and
// set `.dark` before React mounts, so the first paint is already the
// user's theme rather than a frame of the app.css defaults.
applyInitialTheme();

const queryClient = new QueryClient({
  mutationCache: createHostMutationCache(),
  defaultOptions: {
    queries: {
      staleTime: 10_000,
      retry: shouldRetryQuery,
      refetchOnWindowFocus: false,
    },
  },
});

await initializeI18n();

// Before the first render, so a plugin bundle mounted on the very first route
// already finds the selected environment rather than a private copy of the
// store. Unlike the permissions bridge this needs no query and no auth — the
// store is already hydrated from localStorage by the time this line runs.
publishEnvironmentBridge();
publishToastBridge();
captureInstallPrompt();
registerServiceWorker();

const rootElement = document.getElementById('root');

if (!rootElement) {
  throw new Error('root element not found');
}

createRoot(rootElement).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <ThemeProvider>
        <TooltipProvider delayDuration={200}>
          <AuthProvider>
            <PermissionsBridge />
            <App />
            <AppToaster />
          </AuthProvider>
        </TooltipProvider>
      </ThemeProvider>
    </QueryClientProvider>
  </StrictMode>,
);
