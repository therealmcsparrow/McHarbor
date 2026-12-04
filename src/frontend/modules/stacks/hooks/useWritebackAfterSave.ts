// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { usePermission } from '@core/auth/usePermission';
import { PERM } from '@core/auth/permissionKeys';
import { useStackGitSource, useStackWriteback, type WritebackConflict } from './useStackGitSource';

/**
 * The commit half of saving a git-backed stack. The save itself stays the stacks
 * module's; this runs afterwards against the saved files, so a refused commit
 * never loses the edit — it only leaves Git behind until the conflict is settled.
 */
export function useWritebackAfterSave(stackName: string) {
  const { data: source } = useStackGitSource(stackName);
  const canWrite = usePermission(PERM.GITOPS_MANAGE);
  const writeback = useStackWriteback(stackName);
  const [message, setMessage] = useState('');
  const [conflict, setConflict] = useState<WritebackConflict | null>(null);

  const enabled = !!source && source.writeback !== 'off' && canWrite;

  const run = (onTopOf?: string) => {
    if (!enabled) return;
    writeback.mutate(
      { message, onTopOf },
      {
        onSuccess: (outcome) => {
          if (outcome.kind === 'conflict') {
            setConflict(outcome.conflict);
            return;
          }
          setConflict(null);
          setMessage('');
        },
      },
    );
  };

  return {
    enabled,
    source,
    message,
    setMessage,
    run,
    pending: writeback.isPending,
    conflict,
    clearConflict: () => setConflict(null),
  };
}

export type WritebackAfterSave = ReturnType<typeof useWritebackAfterSave>;
