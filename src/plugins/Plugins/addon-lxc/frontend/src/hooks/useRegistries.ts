// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useQuery } from '@tanstack/react-query';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';

/** A host registry row as the list route returns it: the password is never part of it. */
export type RegistryRow = {
  id: string;
  name: string;
  url: string;
};

/**
 * The host's stored registry logins, for the OCI pull picker. Disabled without
 * registry.view: the host route would refuse, and the picker names the key instead.
 */
export function useRegistries(enabled: boolean) {
  return useQuery({
    queryKey: ['lxc', 'registries'],
    enabled,
    queryFn: async () =>
      assertSuccess(await api.get<{ items: RegistryRow[] }>('/registries', { per_page: '1000' }))?.items ?? [],
  });
}
