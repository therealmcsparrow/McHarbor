// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import type { ReactElement } from 'react';
import { TooltipProvider } from '@resources/components/ui/Tooltip';
import { createHostMutationCache } from '@resources/utils/hostMutationCache';
import { server } from '../../../../test/server';
import type { EncryptionStatus } from '../hooks/useEncryption';

/** Renders under the host's real mutation cache, so a failure that would toast in the app toasts here too. */
export function renderWithHostToasts(ui: ReactElement) {
  const client = new QueryClient({
    mutationCache: createHostMutationCache(),
    defaultOptions: { queries: { retry: false, gcTime: 0 }, mutations: { retry: false } },
  });
  return render(
    <QueryClientProvider client={client}>
      <TooltipProvider>{ui}</TooltipProvider>
    </QueryClientProvider>,
  );
}

export const ringStatus: EncryptionStatus = {
  ringLoaded: true,
  pendingSwitch: false,
  activeKid: 'kid-active-0001',
  keys: [
    { kid: 'kid-active-0001', kind: 'data', state: 'active', createdAt: '2026-12-01T10:00:00Z' },
    { kid: 'kid-old-0002', kind: 'data', state: 'retired', createdAt: '2026-06-01T10:00:00Z' },
    { kid: 'kid-hmac-0003', kind: 'hmac', state: 'active', createdAt: '2026-06-01T10:00:00Z' },
  ],
  masterSource: 'env',
  runActive: false,
  failedCount: 0,
  pluginUnconverted: 0,
  legacyFingerprints: {},
  previousMaster: { configured: false, needed: false, reasons: [], reencryptAvailable: false },
  canRotate: true,
  canReencrypt: true,
};

export const pendingStatus: EncryptionStatus = {
  ...ringStatus,
  ringLoaded: false,
  pendingSwitch: true,
  ringReason: 'pending_switch',
  activeKid: undefined,
  keys: [],
  canRotate: false,
  canReencrypt: false,
};

export function serveStatus(body: EncryptionStatus | Record<string, unknown>) {
  server.use(http.get('*/api/encryption/status', () => HttpResponse.json({ success: true, data: body })));
}
