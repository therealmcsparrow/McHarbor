// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { hasPermission, useCurrentUserPermissions } from '@core/auth/usePermission';

/**
 * Returns the first key of an all-of list the caller lacks, or undefined when
 * they hold every one.
 *
 * `<Button permission>` is any-of, so an action that needs several keys passes
 * this result to it: the button then disables itself and its tooltip names the
 * exact key that is missing rather than the first one in the list.
 */
export function useFirstMissingPermission(required: readonly string[]): string | undefined {
  const { data } = useCurrentUserPermissions();
  return required.find((key) => !hasPermission(data, key));
}
