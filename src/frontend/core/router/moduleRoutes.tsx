// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { Navigate, type IndexRouteObject, type NonIndexRouteObject, type RouteObject } from 'react-router';
import { MFAEnrollmentGuard } from '@core/auth/MFAEnrollmentGuard';
import type { ModuleRegistry } from '@core/module/registry';
import type { LeafRouteDecl, ModuleRoute, RouteMount } from '@core/module/types';
import { ErrorPage, pageRoute } from './routeHelpers';

function leaf(decl: LeafRouteDecl): RouteObject {
  if ('redirect' in decl) {
    const element = <Navigate to={decl.redirect} replace />;
    if (decl.index) {
      const indexRoute: IndexRouteObject = { index: true, element };
      return indexRoute;
    }
    const pathRoute: NonIndexRouteObject = { path: decl.path, element };
    return pathRoute;
  }
  return pageRoute(decl.path, decl.page, decl.handle);
}

function toRoute(decl: ModuleRoute): RouteObject {
  if ('layout' in decl) {
    const Layout = decl.layout;
    return {
      path: decl.path,
      element:
        decl.guard === 'mfa' ? (
          <MFAEnrollmentGuard>
            <Layout />
          </MFAEnrollmentGuard>
        ) : (
          <Layout />
        ),
      children: decl.children.map(leaf),
    };
  }
  return leaf(decl);
}

/** routesFor turns one mount point's declarations into route objects; a root route gets its own error page. */
export function routesFor(registry: ModuleRegistry, mount: RouteMount): RouteObject[] {
  return registry.routes(mount).map((decl) => {
    const route = toRoute(decl);
    if (mount === 'root') route.errorElement = <ErrorPage />;
    return route;
  });
}
