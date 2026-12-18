// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { MutationCache } from '@tanstack/react-query';

import { isApprovalRequired, type MutationMeta } from '@resources/utils/api-mutation';
import { appToast, toastError } from '@resources/utils/toast';

/** The host's default mutation toasts: `meta.success` on success, the operation plus the server's message on failure. */
export function createHostMutationCache(): MutationCache {
  return new MutationCache({
    onSuccess: (data, variables, _context, mutation) => {
      const meta = mutation.options.meta as MutationMeta | undefined;
      if (meta?.success) {
        const msg = typeof meta.success === 'function' ? meta.success(data, variables) : meta.success;
        if (msg) appToast.success(msg);
      }
    },
    onError: (error, _variables, _context, mutation) => {
      if (isApprovalRequired(error)) {
        appToast.info(error.message);
        return;
      }
      const meta = mutation.options.meta as MutationMeta | undefined;
      if (meta?.inlineError) return;
      // meta.error names the operation; the server's own message and cause are
      // always shown under it, never replaced by it.
      const operation = typeof meta?.error === 'function' ? meta.error(error) : meta?.error;
      toastError(error, operation || undefined);
    },
  });
}
