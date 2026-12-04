// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { lazy } from 'react';
import { defineModule } from '@core/module/defineModule';

const RootPage = lazy(() => import('./RootPage'));
const LoginPage = lazy(() => import('./LoginPage'));
const SetupPage = lazy(() => import('./SetupPage'));
const ForcePasswordChangePage = lazy(() => import('./ForcePasswordChangePage'));
const PasswordResetRequestPage = lazy(() => import('./PasswordResetRequestPage'));
const PasswordResetConsumePage = lazy(() => import('./PasswordResetConsumePage'));

const authHandle = { scroll: 'data' } as const;

/** The sign-in and first-run screens are core: they exist before any module may be reached. */
export const authModule = defineModule({
  id: 'core.auth',
  order: -10,
  routes: [
    { mount: 'root', path: '/', page: RootPage },
    { mount: 'auth', path: '/login', page: LoginPage, handle: authHandle },
    { mount: 'auth', path: '/setup', page: SetupPage, handle: authHandle },
    {
      mount: 'auth',
      path: '/force-password-change',
      page: ForcePasswordChangePage,
      handle: authHandle,
    },
    { mount: 'auth', path: '/reset-password', page: PasswordResetRequestPage, handle: authHandle },
    {
      mount: 'auth',
      path: '/reset-password/:token',
      page: PasswordResetConsumePage,
      handle: authHandle,
    },
  ],
});
