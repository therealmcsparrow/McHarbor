// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useEffect } from 'react';
import { useSearchParams } from 'react-router';
import type { Secret } from '../types';

/** The query parameter another page (the leak scan) sets to open the rotation dialog of one secret. */
export const ROTATE_PARAM = 'rotate';

/**
 * The secret id a `?rotate=` link asks for, or null. The vault lists system secrets while one is
 * pending, so a leak of an adopted system credential still opens its dialog.
 */
export function useRotateWanted(): string | null {
  const [params] = useSearchParams();
  return params.get(ROTATE_PARAM);
}

/**
 * Opens the rotation dialog for `?rotate=<secret id>` once the list holding that secret has
 * loaded, then drops the parameter so a reload or back does not open it again. A secret the
 * reader cannot see is simply not in the list, and nothing opens.
 */
export function useRotateDeepLink(secrets: Secret[], openRotate: (secret: Secret) => void) {
  const [params, setParams] = useSearchParams();
  const wanted = params.get(ROTATE_PARAM);
  useEffect(() => {
    if (!wanted) return;
    const target = secrets.find((s) => s.id === wanted);
    if (!target) return;
    openRotate(target);
    setParams(
      (current) => {
        const next = new URLSearchParams(current);
        next.delete(ROTATE_PARAM);
        return next;
      },
      { replace: true },
    );
  }, [wanted, secrets, openRotate, setParams]);
}
