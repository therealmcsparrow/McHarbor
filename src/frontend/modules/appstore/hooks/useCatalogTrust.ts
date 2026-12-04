// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useQuery } from '@tanstack/react-query';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';
import type { CatalogTrustStatus } from '../types/plugins';
import { PLUGIN_QUERY_KEY } from './pluginQueryKey';

/** Reads which plugin catalog sources this host refused, and why, from the host's own verification. */
export function useCatalogTrust() {
  return useQuery({
    queryKey: [PLUGIN_QUERY_KEY, 'catalog-trust'],
    queryFn: () => api.get<CatalogTrustStatus>('/appstore/plugins/catalog/trust').then(assertSuccess),
    staleTime: 30_000,
  });
}
