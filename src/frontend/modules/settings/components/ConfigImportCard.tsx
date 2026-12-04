// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconFileUpload, IconPlayerPlay } from '@tabler/icons-react';
import { PERM } from '@core/auth/permissionKeys';
import { Button } from '@resources/components/ui/Button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@resources/components/ui/Card';
import { FileUpload } from '@resources/components/ui/FileUpload';
import { Label } from '@resources/components/ui/Label';
import { StatusError } from '@resources/components/ui/StatusError';
import { Switch } from '@resources/components/ui/Switch';
import { toastError } from '@resources/utils/toast';
import {
  readBundle,
  usePlanConfig,
  type ConfigApplyRequest,
  type ConfigApplyResult,
  type ConfigBundle,
  type ConfigPlan,
} from '../hooks/useConfigSync';
import { ConfigApplyDialog } from './ConfigApplyDialog';
import { ConfigPlanTable } from './ConfigPlanTable';

export function ConfigImportCard() {
  const { t } = useTranslation('configsync');
  const planConfig = usePlanConfig();
  const [file, setFile] = useState<File | null>(null);
  const [prune, setPrune] = useState(false);
  const [planned, setPlanned] = useState<{ bundle: ConfigBundle; plan: ConfigPlan } | null>(null);
  const [applying, setApplying] = useState<ConfigApplyRequest | null>(null);
  const [lastResult, setLastResult] = useState<ConfigApplyResult | null>(null);

  const runPlan = async () => {
    if (!file) return;
    let bundle: ConfigBundle;
    try {
      bundle = await readBundle(file, prune);
    } catch (err) {
      toastError(err, t('import.planFailed'));
      return;
    }
    planConfig.mutate(bundle, { onSuccess: (plan) => setPlanned({ bundle, plan }) });
  };

  const plan = planned?.plan;
  const applicable = plan?.steps.filter((s) => ['create', 'change', 'delete'].includes(s.action)) ?? [];
  const allowedCount = applicable.filter((s) => s.allowed).length;
  const blocked = !plan || plan.summary.invalid > 0 || allowedCount === 0;

  const onApplied = (result: ConfigApplyResult) => {
    setLastResult(result);
    setPlanned(null);
  };
  const failure = lastResult?.results
    .filter((r) => r.status === 'failed')
    .map((r) => `${r.kind} ${r.name}: ${r.error ?? ''}`)
    .join('\n');

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('import.title')}</CardTitle>
        <CardDescription>{t('import.description')}</CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        <FileUpload
          accept=".yaml,.yml,.zip"
          label={t('import.file')}
          onChange={(files) => {
            setFile(files[0] ?? null);
            setPlanned(null);
            setLastResult(null);
          }}
        />
        <div className="flex items-start gap-3">
          <Switch
            id="config-sync-prune"
            checked={prune}
            onCheckedChange={(v) => {
              setPrune(v);
              // readBundle baked the old prune flag into the planned bundle, so Apply
              // would send that instead of what the switch now shows.
              setPlanned(null);
            }}
          />
          <div>
            <Label htmlFor="config-sync-prune">{t('import.prune')}</Label>
            <p className="text-xs text-muted-foreground">{t('import.pruneHint')}</p>
          </div>
        </div>
        <div className="flex flex-wrap gap-2">
          <Button
            variant="outline"
            permission={PERM.CONFIG_SYNC_VIEW}
            disabled={!file || planConfig.isPending}
            onClick={() => void runPlan()}
          >
            <IconFileUpload className="size-4" aria-hidden />
            {t('import.plan')}
          </Button>
          <Button
            permission={PERM.CONFIG_SYNC_MANAGE}
            disabled={blocked}
            onClick={() =>
              planned &&
              setApplying({
                ...planned.bundle,
                fingerprint: planned.plan.fingerprint,
                // The dialog names the widening steps before confirming, so confirming accepts them.
                acceptWidening: (planned.plan.summary.widening ?? 0) > 0,
              })
            }
          >
            <IconPlayerPlay className="size-4" aria-hidden />
            {t('import.apply')}
          </Button>
        </div>
        {lastResult && (
          <output className="flex items-center gap-2 text-sm text-foreground">
            {t('apply.result', {
              applied: lastResult.applied,
              skipped: lastResult.skipped,
              failed: lastResult.failed,
            })}
            <StatusError error={failure} />
          </output>
        )}
        {plan && plan.summary.invalid > 0 && <p className="text-sm text-destructive">{t('import.invalidBlocks')}</p>}
        {plan && plan.summary.invalid === 0 && applicable.length > 0 && allowedCount === 0 && (
          <p className="text-sm text-muted-foreground">{t('import.nothingAllowed')}</p>
        )}
        {plan && <ConfigPlanTable plan={plan} />}
        {plan && (
          <ConfigApplyDialog
            request={applying}
            summary={plan.summary}
            onOpenChange={(isOpen) => !isOpen && setApplying(null)}
            onSuccess={onApplied}
          />
        )}
      </CardContent>
    </Card>
  );
}
