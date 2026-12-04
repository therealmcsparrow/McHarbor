// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { IconGitCommit } from '@tabler/icons-react';
import { Input } from '@resources/components/ui/Input';
import type { WritebackAfterSave } from '../../hooks/useWritebackAfterSave';
import { GitConflictDialog } from './GitConflictDialog';

type GitCommitFieldProps = {
  stackName: string;
  writeback: WritebackAfterSave;
};

export function GitCommitField({ stackName, writeback }: GitCommitFieldProps) {
  const { t } = useTranslation('gitops');
  const id = useId();
  const { source } = writeback;
  if (!writeback.enabled || !source) return null;

  return (
    <div className="flex min-w-0 flex-col gap-1">
      <div className="flex items-center gap-2">
        <IconGitCommit className="h-4 w-4 shrink-0 text-muted-foreground" aria-hidden="true" />
        <label htmlFor={id} className="sr-only">
          {t('writeback.commitMessage')}
        </label>
        <Input
          id={id}
          value={writeback.message}
          onChange={(changeEvent) => writeback.setMessage(changeEvent.target.value)}
          placeholder={t('writeback.commitMessagePlaceholder', { stack: stackName })}
          maxLength={4000}
          className="h-8 w-72 text-xs"
        />
      </div>
      <p className="text-xs text-muted-foreground">
        {t(source.writeback === 'pull_request' ? 'writeback.commitHint.pull_request' : 'writeback.commitHint.branch', {
          branch: source.branch,
        })}
      </p>
    </div>
  );
}

type GitWritebackConflictProps = {
  writeback: WritebackAfterSave;
};

/** Mounted beside a save button, so a conflict raised by that save opens over the same tab. */
export function GitWritebackConflict({ writeback }: GitWritebackConflictProps) {
  return (
    <GitConflictDialog
      conflict={writeback.conflict}
      pending={writeback.pending}
      onClose={writeback.clearConflict}
      onCommitOnTop={(remoteCommit) => writeback.run(remoteCommit)}
    />
  );
}
