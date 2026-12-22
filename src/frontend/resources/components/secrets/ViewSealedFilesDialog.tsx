// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconFile } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@resources/components/ui/Dialog';
import { Spinner } from '@resources/components/ui/Spinner';
import { PERM } from '@core/auth/permissionKeys';
import { StepUpFields } from '@resources/components/secrets/StepUpFields';
import { useSealedFileContent, useSealedFiles } from '@resources/hooks/useSealedSecrets';
import { useStepUp } from '@resources/hooks/useSecrets';
import { formatBytes } from '@resources/utils/format';
import { isSudoRequired } from '@resources/utils/sealed';

type ViewSealedFilesDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  owner: string;
  environmentId?: string | null;
};

/**
 * Lists a sealed mount's files and shows one on request. Every view is audited server-side and
 * needs a step-up window, so a refusal for a missing window turns the dialog into the step-up form
 * and retries once it is granted. The content lives in state only and is wiped with the dialog.
 */
export function ViewSealedFilesDialog({
  open: isOpen,
  onOpenChange,
  owner,
  environmentId,
}: ViewSealedFilesDialogProps) {
  const { t } = useTranslation('secrets');
  const envId = environmentId ?? undefined;
  const files = useSealedFiles(owner, envId, isOpen);
  const content = useSealedFileContent(owner, envId);
  const stepUp = useStepUp();
  const [password, setPassword] = useState('');
  const [totpCode, setTotpCode] = useState('');
  const [shown, setShown] = useState<{ path: string; content: string } | null>(null);

  const needsStepUp = isSudoRequired(files.error) || isSudoRequired(content.error);

  const handleOpenChange = (next: boolean) => {
    if (!next) {
      setPassword('');
      setTotpCode('');
      setShown(null);
      content.reset();
      stepUp.reset();
    }
    onOpenChange(next);
  };

  const confirmStepUp = () => {
    stepUp.mutate(
      { password: password || undefined, totpCode: totpCode || undefined },
      {
        onSuccess: () => {
          setPassword('');
          setTotpCode('');
          content.reset();
          void files.refetch();
        },
      },
    );
  };

  const view = (path: string) => {
    content.mutate(path, { onSuccess: (data) => setShown({ path: data.path, content: data.content }) });
  };

  return (
    <Dialog open={isOpen} onOpenChange={handleOpenChange}>
      <DialogContent className="max-w-xl">
        <DialogHeader>
          <DialogTitle>{t('sealed.view.title')}</DialogTitle>
          <DialogDescription>{t('sealed.view.description')}</DialogDescription>
        </DialogHeader>

        {needsStepUp ? (
          <div className="space-y-3">
            <p className="text-sm text-muted-foreground">{t('sealed.view.stepUp')}</p>
            <StepUpFields password={password} totpCode={totpCode} onPassword={setPassword} onTotpCode={setTotpCode} />
            {stepUp.isError && (
              <p role="alert" className="text-xs break-words text-destructive">
                {stepUp.error.message}
              </p>
            )}
          </div>
        ) : files.isPending ? (
          <div className="flex justify-center py-6">
            <Spinner />
          </div>
        ) : files.isError ? (
          <p role="alert" className="text-sm break-words text-destructive">
            {files.error.message}
          </p>
        ) : files.data.length === 0 ? (
          <p className="text-sm text-muted-foreground">{t('sealed.view.empty')}</p>
        ) : (
          <ul className="max-h-60 divide-y divide-border overflow-auto rounded-md border border-border">
            {files.data.map((f) => (
              <li key={f.name} className="flex items-center justify-between gap-3 px-3 py-2 text-sm">
                <span className="flex min-w-0 items-center gap-2">
                  <IconFile className="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
                  <span className="truncate font-mono">{f.name}</span>
                  <span className="shrink-0 text-xs text-muted-foreground">{formatBytes(f.size)}</span>
                </span>
                <Button
                  size="sm"
                  variant="outline"
                  permission={PERM.SECRETS_MOUNT_VIEW}
                  permissionEnvironmentId={envId}
                  disabled={content.isPending}
                  onClick={() => view(f.name)}
                >
                  {t('sealed.view.show')}
                </Button>
              </li>
            ))}
          </ul>
        )}

        {content.isError && !needsStepUp && (
          <p role="alert" className="text-sm break-words text-destructive">
            {content.error.message}
          </p>
        )}
        {shown && !needsStepUp && (
          <div className="space-y-1">
            <p className="text-xs text-muted-foreground">{t('sealed.view.contentOf', { path: shown.path })}</p>
            <pre className="max-h-60 overflow-auto rounded-md border border-border bg-muted p-3 font-mono text-xs break-all whitespace-pre-wrap">
              {shown.content}
            </pre>
          </div>
        )}

        <DialogFooter>
          <Button variant="outline" onClick={() => handleOpenChange(false)}>
            {t('actions.close', { ns: 'common' })}
          </Button>
          {needsStepUp && (
            <Button disabled={(password === '' && totpCode === '') || stepUp.isPending} onClick={confirmStepUp}>
              {t('sealed.view.confirm')}
            </Button>
          )}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
