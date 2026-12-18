// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { CodeEditor, type CodeEditorProps } from '@resources/components/CodeEditor';
import { Button } from '@resources/components/ui/Button';
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@resources/components/ui/Dialog';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { Spinner } from '@resources/components/ui/Spinner';
import { useEnvironmentStore } from '@resources/stores/environment';
import { useSaveVolumeFile, useVolumeFileContent } from '../hooks/useVolumeFiles';
import { RunningContainersWarning } from './RunningContainersWarning';

type EditVolumeFileDialogProps = {
  volumeName: string;
  /** Path of the file to edit; null keeps the dialog closed. */
  path: string | null;
  runningContainers: string[];
  onOpenChange: (open: boolean) => void;
};

/** The editor only highlights these; everything else is edited as plain YAML-ish text. */
function languageFor(path: string): CodeEditorProps['language'] {
  if (/\.(m?js|cjs|json)$/i.test(path)) return 'javascript';
  if (/\.tsx?$/i.test(path)) return 'typescript';
  return 'yaml';
}

export function EditVolumeFileDialog({ volumeName, path, runningContainers, onOpenChange }: EditVolumeFileDialogProps) {
  const { t } = useTranslation('volumes');
  const fileName = path?.split('/').pop() ?? '';
  return (
    <Dialog open={path !== null} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-4xl">
        <DialogHeader>
          <DialogTitle>{t('files.editTitle', { name: fileName })}</DialogTitle>
        </DialogHeader>
        {path !== null && (
          <EditorBody
            key={path}
            volumeName={volumeName}
            path={path}
            runningContainers={runningContainers}
            onOpenChange={onOpenChange}
          />
        )}
      </DialogContent>
    </Dialog>
  );
}

function EditorBody({
  volumeName,
  path,
  runningContainers,
  onOpenChange,
}: EditVolumeFileDialogProps & { path: string }) {
  const { t } = useTranslation('volumes');
  const envId = useEnvironmentStore((s) => s.currentId);
  const file = useVolumeFileContent(volumeName, path);
  const save = useSaveVolumeFile(volumeName);
  const [draft, setDraft] = useState<string | null>(null);
  const value = draft ?? file.data?.content ?? '';

  if (file.isPending) {
    return (
      <div className="flex min-h-[12rem] items-center justify-center">
        <Spinner />
      </div>
    );
  }
  if (file.isError) {
    return (
      <ErrorState
        variant="inline"
        title={t('files.editLoadFailed')}
        error={file.error}
        onRetry={() => void file.refetch()}
      />
    );
  }

  return (
    <>
      <div className="space-y-3">
        <RunningContainersWarning names={runningContainers} />
        <CodeEditor value={value} onChange={setDraft} language={languageFor(path)} minHeight="360px" />
      </div>
      <DialogFooter>
        <Button variant="outline" onClick={() => onOpenChange(false)}>
          {t('actions.cancel', { ns: 'common' })}
        </Button>
        <Button
          permission={PERM.VOLUMES_WRITE}
          permissionEnvironmentId={envId || undefined}
          disabled={draft === null || save.isPending}
          onClick={() => save.mutate({ path, content: value }, { onSuccess: () => onOpenChange(false) })}
        >
          {save.isPending ? t('actions.saving', { ns: 'common' }) : t('actions.save', { ns: 'common' })}
        </Button>
      </DialogFooter>
    </>
  );
}
