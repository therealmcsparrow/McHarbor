// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMemo } from 'react';
import { useAPIKeyGrantOptions, type APIKeyGrantOptions } from './useAPIKeys';
import { useEffectivePermissions, type EffectivePermissions } from './useAccessReview';

/** What a principal holds globally: the permission keys and whether it holds the wildcard. */
export type HeldPermissions = { permissions: ReadonlySet<string>; wildcard: boolean };

/**
 * heldPermissions reads the server's effective-permission answer for one user
 * at global scope. That answer is the one every permission gate uses, so it
 * already counts roles that come from groups and leaves out roles bound to a
 * single environment. Returns null when the answer is incomplete.
 */
export function heldPermissions(explained: EffectivePermissions | undefined): HeldPermissions | null {
  if (!explained || !Array.isArray(explained.permissions)) return null;
  return {
    permissions: new Set(explained.permissions.filter((p) => p.effective).map((p) => p.key)),
    wildcard: explained.wildcard === true,
  };
}

/**
 * restrictToPrincipal narrows the caller's grant options to what the service
 * principal itself holds. The server checks a principal's key against the
 * principal's permissions, so an option the principal lacks would only be
 * refused on submit.
 */
export function restrictToPrincipal(options: APIKeyGrantOptions, held: HeldPermissions): APIKeyGrantOptions {
  return {
    ...options,
    roles: options.roles.map((role) => ({
      ...role,
      grantable: role.grantable && (held.wildcard || role.permissions.every((p) => held.permissions.has(p))),
    })),
    permissions: held.wildcard ? options.permissions : options.permissions.filter((p) => held.permissions.has(p)),
    wildcard: options.wildcard && held.wildcard,
  };
}

/**
 * Grant options for a key minted for `principalId`: the caller's options
 * limited to what that principal holds. Without a principal id the caller's
 * own options come back unchanged.
 *
 * When the principal's permissions cannot be read (the admin lacks
 * `permissions.view`, or the request fails) the caller's own options come back
 * unfiltered and `unverified` is true: the server still checks the key against
 * the principal, so this only costs a refusal on submit, never a wider key.
 */
export function usePrincipalGrantOptions(enabled: boolean, principalId?: string) {
  const own = useAPIKeyGrantOptions(enabled);
  const lookup = !!principalId && enabled;
  const effective = useEffectivePermissions({
    userId: lookup ? principalId : '',
    environmentId: '',
    stack: '',
  });

  const held = useMemo(() => heldPermissions(effective.data), [effective.data]);
  const pending = lookup && effective.isLoading;
  const unverified = lookup && !pending && held === null;

  const data = useMemo(() => {
    if (!lookup || !own.data) return own.data;
    return held ? restrictToPrincipal(own.data, held) : own.data;
  }, [lookup, own.data, held]);

  return {
    data: pending ? undefined : data,
    isLoading: own.isLoading || pending,
    unverified,
  };
}
