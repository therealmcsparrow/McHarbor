// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { Button } from '@resources/components/ui/Button';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@resources/components/ui/Dialog';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { Label } from '@resources/components/ui/Label';
import { Select } from '@resources/components/ui/Select';
import { Spinner } from '@resources/components/ui/Spinner';
import { StatusError } from '@resources/components/ui/StatusError';
import { Switch } from '@resources/components/ui/Switch';
import { formatDate } from '@resources/utils/format';
import type { ConfigApplyResult } from '../hooks/useConfigSync';
import {
  usePlanStackGitRestore,
  useStackGitBackupCommits,
  type StackGitBackupPlan,
  type StackGitRestorePreview,
  type StackGitRestoreRequest,
} from '../hooks/useStackGitBackup';
import { ConfigPlanTable } from './ConfigPlanTable';
import { StackGitRestoreDialog } from './StackGitRestoreDialog';

type StackGitRestoreFlowProps = {
  plan: StackGitBackupPlan | null;
  onClose: () => void;
};

/** StackGitRestoreFlow lists a plan's backup commits, previews restoring one, then hands the reviewed plan to the confirm dialog. */
export function StackGitRestoreFlow({ plan, onClose }: StackGitRestoreFlowProps) {
  const { t } = useTranslation('configsync');
  const commits = useStackGitBackupCommits(plan?.id ?? null);
  const planRestore = usePlanStackGitRestore();
  const [commit, setCommit] = useState('');
  const [prune, setPrune] = useState(false);
  const [preview, setPreview] = useState<StackGitRestorePreview | null>(null);
  const [applying, setApplying] = useState<StackGitRestoreRequest | null>(null);
  const [result, setResult] = useState<ConfigApplyResult | null>(null);

  const summary = preview?.plan.summary;
  const changes = summary ? summary.create + summary.change + summary.delete : 0;
  // Changing the commit or prune clears the preview, so Apply can only send the fingerprint
  // of a plan the operator actually reviewed for the current choice.
  const blocked = !preview || !summary || summary.invalid > 0 || changes === 0;
  const failure = result?.results
    .filter((r) => r.status === 'failed')
    .map((r) => `${r.name}: ${r.error ?? ''}`)
    .join('\n');

  const runPreview = () => {
    if (!plan) return;
    setResult(null);
    planRestore.mutate({ planId: plan.id, commit, prune }, { onSuccess: setPreview });
  };

  return (
    <Dialog open={plan !== null} onOpenChange={(isOpen) => !isOpen && onClose()}>
      <DialogContent className="max-w-3xl">
        <DialogHeader>
          <DialogTitle>{t('stackGit.restore.title', { name: plan?.name ?? '' })}</DialogTitle>
          <DialogDescription>{t('stackGit.restore.description')}</DialogDescription>
        </DialogHeader>
        <DialogBody className="space-y-4">
          {commits.isPending && <Spinner />}
          {commits.isError && <ErrorState error={commits.error} onRetry={() => void commits.refetch()} />}
          {commits.data && commits.data.length === 0 && (
            <p className="text-sm text-muted-foreground">{t('stackGit.restore.noCommits')}</p>
          )}
          {commits.data && commits.data.length > 0 && (
            <div className="space-y-1.5">
              <Label>{t('stackGit.restore.commit')}</Label>
              <Select
                value={commit}
                onChange={(sha) => {
                  setCommit(sha);
                  setPreview(null);
                }}
                placeholder={t('stackGit.restore.commitPlaceholder')}
                options={commits.data.map((c) => ({
                  value: c.sha,
                  label: `${c.sha.slice(0, 8)}  ${formatDate(c.when)}  ${c.message}`,
                }))}
              />
            </div>
          )}
          <div className="flex items-start gap-3">
            <Switch
              id="stack-git-prune"
              checked={prune}
              onCheckedChange={(v) => {
                setPrune(v);
                setPreview(null);
              }}
            />
            <div>
              <Label htmlFor="stack-git-prune">{t('stackGit.restore.prune')}</Label>
              <p className="text-xs text-muted-foreground">{t('stackGit.restore.pruneHint')}</p>
            </div>
          </div>
          <div className="flex flex-wrap gap-2">
            <Button
              variant="outline"
              permission={PERM.RESTORE_VIEW}
              permissionEnvironmentId={plan?.environmentId}
              disabled={commit === '' || planRestore.isPending}
              onClick={runPreview}
            >
              {t('stackGit.restore.preview')}
            </Button>
            <Button
              variant="destructive"
              permission={PERM.RESTORE_RUN}
              permissionEnvironmentId={plan?.environmentId}
              disabled={blocked}
              onClick={() =>
                preview &&
                plan &&
                setApplying({
                  planId: plan.id,
                  commit: preview.commit,
                  prune,
                  fingerprint: preview.plan.fingerprint,
                })
              }
            >
              {t('stackGit.restore.apply')}
            </Button>
          </div>
          {summary && summary.invalid > 0 && (
            <p className="text-sm text-destructive">{t('stackGit.restore.invalidBlocks')}</p>
          )}
          {summary && summary.invalid === 0 && changes === 0 && (
            <p className="text-sm text-muted-foreground">{t('stackGit.restore.nothingToRestore')}</p>
          )}
          {result && (
            <output className="flex items-center gap-2 text-sm text-foreground">
              {t('apply.result', {
                applied: result.applied,
                skipped: result.skipped,
                failed: result.failed,
              })}
              <StatusError error={failure} />
            </output>
          )}
          {preview && <ConfigPlanTable plan={preview.plan} />}
        </DialogBody>
        {summary && (
          <StackGitRestoreDialog
            request={applying}
            summary={summary}
            environmentId={plan?.environmentId}
            onOpenChange={(isOpen) => !isOpen && setApplying(null)}
            onSuccess={(r) => {
              setResult(r);
              setPreview(null);
            }}
          />
        )}
      </DialogContent>
    </Dialog>
  );
}
