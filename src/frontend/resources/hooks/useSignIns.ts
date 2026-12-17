// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Sign-in history, shared by the profile page (the caller's own) and the security module (an
// administrator reading one user's). It lives in @resources because both modules need it.

import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { api, type PaginatedData } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';

export type SignInView = {
  id: string;
  createdAt: string;
  ipAddress: string;
  browser: string;
  userAgent: string;
  succeeded: boolean;
  reason?: string;
};

export const SIGN_IN_PAGE_SIZE = 25;

/** `null` reads the caller's own history; a user id reads that user's (needs users.view). */
export function useSignIns(userId: string | null, page: number) {
  return useQuery({
    queryKey: userId ? ['user-sign-ins', userId, page] : ['my-sign-ins', page],
    queryFn: () => {
      const path = userId ? `/users/${encodeURIComponent(userId)}/sign-ins` : '/auth/sign-ins';
      return api
        .get<PaginatedData<SignInView>>(`${path}?page=${page}&per_page=${SIGN_IN_PAGE_SIZE}`)
        .then(assertSuccess);
    },
    placeholderData: keepPreviousData,
  });
}
