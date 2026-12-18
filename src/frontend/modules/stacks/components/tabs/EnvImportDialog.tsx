// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useRef, useState, type ChangeEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { IconUpload } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@resources/components/ui/Dialog';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { Textarea } from '@resources/components/ui/Textarea';
import {
  useEnvImportApply,
  useEnvImportPreview,
  type EnvImportMode,
  type EnvImportPreview,
  type EnvImportResult,
} from '@resources/hooks/useStacks';
import { PERM } from '@core/auth/permissionKeys';
import { EnvImportReview } from '@resources/components/env-import/EnvImportReview';
import { blocker, buildRequest, initialChoices, type VaultChoices } from '@resources/components/env-import/envImportDraft';

const MAX_TEXT_BYTES = 1 << 20;

type EnvImportDialogProps = {
  stackName: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
};

/** Paste or upload a .env, review what it changes, and import it, optionally into the vault. */
export function EnvImportDialog({ stackName, open: isOpen, onOpenChange }: EnvImportDialogProps) {
  const { t } = useTranslation('stacks');
  const fileInput = useRef<HTMLInputElement>(null);
  const preview = useEnvImportPreview(stackName);
  const apply = useEnvImportApply(stackName);

  const [text, setText] = useState('');
  const [fileName, setFileName] = useState('');
  const [reviewed, setReviewed] = useState<EnvImportPreview | null>(null);
  const [choices, setChoices] = useState<VaultChoices>({});
  const [mode, setMode] = useState<EnvImportMode>('merge');
  const [result, setResult] = useState<EnvImportResult | null>(null);
  const [confirmingReplace, setConfirmingReplace] = useState(false);

  const closeDialog = (next: boolean) => {
    onOpenChange(next);
    if (!next) {
      setText('');
      setFileName('');
      setReviewed(null);
      setChoices({});
      setMode('merge');
      setResult(null);
      preview.reset();
      apply.reset();
    }
  };

  const onFile = (evt: ChangeEvent<HTMLInputElement>) => {
    const file = evt.target.files?.[0];
    if (!file) return;
    void file.text().then((content) => {
      setText(content);
      setFileName(file.name);
    });
  };

  const runPreview = () => {
    preview.mutate(text, {
      onSuccess: (data) => {
        setReviewed(data);
        setChoices(initialChoices(data));
      },
    });
  };

  const request = reviewed ? buildRequest(text, mode, reviewed, choices) : null;
  const stopped = reviewed ? blocker(reviewed, choices) : null;
  const sendImport = () => {
    if (!request) return;
    if (mode === 'replace') {
      setConfirmingReplace(true);
      return;
    }
    apply.mutate(request, { onSuccess: setResult });
  };

  const tooLarge = new Blob([text]).size > MAX_TEXT_BYTES;

  return (
    <>
      <Dialog open={isOpen} onOpenChange={closeDialog}>
        <DialogContent className="max-w-4xl">
          <DialogHeader>
            <DialogTitle>{t('envImport.title')}</DialogTitle>
            <DialogDescription>{t('envImport.description', { name: stackName })}</DialogDescription>
          </DialogHeader>

          {result ? (
            <div className="space-y-2 text-sm">
              <p className="font-medium">{t('envImport.doneTitle')}</p>
              <p>{t('envImport.doneCounts', result)}</p>
              {result.vaulted.length > 0 && (
                <p>{t('envImport.doneVaulted', { names: result.vaulted.join(', ') })}</p>
              )}
              {result.linked.length > 0 && <p>{t('envImport.doneLinked', { names: result.linked.join(', ') })}</p>}
              <p className="text-muted-foreground">{t('envImport.doneNote')}</p>
            </div>
          ) : reviewed ? (
            <EnvImportReview
              preview={reviewed}
              choices={choices}
              onChoices={setChoices}
              mode={mode}
              onMode={setMode}
            />
          ) : (
            <div className="space-y-3">
              <Textarea
                aria-label={t('envImport.pasteLabel')}
                placeholder={t('envImport.pastePlaceholder')}
                className="min-h-[220px] font-mono text-xs"
                value={text}
                onChange={(evt) => {
                  setText(evt.target.value);
                  setFileName('');
                }}
              />
              <div className="flex items-center gap-3">
                <input
                  ref={fileInput}
                  type="file"
                  className="sr-only"
                  tabIndex={-1}
                  aria-label={t('envImport.chooseFile')}
                  onChange={onFile}
                />
                <Button variant="outline" size="sm" onClick={() => fileInput.current?.click()}>
                  <IconUpload className="mr-1 size-3.5" />
                  {t('envImport.chooseFile')}
                </Button>
                {fileName && <span className="text-xs text-muted-foreground">{t('envImport.fileLoaded', { name: fileName })}</span>}
                {tooLarge && <span className="text-xs text-destructive">{t('envImport.tooLarge')}</span>}
              </div>
            </div>
          )}

          <DialogFooter>
            {result ? (
              <Button onClick={() => closeDialog(false)}>{t('envImport.close')}</Button>
            ) : reviewed ? (
              <>
                <Button variant="outline" onClick={() => setReviewed(null)}>
                  {t('envImport.back')}
                </Button>
                <Button
                  permission={PERM.STACKS_MANAGE}
                  disabled={stopped !== null || apply.isPending}
                  onClick={sendImport}
                >
                  {apply.isPending ? t('envImport.applying') : t('envImport.apply')}
                </Button>
              </>
            ) : (
              <>
                <Button variant="outline" onClick={() => closeDialog(false)}>
                  {t('actions.cancel', { ns: 'common' })}
                </Button>
                <Button
                  permission={PERM.STACKS_MANAGE}
                  disabled={text.trim() === '' || tooLarge || preview.isPending}
                  onClick={runPreview}
                >
                  {preview.isPending ? t('envImport.previewing') : t('envImport.preview')}
                </Button>
              </>
            )}
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {reviewed && request && (
        <MutationConfirmDialog
          open={confirmingReplace}
          onOpenChange={setConfirmingReplace}
          title={t('envImport.confirmReplaceTitle')}
          description={t('envImport.confirmReplaceBody', { count: reviewed.removed.length })}
          confirmLabel={t('envImport.confirmReplaceConfirm')}
          permission={PERM.STACKS_MANAGE}
          mutation={apply}
          variables={request}
          onSuccess={setResult}
        >
          {reviewed.removed.length > 0 && (
            <p className="break-words font-mono text-xs text-muted-foreground">
              {t('envImport.confirmReplaceRemoved', { keys: reviewed.removed.join(', ') })}
            </p>
          )}
        </MutationConfirmDialog>
      )}
    </>
  );
}
