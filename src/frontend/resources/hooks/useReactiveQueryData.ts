// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useSyncExternalStore } from 'react';
import { type QueryKey, useQueryClient } from '@tanstack/react-query';

/**
 * Reads a cache entry nothing fetches, such as ['container-updates', env] and ['stack-updates', env],
 * which their checks fill with setQueryData; useQuery would want a queryFn to refetch them with.
 */
export function useReactiveQueryData<T>(queryKey: QueryKey) {
  const queryClient = useQueryClient();

  return useSyncExternalStore(
    (onStoreChange) => queryClient.getQueryCache().subscribe(() => onStoreChange()),
    () => queryClient.getQueryData<T>(queryKey),
    () => queryClient.getQueryData<T>(queryKey),
  );
}
