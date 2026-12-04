// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import type { ContainerInfo } from '@core/types/docker';
import { Button } from '@resources/components/ui/Button';
import { CodeEditor } from '@resources/components/CodeEditor';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@resources/components/ui/Dialog';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { Spinner } from '@resources/components/ui/Spinner';
import { useAdoptAsStack, useComposePreview } from '../hooks/useComposeConvert';
import { AdoptStackDialog } from './AdoptStackDialog';
import { ComposeConvertNotes } from './ComposeConvertNotes';

type ConvertToComposeDialogProps = {
  containers: ContainerInfo[];
  open: boolean;
  onOpenChange: (open: boolean) => void;
};

// Same pattern as stackNamePattern in backend modules/composeconvert/handler.go.
const STACK_NAME = /^[a-z0-9][a-z0-9_-]{0,62}$/;

function suggestName(containers: ContainerInfo[]): string {
  const first = containers[0]?.Names?.[0]?.replace(/^\//, '') ?? '';
  return first
    .toLowerCase()
    .replace(/[^a-z0-9_-]+/g, '-')
    .replace(/^[-_]+/, '');
}

export function ConvertToComposeDialog({ containers, open: isOpen, onOpenChange }: ConvertToComposeDialogProps) {
  const { t } = useTranslation('containers');
  const ids = useMemo(() => containers.map((c) => c.Id), [containers]);
  const preview = useComposePreview(ids, isOpen);
  const save = useAdoptAsStack();
  const [stackName, setStackName] = useState('');
  const [adoptOpen, setAdoptOpen] = useState(false);
  const idsKey = ids.join('|');
  const [appliedKey, setAppliedKey] = useState('');
  if (isOpen && appliedKey !== idsKey) {
    setAppliedKey(idsKey);
    setStackName(suggestName(containers));
  }

  const validName = STACK_NAME.test(stackName);
  const data = preview.data;

  return (
    <>
      <Dialog open={isOpen} onOpenChange={onOpenChange}>
        <DialogContent className="max-w-3xl">
          <DialogHeader>
            <DialogTitle>{t('composeConvert.title')}</DialogTitle>
            <DialogDescription>{t('composeConvert.description', { count: containers.length })}</DialogDescription>
          </DialogHeader>

          <div className="max-h-[60vh] space-y-4 overflow-y-auto px-4 py-3">
            {preview.isPending && (
              <div className="flex items-center gap-2 text-sm text-muted-foreground">
                <Spinner decorative />
                {t('composeConvert.loading')}
              </div>
            )}
            {preview.isError && (
              <ErrorState variant="inline" error={preview.error} onRetry={() => void preview.refetch()} />
            )}
            {data && (
              <>
                <section className="space-y-1.5">
                  <h3 className="text-sm font-medium">{t('composeConvert.yamlLabel')}</h3>
                  <CodeEditor value={data.yaml} readOnly minHeight="240px" />
                  {data.variableNames.length > 0 && (
                    <p className="text-xs text-muted-foreground">
                      {t('composeConvert.variables', { names: data.variableNames.join(', ') })}
                    </p>
                  )}
                </section>
                <section className="space-y-1.5">
                  <h3 className="text-sm font-medium">{t('composeConvert.notesTitle')}</h3>
                  <ComposeConvertNotes notes={data.notes} />
                </section>
                <section className="space-y-1.5">
                  <Label htmlFor="compose-convert-stack-name">{t('composeConvert.stackName')}</Label>
                  <Input
                    id="compose-convert-stack-name"
                    value={stackName}
                    onChange={(e) => setStackName(e.target.value)}
                    aria-invalid={stackName !== '' && !validName}
                  />
                  <p className="text-xs text-muted-foreground">{t('composeConvert.stackNameHint')}</p>
                </section>
              </>
            )}
          </div>

          <DialogFooter>
            <Button variant="outline" onClick={() => onOpenChange(false)}>
              {t('actions.cancel', { ns: 'common' })}
            </Button>
            <Button
              variant="outline"
              permission={PERM.STACKS_MANAGE}
              disabled={!data || !validName || save.isPending}
              // dryRun saves the stack and its compose file but leaves the
              // containers running as they are; only Adopt recreates them.
              onClick={() =>
                save.mutate({ containerIds: ids, stackName, dryRun: true }, { onSuccess: () => onOpenChange(false) })
              }
            >
              {t('composeConvert.saveOnly')}
            </Button>
            <Button disabled={!data || !validName} onClick={() => setAdoptOpen(true)}>
              {t('composeConvert.adopt.open')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <AdoptStackDialog
        containerIds={ids}
        stackName={stackName}
        open={adoptOpen}
        onOpenChange={setAdoptOpen}
        onSuccess={() => onOpenChange(false)}
      />
    </>
  );
}
