// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { createBrowserRouter, type RouteObject } from 'react-router';
import { AppLayout } from '@resources/layout/AppLayout';
import { AuthLayout } from '@resources/layout/AuthLayout';
import { MFAEnrollmentGuard } from '@core/auth/MFAEnrollmentGuard';
import { moduleRegistry } from '@core/module/registry';
import './router/modules';
import { routesFor } from './router/moduleRoutes';
import { ErrorPage } from './router/routeHelpers';

// Every route comes from a module declaration (`modules/*/module.ts`, `core/*/module.ts`); this file
// only decides the three mount points and the guards around them.
const routes: RouteObject[] = [
  ...routesFor(moduleRegistry, 'root'),
  {
    element: <AuthLayout />,
    errorElement: <ErrorPage />,
    children: routesFor(moduleRegistry, 'auth'),
  },
  {
    element: (
      <MFAEnrollmentGuard>
        <AppLayout />
      </MFAEnrollmentGuard>
    ),
    errorElement: <ErrorPage />,
    children: routesFor(moduleRegistry, 'app'),
  },
];

export const router = createBrowserRouter(routes);
