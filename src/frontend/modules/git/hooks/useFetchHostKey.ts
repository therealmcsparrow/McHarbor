// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation } from '@tanstack/react-query';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';

/** Must stay in sync with `gitssh.OfferedKey` in core/gitssh/gitssh.go. */
export type OfferedHostKey = {
  algorithm: string;
  fingerprint: string;
  knownHostsLine: string;
};

export type FetchHostKeyResult = {
  url: string;
  keys: OfferedHostKey[];
};

// The route stores nothing: the operator confirms a fingerprint, and only the saved
// repository carries the pin.
export function useFetchHostKey(errorTitle: string) {
  return useMutation({
    mutationFn: (url: string) => api.post<FetchHostKeyResult>('/git/fetch-host-key', { url }).then(assertSuccess),
    meta: { error: errorTitle },
  });
}
