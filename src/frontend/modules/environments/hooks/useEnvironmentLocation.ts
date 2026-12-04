// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQueryClient } from '@tanstack/react-query';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';
import type { EnvironmentLocation } from '@resources/hooks/useEnvironmentList';

export type LocationInput = { latitude: number | null; longitude: number | null; label: string };

/** Mirrors the server's bounds so the form can block a save the API would refuse. */
export function parseCoordinate(raw: string, limit: number): number | null | 'invalid' {
  const trimmed = raw.trim();
  if (trimmed === '') return null;
  const value = Number(trimmed);
  if (!Number.isFinite(value) || value < -limit || value > limit) return 'invalid';
  return value;
}

/** Sets or clears an environment's site-map location; both coordinates null clears it. */
export function useSetEnvironmentLocation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ id, input }: { id: string; input: LocationInput }) =>
      api.put<EnvironmentLocation>(`/environments/${id}/location`, input).then(assertSuccess),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['environments'] });
    },
  });
}
