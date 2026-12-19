// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@resources/components/ui/Button';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@resources/components/ui/Dialog';
import { FormField } from '@resources/components/ui/FormField';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { MultiSelect } from '@resources/components/ui/MultiSelect';
import { NumberInput } from '@resources/components/ui/NumberInput';
import { Select } from '@resources/components/ui/Select';
import { Switch } from '@resources/components/ui/Switch';
import { ReadableScheduleField } from '@resources/components/ReadableScheduleField';
import { useEnvironmentList } from '@resources/hooks/useEnvironmentList';
import { PERM } from '@core/auth/permissionKeys';
import {
  DIGEST_SEVERITIES,
  digestInputOf,
  emptyDigestInput,
  useDigestChannels,
  useSaveScanDigest,
  type DigestSeverity,
  type ScanDigest,
  type ScanDigestInput,
} from '../hooks/useScanDigests';

type ScanDigestDialogProps = {
  open: boolean;
  digest: ScanDigest | null;
  onClose: () => void;
};

export function ScanDigestDialog({ open: isOpen, digest, onClose }: ScanDigestDialogProps) {
  return (
    <Dialog open={isOpen} onOpenChange={(next) => !next && onClose()}>
      {isOpen && <ScanDigestBody key={digest?.id ?? 'new'} digest={digest} onClose={onClose} />}
    </Dialog>
  );
}

type SwitchRowProps = { label: string; checked: boolean; onChange: (next: boolean) => void; hint?: string };

function SwitchRow({ label, checked, onChange, hint }: SwitchRowProps) {
  return (
    <div className="space-y-1">
      <Label className="flex items-center gap-3 font-normal">
        <Switch checked={checked} onCheckedChange={onChange} aria-label={label} />
        {label}
      </Label>
      {hint && <p className="pl-12 text-xs text-muted-foreground">{hint}</p>}
    </div>
  );
}

function ScanDigestBody({ digest, onClose }: { digest: ScanDigest | null; onClose: () => void }) {
  const { t } = useTranslation('security');
  const [draft, setDraft] = useState<ScanDigestInput>(() => (digest ? digestInputOf(digest) : emptyDigestInput()));
  const environments = useEnvironmentList();
  const channels = useDigestChannels();
  const save = useSaveScanDigest();

  const set = <K extends keyof ScanDigestInput>(key: K, value: ScanDigestInput[K]) =>
    setDraft((prev) => ({ ...prev, [key]: value }));

  const hasSection = draft.includeNew || draft.includeTotals || draft.includeTopImages;
  const problem =
    draft.name.trim() === ''
      ? t('scanDigests.problem.name')
      : draft.channels.length === 0
        ? t('scanDigests.problem.channel')
        : !hasSection
          ? t('scanDigests.problem.section')
          : null;

  const submit = () => save.mutate({ id: digest?.id ?? null, input: draft }, { onSuccess: onClose });

  return (
    <DialogContent className="max-w-2xl">
      <DialogHeader>
        <DialogTitle>{digest ? t('scanDigests.dialog.editTitle') : t('scanDigests.dialog.createTitle')}</DialogTitle>
        <DialogDescription>{t('scanDigests.dialog.description')}</DialogDescription>
      </DialogHeader>
      <DialogBody className="space-y-5">
        <FormField label={t('scanDigests.field.name')} htmlFor="scan-digest-name">
          <Input id="scan-digest-name" value={draft.name} onChange={(e) => set('name', e.target.value)} />
        </FormField>
        <div className="grid gap-5 sm:grid-cols-2">
          <FormField label={t('scanDigests.field.environments')} description={t('scanDigests.field.environmentsHint')}>
            <MultiSelect
              value={draft.environments}
              onChange={(next) => set('environments', next)}
              options={(environments.data ?? []).map((e) => ({ value: e.id, label: e.name }))}
              emptyLabel={t('scanDigests.allEnvironments')}
              ariaLabel={t('scanDigests.field.environments')}
            />
          </FormField>
          <FormField label={t('scanDigests.field.channels')} description={t('scanDigests.field.channelsHint')}>
            <MultiSelect
              value={draft.channels}
              onChange={(next) => set('channels', next)}
              options={(channels.data ?? []).map((c) => ({ value: c.id, label: c.name, description: c.type }))}
              placeholder={
                channels.isError ? t('scanDigests.channelsUnavailable') : t('scanDigests.field.channelsPlaceholder')
              }
              ariaLabel={t('scanDigests.field.channels')}
            />
          </FormField>
          <FormField
            label={t('scanDigests.field.severityFloor')}
            description={t('scanDigests.field.severityFloorHint')}
          >
            <Select
              value={draft.severityFloor}
              onChange={(value) => set('severityFloor', value as DigestSeverity)}
              options={DIGEST_SEVERITIES.map((s) => ({ value: s, label: t(`scanDigests.severity.${s}`) }))}
              ariaLabel={t('scanDigests.field.severityFloor')}
            />
          </FormField>
          <FormField label={t('scanDigests.field.topN')} htmlFor="scan-digest-top-n">
            <NumberInput
              id="scan-digest-top-n"
              value={draft.topN}
              min={1}
              max={100}
              disabled={!draft.includeTopImages}
              onChange={(next) => set('topN', next)}
            />
          </FormField>
        </div>
        <fieldset className="space-y-3">
          <legend className="mb-2 text-sm font-medium">{t('scanDigests.field.content')}</legend>
          <SwitchRow
            label={t('scanDigests.field.includeNew')}
            checked={draft.includeNew}
            onChange={(v) => set('includeNew', v)}
          />
          <SwitchRow
            label={t('scanDigests.field.includeTotals')}
            checked={draft.includeTotals}
            onChange={(v) => set('includeTotals', v)}
          />
          <SwitchRow
            label={t('scanDigests.field.includeTopImages')}
            checked={draft.includeTopImages}
            onChange={(v) => set('includeTopImages', v)}
          />
          <SwitchRow
            label={t('scanDigests.field.fixableOnly')}
            hint={t('scanDigests.field.fixableOnlyHint')}
            checked={draft.fixableOnly}
            onChange={(v) => set('fixableOnly', v)}
          />
        </fieldset>
        <ReadableScheduleField
          value={draft.cron}
          label={t('scanDigests.field.schedule')}
          hint={t('scanDigests.field.scheduleHint')}
          onChange={(cron) => set('cron', cron)}
        />
        <SwitchRow
          label={t('scanDigests.field.sendWhenEmpty')}
          hint={t('scanDigests.field.sendWhenEmptyHint')}
          checked={draft.sendWhenEmpty}
          onChange={(v) => set('sendWhenEmpty', v)}
        />
        <SwitchRow label={t('scanDigests.field.enabled')} checked={draft.enabled} onChange={(v) => set('enabled', v)} />
        {problem && <p className="text-xs text-muted-foreground">{problem}</p>}
      </DialogBody>
      <DialogFooter>
        <Button variant="outline" onClick={onClose}>
          {t('actions.cancel', { ns: 'common' })}
        </Button>
        <Button permission={PERM.SCANS_DIGESTS_MANAGE} disabled={save.isPending || problem !== null} onClick={submit}>
          {t('actions.save', { ns: 'common' })}
        </Button>
      </DialogFooter>
    </DialogContent>
  );
}
