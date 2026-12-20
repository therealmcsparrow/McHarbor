// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import '@testing-library/jest-dom/vitest';
import { cleanup } from '@testing-library/react';
import { afterAll, afterEach, beforeAll } from 'vitest';
import { i18n, initTestI18n } from '../../../../frontend/test/i18n';
import { resetPermissions } from '../../../../frontend/test/permissions';
import { server } from '../../../../frontend/test/server';
import kubernetes from '../i18n/en/kubernetes.json';

// Mirrors the host's test/setup.ts: the shared dialogs read the common namespace and the
// destructive-dialog helpers answer requests through the host's msw server.
beforeAll(async () => {
  await initTestI18n();
  i18n.addResourceBundle('en', 'kubernetes', kubernetes, true, true);
  i18n.setDefaultNamespace('kubernetes');
  server.listen({ onUnhandledFrame: 'error' });
});

afterEach(() => {
  cleanup();
  server.resetHandlers();
  resetPermissions();
  localStorage.clear();
});

afterAll(() => {
  server.close();
});
