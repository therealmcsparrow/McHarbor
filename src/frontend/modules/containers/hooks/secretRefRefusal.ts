// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { ApiResponse } from '@core/api/client';

export const SECRET_REF_UNLINKED = 'err.container.secret_ref_unlinked';

function refusedVariable(data: unknown): string {
  return typeof data === 'object' && data !== null && 'variable' in data && typeof data.variable === 'string'
    ? data.variable
    : '';
}

/** The server names the refused variable in data; it becomes the error's detail so the toast shows it. */
export function withRefusedVariable<T>(res: ApiResponse<T>, detailFor: (variable: string) => string): ApiResponse<T> {
  if (res.success || res.code !== SECRET_REF_UNLINKED) return res;
  const variable = refusedVariable(res.data);
  return variable ? { ...res, detail: detailFor(variable) } : res;
}
